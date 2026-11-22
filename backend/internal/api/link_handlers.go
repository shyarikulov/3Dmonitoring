package api

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"infra3d/internal/monitor"
	"infra3d/internal/realtime"
)

// ---------- camera sector / AP radius ----------

func (s *Server) updateSector(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		MountH  *float64 `json:"mount_h"`
		Heading *float64 `json:"heading_deg"`
		FOV     *float64 `json:"fov_deg"`
		Range   *float64 `json:"range_m"`
		Tilt    *float64 `json:"tilt_deg"`
	}
	if !decode(w, r, &in) {
		return
	}
	chk := func(p *float64, lo, hi float64) bool { return p == nil || (finite(*p) && *p >= lo && *p <= hi) }
	if in.Heading != nil {
		h := math.Mod(math.Mod(*in.Heading, 360)+360, 360)
		in.Heading = &h
	}
	if !chk(in.MountH, 0, 60) || !chk(in.FOV, 1, 360) || !chk(in.Range, 0.5, 500) || !chk(in.Tilt, -90, 90) {
		fail(w, 400, "Sektor qiymatlari noto'g'ri (balandlik 0–60 m, burchak 1–360°, masofa 0.5–500 m)")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE devices SET mount_h=$2, heading_deg=$3, fov_deg=$4, range_m=$5, tilt_deg=$6, updated_at=now() WHERE id=$1`,
		id, in.MountH, in.Heading, in.FOV, in.Range, in.Tilt)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "device_sector_updated", strconv.FormatInt(id, 10), in)
	realtime.Publish(r.Context(), s.RDB, "device_moved", map[string]any{"id": id})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- connection path (device → switch:port → uplink → … → core) ----------

type hop struct {
	DeviceID    int64      `json:"device_id"`
	Name        string     `json:"name"`
	Type        string     `json:"type"`
	IP          *string    `json:"ip"`
	Status      string     `json:"status"`
	Location    *string    `json:"location"`
	FloorID     *int64     `json:"floor_id"`
	BuildingID  *int64     `json:"building_id"`
	UpPort      *string    `json:"up_port"`       // this device's port towards the next hop (uplinks)
	PeerPort    *string    `json:"peer_port"`     // port on the next hop where this device is plugged
	PeerPortIdx *int32     `json:"peer_port_idx"` // ifIndex on the next hop
	PortOper    *string    `json:"port_oper"`     // oper status of PeerPort (SNMP)
	PortAdmin   *string    `json:"port_admin"`
	PortSpeed   *int64     `json:"port_speed"`
	PortSeen    *time.Time `json:"port_updated_at"`
	Source      *string    `json:"source"` // manual | lldp | fdb
	Confidence  *string    `json:"confidence"`
	LinkSeen    *time.Time `json:"link_last_seen"`
}

// PathOf walks effective_links upward from a device. Exported for the notifier/root cause.
func PathOf(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, id int64) ([]hop, error) {
	rows, err := q.Query(ctx, `
		WITH RECURSIVE up(dev, depth, seen) AS (
			SELECT $1::bigint, 0, ARRAY[$1::bigint]
			UNION ALL
			SELECT l.b_device_id, up.depth + 1, up.seen || l.b_device_id
			FROM up JOIN effective_links l ON l.a_device_id = up.dev
			WHERE up.depth < 12 AND NOT l.b_device_id = ANY(up.seen)
		)
		SELECT d.id, d.name, d.type, host(d.ip), d.status,
		       concat_ws(' / ', b.name, f.name, r.number || COALESCE(' ' || r.name, '')) AS location, d.floor_id, d.building_id,
		       l.a_port_name, l.b_port_name, l.b_port, i.oper_status, i.admin_status, i.speed_mbps, i.updated_at,
		       l.source, l.confidence, l.last_seen
		FROM up
		JOIN devices d ON d.id = up.dev
		LEFT JOIN floors f ON f.id = d.floor_id
		LEFT JOIN buildings b ON b.id = d.building_id
		LEFT JOIN rooms r ON r.id = d.room_id
		LEFT JOIN effective_links l ON l.a_device_id = d.id
		LEFT JOIN interfaces i ON i.device_id = l.b_device_id AND i.if_index = l.b_port
		ORDER BY up.depth`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []hop
	for rows.Next() {
		var h hop
		if err := rows.Scan(&h.DeviceID, &h.Name, &h.Type, &h.IP, &h.Status, &h.Location, &h.FloorID, &h.BuildingID,
			&h.UpPort, &h.PeerPort, &h.PeerPortIdx, &h.PortOper, &h.PortAdmin, &h.PortSpeed, &h.PortSeen,
			&h.Source, &h.Confidence, &h.LinkSeen); err != nil {
			return nil, err
		}
		if h.Location != nil && *h.Location == "" {
			h.Location = nil
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Server) devicePath(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	path, err := PathOf(r.Context(), s.DB, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if len(path) == 0 {
		fail(w, 404, "not_found")
		return
	}
	var downstream int64
	_ = s.DB.QueryRow(r.Context(), `
		WITH RECURSIVE dn(dev, depth) AS (
			SELECT $1::bigint, 0
			UNION ALL
			SELECT l.a_device_id, dn.depth + 1 FROM dn JOIN effective_links l ON l.b_device_id = dn.dev WHERE dn.depth < 12
		) SELECT count(*) - 1 FROM dn`, id).Scan(&downstream)
	writeJSON(w, 200, map[string]any{"path": path, "downstream_devices": downstream})
}

// ---------- switch port panel ----------

func (s *Server) devicePorts(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	type port struct {
		IfIndex    int32      `db:"if_index" json:"if_index"`
		Name       *string    `db:"name" json:"name"`
		Oper       *string    `db:"oper_status" json:"oper_status"`
		Admin      *string    `db:"admin_status" json:"admin_status"`
		Speed      *int64     `db:"speed_mbps" json:"speed_mbps"`
		Errors     *int64     `db:"errors" json:"errors"`
		UpdatedAt  *time.Time `db:"updated_at" json:"updated_at"`
		DeviceID   *int64     `db:"device_id" json:"device_id"`
		DeviceName *string    `db:"device_name" json:"device_name"`
		DeviceType *string    `db:"device_type" json:"device_type"`
		DevStatus  *string    `db:"device_status" json:"device_status"`
		Source     *string    `db:"source" json:"source"`
		Uplink     bool       `db:"uplink" json:"uplink"`
		Point      *string    `db:"point_number" json:"point_number"`
	}
	// all interfaces + devices attached to them (+ attachments to ports we have no SNMP row for)
	out, err := list[port](r.Context(), s.DB, `
		WITH att AS (
			SELECT l.b_port AS if_index, l.a_device_id, l.source, d.type, d.name, d.status
			FROM effective_links l JOIN devices d ON d.id = l.a_device_id
			WHERE l.b_device_id = $1 AND l.b_port IS NOT NULL
		), up AS (
			SELECT a_port AS if_index FROM effective_links WHERE a_device_id = $1 AND a_port IS NOT NULL
		), idx AS (
			SELECT if_index FROM interfaces WHERE device_id = $1
			UNION SELECT if_index FROM att UNION SELECT if_index FROM up
		)
		SELECT idx.if_index, i.name, i.oper_status, i.admin_status, i.speed_mbps,
		       COALESCE(i.in_errors,0) + COALESCE(i.out_errors,0) AS errors, i.updated_at,
		       att.a_device_id AS device_id, att.name AS device_name, att.type AS device_type, att.status AS device_status, att.source,
		       COALESCE((idx.if_index IN (SELECT if_index FROM up)) OR att.type IN ('switch','router','firewall'), false) AS uplink,
		       (SELECT np.point_number FROM network_points np WHERE np.switch_device_id=$1 AND np.switch_port_index=idx.if_index LIMIT 1) AS point_number
		FROM idx
		LEFT JOIN interfaces i ON i.device_id = $1 AND i.if_index = idx.if_index
		LEFT JOIN LATERAL (SELECT * FROM att WHERE att.if_index = idx.if_index ORDER BY att.name LIMIT 1) att ON true
		ORDER BY idx.if_index`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// ---------- links list and manual uplink ----------

func (s *Server) listLinks(w http.ResponseWriter, r *http.Request) {
	type link struct {
		ID         int64     `db:"id" json:"id"`
		A          int64     `db:"a_device_id" json:"a_device_id"`
		AName      string    `db:"a_name" json:"a_name"`
		AType      string    `db:"a_type" json:"a_type"`
		AStatus    string    `db:"a_status" json:"a_status"`
		APort      *string   `db:"a_port_name" json:"a_port_name"`
		B          int64     `db:"b_device_id" json:"b_device_id"`
		BName      string    `db:"b_name" json:"b_name"`
		BType      string    `db:"b_type" json:"b_type"`
		BStatus    string    `db:"b_status" json:"b_status"`
		BPort      *int32    `db:"b_port" json:"b_port"`
		BPortName  *string   `db:"b_port_name" json:"b_port_name"`
		Medium     string    `db:"medium" json:"medium"`
		Source     string    `db:"source" json:"source"`
		Confidence string    `db:"confidence" json:"confidence"`
		LastSeen   time.Time `db:"last_seen" json:"last_seen"`
		Sim        bool      `db:"is_simulated" json:"is_simulated"`
	}
	var where []string
	var args []any
	if v := qInt64(r, "device_id"); v != nil {
		args = append(args, *v)
		where = append(where, "(l.a_device_id=$1 OR l.b_device_id=$1)")
	}
	if v := qInt64(r, "building_id"); v != nil {
		args = append(args, *v)
		where = append(where, "(da.building_id=$"+strconv.Itoa(len(args))+" OR db.building_id=$"+strconv.Itoa(len(args))+")")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	out, err := list[link](r.Context(), s.DB, `SELECT l.id, l.a_device_id, da.name AS a_name, da.type AS a_type, da.status AS a_status, l.a_port_name,
		l.b_device_id, db.name AS b_name, db.type AS b_type, db.status AS b_status, l.b_port, l.b_port_name,
		l.medium, l.source, l.confidence, l.last_seen, l.is_simulated
		FROM effective_links l JOIN devices da ON da.id=l.a_device_id JOIN devices db ON db.id=l.b_device_id`+cond+
		` ORDER BY db.name, l.b_port NULLS LAST LIMIT 20000`, args...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// setUplink records an operator-verified attachment. It wins over discovered links.
func (s *Server) setUplink(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		SwitchID  int64   `json:"switch_id"`
		Port      *int32  `json:"port"`
		PortName  *string `json:"port_name"`
		APortName *string `json:"a_port_name"`
		Medium    string  `json:"medium"`
		Notes     *string `json:"notes"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.SwitchID <= 0 || in.SwitchID == id {
		fail(w, 400, "Yuqori qurilmani (switch) tanlang")
		return
	}
	if in.Medium == "" {
		in.Medium = "ethernet"
	}
	if in.Medium != "ethernet" && in.Medium != "fiber" && in.Medium != "wifi" {
		fail(w, 400, "Noto'g'ri ulanish turi")
		return
	}
	if in.Port != nil && (*in.Port < 1 || *in.Port > 100000) {
		fail(w, 400, "Noto'g'ri port raqami")
		return
	}
	in.PortName, in.APortName, in.Notes = emptyToNil(in.PortName), emptyToNil(in.APortName), emptyToNil(in.Notes)
	ctx := r.Context()
	// port name from SNMP if only the index was given
	if in.Port != nil && in.PortName == nil {
		var n *string
		_ = s.DB.QueryRow(ctx, `SELECT name FROM interfaces WHERE device_id=$1 AND if_index=$2`, in.SwitchID, *in.Port).Scan(&n)
		in.PortName = n
	}
	// refuse loops: the chosen switch must not be downstream of this device
	var loop bool
	if err := s.DB.QueryRow(ctx, `
		WITH RECURSIVE up(dev, depth) AS (
			SELECT $2::bigint, 0 UNION ALL
			SELECT l.b_device_id, up.depth+1 FROM up JOIN effective_links l ON l.a_device_id=up.dev WHERE up.depth < 12
		) SELECT EXISTS (SELECT 1 FROM up WHERE dev=$1)`, id, in.SwitchID).Scan(&loop); err != nil {
		s.dbErr(w, err)
		return
	}
	if loop {
		fail(w, 400, "Halqa hosil bo'ladi: tanlangan qurilma bu qurilmaga ulangan")
		return
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO links (a_device_id, a_port_name, b_device_id, b_port, b_port_name, medium, source, confidence, notes, is_simulated)
		VALUES ($1,$2,$3,$4,$5,$6,'manual','high',$7,(SELECT is_simulated FROM devices WHERE id=$1))
		ON CONFLICT (a_device_id, source) DO UPDATE SET a_port_name=EXCLUDED.a_port_name, b_device_id=EXCLUDED.b_device_id,
			b_port=EXCLUDED.b_port, b_port_name=EXCLUDED.b_port_name, medium=EXCLUDED.medium, notes=EXCLUDED.notes, last_seen=now()`,
		id, in.APortName, in.SwitchID, in.Port, in.PortName, in.Medium, in.Notes)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "uplink_set", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteUplink(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM links WHERE a_device_id=$1 AND source='manual'`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "uplink_removed", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- topology discovery runs ----------

func (s *Server) runTopology(w http.ResponseWriter, r *http.Request) {
	var running int64
	_ = s.DB.QueryRow(r.Context(), `SELECT count(*) FROM topology_runs WHERE status IN ('queued','running') AND created_at > now() - interval '30 minutes'`).Scan(&running)
	if running > 0 {
		fail(w, 409, "Topologiya tekshiruvi allaqachon navbatda yoki bajarilmoqda")
		return
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO topology_runs (requested_by) VALUES ($1) RETURNING id`, sessionFrom(r).Username).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.RDB.LPush(r.Context(), monitor.TopologyQueue, id)
	s.audit(r, "topology_run_requested", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 202, map[string]int64{"id": id})
}

func (s *Server) listTopologyRuns(w http.ResponseWriter, r *http.Request) {
	type run struct {
		ID          int64      `db:"id" json:"id"`
		Status      string     `db:"status" json:"status"`
		RequestedBy *string    `db:"requested_by" json:"requested_by"`
		StartedAt   *time.Time `db:"started_at" json:"started_at"`
		FinishedAt  *time.Time `db:"finished_at" json:"finished_at"`
		Switches    int32      `db:"switches" json:"switches"`
		SwitchesOK  int32      `db:"switches_ok" json:"switches_ok"`
		LinksLLDP   int32      `db:"links_lldp" json:"links_lldp"`
		LinksFDB    int32      `db:"links_fdb" json:"links_fdb"`
		MACs        int32      `db:"macs_learned" json:"macs_learned"`
		Moved       int32      `db:"moved" json:"moved"`
		Error       *string    `db:"error" json:"error"`
		CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	}
	out, err := list[run](r.Context(), s.DB, `SELECT id, status, requested_by, started_at, finished_at, switches, switches_ok, links_lldp, links_fdb,
		macs_learned, moved, error, created_at FROM topology_runs ORDER BY id DESC LIMIT 20`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}
