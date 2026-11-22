package api

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"infra3d/internal/auth"
	"infra3d/internal/domain"
	"infra3d/internal/kuma"
	"infra3d/internal/zabbix"
)

type integrationRow struct {
	ID           int64      `db:"id" json:"id"`
	Kind         string     `db:"kind" json:"kind"`
	Name         string     `db:"name" json:"name"`
	URL          string     `db:"url" json:"url"`
	VerifyTLS    bool       `db:"verify_tls" json:"verify_tls"`
	IntervalSec  int32      `db:"interval_sec" json:"interval_sec"`
	Enabled      bool       `db:"enabled" json:"enabled"`
	IsSimulated  bool       `db:"is_simulated" json:"is_simulated"`
	Version      *string    `db:"version" json:"version"`
	LastSyncAt   *time.Time `db:"last_sync_at" json:"last_sync_at"`
	LastOKAt     *time.Time `db:"last_ok_at" json:"last_ok_at"`
	LastError    *string    `db:"last_error" json:"last_error"`
	HostsTotal   int32      `db:"hosts_total" json:"hosts_total"`
	HostsMatched int32      `db:"hosts_matched" json:"hosts_matched"`
	Devices      int64      `db:"devices" json:"devices"`
}

func (s *Server) listIntegrations(w http.ResponseWriter, r *http.Request) {
	out, err := list[integrationRow](r.Context(), s.DB, `SELECT i.id, i.kind, i.name, i.url, i.verify_tls, i.interval_sec, i.enabled, i.is_simulated,
		i.version, i.last_sync_at, i.last_ok_at, i.last_error, i.hosts_total, i.hosts_matched,
		(SELECT count(*) FROM zabbix_hosts z JOIN devices d ON d.id=z.device_id WHERE z.integration_id=i.id AND d.monitor_source <> 'native') AS devices
		FROM integrations i ORDER BY i.name`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type integrationIn struct {
	// "zabbix" (default, unchanged behaviour) or "uptime_kuma"
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Token       string `json:"token"`
	VerifyTLS   bool   `json:"verify_tls"`
	IntervalSec int32  `json:"interval_sec"`
	Enabled     *bool  `json:"enabled"`
}

var zbxTokenRe = regexp.MustCompile(`^[A-Za-z0-9]{32,128}$`)

// Uptime Kuma API keys look like "uk1_xxxxxxxx…"; accept any visible ASCII without spaces.
var kumaKeyRe = regexp.MustCompile(`^[\x21-\x7e]{8,200}$`)

func (in *integrationIn) valid(create bool) string {
	in.Name, in.URL, in.Token = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL), strings.TrimSpace(in.Token)
	if in.Kind == "" {
		in.Kind = "zabbix"
	}
	if in.Name == "" || len(in.Name) > 64 {
		return "Nom 1–64 belgi"
	}
	switch in.Kind {
	case "zabbix":
		if _, err := zabbix.New(in.URL, "x", true); err != nil || len(in.URL) > 300 {
			return "Zabbix URL http(s)://host/... ko'rinishida bo'lsin"
		}
		if (create || in.Token != "") && !zbxTokenRe.MatchString(in.Token) {
			return "Zabbix API token (Users → API tokens) 32–128 belgili bo'lsin"
		}
	case "uptime_kuma":
		if _, err := kuma.New(in.URL, "x", true); err != nil || len(in.URL) > 300 {
			return "Uptime Kuma URL http(s)://host:3001 ko'rinishida bo'lsin"
		}
		if (create || in.Token != "") && !kumaKeyRe.MatchString(in.Token) {
			return "Uptime Kuma API kaliti (Settings → API Keys) 8–200 belgi, bo'shliqsiz"
		}
	default:
		return "Integratsiya turi: zabbix yoki uptime_kuma"
	}
	if in.IntervalSec == 0 {
		in.IntervalSec = 60
	}
	if in.IntervalSec < 30 || in.IntervalSec > 3600 {
		return "Sinxronlash intervali 30–3600 soniya"
	}
	return ""
}

func (s *Server) createIntegration(w http.ResponseWriter, r *http.Request) {
	var in integrationIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(true); m != "" {
		fail(w, 400, m)
		return
	}
	enc, err := s.Box.Seal([]byte(in.Token))
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	enabled := in.Enabled == nil || *in.Enabled
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO integrations (kind, name, url, secret_enc, verify_tls, interval_sec, enabled) VALUES ($7,$1,$2,$3,$4,$5,$6) RETURNING id`,
		in.Name, in.URL, enc, in.VerifyTLS, in.IntervalSec, enabled, in.Kind).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "integration_created", in.Name, map[string]any{"kind": in.Kind, "url": in.URL, "interval": in.IntervalSec})
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateIntegration(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in integrationIn
	if !decode(w, r, &in) {
		return
	}
	// the kind of an existing integration never changes; validate against the stored one
	if err := s.DB.QueryRow(r.Context(), `SELECT kind FROM integrations WHERE id=$1`, id).Scan(&in.Kind); err != nil {
		s.dbErr(w, err)
		return
	}
	if m := in.valid(false); m != "" {
		fail(w, 400, m)
		return
	}
	enabled := in.Enabled == nil || *in.Enabled
	var err error
	if in.Token != "" {
		enc, e := s.Box.Seal([]byte(in.Token))
		if e != nil {
			fail(w, 500, "internal_error")
			return
		}
		_, err = s.DB.Exec(r.Context(), `UPDATE integrations SET name=$2, url=$3, secret_enc=$4, verify_tls=$5, interval_sec=$6, enabled=$7 WHERE id=$1`,
			id, in.Name, in.URL, enc, in.VerifyTLS, in.IntervalSec, enabled)
	} else {
		_, err = s.DB.Exec(r.Context(), `UPDATE integrations SET name=$2, url=$3, verify_tls=$4, interval_sec=$5, enabled=$6 WHERE id=$1`,
			id, in.Name, in.URL, in.VerifyTLS, in.IntervalSec, enabled)
	}
	if err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "integration_updated", strconv.FormatInt(id, 10), map[string]any{"url": in.URL, "token_changed": in.Token != "", "enabled": enabled})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteIntegration(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	// devices that relied on this integration become unmonitored-by-zabbix (native fallback is the admin's choice)
	_, _ = s.DB.Exec(ctx, `UPDATE devices d SET zabbix_hostid=NULL,
		monitor_source = CASE WHEN d.monitor_source='both' THEN 'native' ELSE d.monitor_source END,
		status = CASE WHEN d.monitor_source='zabbix' THEN 'unknown' ELSE d.status END
		FROM zabbix_hosts z WHERE z.integration_id=$1 AND z.device_id=d.id`, id)
	// Uptime Kuma: close its open alerts and drop the monitors' history (samples have no FK)
	_, _ = s.DB.Exec(ctx, `UPDATE alerts SET status='resolved', resolved_at=now(), resolution_notes=COALESCE(resolution_notes,'Integratsiya o''chirildi')
		WHERE dedup_key LIKE 'kuma:' || $1::text || ':%' AND status <> 'resolved'`, id)
	_, _ = s.DB.Exec(ctx, `DELETE FROM kuma_samples WHERE monitor_id IN (SELECT id FROM kuma_monitors WHERE integration_id=$1)`, id)
	tag, err := s.DB.Exec(ctx, `DELETE FROM integrations WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "integration_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) zabbixClient(ctx context.Context, id int64) (*zabbix.Client, error) {
	var url string
	var enc []byte
	var verify bool
	if err := s.DB.QueryRow(ctx, `SELECT url, secret_enc, verify_tls FROM integrations WHERE id=$1`, id).Scan(&url, &enc, &verify); err != nil {
		return nil, err
	}
	tok, err := s.Box.Open(enc)
	if err != nil {
		return nil, err
	}
	return zabbix.New(url, string(tok), verify)
}

func (s *Server) testIntegration(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if !s.Sess.Allow(r.Context(), "zbx-test:"+strconv.FormatInt(id, 10), 6, time.Minute) {
		fail(w, 429, "Juda tez-tez: bir daqiqada ko'pi bilan 6 ta sinov")
		return
	}
	var kind string
	if err := s.DB.QueryRow(r.Context(), `SELECT kind FROM integrations WHERE id=$1`, id).Scan(&kind); err != nil {
		s.dbErr(w, err)
		return
	}
	if kind == "uptime_kuma" {
		// the API is not on the monitoring network: the worker runs the test and answers via Redis
		req := strconv.FormatInt(id, 10) + ":" + auth.RandomToken(8)
		if err := s.RDB.LPush(r.Context(), kuma.TestQueue, req).Err(); err != nil {
			fail(w, 500, "internal_error")
			return
		}
		res, err := s.RDB.BRPop(r.Context(), 30*time.Second, kuma.TestQueue+":res:"+req).Result()
		if err != nil || len(res) < 2 {
			fail(w, 504, "Monitoring worker javob bermadi (worker ishlayaptimi?)")
			return
		}
		var out kuma.TestResult
		if json.Unmarshal([]byte(res[1]), &out) != nil {
			fail(w, 500, "internal_error")
			return
		}
		if out.Error != "" {
			fail(w, 502, out.Error)
			return
		}
		writeJSON(w, 200, map[string]any{"version": "Uptime Kuma", "hosts": out.Monitors})
		return
	}
	c, err := s.zabbixClient(r.Context(), id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	v, err := c.Version(ctx)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	hosts, err := c.Hosts(ctx)
	if err != nil {
		fail(w, 502, "Versiya "+v+" aniqlandi, lekin token bilan ma'lumot olinmadi: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"version": v, "hosts": len(hosts)})
}

func (s *Server) syncIntegration(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var kind string
	if err := s.DB.QueryRow(r.Context(), `SELECT kind FROM integrations WHERE id=$1`, id).Scan(&kind); err != nil {
		s.dbErr(w, err)
		return
	}
	q := zabbix.SyncQueue
	if kind == "uptime_kuma" {
		q = kuma.SyncQueue
	}
	s.RDB.LPush(r.Context(), q, id)
	writeJSON(w, 202, map[string]bool{"queued": true})
}

func (s *Server) integrationHosts(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	type row struct {
		HostID      string     `db:"hostid" json:"hostid"`
		Host        string     `db:"host" json:"host"`
		Name        *string    `db:"name" json:"name"`
		IP          *string    `db:"ip" json:"ip"`
		MAC         *string    `db:"mac" json:"mac"`
		Available   *int32     `db:"available" json:"available"`
		ICMPValue   *float64   `db:"icmp_value" json:"icmp_value"`
		ICMPClock   *time.Time `db:"icmp_clock" json:"icmp_clock"`
		Problems    int32      `db:"problems" json:"problems"`
		MaxPriority *int32     `db:"max_priority" json:"max_priority"`
		Status      *string    `db:"status" json:"status"`
		DeviceID    *int64     `db:"device_id" json:"device_id"`
		DeviceName  *string    `db:"device_name" json:"device_name"`
		Source      *string    `db:"monitor_source" json:"monitor_source"`
		UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	}
	cond := ""
	if r.URL.Query().Get("unmatched") == "1" {
		cond = " AND z.device_id IS NULL"
	}
	out, err := list[row](r.Context(), s.DB, `SELECT z.hostid, z.host, z.name, host(z.ip) AS ip, z.mac::text AS mac, z.available, z.icmp_value, z.icmp_clock,
		z.problems, z.max_priority, z.status, z.device_id, d.name AS device_name, d.monitor_source, z.updated_at
		FROM zabbix_hosts z LEFT JOIN devices d ON d.id=z.device_id WHERE z.integration_id=$1`+cond+` ORDER BY z.device_id NULLS FIRST, z.host LIMIT 5000`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) importZabbixHost(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	hostid := chi.URLParam(r, "hostid")
	var in struct {
		Type   string `json:"type"`
		Source string `json:"monitor_source"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Type == "" {
		in.Type = "other"
	}
	if !domain.ValidDeviceType(in.Type) {
		fail(w, 400, "Noto'g'ri qurilma turi")
		return
	}
	if in.Source == "" {
		in.Source = "zabbix"
	}
	if in.Source != "zabbix" && in.Source != "both" {
		fail(w, 400, "Manba zabbix yoki both")
		return
	}
	ctx := r.Context()
	var devID int64
	err := s.DB.QueryRow(ctx, `INSERT INTO devices (name, type, ip, mac, mac_source, monitoring_enabled, monitor_icmp, monitor_source, zabbix_hostid, is_simulated, status)
		SELECT COALESCE(NULLIF(z.name,''), z.host), $3, z.ip, z.mac, CASE WHEN z.mac IS NULL THEN NULL ELSE 'zabbix' END,
		       true, $4 = 'both' AND z.ip IS NOT NULL, $4, z.hostid, i.is_simulated, 'unknown'
		FROM zabbix_hosts z JOIN integrations i ON i.id=z.integration_id
		WHERE z.integration_id=$1 AND z.hostid=$2 AND z.device_id IS NULL
		RETURNING id`, id, hostid, in.Type, in.Source).Scan(&devID)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	_, _ = s.DB.Exec(ctx, `UPDATE zabbix_hosts SET device_id=$3 WHERE integration_id=$1 AND hostid=$2`, id, hostid, devID)
	s.RDB.LPush(ctx, zabbix.SyncQueue, id)
	s.audit(r, "zabbix_host_imported", hostid, map[string]any{"device_id": devID, "type": in.Type})
	writeJSON(w, 201, map[string]int64{"id": devID})
}

func (s *Server) linkZabbixHost(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	hostid := chi.URLParam(r, "hostid")
	var in struct {
		DeviceID int64  `json:"device_id"`
		Source   string `json:"monitor_source"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Source != "zabbix" && in.Source != "both" && in.Source != "native" {
		fail(w, 400, "Manba: zabbix, both yoki native")
		return
	}
	ctx := r.Context()
	var exists bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM zabbix_hosts WHERE integration_id=$1 AND hostid=$2)`, id, hostid).Scan(&exists); err != nil || !exists {
		fail(w, 404, "not_found")
		return
	}
	_, _ = s.DB.Exec(ctx, `UPDATE devices SET zabbix_hostid=NULL WHERE zabbix_hostid=$1 AND id <> $2`, hostid, in.DeviceID)
	tag, err := s.DB.Exec(ctx, `UPDATE devices SET zabbix_hostid=$2, monitor_source=$3, updated_at=now() WHERE id=$1`, in.DeviceID, hostid, in.Source)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	_, _ = s.DB.Exec(ctx, `UPDATE zabbix_hosts SET device_id=$3 WHERE integration_id=$1 AND hostid=$2`, id, hostid, in.DeviceID)
	s.RDB.LPush(ctx, zabbix.SyncQueue, id)
	s.audit(r, "zabbix_host_linked", hostid, in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
