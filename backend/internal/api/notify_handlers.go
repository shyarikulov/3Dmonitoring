package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"infra3d/internal/domain"
	"infra3d/internal/notify"
)

// ---------- channels ----------

func (s *Server) loadChannel(ctx context.Context, id int64) (string, notify.Config, error) {
	var kind string
	var enc []byte
	var c notify.Config
	if err := s.DB.QueryRow(ctx, `SELECT kind, config_enc FROM notify_channels WHERE id=$1`, id).Scan(&kind, &enc); err != nil {
		return "", c, err
	}
	plain, err := s.Box.Open(enc)
	if err != nil {
		return "", c, err
	}
	err = json.Unmarshal(plain, &c)
	return kind, c, err
}

func (s *Server) listChannels(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `SELECT c.id, c.name, c.kind, c.config_enc, c.enabled, c.created_at,
		(SELECT count(*) FROM notify_rules nr WHERE nr.channel_id=c.id) AS rules,
		(SELECT max(at) FROM notify_log l WHERE l.channel_id=c.id AND l.status='sent') AS last_sent,
		(SELECT error FROM notify_log l WHERE l.channel_id=c.id ORDER BY at DESC LIMIT 1) AS last_error,
		COALESCE(octet_length(c.voice_audio), 0) / 16000.0 AS audio_sec
		FROM notify_channels c ORDER BY c.name`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, rules int64
		var name, kind string
		var enc []byte
		var enabled bool
		var created time.Time
		var lastSent *time.Time
		var lastErr *string
		var audioSec float64
		if err := rows.Scan(&id, &name, &kind, &enc, &enabled, &created, &rules, &lastSent, &lastErr, &audioSec); err != nil {
			s.dbErr(w, err)
			return
		}
		var c notify.Config
		if plain, err := s.Box.Open(enc); err == nil {
			_ = json.Unmarshal(plain, &c)
		}
		out = append(out, map[string]any{"id": id, "name": name, "kind": kind, "enabled": enabled, "created_at": created,
			"rules": rules, "last_sent": lastSent, "last_error": lastErr, "config": c.Public(kind), "audio_sec": audioSec})
	}
	writeJSON(w, 200, out)
}

type channelIn struct {
	Name    string        `json:"name"`
	Kind    string        `json:"kind"`
	Enabled *bool         `json:"enabled"`
	Config  notify.Config `json:"config"`
}

func (s *Server) saveChannel(w http.ResponseWriter, r *http.Request, id int64) {
	var in channelIn
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 {
		fail(w, 400, "Nom 1–64 belgi")
		return
	}
	ctx := r.Context()
	if id > 0 {
		kind, old, err := s.loadChannel(ctx, id)
		if err != nil {
			s.dbErr(w, err)
			return
		}
		in.Kind = kind // kind is immutable
		in.Config.MergeSecrets(old)
	}
	if err := in.Config.Validate(in.Kind); err != nil {
		fail(w, 400, err.Error())
		return
	}
	plain, _ := json.Marshal(in.Config)
	enc, err := s.Box.Seal(plain)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	enabled := in.Enabled == nil || *in.Enabled
	if id == 0 {
		if err := s.DB.QueryRow(ctx, `INSERT INTO notify_channels (name, kind, config_enc, enabled) VALUES ($1,$2,$3,$4) RETURNING id`,
			in.Name, in.Kind, enc, enabled).Scan(&id); err != nil {
			s.dbErr(w, err)
			return
		}
		s.audit(r, "notify_channel_created", in.Name, map[string]string{"kind": in.Kind})
		writeJSON(w, 201, map[string]int64{"id": id})
		return
	}
	if _, err := s.DB.Exec(ctx, `UPDATE notify_channels SET name=$2, config_enc=$3, enabled=$4 WHERE id=$1`, id, in.Name, enc, enabled); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "notify_channel_updated", in.Name, map[string]any{"id": id, "enabled": enabled})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) createChannel(w http.ResponseWriter, r *http.Request) { s.saveChannel(w, r, 0) }

func (s *Server) updateChannel(w http.ResponseWriter, r *http.Request) {
	if id, ok := idParam(w, r); ok {
		s.saveChannel(w, r, id)
	}
}

func (s *Server) deleteChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM notify_channels WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "notify_channel_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) testChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if !s.Sess.Allow(r.Context(), "notify-test:"+strconv.FormatInt(id, 10), 6, time.Minute) {
		fail(w, 429, "Juda tez-tez: bir daqiqada ko'pi bilan 6 ta sinov")
		return
	}
	if _, _, err := s.loadChannel(r.Context(), id); err != nil {
		s.dbErr(w, err)
		return
	}
	// The worker delivers every notification (it has the outbound network path; the API is
	// deliberately isolated), so the test goes through the same path and waits for its result.
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	errText, err := notify.RequestTest(ctx, s.RDB, id)
	if err != nil {
		fail(w, 504, "Worker javob bermadi: "+err.Error())
		return
	}
	status := "sent"
	if errText != "" {
		status = "failed"
	}
	s.audit(r, "notify_channel_tested", strconv.FormatInt(id, 10), map[string]string{"status": status})
	if errText != "" {
		fail(w, 502, errText)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- rules ----------

type ruleRow struct {
	ID               int64     `db:"id" json:"id"`
	Name             string    `db:"name" json:"name"`
	ChannelID        int64     `db:"channel_id" json:"channel_id"`
	ChannelName      string    `db:"channel_name" json:"channel_name"`
	MinSeverity      string    `db:"min_severity" json:"min_severity"`
	DeviceTypes      []string  `db:"device_types" json:"device_types"`
	BuildingID       *int64    `db:"building_id" json:"building_id"`
	FloorID          *int64    `db:"floor_id" json:"floor_id"`
	NotifyResolved   bool      `db:"notify_resolved" json:"notify_resolved"`
	RepeatMin        int32     `db:"repeat_min" json:"repeat_min"`
	IncludeSimulated bool      `db:"include_simulated" json:"include_simulated"`
	Enabled          bool      `db:"enabled" json:"enabled"`
	CreatedAt        time.Time `db:"created_at" json:"created_at"`
}

func (s *Server) listRules(w http.ResponseWriter, r *http.Request) {
	out, err := list[ruleRow](r.Context(), s.DB, `SELECT nr.id, nr.name, nr.channel_id, c.name AS channel_name, nr.min_severity, nr.device_types,
		nr.building_id, nr.floor_id, nr.notify_resolved, nr.repeat_min, nr.include_simulated, nr.enabled, nr.created_at
		FROM notify_rules nr JOIN notify_channels c ON c.id=nr.channel_id ORDER BY nr.name`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type ruleIn struct {
	Name             string   `json:"name"`
	ChannelID        int64    `json:"channel_id"`
	MinSeverity      string   `json:"min_severity"`
	DeviceTypes      []string `json:"device_types"`
	BuildingID       *int64   `json:"building_id"`
	FloorID          *int64   `json:"floor_id"`
	NotifyResolved   bool     `json:"notify_resolved"`
	RepeatMin        int32    `json:"repeat_min"`
	IncludeSimulated bool     `json:"include_simulated"`
	Enabled          *bool    `json:"enabled"`
}

func (in *ruleIn) valid() string {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		return "Nom 1–80 belgi"
	}
	if in.ChannelID <= 0 {
		return "Kanal tanlang"
	}
	switch in.MinSeverity {
	case "critical", "high", "medium", "low", "info":
	case "":
		in.MinSeverity = "high"
	default:
		return "Noto'g'ri daraja"
	}
	if in.DeviceTypes == nil {
		in.DeviceTypes = []string{}
	}
	for _, t := range in.DeviceTypes {
		if !domain.ValidDeviceType(t) {
			return "Noto'g'ri qurilma turi: " + t
		}
	}
	if in.RepeatMin != 0 && (in.RepeatMin < 5 || in.RepeatMin > 1440) {
		return "Takrorlash 0 (o'chiq) yoki 5–1440 daqiqa"
	}
	return ""
}

func (s *Server) saveRule(w http.ResponseWriter, r *http.Request, id int64) {
	var in ruleIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	enabled := in.Enabled == nil || *in.Enabled
	ctx := r.Context()
	if id == 0 {
		if err := s.DB.QueryRow(ctx, `INSERT INTO notify_rules (name, channel_id, min_severity, device_types, building_id, floor_id, notify_resolved,
			repeat_min, include_simulated, enabled) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			in.Name, in.ChannelID, in.MinSeverity, in.DeviceTypes, in.BuildingID, in.FloorID, in.NotifyResolved, in.RepeatMin, in.IncludeSimulated, enabled).Scan(&id); err != nil {
			s.dbErr(w, err)
			return
		}
		s.audit(r, "notify_rule_created", in.Name, in)
		writeJSON(w, 201, map[string]int64{"id": id})
		return
	}
	tag, err := s.DB.Exec(ctx, `UPDATE notify_rules SET name=$2, channel_id=$3, min_severity=$4, device_types=$5, building_id=$6, floor_id=$7,
		notify_resolved=$8, repeat_min=$9, include_simulated=$10, enabled=$11 WHERE id=$1`,
		id, in.Name, in.ChannelID, in.MinSeverity, in.DeviceTypes, in.BuildingID, in.FloorID, in.NotifyResolved, in.RepeatMin, in.IncludeSimulated, enabled)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "notify_rule_updated", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) { s.saveRule(w, r, 0) }

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request) {
	if id, ok := idParam(w, r); ok {
		s.saveRule(w, r, id)
	}
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM notify_rules WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "notify_rule_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) notifyLog(w http.ResponseWriter, r *http.Request) {
	type row struct {
		ID          int64     `db:"id" json:"id"`
		At          time.Time `db:"at" json:"at"`
		ChannelID   *int64    `db:"channel_id" json:"channel_id"`
		ChannelName *string   `db:"channel_name" json:"channel_name"`
		Kind        string    `db:"kind" json:"kind"`
		Status      string    `db:"status" json:"status"`
		Error       *string   `db:"error" json:"error"`
		Message     string    `db:"message" json:"message"`
		AlertIDs    []int64   `db:"alert_ids" json:"alert_ids"`
	}
	out, err := list[row](r.Context(), s.DB, `SELECT l.id, l.at, l.channel_id, c.name AS channel_name, l.kind, l.status, l.error, l.message, l.alert_ids
		FROM notify_log l LEFT JOIN notify_channels c ON c.id=l.channel_id ORDER BY l.at DESC LIMIT $1`, qInt(r, "limit", 100, 500))
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) getNotifySettings(w http.ResponseWriter, r *http.Request) {
	var hold int32
	var pu *string
	if err := s.DB.QueryRow(r.Context(), `SELECT hold_sec, public_url FROM notify_settings WHERE id=1`).Scan(&hold, &pu); err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"hold_sec": hold, "public_url": pu})
}

func (s *Server) putNotifySettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		HoldSec   int32   `json:"hold_sec"`
		PublicURL *string `json:"public_url"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.HoldSec < 0 || in.HoldSec > 900 {
		fail(w, 400, "Kutish vaqti 0–900 soniya")
		return
	}
	in.PublicURL = emptyToNil(in.PublicURL)
	if in.PublicURL != nil {
		v := strings.TrimRight(*in.PublicURL, "/")
		if !strings.HasPrefix(v, "https://") && !strings.HasPrefix(v, "http://") || len(v) > 200 || strings.ContainsAny(v, " \n\r\"'<>") {
			fail(w, 400, "Tizim manzili https://... ko'rinishida bo'lsin")
			return
		}
		in.PublicURL = &v
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE notify_settings SET hold_sec=$1, public_url=$2 WHERE id=1`, in.HoldSec, in.PublicURL); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "notify_settings_updated", "", in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
