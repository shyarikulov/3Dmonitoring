// Package monitor is the polling engine: scheduler + bounded worker pool,
// per-device circuit breakers, batched time-series writes, and alert rules.
package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/alerts"
	"infra3d/internal/config"
	"infra3d/internal/health"
	"infra3d/internal/realtime"
	"infra3d/internal/secret"
)

const StatsKey = "infra3d:worker:stats"

type Target struct {
	ID          int64
	Name        string
	Type        string
	IP          string
	ICMP        bool
	SNMP        bool
	SNMPPort    int
	CredID      *int64
	TCPPorts    []int
	Interval    time.Duration
	Criticality string
	Simulated   bool
}

type sched struct {
	t       Target
	status  string
	next    time.Time
	running bool
	br      breaker
	ifCache map[int]IfState
	th      map[string]bool // known open/closed state of threshold alerts
}

type job struct {
	s *sched
	t Target
}

type devRef struct {
	id        int64
	simulated bool
}

type Engine struct {
	db  *pgxpool.Pool
	rdb *redis.Client
	box *secret.Box
	cfg config.Config

	mu      sync.Mutex
	targets map[int64]*sched
	creds   map[int64]*SNMPCred
	byIP    map[string]devRef

	jobs     chan job
	metricCh chan []any
	eventCh  chan []any

	polls, pollFail, skipped, dropped, inflight, durMs atomic.Int64
	traps, syslogs, rateLimited                        atomic.Int64
	lastDispatch                                       atomic.Int64 // unix seconds of the last scheduler pass
	topoFails                                          atomic.Int64 // consecutive failed topology runs
}

// LastDispatch is when the scheduler last ran; zero before the first pass.
func (e *Engine) LastDispatch() time.Time {
	v := e.lastDispatch.Load()
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0)
}

func NewEngine(db *pgxpool.Pool, rdb *redis.Client, box *secret.Box, cfg config.Config) *Engine {
	return &Engine{
		db: db, rdb: rdb, box: box, cfg: cfg,
		targets:  map[int64]*sched{},
		creds:    map[int64]*SNMPCred{},
		byIP:     map[string]devRef{},
		jobs:     make(chan job, cfg.QueueSize),
		metricCh: make(chan []any, 50000),
		eventCh:  make(chan []any, 10000),
	}
}

func (e *Engine) Run(ctx context.Context) {
	if err := e.refresh(ctx); err != nil {
		slog.Error("initial refresh", "err", err)
	}
	for i := 0; i < e.cfg.Workers; i++ {
		go e.worker(ctx)
	}
	go e.writer(ctx, "metrics", []string{"time", "device_id", "name", "value", "source"}, e.metricCh)
	go e.writer(ctx, "events", []string{"time", "device_id", "kind", "severity", "remote_ip", "message", "source"}, e.eventCh)
	go e.statsLoop(ctx)
	go e.discoveryLoop(ctx)
	go e.topologyLoop(ctx)

	refresh := time.NewTicker(15 * time.Second)
	tick := time.NewTicker(200 * time.Millisecond)
	defer refresh.Stop()
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-refresh.C:
			if err := e.refresh(ctx); err != nil {
				slog.Error("refresh", "err", err)
			}
		case now := <-tick.C:
			e.dispatch(now)
		}
	}
}

func (e *Engine) dispatch(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lastDispatch.Store(now.Unix())
	for _, s := range e.targets {
		if s.running || now.Before(s.next) {
			continue
		}
		if !s.br.allow(now) {
			s.next = s.br.openUntil
			continue
		}
		select {
		case e.jobs <- job{s: s, t: s.t}:
			s.running = true
		default:
			// bounded queue full: skip this cycle rather than block the scheduler
			e.skipped.Add(1)
			s.next = now.Add(s.t.Interval / 4)
		}
	}
}

func (e *Engine) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-e.jobs:
			e.inflight.Add(1)
			start := time.Now()
			o := e.poll(ctx, j.t)
			e.handle(ctx, j.s, j.t, o)
			e.durMs.Add(time.Since(start).Milliseconds())
			e.polls.Add(1)
			e.inflight.Add(-1)
			st := o.status()
			now := time.Now()
			e.mu.Lock()
			j.s.running = false
			if st == "offline" {
				e.pollFail.Add(1)
				j.s.br.failure(now, j.t.Interval)
			} else {
				j.s.br.success()
			}
			j.s.next = now.Add(jitter(j.t.Interval))
			e.mu.Unlock()
		}
	}
}

type pollOutcome struct {
	icmpTried, icmpUp bool
	loss, rtt         float64
	snmpTried, snmpUp bool
	snmp              *SNMPData
	snmpErr           string
	tcpTried, tcpUp   int
	tcp               map[int]bool
	smtp              map[int]SMTPResult
}

func (o pollOutcome) status() string {
	if !o.icmpTried && !o.snmpTried && o.tcpTried == 0 {
		return "unmonitored"
	}
	if !o.icmpUp && !o.snmpUp && o.tcpUp == 0 {
		return "offline"
	}
	if (o.icmpTried && o.loss >= 20) || (o.snmpTried && !o.snmpUp) || (o.tcpTried > 0 && o.tcpUp < o.tcpTried) {
		return "degraded"
	}
	return "online"
}

func (e *Engine) poll(parent context.Context, t Target) pollOutcome {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	o := pollOutcome{tcp: map[int]bool{}, smtp: map[int]SMTPResult{}}
	if t.ICMP {
		o.icmpTried = true
		r, err := Ping(ctx, t.IP, 3, 3*time.Second)
		if err == nil {
			o.loss, o.rtt = r.Loss, r.RTTms
			o.icmpUp = r.Loss < 100
		} else {
			o.loss = 100
		}
	}
	if t.SNMP && t.CredID != nil {
		e.mu.Lock()
		c := e.creds[*t.CredID]
		e.mu.Unlock()
		if c != nil {
			o.snmpTried = true
			d, err := PollSNMP(ctx, t.IP, t.SNMPPort, c, 2*time.Second, true)
			if d != nil {
				o.snmpUp, o.snmp = true, d
			}
			if err != nil {
				o.snmpErr = err.Error()
			}
		}
	}
	for _, p := range t.TCPPorts {
		o.tcpTried++
		if isSMTPPort(p) {
			r := SMTPCheck(ctx, t.IP, p, 5*time.Second)
			o.smtp[p] = r
			o.tcp[p] = r.OK
		} else {
			ok, _ := TCPCheck(ctx, t.IP, p, 3*time.Second)
			o.tcp[p] = ok
		}
		if o.tcp[p] {
			o.tcpUp++
		}
	}
	return o
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (e *Engine) emit(ch chan []any, row []any) {
	select {
	case ch <- row:
	default:
		e.dropped.Add(1)
	}
}

func (e *Engine) handle(ctx context.Context, s *sched, t Target, o pollOutcome) {
	now := time.Now()
	src := "real"
	if t.Simulated {
		src = "simulated"
	}
	st := o.status()
	m := func(name string, v float64) { e.emit(e.metricCh, []any{now, t.ID, name, v, src}) }

	reachable := st == "online" || st == "degraded"
	m("up", b2f(reachable))
	var rtt, loss, cpu, mem *float64
	var uptime *int64
	var sysName, sysDescr *string
	if o.icmpTried {
		l := o.loss
		loss = &l
		m("packet_loss", l)
		if o.icmpUp {
			r := o.rtt
			rtt = &r
			m("rtt_ms", r)
		}
	}
	if o.snmp != nil {
		cpu, mem = o.snmp.CPU, o.snmp.Mem
		if cpu != nil {
			m("cpu", *cpu)
		}
		if mem != nil {
			m("mem", *mem)
		}
		u := o.snmp.UptimeSec
		uptime = &u
		if o.snmp.SysName != "" {
			sysName = &o.snmp.SysName
		}
		if o.snmp.SysDescr != "" {
			sysDescr = &o.snmp.SysDescr
		}
		var inErr, outErr int64
		for _, i := range o.snmp.Ifaces {
			inErr += i.InErr
			outErr += i.OutErr
		}
		m("if_errors_total", float64(inErr+outErr))
	}
	for p, ok := range o.tcp {
		m("tcp_"+strconv.Itoa(p), b2f(ok))
	}
	for p, r := range o.smtp {
		if r.OK {
			m("smtp_response_ms_"+strconv.Itoa(p), r.ResponseMs)
		}
		if r.CertDaysLeft != nil {
			m("smtp_cert_days_"+strconv.Itoa(p), *r.CertDaysLeft)
		}
	}

	_, err := e.db.Exec(ctx, `
		UPDATE devices SET status=$2,
			last_seen = CASE WHEN $3 THEN now() ELSE last_seen END,
			last_rtt_ms=$4, last_loss=$5, uptime_sec=$6, cpu=$7, mem=$8,
			sys_name=COALESCE($9, sys_name), sys_descr=COALESCE($10, sys_descr)
		WHERE id=$1`, t.ID, st, reachable, rtt, loss, uptime, cpu, mem, sysName, sysDescr)
	if err != nil {
		slog.Warn("device update", "id", t.ID, "err", err)
	}

	if o.snmp != nil && len(o.snmp.Ifaces) > 0 {
		e.saveIfaces(ctx, s, t, o.snmp.Ifaces)
	}

	prev := s.status
	if prev != st {
		s.status = st
		realtime.Publish(ctx, e.rdb, "device_status", map[string]any{"id": t.ID, "status": st, "prev": prev, "rtt": rtt})
		if st == "offline" {
			e.openOffline(ctx, t)
		} else if reachable && prev == "offline" {
			_ = alerts.ResolveByKey(ctx, e.db, e.rdb, fmt.Sprintf("device_offline:%d", t.ID), "Avtomatik: qurilma qayta javob bermoqda")
		}
	}
	if !reachable {
		return
	}
	id := t.ID
	if cpu != nil {
		e.threshold(ctx, s, t, "high_cpu", *cpu > 90, *cpu < 80, "high", fmt.Sprintf("Yuqori CPU: %s (%.0f%%)", t.Name, *cpu))
	}
	if mem != nil {
		e.threshold(ctx, s, t, "high_ram", *mem > 90, *mem < 80, "high", fmt.Sprintf("Yuqori RAM: %s (%.0f%%)", t.Name, *mem))
	}
	if o.icmpTried && o.icmpUp {
		e.threshold(ctx, s, t, "high_packet_loss", o.loss >= 50, o.loss < 10, "medium", fmt.Sprintf("Yuqori packet loss: %s (%.0f%%)", t.Name, o.loss))
		e.threshold(ctx, s, t, "high_latency", o.rtt > 300, o.rtt < 150, "low", fmt.Sprintf("Yuqori kechikish: %s (%.0f ms)", t.Name, o.rtt))
	}
	for p, r := range o.smtp {
		e.threshold(ctx, s, t, "smtp_failure_"+strconv.Itoa(p), !r.OK, r.OK, "high", fmt.Sprintf("SMTP xizmati javob bermayapti: %s:%d", t.Name, p))
		if r.CertDaysLeft != nil {
			e.threshold(ctx, s, t, "smtp_cert_"+strconv.Itoa(p), *r.CertDaysLeft < 14, *r.CertDaysLeft >= 14, "medium",
				fmt.Sprintf("SMTP TLS sertifikati tugayapti: %s:%d (%.0f kun)", t.Name, p, *r.CertDaysLeft))
		}
	}
	_ = id
}

func (e *Engine) threshold(ctx context.Context, s *sched, t Target, typ string, fire, clear bool, sev, title string) {
	if s.th == nil {
		s.th = map[string]bool{}
	}
	key := fmt.Sprintf("%s:%d", typ, t.ID)
	open, known := s.th[typ]
	if fire && (!known || !open) {
		id := t.ID
		if _, _, err := alerts.Open(ctx, e.db, e.rdb, alerts.Alert{DedupKey: key, DeviceID: &id, Type: typ, Severity: sev, Title: title, Description: title, Simulated: t.Simulated}); err == nil {
			s.th[typ] = true
		}
	} else if clear && (!known || open) {
		if err := alerts.ResolveByKey(ctx, e.db, e.rdb, key, "Avtomatik: ko'rsatkich me'yorga qaytdi"); err == nil {
			s.th[typ] = false
		}
	}
}

func (e *Engine) openOffline(ctx context.Context, t Target) {
	recheck := OpenOffline(ctx, e.db, e.rdb, t, "")
	// upstream devices may simply not have been polled yet: re-check them now so the
	// correlation settles within seconds (before the notifier's hold window ends)
	e.pollNow(recheck...)
}

// OpenOffline opens (or deduplicates) the offline alert of a device with an evidence-based
// root cause, groups it under a failed upstream device and adopts already-open downstream
// alerts. It returns upstream device ids worth re-checking (no failed ancestor known yet).
// Used by the native poller and by the Zabbix synchroniser.
func OpenOffline(ctx context.Context, db *pgxpool.Pool, rdb *redis.Client, t Target, detail string) []int64 {
	typ := "device_offline"
	switch t.Type {
	case "ip_camera":
		typ = "camera_offline"
	case "nvr":
		typ = "nvr_failure"
	case "ip_phone":
		typ = "phone_offline"
	}
	rc, parent := RootCause(ctx, db, t.ID)
	var recheck []int64
	if parent == nil {
		if anc, err := ancestors(ctx, db, t.ID); err == nil {
			for _, a := range anc {
				recheck = append(recheck, a.id)
			}
		}
	}
	desc := fmt.Sprintf("%s (%s) monitoring tekshiruvlariga javob bermayapti", t.Name, t.IP)
	if detail != "" {
		desc += ". " + detail
	}
	id := t.ID
	aid, inserted, err := alerts.Open(ctx, db, rdb, alerts.Alert{
		DedupKey:    fmt.Sprintf("device_offline:%d", t.ID),
		DeviceID:    &id,
		Type:        typ,
		Severity:    alerts.SeverityFor(t.Criticality),
		Title:       fmt.Sprintf("Qurilma offline: %s", t.Name),
		Description: desc,
		RootCause:   rc,
		ParentID:    parent,
		Simulated:   t.Simulated,
	})
	if err != nil {
		slog.Warn("open alert", "err", err)
		return recheck
	}
	if inserted {
		// this device may be the upstream of others that already went offline
		if n, err := adoptChildren(ctx, db, t.ID, aid, t.Name); err == nil && n > 0 {
			slog.Info("alerts grouped under upstream failure", "device", t.Name, "children", n)
		}
	}
	return recheck
}

// pollNow schedules an immediate poll of the given targets (if not already running/backing off).
func (e *Engine) pollNow(ids ...int64) {
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, id := range ids {
		if s := e.targets[id]; s != nil && !s.running && s.next.After(now) {
			s.next = now
		}
	}
}

// saveIfaces upserts only interfaces whose state changed since the last poll.
func (e *Engine) saveIfaces(ctx context.Context, s *sched, t Target, ifs []IfState) {
	if s.ifCache == nil {
		s.ifCache = map[int]IfState{}
	}
	b := &pgx.Batch{}
	var changedPorts []map[string]any
	for _, i := range ifs {
		old, ok := s.ifCache[i.Index]
		if ok && old == i {
			continue
		}
		if ok && old.Oper != i.Oper {
			changedPorts = append(changedPorts, map[string]any{"device_id": t.ID, "if_index": i.Index, "oper": i.Oper})
		}
		s.ifCache[i.Index] = i
		b.Queue(`INSERT INTO interfaces (device_id, if_index, name, admin_status, oper_status, speed_mbps, in_errors, out_errors, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now())
			ON CONFLICT (device_id, if_index) DO UPDATE SET name=EXCLUDED.name, admin_status=EXCLUDED.admin_status,
			oper_status=EXCLUDED.oper_status, speed_mbps=EXCLUDED.speed_mbps, in_errors=EXCLUDED.in_errors,
			out_errors=EXCLUDED.out_errors, updated_at=now()`,
			t.ID, i.Index, i.Name, i.Admin, i.Oper, i.SpeedMbps, i.InErr, i.OutErr)
	}
	if b.Len() == 0 {
		return
	}
	if err := e.db.SendBatch(ctx, b).Close(); err != nil {
		slog.Warn("iface batch", "err", err)
		s.ifCache = nil
		return
	}
	if len(changedPorts) > 0 {
		realtime.Publish(ctx, e.rdb, "port_status", changedPorts)
		for _, p := range changedPorts {
			refreshPortCause(ctx, e.db, t.ID, p["if_index"].(int))
		}
	}
}

func (e *Engine) writer(ctx context.Context, table string, cols []string, ch chan []any) {
	buf := make([][]any, 0, 5000)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	flush := func() {
		if len(buf) == 0 {
			return
		}
		fctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err := e.db.CopyFrom(fctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(buf))
		cancel()
		if err != nil {
			slog.Error("copy failed", "table", table, "rows", len(buf), "err", err)
			e.dropped.Add(int64(len(buf)))
		}
		buf = buf[:0]
	}
	for {
		select {
		case <-ctx.Done():
			flush()
			return
		case r := <-ch:
			buf = append(buf, r)
			if len(buf) >= 5000 {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
}

func (e *Engine) refresh(ctx context.Context) error {
	rows, err := e.db.Query(ctx, `
		SELECT id, name, type, host(ip), monitor_icmp, monitor_snmp, snmp_port, credential_id, tcp_ports,
		       poll_interval_sec, criticality, is_simulated, status
		FROM devices WHERE monitoring_enabled AND approval='approved' AND ip IS NOT NULL AND monitor_source <> 'zabbix'`)
	if err != nil {
		return err
	}
	type row struct {
		t      Target
		status string
	}
	var list []row
	for rows.Next() {
		var r row
		var ports []int32
		var interval int32
		var snmpPort int32
		if err := rows.Scan(&r.t.ID, &r.t.Name, &r.t.Type, &r.t.IP, &r.t.ICMP, &r.t.SNMP, &snmpPort, &r.t.CredID,
			&ports, &interval, &r.t.Criticality, &r.t.Simulated, &r.status); err != nil {
			rows.Close()
			return err
		}
		r.t.SNMPPort = int(snmpPort)
		r.t.Interval = time.Duration(interval) * time.Second
		for _, p := range ports {
			r.t.TCPPorts = append(r.t.TCPPorts, int(p))
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	creds := map[int64]*SNMPCred{}
	crows, err := e.db.Query(ctx, `SELECT id, secret_enc FROM credential_profiles`)
	if err != nil {
		return err
	}
	for crows.Next() {
		var id int64
		var enc []byte
		if err := crows.Scan(&id, &enc); err != nil {
			continue
		}
		plain, err := e.box.Open(enc)
		if err != nil {
			slog.Error("credential decrypt failed", "profile", id)
			continue
		}
		var c SNMPCred
		if json.Unmarshal(plain, &c) == nil {
			creds[id] = &c
		}
	}
	crows.Close()

	byIP := map[string]devRef{}
	irows, err := e.db.Query(ctx, `SELECT id, host(ip), is_simulated FROM devices WHERE ip IS NOT NULL AND approval <> 'rejected' ORDER BY id`)
	if err == nil {
		for irows.Next() {
			var r devRef
			var ip string
			if irows.Scan(&r.id, &ip, &r.simulated) == nil {
				if _, ok := byIP[ip]; !ok {
					byIP[ip] = r
				}
			}
		}
		irows.Close()
	}

	_, _ = e.db.Exec(ctx, `UPDATE devices SET status='unmonitored'
		WHERE (NOT monitoring_enabled OR (ip IS NULL AND monitor_source <> 'zabbix')) AND status <> 'unmonitored'`)

	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	seen := make(map[int64]bool, len(list))
	for _, r := range list {
		seen[r.t.ID] = true
		if s, ok := e.targets[r.t.ID]; ok {
			if s.t.Interval != r.t.Interval && !s.running {
				s.next = now.Add(time.Duration(rand.Int64N(int64(r.t.Interval))))
			}
			s.t = r.t
			continue
		}
		// spread first polls across the whole interval so load stays flat (no bursts)
		e.targets[r.t.ID] = &sched{
			t:      r.t,
			status: r.status,
			next:   now.Add(time.Duration(rand.Int64N(int64(r.t.Interval)))),
		}
	}
	for id := range e.targets {
		if !seen[id] {
			delete(e.targets, id)
		}
	}
	e.creds = creds
	e.byIP = byIP
	return nil
}

func (e *Engine) lookupIP(ip string) (devRef, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.byIP[ip]
	return r, ok
}

func (e *Engine) statsLoop(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var lastPolls, lastSkipped int64
	var qf queueFullTracker
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if d := e.LastDispatch(); !d.IsZero() {
				health.Beat(ctx, e.rdb, health.Engine, d)
			}
			sk := e.skipped.Load()
			switch qf.observe(sk - lastSkipped) {
			case qfOpen:
				title := "Monitoring navbati to'lgan: so'rovlar o'tkazib yuborilmoqda"
				_, _, _ = alerts.Open(ctx, e.db, e.rdb, alerts.Alert{DedupKey: "system:queue_full", Type: "system_queue_full", Severity: "high",
					Title: title, Description: fmt.Sprintf("%s. Navbat %d/%d, worker %d. MONITOR_WORKERS yoki MONITOR_QUEUE ni oshiring yoki poll intervalini kattalashtiring.",
						title, len(e.jobs), cap(e.jobs), e.cfg.Workers)})
			case qfResolve:
				_ = alerts.ResolveByKey(ctx, e.db, e.rdb, "system:queue_full", "Navbat 5 daqiqa davomida to'lmadi")
			}
			lastSkipped = sk
			p := e.polls.Load()
			rate := float64(p-lastPolls) / now.Sub(last).Seconds()
			avg := 0.0
			if p > 0 {
				avg = float64(e.durMs.Load()) / float64(p)
			}
			e.mu.Lock()
			n := len(e.targets)
			e.mu.Unlock()
			stats := map[string]any{
				"at": now, "targets": n, "workers": e.cfg.Workers, "queue_len": len(e.jobs), "queue_cap": cap(e.jobs),
				"inflight": e.inflight.Load(), "polls_total": p, "polls_per_sec": rate, "avg_poll_ms": avg,
				"offline_polls": e.pollFail.Load(), "skipped_queue_full": e.skipped.Load(), "dropped_rows": e.dropped.Load(),
				"metric_buffer": len(e.metricCh), "traps_total": e.traps.Load(), "syslog_total": e.syslogs.Load(),
				"rate_limited": e.rateLimited.Load(), "dispatch_at": e.LastDispatch(),
			}
			b, _ := json.Marshal(stats)
			e.rdb.Set(ctx, StatsKey, b, 30*time.Second)
			lastPolls, last = p, now
		}
	}
}
