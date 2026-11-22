package zabbix

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/alerts"
	"infra3d/internal/monitor"
	"infra3d/internal/realtime"
	"infra3d/internal/secret"
)

const SyncQueue = "infra3d:zabbix:sync"

type Syncer struct {
	DB  *pgxpool.Pool
	RDB *redis.Client
	Box *secret.Box
}

type integration struct {
	id       int64
	name     string
	url      string
	token    string
	verify   bool
	interval time.Duration
	sim      bool
	lastSync *time.Time
}

func (s *Syncer) Run(ctx context.Context) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	manual := map[int64]bool{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for {
			v, err := s.RDB.RPop(ctx, SyncQueue).Result()
			if err != nil {
				break
			}
			id, _ := strconv.ParseInt(v, 10, 64)
			manual[id] = true
		}
		list, err := s.load(ctx)
		if err != nil {
			slog.Error("zabbix integrations", "err", err)
			continue
		}
		for _, in := range list {
			if !manual[in.id] && in.lastSync != nil && time.Since(*in.lastSync) < in.interval {
				continue
			}
			delete(manual, in.id)
			sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			if err := s.SyncOne(sctx, in); err != nil {
				slog.Warn("zabbix sync failed", "integration", in.name, "err", err)
			}
			cancel()
		}
	}
}

func (s *Syncer) load(ctx context.Context) ([]integration, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, name, url, secret_enc, verify_tls, interval_sec, is_simulated, last_sync_at FROM integrations WHERE kind='zabbix' AND enabled`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []integration
	for rows.Next() {
		var in integration
		var enc []byte
		var iv int32
		if err := rows.Scan(&in.id, &in.name, &in.url, &enc, &in.verify, &iv, &in.sim, &in.lastSync); err != nil {
			return nil, err
		}
		plain, err := s.Box.Open(enc)
		if err != nil {
			slog.Error("zabbix token decrypt failed", "integration", in.id)
			continue
		}
		in.token = string(plain)
		in.interval = time.Duration(iv) * time.Second
		out = append(out, in)
	}
	return out, rows.Err()
}

// Snapshot is one consistent read of Zabbix.
type Snapshot struct {
	Version  string
	Hosts    []Host
	Ping     map[string]*Item
	Problems map[string][]Trigger // hostid -> active triggers
}

func Fetch(ctx context.Context, c *Client) (*Snapshot, error) {
	v, err := c.Version(ctx)
	if err != nil {
		return nil, err
	}
	hosts, err := c.Hosts(ctx)
	if err != nil {
		return nil, err
	}
	items, err := c.PingItems(ctx)
	if err != nil {
		return nil, err
	}
	trig, err := c.Problems(ctx)
	if err != nil {
		return nil, err
	}
	sn := &Snapshot{Version: v, Hosts: hosts, Ping: map[string]*Item{}, Problems: map[string][]Trigger{}}
	for i := range items {
		it := &items[i]
		if old, ok := sn.Ping[it.HostID]; !ok || it.LastClock > old.LastClock {
			sn.Ping[it.HostID] = it
		}
	}
	for _, t := range trig {
		for _, h := range t.Hosts {
			sn.Problems[h.HostID] = append(sn.Problems[h.HostID], t)
		}
	}
	return sn, nil
}

func (s *Syncer) SyncOne(ctx context.Context, in integration) error {
	c, err := New(in.url, in.token, in.verify)
	if err == nil {
		var sn *Snapshot
		sn, err = Fetch(ctx, c)
		if err == nil {
			err = s.apply(ctx, in, sn)
		}
	}
	if err != nil {
		e := err.Error()
		_, _ = s.DB.Exec(context.Background(), `UPDATE integrations SET last_sync_at=now(), last_error=$2 WHERE id=$1`, in.id, e)
		// data is no longer confirmed: zabbix-only devices fall back to unknown after 3 intervals
		_, _ = s.DB.Exec(context.Background(), `UPDATE devices d SET status='unknown' FROM zabbix_hosts z
			WHERE z.integration_id=$1 AND z.device_id=d.id AND d.monitor_source='zabbix' AND d.status <> 'unknown'
			AND (SELECT last_ok_at FROM integrations WHERE id=$1) < now() - make_interval(secs => $2)`, in.id, int(in.interval.Seconds())*3)
		return err
	}
	return nil
}

type devRow struct {
	id          int64
	name, typ   string
	ip          string
	criticality string
	source      string
	status      string
	sim         bool
}

func (s *Syncer) apply(ctx context.Context, in integration, sn *Snapshot) error {
	now := time.Now()
	// inventory for matching
	rows, err := s.DB.Query(ctx, `SELECT id, name, type, COALESCE(host(ip),''), criticality, monitor_source, status, is_simulated, COALESCE(zabbix_hostid,'')
		FROM devices WHERE approval='approved'`)
	if err != nil {
		return err
	}
	byHostID := map[string]*devRow{}
	byIP := map[string][]*devRow{}
	for rows.Next() {
		d := &devRow{}
		var zid string
		if err := rows.Scan(&d.id, &d.name, &d.typ, &d.ip, &d.criticality, &d.source, &d.status, &d.sim, &zid); err != nil {
			rows.Close()
			return err
		}
		if zid != "" {
			byHostID[zid] = d
		}
		if d.ip != "" {
			byIP[d.ip] = append(byIP[d.ip], d)
		}
	}
	rows.Close()

	src := "real"
	if in.sim {
		src = "simulated"
	}
	matched := 0
	b := &pgx.Batch{}
	type upd struct {
		d  *devRow
		st Status
		h  Host
	}
	var updates []upd
	seenTrig := map[string]bool{}
	type prob struct {
		d *devRow
		t Trigger
	}
	var probs []prob
	for _, h := range sn.Hosts {
		ip := h.MainIP()
		if _, err := netip.ParseAddr(ip); err != nil {
			ip = ""
		}
		d := byHostID[h.HostID]
		if d == nil && ip != "" && len(byIP[ip]) == 1 {
			d = byIP[ip][0] // unique IP match -> link
			b.Queue(`UPDATE devices SET zabbix_hostid=$2 WHERE id=$1 AND zabbix_hostid IS NULL`, d.id, h.HostID)
			byHostID[h.HostID] = d
		}
		maxPrio := -1
		for _, t := range sn.Problems[h.HostID] {
			if p, _ := strconv.Atoi(t.Priority); p > maxPrio {
				maxPrio = p
			}
		}
		st := Evaluate(h, sn.Ping[h.HostID], maxPrio, now)
		var devID *int64
		if d != nil {
			matched++
			devID = &d.id
			if d.source != "native" {
				updates = append(updates, upd{d, st, h})
				for _, t := range sn.Problems[h.HostID] {
					probs = append(probs, prob{d, t})
				}
			}
		}
		var ipArg, macArg any
		if ip != "" {
			ipArg = ip
		}
		if m := h.MAC(); m != "" {
			if hw, err := normalizeMAC(m); err == nil {
				macArg = hw
			}
		}
		var prio any
		if maxPrio >= 0 {
			prio = maxPrio
		}
		b.Queue(`INSERT INTO zabbix_hosts (integration_id, hostid, host, name, ip, mac, available, icmp_value, icmp_clock, problems, max_priority, status, device_id, updated_at)
			VALUES ($1,$2,$3,$4,$5::inet,$6::macaddr,$7,$8,$9,$10,$11,$12,$13,now())
			ON CONFLICT (integration_id, hostid) DO UPDATE SET host=EXCLUDED.host, name=EXCLUDED.name, ip=EXCLUDED.ip, mac=EXCLUDED.mac,
			available=EXCLUDED.available, icmp_value=EXCLUDED.icmp_value, icmp_clock=EXCLUDED.icmp_clock, problems=EXCLUDED.problems,
			max_priority=EXCLUDED.max_priority, status=EXCLUDED.status, device_id=EXCLUDED.device_id, updated_at=now()`,
			in.id, h.HostID, h.Host, h.Name, ipArg, macArg, h.Availability(), st.ICMPValue, st.ICMPClock, len(sn.Problems[h.HostID]), prio, st.Status, devID)
	}
	ids := make([]string, 0, len(sn.Hosts))
	for _, h := range sn.Hosts {
		ids = append(ids, h.HostID)
	}
	b.Queue(`DELETE FROM zabbix_hosts WHERE integration_id=$1 AND NOT hostid = ANY($2)`, in.id, ids)
	b.Queue(`UPDATE integrations SET last_sync_at=now(), last_ok_at=now(), last_error=NULL, version=$2, hosts_total=$3, hosts_matched=$4 WHERE id=$1`,
		in.id, sn.Version, len(sn.Hosts), matched)
	if err := s.DB.SendBatch(ctx, b).Close(); err != nil {
		return err
	}

	// status of zabbix-sourced devices
	for _, u := range updates {
		if u.d.source != "zabbix" {
			continue
		}
		reachable := u.st.Status == "online" || u.st.Status == "degraded"
		var up any
		if u.st.Status != "unknown" {
			if reachable {
				up = 1.0
			} else {
				up = 0.0
			}
		}
		if _, err := s.DB.Exec(ctx, `UPDATE devices SET status=$2, last_seen = CASE WHEN $3 THEN COALESCE($4, now()) ELSE last_seen END WHERE id=$1`,
			u.d.id, u.st.Status, reachable, u.st.ICMPClock); err != nil {
			slog.Warn("zabbix device update", "err", err)
			continue
		}
		if up != nil {
			_, _ = s.DB.Exec(ctx, `INSERT INTO metrics (time, device_id, name, value, source) VALUES (now(), $1, 'up', $2, $3)`, u.d.id, up, src)
		}
		if u.d.status != u.st.Status {
			realtime.Publish(ctx, s.RDB, "device_status", map[string]any{"id": u.d.id, "status": u.st.Status, "prev": u.d.status, "source": "zabbix"})
			key := fmt.Sprintf("device_offline:%d", u.d.id)
			if u.st.Status == "offline" {
				monitor.OpenOffline(ctx, s.DB, s.RDB, monitor.Target{ID: u.d.id, Name: u.d.name, Type: u.d.typ, IP: u.d.ip,
					Criticality: u.d.criticality, Simulated: u.d.sim || in.sim}, "Manba: Zabbix ("+in.name+"). "+u.st.Reason)
			} else if reachable {
				_ = alerts.ResolveByKey(ctx, s.DB, s.RDB, key, "Avtomatik: Zabbix bo'yicha qurilma qayta mavjud")
			}
		}
	}
	// active triggers -> alerts (grouped under the device's offline alert if it has one)
	for _, p := range probs {
		prio, _ := strconv.Atoi(p.t.Priority)
		key := fmt.Sprintf("zabbix:%d:%s:%s", in.id, p.t.TriggerID, p.d.idStr())
		seenTrig[key] = true
		var parent *int64
		var pid int64
		if s.DB.QueryRow(ctx, `SELECT id FROM alerts WHERE dedup_key=$1 AND status <> 'resolved'`, fmt.Sprintf("device_offline:%d", p.d.id)).Scan(&pid) == nil {
			parent = &pid
		}
		id := p.d.id
		_, _, err := alerts.Open(ctx, s.DB, s.RDB, alerts.Alert{DedupKey: key, DeviceID: &id, Type: "zabbix_problem", Severity: SeverityOf(prio),
			Title: p.t.Description + ": " + p.d.name, Description: "Zabbix (" + in.name + ") trigger #" + p.t.TriggerID + ": " + p.t.Description,
			ParentID: parent, Simulated: p.d.sim || in.sim})
		if err != nil {
			slog.Warn("zabbix alert", "err", err)
		}
	}
	// triggers no longer active -> resolve
	orows, err := s.DB.Query(ctx, `SELECT dedup_key FROM alerts WHERE status <> 'resolved' AND dedup_key LIKE $1`, fmt.Sprintf("zabbix:%d:%%", in.id))
	if err == nil {
		var stale []string
		for orows.Next() {
			var k string
			if orows.Scan(&k) == nil && !seenTrig[k] {
				stale = append(stale, k)
			}
		}
		orows.Close()
		for _, k := range stale {
			_ = alerts.ResolveByKey(ctx, s.DB, s.RDB, k, "Avtomatik: Zabbix trigger yopildi")
		}
	}
	slog.Info("zabbix sync", "integration", in.name, "version", sn.Version, "hosts", len(sn.Hosts), "matched", matched, "problems", len(probs))
	return nil
}

func (d *devRow) idStr() string { return strconv.FormatInt(d.id, 10) }

func normalizeMAC(s string) (string, error) {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), "-", ":"), ".", "")
	if len(s) == 12 && !strings.Contains(s, ":") {
		s = s[0:2] + ":" + s[2:4] + ":" + s[4:6] + ":" + s[6:8] + ":" + s[8:10] + ":" + s[10:12]
	}
	if len(s) != 17 {
		return "", fmt.Errorf("bad mac")
	}
	return strings.ToLower(s), nil
}
