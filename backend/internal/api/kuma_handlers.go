package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ================= Uptime Kuma (read-only view of synced monitors) =================

type kumaMonitorRow struct {
	ID            int64      `db:"id" json:"id"`
	IntegrationID int64      `db:"integration_id" json:"integration_id"`
	Integration   string     `db:"integration" json:"integration"`
	Sim           bool       `db:"sim" json:"sim"`
	Name          string     `db:"name" json:"name"`
	Type          string     `db:"type" json:"type"`
	Target        *string    `db:"target" json:"target"`
	Status        int16      `db:"status" json:"status"`
	ResponseMs    *float64   `db:"response_ms" json:"response_ms"`
	CertDays      *int32     `db:"cert_days" json:"cert_days"`
	CertValid     *bool      `db:"cert_valid" json:"cert_valid"`
	DeviceID      *int64     `db:"device_id" json:"device_id"`
	DeviceName    *string    `db:"device_name" json:"device_name"`
	LastChange    time.Time  `db:"last_change" json:"last_change"`
	UpdatedAt     time.Time  `db:"updated_at" json:"updated_at"`
	Uptime24h     *float64   `db:"uptime_24h" json:"uptime_24h"`
	Uptime7d      *float64   `db:"uptime_7d" json:"uptime_7d"`
	AvgMs24h      *float64   `db:"avg_ms_24h" json:"avg_ms_24h"`
	Stale         bool       `db:"stale" json:"stale"`
	LastOKAt      *time.Time `db:"last_ok_at" json:"last_ok_at"`
}

// uptime = up / (up + down); pending and maintenance samples do not count either way.
const kumaMonitorSelect = `SELECT m.id, m.integration_id, i.name AS integration, i.is_simulated AS sim, m.name, m.type, m.target,
	m.status, m.response_ms, m.cert_days, m.cert_valid, m.device_id, d.name AS device_name, m.last_change, m.updated_at,
	u.uptime_24h, u.uptime_7d, u.avg_ms_24h,
	(i.last_ok_at IS NULL OR i.last_ok_at < now() - make_interval(secs => i.interval_sec * 3)) AS stale, i.last_ok_at
	FROM kuma_monitors m
	JOIN integrations i ON i.id=m.integration_id
	LEFT JOIN devices d ON d.id=m.device_id
	LEFT JOIN LATERAL (
		SELECT
		  (count(*) FILTER (WHERE s.status=1 AND s.time > now()-interval '24 hours'))::float8
		    / NULLIF(count(*) FILTER (WHERE s.status IN (0,1) AND s.time > now()-interval '24 hours'), 0) AS uptime_24h,
		  (count(*) FILTER (WHERE s.status=1))::float8 / NULLIF(count(*) FILTER (WHERE s.status IN (0,1)), 0) AS uptime_7d,
		  avg(s.response_ms) FILTER (WHERE s.status=1 AND s.time > now()-interval '24 hours') AS avg_ms_24h
		FROM kuma_samples s WHERE s.monitor_id=m.id AND s.time > now()-interval '7 days'
	) u ON true
	WHERE NOT m.gone`

func (s *Server) kumaMonitors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sql := kumaMonitorSelect
	var args []any
	if v := q.Get("status"); v != "" {
		st, err := strconv.Atoi(v)
		if err != nil || st < 0 || st > 3 {
			fail(w, 400, "status: 0..3")
			return
		}
		args = append(args, st)
		sql += " AND m.status=$" + strconv.Itoa(len(args))
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		args = append(args, "%"+v+"%")
		sql += " AND (m.name ILIKE $" + strconv.Itoa(len(args)) + " OR m.target ILIKE $" + strconv.Itoa(len(args)) + ")"
	}
	if v := qInt64(r, "integration"); v != nil {
		args = append(args, *v)
		sql += " AND m.integration_id=$" + strconv.Itoa(len(args))
	}
	// problems first: down, pending, maintenance, up; then by name
	sql += ` ORDER BY CASE m.status WHEN 0 THEN 0 WHEN 2 THEN 1 WHEN 3 THEN 2 ELSE 3 END, m.name LIMIT 2000`
	out, err := list[kumaMonitorRow](r.Context(), s.DB, sql, args...)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) kumaSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var sum struct {
		Total       int64    `db:"total" json:"total"`
		Up          int64    `db:"up" json:"up"`
		Down        int64    `db:"down" json:"down"`
		Pending     int64    `db:"pending" json:"pending"`
		Maintenance int64    `db:"maintenance" json:"maintenance"`
		AvgMs       *float64 `db:"avg_ms" json:"avg_ms"`
		CertSoon    int64    `db:"cert_soon" json:"cert_soon"`
		Uptime24h   *float64 `db:"uptime_24h" json:"uptime_24h"`
	}
	if err := s.DB.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status=1), count(*) FILTER (WHERE status=0),
		count(*) FILTER (WHERE status=2), count(*) FILTER (WHERE status=3),
		avg(response_ms) FILTER (WHERE status=1), count(*) FILTER (WHERE cert_days < 14),
		(SELECT (count(*) FILTER (WHERE s.status=1))::float8 / NULLIF(count(*) FILTER (WHERE s.status IN (0,1)), 0)
		   FROM kuma_samples s JOIN kuma_monitors km ON km.id=s.monitor_id AND NOT km.gone WHERE s.time > now()-interval '24 hours')
		FROM kuma_monitors WHERE NOT gone`).
		Scan(&sum.Total, &sum.Up, &sum.Down, &sum.Pending, &sum.Maintenance, &sum.AvgMs, &sum.CertSoon, &sum.Uptime24h); err != nil {
		s.dbErr(w, err)
		return
	}
	type integ struct {
		ID         int64      `db:"id" json:"id"`
		Name       string     `db:"name" json:"name"`
		URL        string     `db:"url" json:"url"`
		Enabled    bool       `db:"enabled" json:"enabled"`
		Sim        bool       `db:"is_simulated" json:"sim"`
		LastSyncAt *time.Time `db:"last_sync_at" json:"last_sync_at"`
		LastOKAt   *time.Time `db:"last_ok_at" json:"last_ok_at"`
		LastError  *string    `db:"last_error" json:"last_error"`
		Monitors   int32      `db:"hosts_total" json:"monitors"`
		Linked     int32      `db:"hosts_matched" json:"linked"`
		Interval   int32      `db:"interval_sec" json:"interval_sec"`
	}
	ints, err := list[integ](ctx, s.DB, `SELECT id, name, url, enabled, is_simulated, last_sync_at, last_ok_at, last_error, hosts_total, hosts_matched, interval_sec
		FROM integrations WHERE kind='uptime_kuma' ORDER BY name`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"summary": sum, "integrations": ints})
}

// kumaHistory: response time and uptime per time bucket for one monitor.
func (s *Server) kumaHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ranges := map[string][2]string{"1h": {"1 hour", "1 minute"}, "24h": {"24 hours", "15 minutes"}, "7d": {"7 days", "2 hours"}, "30d": {"30 days", "6 hours"}}
	rg, ok := ranges[r.URL.Query().Get("range")]
	if !ok {
		rg = ranges["24h"]
	}
	type point struct {
		T      time.Time `db:"t" json:"t"`
		AvgMs  *float64  `db:"avg_ms" json:"avg_ms"`
		MaxMs  *float64  `db:"max_ms" json:"max_ms"`
		Uptime *float64  `db:"uptime" json:"uptime"`
		Down   int64     `db:"down" json:"down"`
	}
	pts, err := list[point](r.Context(), s.DB, `SELECT time_bucket($2::interval, time) AS t,
		avg(response_ms) FILTER (WHERE status=1) AS avg_ms, max(response_ms) FILTER (WHERE status=1) AS max_ms,
		(count(*) FILTER (WHERE status=1))::float8 / NULLIF(count(*) FILTER (WHERE status IN (0,1)), 0) AS uptime,
		count(*) FILTER (WHERE status=0) AS down
		FROM kuma_samples WHERE monitor_id=$1 AND time > now() - $3::interval GROUP BY 1 ORDER BY 1`, id, rg[1], rg[0])
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"bucket": rg[1], "points": pts})
}
