package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/jackc/pgx/v5"

	"infra3d/internal/alerts"
)

const TopologyQueue = "infra3d:topology:queue"

const (
	oidIfName             = ".1.3.6.1.2.1.31.1.1.1.1"
	oidDot1dBasePortIf    = ".1.3.6.1.2.1.17.1.4.1.2"
	oidDot1dTpFdbPort     = ".1.3.6.1.2.1.17.4.3.1.2"
	oidDot1dTpFdbStatus   = ".1.3.6.1.2.1.17.4.3.1.3"
	oidDot1qTpFdbPort     = ".1.3.6.1.2.1.17.7.1.2.2.1.2"
	oidDot1qTpFdbStatus   = ".1.3.6.1.2.1.17.7.1.2.2.1.3"
	oidLldpLocPortID      = ".1.0.8802.1.1.2.1.3.7.1.3"
	oidLldpLocPortDesc    = ".1.0.8802.1.1.2.1.3.7.1.4"
	oidLldpRemChassisID   = ".1.0.8802.1.1.2.1.4.1.1.5"
	oidLldpRemPortID      = ".1.0.8802.1.1.2.1.4.1.1.7"
	oidLldpRemPortDesc    = ".1.0.8802.1.1.2.1.4.1.1.8"
	oidLldpRemSysName     = ".1.0.8802.1.1.2.1.4.1.1.9"
	oidIPNetToMediaPhys   = ".1.3.6.1.2.1.4.22.1.2"
	fdbStatusSelf         = 4
	topologyStaleAfterDay = 7
)

func oidTail(name, prefix string) []int {
	s := strings.TrimPrefix(strings.TrimPrefix(name, prefix), ".")
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func macFromInts(x []int) string {
	if len(x) != 6 {
		return ""
	}
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", x[0], x[1], x[2], x[3], x[4], x[5])
}

func macFromBytes(v any) string {
	b, ok := v.([]byte)
	if !ok || len(b) != 6 {
		return ""
	}
	return net.HardwareAddr(b).String()
}

// ScanSwitch reads LLDP, bridge FDB and ARP tables. Strictly read-only (GET/GETBULK).
func ScanSwitch(ctx context.Context, id int64, ip string, port int, c *SNMPCred, timeout time.Duration) (*SwitchScan, error) {
	g, err := client(ctx, ip, port, c, timeout)
	if err != nil {
		return nil, err
	}
	defer g.Conn.Close()
	sc := &SwitchScan{DeviceID: id, PortName: map[int]string{}, FDB: map[string][]int{}, ARP: map[string]string{}}
	walk := func(oid string, fn func(gosnmp.SnmpPDU)) error {
		pdus, err := g.BulkWalkAll(oid)
		if err != nil {
			return err
		}
		for _, p := range pdus {
			if p.Type == gosnmp.NoSuchObject || p.Type == gosnmp.NoSuchInstance || p.Type == gosnmp.EndOfMibView {
				continue
			}
			fn(p)
		}
		return nil
	}
	// port names: prefer ifName, fall back to ifDescr
	if err := walk(oidIfDescr, func(p gosnmp.SnmpPDU) {
		if t := oidTail(p.Name, oidIfDescr); len(t) == 1 {
			sc.PortName[t[0]] = str(p.Value)
		}
	}); err != nil {
		return nil, fmt.Errorf("ifDescr: %w", err)
	}
	_ = walk(oidIfName, func(p gosnmp.SnmpPDU) {
		if t := oidTail(p.Name, oidIfName); len(t) == 1 && str(p.Value) != "" {
			sc.PortName[t[0]] = str(p.Value)
		}
	})
	bridgeIf := map[int]int{}
	_ = walk(oidDot1dBasePortIf, func(p gosnmp.SnmpPDU) {
		if t := oidTail(p.Name, oidDot1dBasePortIf); len(t) == 1 {
			bridgeIf[t[0]] = int(gosnmp.ToBigInt(p.Value).Int64())
		}
	})
	toIf := func(bp int) int {
		if i, ok := bridgeIf[bp]; ok {
			return i
		}
		return bp // many agents use ifIndex == bridge port
	}
	addFDB := func(mac string, ifx int) {
		if mac == "" || ifx <= 0 {
			return
		}
		for _, x := range sc.FDB[mac] {
			if x == ifx {
				return
			}
		}
		sc.FDB[mac] = append(sc.FDB[mac], ifx)
	}
	// Q-BRIDGE (VLAN-aware) first; fall back to BRIDGE-MIB
	self := map[string]bool{}
	_ = walk(oidDot1qTpFdbStatus, func(p gosnmp.SnmpPDU) {
		if t := oidTail(p.Name, oidDot1qTpFdbStatus); len(t) == 7 && gosnmp.ToBigInt(p.Value).Int64() == fdbStatusSelf {
			self[macFromInts(t[1:])] = true
		}
	})
	_ = walk(oidDot1qTpFdbPort, func(p gosnmp.SnmpPDU) {
		if t := oidTail(p.Name, oidDot1qTpFdbPort); len(t) == 7 {
			if m := macFromInts(t[1:]); !self[m] {
				addFDB(m, toIf(int(gosnmp.ToBigInt(p.Value).Int64())))
			}
		}
	})
	if len(sc.FDB) == 0 {
		_ = walk(oidDot1dTpFdbStatus, func(p gosnmp.SnmpPDU) {
			if t := oidTail(p.Name, oidDot1dTpFdbStatus); len(t) == 6 && gosnmp.ToBigInt(p.Value).Int64() == fdbStatusSelf {
				self[macFromInts(t)] = true
			}
		})
		_ = walk(oidDot1dTpFdbPort, func(p gosnmp.SnmpPDU) {
			if t := oidTail(p.Name, oidDot1dTpFdbPort); len(t) == 6 {
				if m := macFromInts(t); !self[m] {
					addFDB(m, toIf(int(gosnmp.ToBigInt(p.Value).Int64())))
				}
			}
		})
	}
	// LLDP: local port number -> ifIndex via port description/id match (fallback: same number)
	locNames := map[int][]string{}
	for _, col := range []string{oidLldpLocPortID, oidLldpLocPortDesc} {
		col := col
		_ = walk(col, func(p gosnmp.SnmpPDU) {
			if t := oidTail(p.Name, col); len(t) == 1 {
				locNames[t[0]] = append(locNames[t[0]], str(p.Value))
			}
		})
	}
	type remKey struct{ port, idx int }
	rem := map[remKey]*LLDPNeighbor{}
	get := func(k remKey) *LLDPNeighbor {
		n := rem[k]
		if n == nil {
			n = &LLDPNeighbor{}
			rem[k] = n
		}
		return n
	}
	for _, col := range []string{oidLldpRemChassisID, oidLldpRemPortID, oidLldpRemPortDesc, oidLldpRemSysName} {
		col := col
		_ = walk(col, func(p gosnmp.SnmpPDU) {
			t := oidTail(p.Name, col)
			if len(t) != 3 {
				return
			}
			n := get(remKey{t[1], t[2]})
			switch col {
			case oidLldpRemChassisID:
				n.RemChassis = macFromBytes(p.Value)
			case oidLldpRemPortID:
				n.RemPortID = str(p.Value)
			case oidLldpRemPortDesc:
				n.RemPortDesc = str(p.Value)
			case oidLldpRemSysName:
				n.RemSysName = str(p.Value)
			}
		})
	}
	for k, n := range rem {
		n.LocalIf = portIndexByName(sc.PortName, locNames[k.port]...)
		if n.LocalIf == 0 {
			if _, ok := sc.PortName[k.port]; ok {
				n.LocalIf = k.port
			}
		}
		sc.LLDP = append(sc.LLDP, *n)
	}
	_ = walk(oidIPNetToMediaPhys, func(p gosnmp.SnmpPDU) {
		t := oidTail(p.Name, oidIPNetToMediaPhys)
		if len(t) != 5 {
			return
		}
		if m := macFromBytes(p.Value); m != "" && m != "00:00:00:00:00:00" && m != "ff:ff:ff:ff:ff:ff" {
			sc.ARP[fmt.Sprintf("%d.%d.%d.%d", t[1], t[2], t[3], t[4])] = m
		}
	})
	return sc, nil
}

// topologyLoop runs discovery periodically and on demand (admin button).
func (e *Engine) topologyLoop(ctx context.Context) {
	interval := time.Duration(e.cfg.TopologyMinutes) * time.Minute
	first := time.NewTimer(90 * time.Second)
	defer first.Stop()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	manual := make(chan int64, 1)
	go func() {
		for ctx.Err() == nil {
			res, err := e.rdb.BRPop(ctx, 5*time.Second, TopologyQueue).Result()
			if err != nil || len(res) < 2 {
				continue
			}
			id, _ := strconv.ParseInt(res[1], 10, 64)
			select {
			case manual <- id:
			default:
			}
		}
	}()
	run := func(runID int64) {
		if runID == 0 {
			if err := e.db.QueryRow(ctx, `INSERT INTO topology_runs (requested_by) VALUES ('scheduler') RETURNING id`).Scan(&runID); err != nil {
				slog.Error("topology run row", "err", err)
				return
			}
		}
		if err := e.RunTopology(ctx, runID); err != nil {
			slog.Error("topology discovery", "run", runID, "err", err)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
			run(0)
		case <-tick.C:
			run(0)
		case id := <-manual:
			run(id)
		}
	}
}

type topoStats struct {
	Switches, OK, LLDP, FDB, MACs, Moved int
}

// RunTopology scans all SNMP-monitored infrastructure devices and persists the result.
func (e *Engine) RunTopology(ctx context.Context, runID int64) error {
	_, _ = e.db.Exec(ctx, `UPDATE topology_runs SET status='running', started_at=now() WHERE id=$1`, runID)
	st, err := e.discoverTopology(ctx)
	status, msg := "done", (*string)(nil)
	if err != nil {
		status = "failed"
		m := err.Error()
		msg = &m
	}
	_, _ = e.db.Exec(context.Background(), `UPDATE topology_runs SET status=$2, finished_at=now(), switches=$3, switches_ok=$4,
		links_lldp=$5, links_fdb=$6, macs_learned=$7, moved=$8, error=$9 WHERE id=$1`,
		runID, status, st.Switches, st.OK, st.LLDP, st.FDB, st.MACs, st.Moved, msg)
	slog.Info("topology discovery finished", "run", runID, "switches", st.Switches, "ok", st.OK, "lldp", st.LLDP, "fdb", st.FDB, "macs", st.MACs, "moved", st.Moved)
	if ctx.Err() == nil {
		e.noteTopologyResult(ctx, err, st)
	}
	return err
}

func (e *Engine) discoverTopology(ctx context.Context) (topoStats, error) {
	var st topoStats
	// pick up credentials/devices added moments ago (e.g. admin clicks "check now" right after)
	if err := e.refresh(ctx); err != nil {
		return st, err
	}
	type sw struct {
		id   int64
		ip   string
		port int
		cred int64
	}
	rows, err := e.db.Query(ctx, `SELECT id, host(ip), snmp_port, credential_id FROM devices
		WHERE monitor_snmp AND credential_id IS NOT NULL AND ip IS NOT NULL AND approval='approved' AND monitoring_enabled
		  AND type IN ('switch','router','firewall') AND status IN ('online','degraded','unknown')`)
	if err != nil {
		return st, err
	}
	var sws []sw
	for rows.Next() {
		var s sw
		var p int32
		if rows.Scan(&s.id, &s.ip, &p, &s.cred) == nil {
			s.port = int(p)
			sws = append(sws, s)
		}
	}
	rows.Close()
	st.Switches = len(sws)
	if len(sws) == 0 {
		return st, nil
	}

	var mu sync.Mutex
	var scans []SwitchScan
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	for _, s := range sws {
		e.mu.Lock()
		c := e.creds[s.cred]
		e.mu.Unlock()
		if c == nil {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(s sw, c *SNMPCred) {
			defer wg.Done()
			defer func() { <-sem }()
			sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			sc, err := ScanSwitch(sctx, s.id, s.ip, s.port, c, 3*time.Second)
			if err != nil {
				slog.Debug("topology scan failed", "device", s.id, "err", err)
				return
			}
			mu.Lock()
			scans = append(scans, *sc)
			mu.Unlock()
		}(s, c)
	}
	wg.Wait()
	st.OK = len(scans)

	// inventory
	drows, err := e.db.Query(ctx, `SELECT id, type, name, COALESCE(sys_name,''), COALESCE(mac::text,''), COALESCE(host(ip),''), criticality
		FROM devices WHERE approval='approved'`)
	if err != nil {
		return st, err
	}
	var known []KnownDevice
	for drows.Next() {
		var k KnownDevice
		if drows.Scan(&k.ID, &k.Type, &k.Name, &k.SysName, &k.MAC, &k.IP, &k.Criticality) == nil {
			known = append(known, k)
		}
	}
	drows.Close()

	res := InferLinks(scans, known)
	return e.persistTopology(ctx, res, st)
}

func (e *Engine) persistTopology(ctx context.Context, res InferResult, st topoStats) (topoStats, error) {
	for id, mac := range res.LearnedMAC {
		tag, err := e.db.Exec(ctx, `UPDATE devices SET mac=$2::macaddr, mac_source='arp', updated_at=now() WHERE id=$1 AND mac IS NULL`, id, mac)
		if err == nil && tag.RowsAffected() > 0 {
			st.MACs++
		}
	}
	type prevLink struct {
		b    int64
		port *int32
	}
	prev := map[string]prevLink{}
	rows, err := e.db.Query(ctx, `SELECT a_device_id, source, b_device_id, b_port FROM links WHERE source IN ('lldp','fdb')`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var a, b int64
		var src string
		var p *int32
		if rows.Scan(&a, &src, &b, &p) == nil {
			prev[fmt.Sprintf("%d:%s", a, src)] = prevLink{b, p}
		}
	}
	rows.Close()

	batch := &pgx.Batch{}
	var moved []map[string]any
	for _, l := range res.Links {
		var bport *int
		if l.BPort > 0 {
			p := l.BPort
			bport = &p
		}
		var bname *string
		if l.BPortName != "" {
			n := l.BPortName
			bname = &n
		}
		if l.Source == "lldp" {
			st.LLDP++
		} else {
			st.FDB++
		}
		if p, ok := prev[fmt.Sprintf("%d:%s", l.A, l.Source)]; ok {
			changed := p.b != l.B || (p.port == nil) != (bport == nil) || (p.port != nil && bport != nil && int(*p.port) != *bport)
			if changed {
				st.Moved++
				moved = append(moved, map[string]any{"device": l.A, "from_switch": p.b, "from_port": p.port, "to_switch": l.B, "to_port": bport})
			}
		}
		batch.Queue(`INSERT INTO links (a_device_id, a_port, a_port_name, b_device_id, b_port, b_port_name, source, confidence, is_simulated)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,(SELECT is_simulated FROM devices WHERE id=$1))
			ON CONFLICT (a_device_id, source) DO UPDATE SET a_port=EXCLUDED.a_port, a_port_name=EXCLUDED.a_port_name,
				b_device_id=EXCLUDED.b_device_id, b_port=EXCLUDED.b_port, b_port_name=EXCLUDED.b_port_name,
				confidence=EXCLUDED.confidence, last_seen=now(),
				first_seen = CASE WHEN links.b_device_id <> EXCLUDED.b_device_id OR links.b_port IS DISTINCT FROM EXCLUDED.b_port
				                  THEN now() ELSE links.first_seen END`,
			l.A, l.APort, l.APortName, l.B, bport, bname, l.Source, l.Confidence)
	}
	batch.Queue(`DELETE FROM links WHERE source IN ('lldp','fdb') AND last_seen < now() - make_interval(days => $1)`, topologyStaleAfterDay)
	if err := e.db.SendBatch(ctx, batch).Close(); err != nil {
		return st, err
	}
	for _, m := range moved {
		b, _ := json.Marshal(m)
		var src string
		_ = e.db.QueryRow(ctx, `SELECT CASE WHEN is_simulated THEN 'simulated' ELSE 'real' END FROM devices WHERE id=$1`, m["device"]).Scan(&src)
		e.emit(e.eventCh, []any{time.Now(), m["device"], "link_moved", nil, nil, "Qurilma boshqa switch portiga ko'chdi: " + string(b), src})
	}
	e.checkMismatches(ctx)
	return st, nil
}

// checkMismatches opens a low alert when an operator-entered link disagrees with a
// high-confidence discovered one, and resolves it once they agree again.
func (e *Engine) checkMismatches(ctx context.Context) {
	rows, err := e.db.Query(ctx, `
		SELECT m.a_device_id, d.name, d.is_simulated, (m.b_device_id <> x.b_device_id OR m.b_port IS DISTINCT FROM x.b_port) AS differs,
		       sm.name, m.b_port_name, sx.name, x.b_port_name
		FROM links m
		JOIN links x ON x.a_device_id = m.a_device_id AND x.source IN ('lldp','fdb') AND x.confidence='high'
		              AND x.last_seen > now() - interval '1 hour'
		JOIN devices d ON d.id = m.a_device_id
		JOIN devices sm ON sm.id = m.b_device_id
		JOIN devices sx ON sx.id = x.b_device_id
		WHERE m.source='manual' AND m.b_port IS NOT NULL`)
	if err != nil {
		return
	}
	type row struct {
		id           int64
		name         string
		sim, differs bool
		mSw, xSw     string
		mPort, xPort *string
	}
	var list []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.name, &r.sim, &r.differs, &r.mSw, &r.mPort, &r.xSw, &r.xPort) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	ps := func(p *string) string {
		if p == nil {
			return "?"
		}
		return *p
	}
	for _, r := range list {
		key := fmt.Sprintf("link_mismatch:%d", r.id)
		if r.differs {
			id := r.id
			desc := fmt.Sprintf("Qo'lda kiritilgan: %s / %s. SNMP bo'yicha aniqlangan: %s / %s. Kabel ko'chirilgan bo'lishi yoki yozuv eskirgan bo'lishi mumkin.",
				r.mSw, ps(r.mPort), r.xSw, ps(r.xPort))
			_, _, _ = alerts.Open(ctx, e.db, e.rdb, alerts.Alert{DedupKey: key, DeviceID: &id, Type: "link_mismatch", Severity: "low",
				Title: "Ulanish mos kelmaydi: " + r.name, Description: desc, Simulated: r.sim})
		} else {
			_ = alerts.ResolveByKey(ctx, e.db, e.rdb, key, "Avtomatik: aniqlangan ulanish qo'lda kiritilganiga mos keldi")
		}
	}
}
