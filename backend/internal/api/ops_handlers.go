package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"infra3d/internal/domain"
	"infra3d/internal/monitor"
	"infra3d/internal/realtime"
)

// ================= Network points =================

type networkPoint struct {
	ID                  int64      `db:"id" json:"id"`
	PointNumber         string     `db:"point_number" json:"point_number"`
	BuildingID          *int64     `db:"building_id" json:"building_id"`
	FloorID             *int64     `db:"floor_id" json:"floor_id"`
	RoomID              *int64     `db:"room_id" json:"room_id"`
	WallPosition        *string    `db:"wall_position" json:"wall_position"`
	PosX                *float64   `db:"pos_x" json:"pos_x"`
	PosZ                *float64   `db:"pos_z" json:"pos_z"`
	SwitchDeviceID      *int64     `db:"switch_device_id" json:"switch_device_id"`
	SwitchPortIndex     *int32     `db:"switch_port_index" json:"switch_port_index"`
	PatchPanel          *string    `db:"patch_panel" json:"patch_panel"`
	PatchPanelPort      *string    `db:"patch_panel_port" json:"patch_panel_port"`
	VLAN                *int32     `db:"vlan" json:"vlan"`
	MAC                 *string    `db:"mac" json:"mac"`
	IP                  *string    `db:"ip" json:"ip"`
	ConnectedDeviceID   *int64     `db:"connected_device_id" json:"connected_device_id"`
	Duplex              *string    `db:"duplex" json:"duplex"`
	SocketOccupied      *bool      `db:"socket_occupied" json:"socket_occupied"`
	CableConnected      *bool      `db:"cable_connected" json:"cable_connected"`
	Reserved            bool       `db:"reserved" json:"reserved"`
	Faulty              bool       `db:"faulty" json:"faulty"`
	IsSimulated         bool       `db:"is_simulated" json:"is_simulated"`
	Notes               *string    `db:"notes" json:"notes"`
	SwitchName          *string    `db:"switch_name" json:"switch_name"`
	SwitchIP            *string    `db:"switch_ip" json:"switch_ip"`
	SwitchStatus        *string    `db:"switch_status" json:"switch_status"`
	PortName            *string    `db:"port_name" json:"port_name"`
	OperStatus          *string    `db:"oper_status" json:"link_status"`
	AdminStatus         *string    `db:"admin_status" json:"admin_status"`
	SpeedMbps           *int64     `db:"speed_mbps" json:"speed_mbps"`
	PortUpdatedAt       *time.Time `db:"port_updated_at" json:"last_seen"`
	ConnectedDeviceName *string    `db:"connected_device_name" json:"connected_device_name"`
	FloorLevel          *int32     `db:"floor_level" json:"floor_level"`
	RoomNumber          *string    `db:"room_number" json:"room_number"`
	Occupancy           string     `db:"occupancy" json:"occupancy"`
}

const npSelect = `SELECT id, point_number, building_id, floor_id, room_id, wall_position, pos_x, pos_z, switch_device_id,
	switch_port_index, patch_panel, patch_panel_port, vlan, mac::text AS mac, host(ip) AS ip, connected_device_id, duplex,
	socket_occupied, cable_connected, reserved, faulty, is_simulated, notes, switch_name, switch_ip, switch_status, port_name,
	oper_status, admin_status, speed_mbps, port_updated_at, connected_device_name, floor_level, room_number, occupancy
	FROM network_points_v`

func (s *Server) listNetworkPoints(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var where []string
	var args []any
	add := func(c string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(c, "?", "$"+strconv.Itoa(len(args))))
	}
	if v := qInt64(r, "building_id"); v != nil {
		add("building_id = ?", *v)
	}
	if v := qInt64(r, "floor_id"); v != nil {
		add("floor_id = ?", *v)
	}
	if v := qInt64(r, "room_id"); v != nil {
		add("room_id = ?", *v)
	}
	if v := qInt64(r, "switch_id"); v != nil {
		add("switch_device_id = ?", *v)
	}
	if v := q.Get("occupancy"); v != "" {
		add("occupancy = ?", v)
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		add("(point_number ILIKE ? OR switch_name ILIKE ? OR patch_panel ILIKE ? OR connected_device_name ILIKE ?)", "%"+v+"%")
		p := "$" + strconv.Itoa(len(args))
		where[len(where)-1] = fmt.Sprintf("(point_number ILIKE %[1]s OR switch_name ILIKE %[1]s OR patch_panel ILIKE %[1]s OR connected_device_name ILIKE %[1]s)", p)
	}
	switch q.Get("simulated") {
	case "yes":
		where = append(where, "is_simulated")
	case "no":
		where = append(where, "NOT is_simulated")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	ctx := r.Context()
	var total int64
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM network_points_v"+cond, args...).Scan(&total); err != nil {
		s.dbErr(w, err)
		return
	}
	items, err := list[networkPoint](ctx, s.DB, npSelect+cond+fmt.Sprintf(" ORDER BY floor_level NULLS LAST, room_number NULLS LAST, point_number LIMIT %d OFFSET %d",
		qInt(r, "limit", 100, 1000), qInt(r, "offset", 0, 0)), args...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) networkPointSummary(w http.ResponseWriter, r *http.Request) {
	group := map[string]string{
		"building": "COALESCE(b.name, '—')",
		"floor":    "COALESCE(b.name || ' / ' || f.name, '—')",
		"room":     "COALESCE(b.name || ' / ' || f.name || ' / ' || r.number, '—')",
	}[r.URL.Query().Get("by")]
	if group == "" {
		group = "COALESCE(b.name || ' / ' || f.name, '—')"
	}
	type row struct {
		Group    string `db:"grp" json:"group"`
		Total    int64  `db:"total" json:"total"`
		Occupied int64  `db:"occupied" json:"occupied"`
		Free     int64  `db:"free" json:"free"`
		LinkDown int64  `db:"link_down" json:"link_down"`
		Faulty   int64  `db:"faulty" json:"faulty"`
		Reserved int64  `db:"reserved" json:"reserved"`
		Unknown  int64  `db:"unknown" json:"unknown"`
	}
	out, err := list[row](r.Context(), s.DB, `SELECT `+group+` AS grp, count(*) AS total,
		count(*) FILTER (WHERE occupancy='occupied') AS occupied, count(*) FILTER (WHERE occupancy='free') AS free,
		count(*) FILTER (WHERE occupancy='link_down') AS link_down, count(*) FILTER (WHERE occupancy='faulty') AS faulty,
		count(*) FILTER (WHERE occupancy='reserved') AS reserved, count(*) FILTER (WHERE occupancy='unknown') AS unknown
		FROM network_points_v np LEFT JOIN buildings b ON b.id=np.building_id LEFT JOIN floors f ON f.id=np.floor_id LEFT JOIN rooms r ON r.id=np.room_id
		GROUP BY 1 ORDER BY 1`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type npIn struct {
	PointNumber       string   `json:"point_number"`
	FloorID           *int64   `json:"floor_id"`
	RoomID            *int64   `json:"room_id"`
	WallPosition      *string  `json:"wall_position"`
	PosX              *float64 `json:"pos_x"`
	PosZ              *float64 `json:"pos_z"`
	SwitchDeviceID    *int64   `json:"switch_device_id"`
	SwitchPortIndex   *int32   `json:"switch_port_index"`
	PatchPanel        *string  `json:"patch_panel"`
	PatchPanelPort    *string  `json:"patch_panel_port"`
	VLAN              *int32   `json:"vlan"`
	MAC               *string  `json:"mac"`
	IP                *string  `json:"ip"`
	ConnectedDeviceID *int64   `json:"connected_device_id"`
	Duplex            *string  `json:"duplex"`
	SocketOccupied    *bool    `json:"socket_occupied"`
	CableConnected    *bool    `json:"cable_connected"`
	Reserved          bool     `json:"reserved"`
	Faulty            bool     `json:"faulty"`
	Notes             *string  `json:"notes"`
}

func (in *npIn) valid() string {
	in.PointNumber = strings.TrimSpace(in.PointNumber)
	if in.PointNumber == "" || len(in.PointNumber) > 64 {
		return "Nuqta raqami 1–64 belgi"
	}
	in.MAC, in.IP = emptyToNil(in.MAC), emptyToNil(in.IP)
	in.WallPosition, in.PatchPanel, in.PatchPanelPort, in.Duplex, in.Notes =
		emptyToNil(in.WallPosition), emptyToNil(in.PatchPanel), emptyToNil(in.PatchPanelPort), emptyToNil(in.Duplex), emptyToNil(in.Notes)
	if in.MAC != nil {
		m, err := domain.NormalizeMAC(*in.MAC)
		if err != nil {
			return err.Error()
		}
		in.MAC = &m
	}
	if in.IP != nil {
		a, err := domain.MonitorableIP(*in.IP)
		if err != nil {
			return err.Error()
		}
		v := a.String()
		in.IP = &v
	}
	if in.VLAN != nil && (*in.VLAN < 1 || *in.VLAN > 4094) {
		return "VLAN 1–4094"
	}
	if (in.SwitchDeviceID == nil) != (in.SwitchPortIndex == nil) {
		return "Switch va port birga ko'rsatilishi kerak"
	}
	if (in.PosX == nil) != (in.PosZ == nil) {
		return "Ikkala koordinata kerak"
	}
	return ""
}

func (s *Server) createNetworkPoint(w http.ResponseWriter, r *http.Request) {
	var in npIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	var id int64
	err := s.DB.QueryRow(r.Context(), `INSERT INTO network_points (point_number, building_id, floor_id, room_id, wall_position, pos_x, pos_z,
		switch_device_id, switch_port_index, patch_panel, patch_panel_port, vlan, mac, ip, connected_device_id, duplex, socket_occupied,
		cable_connected, reserved, faulty, notes)
		VALUES ($1,(SELECT building_id FROM floors WHERE id=$2),$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::macaddr,$13::inet,$14,$15,$16,$17,$18,$19,$20) RETURNING id`,
		in.PointNumber, in.FloorID, in.RoomID, in.WallPosition, in.PosX, in.PosZ, in.SwitchDeviceID, in.SwitchPortIndex, in.PatchPanel,
		in.PatchPanelPort, in.VLAN, in.MAC, in.IP, in.ConnectedDeviceID, in.Duplex, in.SocketOccupied, in.CableConnected, in.Reserved, in.Faulty, in.Notes).Scan(&id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "network_point_created", in.PointNumber, in)
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateNetworkPoint(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in npIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE network_points SET point_number=$2, building_id=(SELECT building_id FROM floors WHERE id=$3),
		floor_id=$3, room_id=$4, wall_position=$5, pos_x=$6, pos_z=$7, switch_device_id=$8, switch_port_index=$9, patch_panel=$10,
		patch_panel_port=$11, vlan=$12, mac=$13::macaddr, ip=$14::inet, connected_device_id=$15, duplex=$16, socket_occupied=$17,
		cable_connected=$18, reserved=$19, faulty=$20, notes=$21 WHERE id=$1`,
		id, in.PointNumber, in.FloorID, in.RoomID, in.WallPosition, in.PosX, in.PosZ, in.SwitchDeviceID, in.SwitchPortIndex, in.PatchPanel,
		in.PatchPanelPort, in.VLAN, in.MAC, in.IP, in.ConnectedDeviceID, in.Duplex, in.SocketOccupied, in.CableConnected, in.Reserved, in.Faulty, in.Notes)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "network_point_updated", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteNetworkPoint(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM network_points WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "network_point_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ================= Alerts =================

type alertRow struct {
	ID              int64      `db:"id" json:"id"`
	DeviceID        *int64     `db:"device_id" json:"device_id"`
	DeviceName      *string    `db:"device_name" json:"device_name"`
	DeviceIP        *string    `db:"device_ip" json:"device_ip"`
	Location        *string    `db:"location" json:"location"`
	Type            string     `db:"type" json:"type"`
	Severity        string     `db:"severity" json:"severity"`
	Title           string     `db:"title" json:"title"`
	Description     *string    `db:"description" json:"description"`
	RootCause       *string    `db:"root_cause" json:"root_cause"`
	Status          string     `db:"status" json:"status"`
	AssignedTo      *int64     `db:"assigned_to" json:"assigned_to"`
	AssignedName    *string    `db:"assigned_name" json:"assigned_name"`
	ResolutionNotes *string    `db:"resolution_notes" json:"resolution_notes"`
	Occurrences     int32      `db:"occurrences" json:"occurrences"`
	Source          string     `db:"source" json:"source"`
	FirstAt         time.Time  `db:"first_at" json:"first_at"`
	LastAt          time.Time  `db:"last_at" json:"last_at"`
	ResolvedAt      *time.Time `db:"resolved_at" json:"resolved_at"`
	// grouping set by root-cause correlation (monitor.adoptChildren)
	ParentAlertID *int64 `db:"parent_alert_id" json:"parent_alert_id"`
	ChildCount    int32  `db:"child_count" json:"child_count"`
	ChildActive   int32  `db:"child_active" json:"child_active"`
}

const alertSelect = `SELECT a.id, a.device_id, d.name AS device_name, host(d.ip) AS device_ip,
	NULLIF(concat_ws(' / ', b.name, f.name, r.number), '') AS location,
	a.type, a.severity, a.title, a.description, a.root_cause, a.status, a.assigned_to, u.username AS assigned_name,
	a.resolution_notes, a.occurrences, a.source, a.first_at, a.last_at, a.resolved_at, a.parent_alert_id,
	(SELECT count(*) FROM alerts c WHERE c.parent_alert_id=a.id)::int AS child_count,
	(SELECT count(*) FROM alerts c WHERE c.parent_alert_id=a.id AND c.status<>'resolved')::int AS child_active
	FROM alerts a LEFT JOIN devices d ON d.id=a.device_id LEFT JOIN buildings b ON b.id=d.building_id
	LEFT JOIN floors f ON f.id=d.floor_id LEFT JOIN rooms r ON r.id=d.room_id LEFT JOIN users u ON u.id=a.assigned_to`

func (s *Server) listAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var where []string
	var args []any
	add := func(c string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(c, "?", "$"+strconv.Itoa(len(args))))
	}
	switch st := q.Get("status"); st {
	case "", "active":
		where = append(where, "a.status <> 'resolved'")
	case "all":
	default:
		add("a.status = ?", st)
	}
	if v := q.Get("severity"); v != "" {
		add("a.severity = ?", v)
	}
	if v := q.Get("source"); v != "" {
		add("a.source = ?", v)
	}
	if v := q.Get("type"); v != "" {
		add("a.type = ?", v)
	}
	if v := qInt64(r, "device_id"); v != nil {
		add("a.device_id = ?", *v)
	}
	if v := qInt64(r, "parent"); v != nil {
		add("a.parent_alert_id = ?", *v)
	}
	if q.Get("top") == "1" {
		// children are hidden only while their parent is still active; once the parent
		// is resolved a still-open child is shown on its own so it is never lost
		where = append(where, `(a.parent_alert_id IS NULL OR NOT EXISTS (SELECT 1 FROM alerts p
			WHERE p.id=a.parent_alert_id AND p.status<>'resolved'))`)
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	ctx := r.Context()
	var total int64
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM alerts a"+cond, args...).Scan(&total); err != nil {
		s.dbErr(w, err)
		return
	}
	items, err := list[alertRow](ctx, s.DB, alertSelect+cond+fmt.Sprintf(` ORDER BY CASE a.severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1
		WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END, a.last_at DESC LIMIT %d OFFSET %d`, qInt(r, "limit", 100, 500), qInt(r, "offset", 0, 0)), args...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) alertAction(w http.ResponseWriter, r *http.Request, action, sql string, note *string, args ...any) {
	s.alertActionThen(w, r, action, sql, note, nil, args...)
}

// alertActionThen runs after(ctx, id) once the alert itself has changed, before the response.
func (s *Server) alertActionThen(w http.ResponseWriter, r *http.Request, action, sql string, note *string,
	after func(ctx context.Context, id int64) map[string]any, args ...any) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tag, err := s.DB.Exec(ctx, sql, append([]any{id}, args...)...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 409, "Holatni o'zgartirib bo'lmaydi")
		return
	}
	sess := sessionFrom(r)
	_, _ = s.DB.Exec(ctx, `INSERT INTO alert_history (alert_id, user_id, username, action, note) VALUES ($1,$2,$3,$4,$5)`, id, sess.UserID, sess.Username, action, note)
	realtime.Publish(ctx, s.RDB, "alert", map[string]any{"id": id, "action": action})
	detail := map[string]any{"note": note}
	resp := map[string]any{"ok": true}
	if after != nil {
		for k, v := range after(ctx, id) {
			detail[k] = v
			resp[k] = v
		}
	}
	s.audit(r, "alert_"+action, strconv.FormatInt(id, 10), detail)
	writeJSON(w, 200, resp)
}

// ackAlert acknowledges one alert; with ?children=1 its open child alerts
// (grouped under it by root-cause correlation) are acknowledged too, each with its own history row.
func (s *Server) ackAlert(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	var after func(ctx context.Context, id int64) map[string]any
	if r.URL.Query().Get("children") == "1" {
		after = func(ctx context.Context, id int64) map[string]any {
			rows, err := s.DB.Query(ctx, `UPDATE alerts SET status='acknowledged', assigned_to=COALESCE(assigned_to,$2)
				WHERE parent_alert_id=$1 AND status='open' RETURNING id`, id, sess.UserID)
			if err != nil {
				return map[string]any{"children_acknowledged": 0}
			}
			var ids []int64
			for rows.Next() {
				var c int64
				if rows.Scan(&c) == nil {
					ids = append(ids, c)
				}
			}
			rows.Close()
			note := "ota hodisa #" + strconv.FormatInt(id, 10) + " bilan birga"
			for _, c := range ids {
				_, _ = s.DB.Exec(ctx, `INSERT INTO alert_history (alert_id, user_id, username, action, note) VALUES ($1,$2,$3,'acknowledged',$4)`,
					c, sess.UserID, sess.Username, note)
			}
			if len(ids) > 0 {
				realtime.Publish(ctx, s.RDB, "alert", map[string]any{"id": id, "action": "acknowledged", "children": len(ids)})
			}
			return map[string]any{"children_acknowledged": len(ids)}
		}
	}
	s.alertActionThen(w, r, "acknowledged", `UPDATE alerts SET status='acknowledged', assigned_to=COALESCE(assigned_to,$2) WHERE id=$1 AND status='open'`, nil, after, sess.UserID)
}

func (s *Server) resolveAlert(w http.ResponseWriter, r *http.Request) {
	var in struct{ Notes string }
	if !decode(w, r, &in) {
		return
	}
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Notes == "" || len(in.Notes) > 4000 {
		fail(w, 400, "Hal qilish izohi majburiy (≤4000 belgi)")
		return
	}
	s.alertAction(w, r, "resolved", `UPDATE alerts SET status='resolved', resolved_at=now(), resolution_notes=$2 WHERE id=$1 AND status<>'resolved'`, &in.Notes, in.Notes)
}

func (s *Server) assignAlert(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID *int64 `json:"user_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	note := "unassigned"
	if in.UserID != nil {
		note = "user " + strconv.FormatInt(*in.UserID, 10)
	}
	s.alertAction(w, r, "assigned", `UPDATE alerts SET assigned_to=$2 WHERE id=$1 AND status<>'resolved'
		AND ($2::bigint IS NULL OR EXISTS (SELECT 1 FROM users WHERE id=$2 AND NOT disabled))`, &note, in.UserID)
}

func (s *Server) noteAlert(w http.ResponseWriter, r *http.Request) {
	var in struct{ Note string }
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Note == "" || len(in.Note) > 4000 {
		fail(w, 400, "Izoh 1–4000 belgi")
		return
	}
	s.alertAction(w, r, "note", `UPDATE alerts SET last_at=last_at WHERE id=$1`, &in.Note)
}

func (s *Server) alertHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	type h struct {
		At       time.Time `db:"at" json:"at"`
		Username *string   `db:"username" json:"username"`
		Action   string    `db:"action" json:"action"`
		Note     *string   `db:"note" json:"note"`
	}
	out, err := list[h](r.Context(), s.DB, `SELECT at, username, action, note FROM alert_history WHERE alert_id=$1 ORDER BY at`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// ================= Credentials (secrets never leave the server) =================

func (s *Server) listCredentials(w http.ResponseWriter, r *http.Request) {
	type c struct {
		ID        int64     `db:"id" json:"id"`
		Name      string    `db:"name" json:"name"`
		Kind      string    `db:"kind" json:"kind"`
		CreatedAt time.Time `db:"created_at" json:"created_at"`
		InUse     int64     `db:"in_use" json:"in_use"`
	}
	out, err := list[c](r.Context(), s.DB, `SELECT c.id, c.name, c.kind, c.created_at, (SELECT count(*) FROM devices d WHERE d.credential_id=c.id) AS in_use FROM credential_profiles c ORDER BY c.name`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) createCredential(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		monitor.SNMPCred
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 {
		fail(w, 400, "Nom 1–64 belgi")
		return
	}
	if err := in.SNMPCred.Validate(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	plain, _ := json.Marshal(in.SNMPCred)
	enc, err := s.Box.Seal(plain)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	kind := "snmp_" + in.Version
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO credential_profiles (name, kind, secret_enc) VALUES ($1,$2,$3) RETURNING id`, in.Name, kind, enc).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "credential_created", in.Name, map[string]string{"kind": kind}) // never log secret material
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) deleteCredential(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM credential_profiles WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "credential_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ================= Discovery =================

func (s *Server) listRanges(w http.ResponseWriter, r *http.Request) {
	type rg struct {
		ID           int64     `db:"id" json:"id"`
		CIDR         string    `db:"cidr" json:"cidr"`
		Description  *string   `db:"description" json:"description"`
		CredentialID *int64    `db:"credential_id" json:"credential_id"`
		CreatedAt    time.Time `db:"created_at" json:"created_at"`
	}
	out, err := list[rg](r.Context(), s.DB, `SELECT id, cidr::text AS cidr, description, credential_id, created_at FROM discovery_ranges ORDER BY cidr`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) createRange(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CIDR         string  `json:"cidr"`
		Description  *string `json:"description"`
		CredentialID *int64  `json:"credential_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, err := domain.ValidDiscoveryCIDR(in.CIDR)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO discovery_ranges (cidr, description, credential_id) VALUES ($1::cidr,$2,$3) RETURNING id`,
		p.String(), emptyToNil(in.Description), in.CredentialID).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "discovery_range_created", p.String(), nil)
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) deleteRange(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM discovery_ranges WHERE id=$1`, id)
	if err != nil || tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "discovery_range_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) runRange(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var busy bool
	_ = s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM discovery_runs WHERE range_id=$1 AND status IN ('queued','running'))`, id).Scan(&busy)
	if busy {
		fail(w, 409, "Bu diapazon uchun skan allaqachon navbatda")
		return
	}
	var runID int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO discovery_runs (range_id, requested_by) SELECT id, $2 FROM discovery_ranges WHERE id=$1 RETURNING id`,
		id, sessionFrom(r).Username).Scan(&runID); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "discovery_started", strconv.FormatInt(id, 10), map[string]int64{"run_id": runID})
	writeJSON(w, 202, map[string]int64{"run_id": runID})
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	type run struct {
		ID           int64      `db:"id" json:"id"`
		CIDR         *string    `db:"cidr" json:"cidr"`
		Status       string     `db:"status" json:"status"`
		RequestedBy  *string    `db:"requested_by" json:"requested_by"`
		StartedAt    *time.Time `db:"started_at" json:"started_at"`
		FinishedAt   *time.Time `db:"finished_at" json:"finished_at"`
		HostsScanned int32      `db:"hosts_scanned" json:"hosts_scanned"`
		HostsAlive   int32      `db:"hosts_alive" json:"hosts_alive"`
		NewDevices   int32      `db:"new_devices" json:"new_devices"`
		Error        *string    `db:"error" json:"error"`
		CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	}
	out, err := list[run](r.Context(), s.DB, `SELECT dr.id, g.cidr::text AS cidr, dr.status, dr.requested_by, dr.started_at, dr.finished_at,
		dr.hosts_scanned, dr.hosts_alive, dr.new_devices, dr.error, dr.created_at
		FROM discovery_runs dr LEFT JOIN discovery_ranges g ON g.id=dr.range_id ORDER BY dr.id DESC LIMIT 50`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}
