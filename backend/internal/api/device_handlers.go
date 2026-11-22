package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"infra3d/internal/alerts"
	"infra3d/internal/domain"
	"infra3d/internal/realtime"
)

type device struct {
	ID                int64      `db:"id" json:"id"`
	Name              string     `db:"name" json:"name"`
	Type              string     `db:"type" json:"type"`
	IP                *string    `db:"ip" json:"ip"`
	MAC               *string    `db:"mac" json:"mac"`
	Vendor            *string    `db:"vendor" json:"vendor"`
	Model             *string    `db:"model" json:"model"`
	Firmware          *string    `db:"firmware" json:"firmware"`
	Serial            *string    `db:"serial" json:"serial"`
	BuildingID        *int64     `db:"building_id" json:"building_id"`
	FloorID           *int64     `db:"floor_id" json:"floor_id"`
	RoomID            *int64     `db:"room_id" json:"room_id"`
	PosX              *float64   `db:"pos_x" json:"pos_x"`
	PosZ              *float64   `db:"pos_z" json:"pos_z"`
	MonitoringEnabled bool       `db:"monitoring_enabled" json:"monitoring_enabled"`
	MonitorICMP       bool       `db:"monitor_icmp" json:"monitor_icmp"`
	MonitorSNMP       bool       `db:"monitor_snmp" json:"monitor_snmp"`
	SNMPPort          int32      `db:"snmp_port" json:"snmp_port"`
	CredentialID      *int64     `db:"credential_id" json:"credential_id"`
	TCPPorts          []int32    `db:"tcp_ports" json:"tcp_ports"`
	PollIntervalSec   int32      `db:"poll_interval_sec" json:"poll_interval_sec"`
	Criticality       string     `db:"criticality" json:"criticality"`
	IsSimulated       bool       `db:"is_simulated" json:"is_simulated"`
	Approval          string     `db:"approval" json:"approval"`
	Status            string     `db:"status" json:"status"`
	LastSeen          *time.Time `db:"last_seen" json:"last_seen"`
	LastRTT           *float64   `db:"last_rtt_ms" json:"last_rtt_ms"`
	LastLoss          *float64   `db:"last_loss" json:"last_loss"`
	SysName           *string    `db:"sys_name" json:"sys_name"`
	SysDescr          *string    `db:"sys_descr" json:"sys_descr"`
	UptimeSec         *int64     `db:"uptime_sec" json:"uptime_sec"`
	CPU               *float64   `db:"cpu" json:"cpu"`
	Mem               *float64   `db:"mem" json:"mem"`
	DiscoveredAt      *time.Time `db:"discovered_at" json:"discovered_at"`
	UpdatedAt         time.Time  `db:"updated_at" json:"updated_at"`
	FloorLevel        *int32     `db:"floor_level" json:"floor_level"`
	FloorName         *string    `db:"floor_name" json:"floor_name"`
	RoomNumber        *string    `db:"room_number" json:"room_number"`
	BuildingName      *string    `db:"building_name" json:"building_name"`
	MountH            *float64   `db:"mount_h" json:"mount_h"`
	HeadingDeg        *float64   `db:"heading_deg" json:"heading_deg"`
	FOVDeg            *float64   `db:"fov_deg" json:"fov_deg"`
	RangeM            *float64   `db:"range_m" json:"range_m"`
	TiltDeg           *float64   `db:"tilt_deg" json:"tilt_deg"`
	MonitorSource     string     `db:"monitor_source" json:"monitor_source"`
	ZabbixHostID      *string    `db:"zabbix_hostid" json:"zabbix_hostid"`
	MACSource         *string    `db:"mac_source" json:"mac_source"`
}

const deviceSelect = `SELECT d.id, d.name, d.type, host(d.ip) AS ip, d.mac::text AS mac, d.vendor, d.model, d.firmware, d.serial,
	d.building_id, d.floor_id, d.room_id, d.pos_x, d.pos_z, d.monitoring_enabled, d.monitor_icmp, d.monitor_snmp, d.snmp_port,
	d.credential_id, d.tcp_ports, d.poll_interval_sec, d.criticality, d.is_simulated, d.approval, d.status, d.last_seen,
	d.last_rtt_ms, d.last_loss, d.sys_name, d.sys_descr, d.uptime_sec, d.cpu, d.mem, d.discovered_at, d.updated_at,
	f.level AS floor_level, f.name AS floor_name, r.number AS room_number, b.name AS building_name,
	d.mount_h, d.heading_deg, d.fov_deg, d.range_m, d.tilt_deg, d.monitor_source, d.zabbix_hostid, d.mac_source
	FROM devices d LEFT JOIN floors f ON f.id=d.floor_id LEFT JOIN rooms r ON r.id=d.room_id LEFT JOIN buildings b ON b.id=d.building_id`

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	approval := q.Get("approval")
	if approval == "" {
		approval = "approved"
	}
	if approval != "all" {
		add("d.approval = ?", approval)
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		add("(d.name ILIKE ? OR host(d.ip) LIKE ? OR d.mac::text ILIKE ? OR d.vendor ILIKE ? OR d.model ILIKE ?)", "%"+v+"%")
		// same placeholder reused for every column
		last := "$" + strconv.Itoa(len(args))
		where[len(where)-1] = fmt.Sprintf("(d.name ILIKE %[1]s OR host(d.ip) LIKE %[1]s OR d.mac::text ILIKE %[1]s OR d.vendor ILIKE %[1]s OR d.model ILIKE %[1]s)", last)
	}
	if v := q.Get("type"); v != "" {
		add("d.type = ANY(?)", strings.Split(v, ","))
	}
	if v := q.Get("status"); v != "" {
		add("d.status = ANY(?)", strings.Split(v, ","))
	}
	if v := qInt64(r, "floor_id"); v != nil {
		add("d.floor_id = ?", *v)
	}
	if v := qInt64(r, "building_id"); v != nil {
		add("d.building_id = ?", *v)
	}
	if v := qInt64(r, "room_id"); v != nil {
		add("d.room_id = ?", *v)
	}
	switch q.Get("placed") {
	case "yes":
		where = append(where, "d.pos_x IS NOT NULL")
	case "no":
		where = append(where, "d.pos_x IS NULL")
	}
	switch q.Get("simulated") {
	case "yes":
		where = append(where, "d.is_simulated")
	case "no":
		where = append(where, "NOT d.is_simulated")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	order := map[string]string{
		"name": "d.name", "status": "d.status, d.name", "type": "d.type, d.name", "ip": "d.ip NULLS LAST",
		"last_seen": "d.last_seen DESC NULLS LAST", "rtt": "d.last_rtt_ms DESC NULLS LAST", "cpu": "d.cpu DESC NULLS LAST",
	}[q.Get("sort")]
	if order == "" {
		order = "d.name"
	}
	limit := qInt(r, "limit", 100, 1000)
	offset := qInt(r, "offset", 0, 0)
	ctx := r.Context()
	var total int64
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM devices d"+cond, args...).Scan(&total); err != nil {
		s.dbErr(w, err)
		return
	}
	items, err := list[device](ctx, s.DB, deviceSelect+cond+" ORDER BY "+order+", d.id"+
		fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset), args...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) getDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	d, err := one[device](r.Context(), s.DB, deviceSelect+" WHERE d.id=$1", id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, d)
}

type deviceIn struct {
	Name              string  `json:"name"`
	Type              string  `json:"type"`
	IP                *string `json:"ip"`
	MAC               *string `json:"mac"`
	Vendor            *string `json:"vendor"`
	Model             *string `json:"model"`
	Firmware          *string `json:"firmware"`
	Serial            *string `json:"serial"`
	MonitoringEnabled bool    `json:"monitoring_enabled"`
	MonitorICMP       bool    `json:"monitor_icmp"`
	MonitorSNMP       bool    `json:"monitor_snmp"`
	SNMPPort          int32   `json:"snmp_port"`
	CredentialID      *int64  `json:"credential_id"`
	TCPPorts          []int32 `json:"tcp_ports"`
	PollIntervalSec   int32   `json:"poll_interval_sec"`
	Criticality       string  `json:"criticality"`
	MonitorSource     string  `json:"monitor_source"`
}

func emptyToNil(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

func (in *deviceIn) valid() string {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 128 {
		return "Nom 1–128 belgi"
	}
	if !domain.ValidDeviceType(in.Type) {
		return "Noto'g'ri qurilma turi"
	}
	in.IP, in.MAC = emptyToNil(in.IP), emptyToNil(in.MAC)
	in.Vendor, in.Model, in.Firmware, in.Serial = emptyToNil(in.Vendor), emptyToNil(in.Model), emptyToNil(in.Firmware), emptyToNil(in.Serial)
	if in.IP != nil {
		a, err := domain.MonitorableIP(*in.IP)
		if err != nil {
			return err.Error()
		}
		v := a.String()
		in.IP = &v
	}
	if in.MAC != nil {
		m, err := domain.NormalizeMAC(*in.MAC)
		if err != nil {
			return err.Error()
		}
		in.MAC = &m
	}
	if in.MonitorSource == "" {
		in.MonitorSource = "native"
	}
	if in.MonitorSource != "native" && in.MonitorSource != "zabbix" && in.MonitorSource != "both" {
		return "Noto'g'ri monitoring manbasi"
	}
	if in.MonitoringEnabled && in.IP == nil && in.MonitorSource != "zabbix" {
		return "Monitoring uchun IP manzil kerak"
	}
	if in.MonitorSNMP && in.CredentialID == nil {
		return "SNMP monitoring uchun credential profil tanlang"
	}
	if in.SNMPPort == 0 {
		in.SNMPPort = 161
	}
	if in.SNMPPort < 1 || in.SNMPPort > 65535 {
		return "Noto'g'ri SNMP port"
	}
	if len(in.TCPPorts) > 10 {
		return "Ko'pi bilan 10 ta TCP port"
	}
	for _, p := range in.TCPPorts {
		if p < 1 || p > 65535 {
			return "Noto'g'ri TCP port"
		}
	}
	if in.TCPPorts == nil {
		in.TCPPorts = []int32{}
	}
	if in.PollIntervalSec == 0 {
		in.PollIntervalSec = 60
	}
	if in.PollIntervalSec < 10 || in.PollIntervalSec > 3600 {
		return "Polling intervali 10–3600 soniya"
	}
	if in.Criticality == "" {
		in.Criticality = "normal"
	}
	if !domain.Criticalities[in.Criticality] {
		return "Noto'g'ri muhimlik darajasi"
	}
	return ""
}

func (s *Server) createDevice(w http.ResponseWriter, r *http.Request) {
	var in deviceIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	status := "unknown"
	if !in.MonitoringEnabled {
		status = "unmonitored"
	}
	var id int64
	err := s.DB.QueryRow(r.Context(), `INSERT INTO devices (name, type, ip, mac, vendor, model, firmware, serial, monitoring_enabled,
		monitor_icmp, monitor_snmp, snmp_port, credential_id, tcp_ports, poll_interval_sec, criticality, status, monitor_source, mac_source)
		VALUES ($1,$2,$3::inet,$4::macaddr,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18, CASE WHEN $4::macaddr IS NULL THEN NULL ELSE 'manual' END) RETURNING id`,
		in.Name, in.Type, in.IP, in.MAC, in.Vendor, in.Model, in.Firmware, in.Serial, in.MonitoringEnabled,
		in.MonitorICMP, in.MonitorSNMP, in.SNMPPort, in.CredentialID, in.TCPPorts, in.PollIntervalSec, in.Criticality, status, in.MonitorSource).Scan(&id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "device_created", in.Name, in)
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in deviceIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE devices SET name=$2, type=$3, ip=$4::inet, mac=$5::macaddr, vendor=$6, model=$7, firmware=$8,
		serial=$9, monitoring_enabled=$10, monitor_icmp=$11, monitor_snmp=$12, snmp_port=$13, credential_id=$14, tcp_ports=$15,
		poll_interval_sec=$16, criticality=$17, monitor_source=$18, updated_at=now(),
		mac_source = CASE WHEN $5::macaddr IS NULL THEN NULL WHEN mac IS DISTINCT FROM $5::macaddr THEN 'manual' ELSE mac_source END,
		status = CASE WHEN NOT $10 THEN 'unmonitored' WHEN status='unmonitored' THEN 'unknown' ELSE status END
		WHERE id=$1`,
		id, in.Name, in.Type, in.IP, in.MAC, in.Vendor, in.Model, in.Firmware, in.Serial, in.MonitoringEnabled,
		in.MonitorICMP, in.MonitorSNMP, in.SNMPPort, in.CredentialID, in.TCPPorts, in.PollIntervalSec, in.Criticality, in.MonitorSource)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "device_updated", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var name string
	if err := s.DB.QueryRow(r.Context(), `DELETE FROM devices WHERE id=$1 RETURNING name`, id).Scan(&name); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "device_deleted", name, map[string]int64{"id": id})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// positionDevice places a device on a floor (or removes its placement). Coordinates
// come only from an operator — the system never guesses locations.
func (s *Server) positionDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		FloorID *int64   `json:"floor_id"`
		RoomID  *int64   `json:"room_id"`
		X       *float64 `json:"x"`
		Z       *float64 `json:"z"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	if in.FloorID == nil {
		_, err := s.DB.Exec(ctx, `UPDATE devices SET building_id=NULL, floor_id=NULL, room_id=NULL, pos_x=NULL, pos_z=NULL, updated_at=now() WHERE id=$1`, id)
		if err != nil {
			s.dbErr(w, err)
			return
		}
		s.audit(r, "device_unplaced", strconv.FormatInt(id, 10), nil)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if in.X == nil || in.Z == nil {
		fail(w, 400, "Koordinatalar kerak")
		return
	}
	var bid int64
	var bw, bd float64
	if err := s.DB.QueryRow(ctx, `SELECT b.id, b.width, b.depth FROM floors f JOIN buildings b ON b.id=f.building_id WHERE f.id=$1`, *in.FloorID).Scan(&bid, &bw, &bd); err != nil {
		s.dbErr(w, err)
		return
	}
	if *in.X < 0 || *in.Z < 0 || *in.X > bw || *in.Z > bd {
		fail(w, 400, "Koordinatalar bino chegarasidan tashqarida")
		return
	}
	roomID := in.RoomID
	if roomID == nil {
		// assign the room that geometrically contains the point, if any
		var rid int64
		if err := s.DB.QueryRow(ctx, `SELECT id FROM rooms WHERE floor_id=$1 AND $2 BETWEEN x AND x+w AND $3 BETWEEN z AND z+d ORDER BY w*d LIMIT 1`,
			*in.FloorID, *in.X, *in.Z).Scan(&rid); err == nil {
			roomID = &rid
		}
	}
	_, err := s.DB.Exec(ctx, `UPDATE devices SET building_id=$2, floor_id=$3, room_id=$4, pos_x=$5, pos_z=$6, updated_at=now() WHERE id=$1`,
		id, bid, *in.FloorID, roomID, *in.X, *in.Z)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "device_placed", strconv.FormatInt(id, 10), in)
	realtime.Publish(ctx, s.RDB, "device_moved", map[string]any{"id": id, "floor_id": in.FloorID})
	writeJSON(w, 200, map[string]any{"ok": true, "room_id": roomID})
}

func (s *Server) approveDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Type != "" && !domain.ValidDeviceType(in.Type) {
		fail(w, 400, "Noto'g'ri qurilma turi")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE devices SET approval='approved', monitoring_enabled=true, status='unknown',
		name=COALESCE(NULLIF($2,''), name), type=COALESCE(NULLIF($3,''), type), updated_at=now() WHERE id=$1 AND approval='pending'`, id, strings.TrimSpace(in.Name), in.Type)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	_ = alerts.ResolveByKey(r.Context(), s.DB, s.RDB, fmt.Sprintf("unauthorized_device:%d", id), "Administrator tomonidan tasdiqlandi: "+sessionFrom(r).Username)
	s.audit(r, "device_approved", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) rejectDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE devices SET approval='rejected', monitoring_enabled=false, status='unmonitored', updated_at=now() WHERE id=$1 AND approval='pending'`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	_ = alerts.ResolveByKey(r.Context(), s.DB, s.RDB, fmt.Sprintf("unauthorized_device:%d", id), "Rad etildi: "+sessionFrom(r).Username)
	s.audit(r, "device_rejected", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

var rangeBuckets = map[string][2]string{
	"1h":   {"1 hour", "1 minute"},
	"6h":   {"6 hours", "5 minutes"},
	"24h":  {"24 hours", "15 minutes"},
	"7d":   {"7 days", "2 hours"},
	"30d":  {"30 days", "6 hours"},
	"365d": {"365 days", "1 day"},
}

func (s *Server) deviceMetrics(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	rb, ok := rangeBuckets[r.URL.Query().Get("range")]
	if !ok {
		rb = rangeBuckets["24h"]
	}
	names := strings.Split(r.URL.Query().Get("names"), ",")
	if len(names) == 0 || names[0] == "" {
		names = []string{"up", "rtt_ms", "packet_loss", "cpu", "mem"}
	}
	if len(names) > 10 {
		names = names[:10]
	}
	type pt struct {
		T    time.Time `db:"t" json:"t"`
		Name string    `db:"name" json:"name"`
		Avg  *float64  `db:"avg" json:"avg"`
		Max  *float64  `db:"max" json:"max"`
	}
	out, err := list[pt](r.Context(), s.DB, `
		SELECT time_bucket($3::text::interval, time) AS t, name, avg(value) AS avg, max(value) AS max
		FROM metrics WHERE device_id=$1 AND name = ANY($2) AND time > now() - $4::text::interval
		GROUP BY t, name ORDER BY t`, id, names, rb[1], rb[0])
	if err != nil {
		s.dbErr(w, err)
		return
	}
	series := map[string][]pt{}
	for _, p := range out {
		series[p.Name] = append(series[p.Name], p)
	}
	writeJSON(w, 200, map[string]any{"bucket": rb[1], "series": series})
}

func (s *Server) deviceInterfaces(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	type ifc struct {
		IfIndex   int32     `db:"if_index" json:"if_index"`
		Name      *string   `db:"name" json:"name"`
		Admin     *string   `db:"admin_status" json:"admin_status"`
		Oper      *string   `db:"oper_status" json:"oper_status"`
		Speed     *int64    `db:"speed_mbps" json:"speed_mbps"`
		InErr     *int64    `db:"in_errors" json:"in_errors"`
		OutErr    *int64    `db:"out_errors" json:"out_errors"`
		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
		Point     *string   `db:"point_number" json:"point_number"`
	}
	out, err := list[ifc](r.Context(), s.DB, `SELECT i.if_index, i.name, i.admin_status, i.oper_status, i.speed_mbps, i.in_errors, i.out_errors, i.updated_at,
		(SELECT np.point_number FROM network_points np WHERE np.switch_device_id=i.device_id AND np.switch_port_index=i.if_index LIMIT 1) AS point_number
		FROM interfaces i WHERE i.device_id=$1 ORDER BY i.if_index`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type eventRow struct {
	Time       time.Time `db:"time" json:"time"`
	DeviceID   *int64    `db:"device_id" json:"device_id"`
	DeviceName *string   `db:"device_name" json:"device_name"`
	Kind       string    `db:"kind" json:"kind"`
	Severity   *int32    `db:"severity" json:"severity"`
	RemoteIP   *string   `db:"remote_ip" json:"remote_ip"`
	Message    string    `db:"message" json:"message"`
	Source     string    `db:"source" json:"source"`
}

func (s *Server) deviceEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	out, err := list[eventRow](r.Context(), s.DB, `SELECT e.time, e.device_id, d.name AS device_name, e.kind, e.severity, e.remote_ip, e.message, e.source
		FROM events e LEFT JOIN devices d ON d.id=e.device_id WHERE e.device_id=$1 ORDER BY e.time DESC LIMIT $2`, id, qInt(r, "limit", 100, 500))
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	args := []any{qInt(r, "limit", 200, 1000)}
	cond := ""
	if k := r.URL.Query().Get("kind"); k != "" {
		args = append(args, k)
		cond = " WHERE e.kind=$2"
	}
	out, err := list[eventRow](r.Context(), s.DB, `SELECT e.time, e.device_id, d.name AS device_name, e.kind, e.severity, e.remote_ip, e.message, e.source
		FROM events e LEFT JOIN devices d ON d.id=e.device_id`+cond+` ORDER BY e.time DESC LIMIT $1`, args...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"device_types":  domain.DeviceTypes,
		"criticalities": []string{"low", "normal", "high", "critical"},
		"room_kinds":    domain.RoomKindList,
	})
}
