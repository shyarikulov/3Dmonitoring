package api

import (
	"encoding/json"
	"net/http"
	"time"

	"infra3d/internal/health"
	"infra3d/internal/monitor"
)

type countRow struct {
	Key   string `db:"key" json:"key"`
	Total int64  `db:"total" json:"total"`
	Up    int64  `db:"up" json:"up"`
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	type totals struct {
		Total       int64    `db:"total" json:"total"`
		Online      int64    `db:"online" json:"online"`
		Offline     int64    `db:"offline" json:"offline"`
		Degraded    int64    `db:"degraded" json:"degraded"`
		Unknown     int64    `db:"unknown" json:"unknown"`
		Unmonitored int64    `db:"unmonitored" json:"unmonitored"`
		Simulated   int64    `db:"simulated" json:"simulated"`
		Unplaced    int64    `db:"unplaced" json:"unplaced"`
		AvgRTT      *float64 `db:"avg_rtt" json:"avg_rtt_ms"`
	}
	sim := r.URL.Query().Get("simulated") // yes|no|"" (all)
	simCond := ""
	switch sim {
	case "yes":
		simCond = " AND is_simulated"
	case "no":
		simCond = " AND NOT is_simulated"
	}
	t, err := one[totals](ctx, s.DB, `SELECT count(*) AS total,
		count(*) FILTER (WHERE status='online') AS online, count(*) FILTER (WHERE status='offline') AS offline,
		count(*) FILTER (WHERE status='degraded') AS degraded, count(*) FILTER (WHERE status='unknown') AS unknown,
		count(*) FILTER (WHERE status='unmonitored') AS unmonitored, count(*) FILTER (WHERE is_simulated) AS simulated,
		count(*) FILTER (WHERE pos_x IS NULL) AS unplaced,
		avg(last_rtt_ms) FILTER (WHERE status IN ('online','degraded')) AS avg_rtt
		FROM devices WHERE approval='approved'`+simCond)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	byType, err := list[countRow](ctx, s.DB, `SELECT type AS key, count(*) AS total, count(*) FILTER (WHERE status IN ('online','degraded')) AS up
		FROM devices WHERE approval='approved'`+simCond+` GROUP BY type ORDER BY total DESC`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	byFloor, err := list[countRow](ctx, s.DB, `SELECT COALESCE(b.name || ' / ' || f.name, '— joylashtirilmagan') AS key, count(*) AS total,
		count(*) FILTER (WHERE d.status IN ('online','degraded')) AS up
		FROM devices d LEFT JOIN floors f ON f.id=d.floor_id LEFT JOIN buildings b ON b.id=f.building_id
		WHERE d.approval='approved'`+replaceSim(simCond)+` GROUP BY 1 ORDER BY 1 LIMIT 50`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	bySev, err := list[countRow](ctx, s.DB, `SELECT severity AS key, count(*) AS total, 0::bigint AS up FROM alerts WHERE status <> 'resolved' GROUP BY severity`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	occ, err := list[countRow](ctx, s.DB, `SELECT occupancy AS key, count(*) AS total, 0::bigint AS up FROM network_points_v GROUP BY occupancy`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	var pending int64
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM devices WHERE approval='pending'`).Scan(&pending)
	type port struct {
		Total int64 `db:"total" json:"total"`
		Up    int64 `db:"up" json:"up"`
	}
	ports, _ := one[port](ctx, s.DB, `SELECT count(*) AS total, count(*) FILTER (WHERE oper_status='up') AS up FROM interfaces`)
	writeJSON(w, 200, map[string]any{
		"devices": t, "by_type": byType, "by_floor": byFloor, "alerts_by_severity": bySev,
		"network_points": occ, "pending_approval": pending, "switch_ports": ports,
	})
}

func replaceSim(c string) string {
	switch c {
	case " AND is_simulated":
		return " AND d.is_simulated"
	case " AND NOT is_simulated":
		return " AND NOT d.is_simulated"
	}
	return ""
}

func (s *Server) analytics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rb, ok := rangeBuckets[r.URL.Query().Get("range")]
	if !ok {
		rb = rangeBuckets["24h"]
	}
	source := r.URL.Query().Get("source")
	if source != "simulated" {
		source = "real"
	}
	type pt struct {
		T time.Time `db:"t" json:"t"`
		V *float64  `db:"v" json:"v"`
	}
	avail, err := list[pt](ctx, s.DB, `SELECT time_bucket($1::text::interval, time) AS t, avg(value)*100 AS v FROM metrics
		WHERE name='up' AND source=$3 AND time > now() - $2::text::interval GROUP BY t ORDER BY t`, rb[1], rb[0], source)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	rtt, err := list[pt](ctx, s.DB, `SELECT time_bucket($1::text::interval, time) AS t, avg(value) AS v FROM metrics
		WHERE name='rtt_ms' AND source=$3 AND time > now() - $2::text::interval GROUP BY t ORDER BY t`, rb[1], rb[0], source)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	type ac struct {
		T        time.Time `db:"t" json:"t"`
		Severity string    `db:"severity" json:"severity"`
		N        int64     `db:"n" json:"n"`
	}
	incidents, err := list[ac](ctx, s.DB, `SELECT time_bucket($1::text::interval, first_at) AS t, severity, count(*) AS n FROM alerts
		WHERE source=$3 AND first_at > now() - $2::text::interval GROUP BY t, severity ORDER BY t`, rb[1], rb[0], source)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	type top struct {
		DeviceID int64   `db:"device_id" json:"device_id"`
		Name     *string `db:"name" json:"name"`
		Alerts   int64   `db:"alerts" json:"alerts"`
		Events   int64   `db:"events" json:"occurrences"`
	}
	tops, err := list[top](ctx, s.DB, `SELECT a.device_id, d.name, count(*) AS alerts, sum(a.occurrences) AS events FROM alerts a
		JOIN devices d ON d.id=a.device_id WHERE a.source=$2 AND a.first_at > now() - $1::text::interval
		GROUP BY a.device_id, d.name ORDER BY alerts DESC, events DESC LIMIT 10`, rb[0], source)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	type vlan struct {
		VLAN  *int32 `db:"vlan" json:"vlan"`
		Total int64  `db:"total" json:"total"`
		Used  int64  `db:"used" json:"used"`
	}
	vlans, err := list[vlan](ctx, s.DB, `SELECT vlan, count(*) AS total, count(*) FILTER (WHERE occupancy='occupied') AS used
		FROM network_points_v WHERE vlan IS NOT NULL GROUP BY vlan ORDER BY vlan LIMIT 100`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"bucket": rb[1], "source": source, "availability": avail, "rtt": rtt,
		"incidents": incidents, "top_devices": tops, "vlans": vlans})
}

// system reports the health of the monitoring platform itself.
func (s *Server) system(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var worker any
	if b, err := s.RDB.Get(ctx, monitor.StatsKey).Bytes(); err == nil {
		_ = json.Unmarshal(b, &worker)
	}
	st := s.DB.Stat()
	var dbSize, metricRows string
	_ = s.DB.QueryRow(ctx, `SELECT pg_size_pretty(pg_database_size(current_database()))`).Scan(&dbSize)
	_ = s.DB.QueryRow(ctx, `SELECT COALESCE(approximate_row_count('metrics'),0)::text`).Scan(&metricRows)
	now := time.Now()
	ages := map[string]any{}
	for _, hb := range []struct {
		name, key string
		limit     time.Duration
	}{{"engine", health.Engine, health.EngineStale}, {"notifier", health.Notifier, health.NotifierStale}} {
		last, ok, _ := health.Last(ctx, s.RDB, hb.key)
		ages[hb.name] = map[string]any{"age_sec": health.Age(now, last, ok), "stale": !ok || now.Sub(last) > hb.limit}
	}
	writeJSON(w, 200, map[string]any{
		"heartbeats":  ages,   // age_sec null => loop never reported
		"worker":      worker, // null => worker not reporting
		"ws_clients":  s.Hub.Count(),
		"ws_dropped":  s.Hub.Dropped.Load(),
		"db_pool":     map[string]any{"total": st.TotalConns(), "idle": st.IdleConns(), "max": st.MaxConns()},
		"db_size":     dbSize,
		"metric_rows": metricRows,
		"time":        time.Now(),
	})
}

func (s *Server) topology(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	type node struct {
		ID     int64   `db:"id" json:"id"`
		Name   string  `db:"name" json:"name"`
		Type   string  `db:"type" json:"type"`
		Status string  `db:"status" json:"status"`
		IP     *string `db:"ip" json:"ip"`
		Sim    bool    `db:"is_simulated" json:"sim"`
	}
	type edge struct {
		Source int64   `db:"source" json:"source"`
		Target int64   `db:"target" json:"target"`
		Port   *string `db:"port" json:"port"`
		Point  string  `db:"point" json:"point"`
		VLAN   *int32  `db:"vlan" json:"vlan"`
		Link   *string `db:"link" json:"link"`
	}
	edges, err := list[edge](ctx, s.DB, `SELECT switch_device_id AS source, connected_device_id AS target, port_name AS port,
		point_number AS point, vlan, oper_status AS link FROM network_points_v
		WHERE switch_device_id IS NOT NULL AND connected_device_id IS NOT NULL LIMIT 5000`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	withSim := r.URL.Query().Get("simulated") == "yes"
	// links: device uplinks from effective_links (manual > lldp > fdb per device).
	// b_device_id is the upstream switch, a_device_id the attached device.
	type link struct {
		Source     int64     `db:"source" json:"source"`
		Target     int64     `db:"target" json:"target"`
		Port       *string   `db:"port" json:"port"`
		Kind       string    `db:"kind" json:"kind"`
		Confidence string    `db:"confidence" json:"confidence"`
		Medium     string    `db:"medium" json:"medium"`
		LastSeen   time.Time `db:"last_seen" json:"last_seen"`
	}
	links, err := list[link](ctx, s.DB, `SELECT b_device_id AS source, a_device_id AS target,
		COALESCE(b_port_name, b_port::text) AS port, source AS kind, confidence, medium, last_seen
		FROM effective_links WHERE ($1 OR NOT is_simulated) LIMIT 10000`, withSim)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	nodes, err := list[node](ctx, s.DB, `SELECT id, name, type, status, host(ip) AS ip, is_simulated FROM devices
		WHERE approval='approved' AND (type IN ('switch','router','firewall','access_point') OR id IN (
			SELECT connected_device_id FROM network_points WHERE connected_device_id IS NOT NULL) OR id IN (
			SELECT a_device_id FROM effective_links UNION SELECT b_device_id FROM effective_links))
		AND ($1 OR NOT is_simulated) LIMIT 10000`, withSim)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"nodes": nodes, "edges": edges, "links": links,
		"note": "Ulanishlar ikki manbadan olinadi: network point yozuvlari (switch porti ↔ rozetka ↔ qurilma) va qurilma uplinklari (qo'lda kiritilgan, LLDP yoki MAC jadvali orqali topilgan)."})
}
