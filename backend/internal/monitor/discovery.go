package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"infra3d/internal/alerts"
	"infra3d/internal/domain"
	"infra3d/internal/realtime"
)

func (e *Engine) discoveryLoop(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			e.runDiscovery(ctx)
		}
	}
}

func arpTable() map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return out
	}
	for i, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 4 || f[3] == "00:00:00:00:00:00" {
			continue
		}
		out[f[0]] = f[3]
	}
	return out
}

func (e *Engine) runDiscovery(ctx context.Context) {
	var runID, rangeID int64
	err := e.db.QueryRow(ctx, `
		UPDATE discovery_runs SET status='running', started_at=now()
		WHERE id = (SELECT id FROM discovery_runs WHERE status='queued' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, range_id`).Scan(&runID, &rangeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return
	}
	if err != nil {
		slog.Warn("discovery claim", "err", err)
		return
	}
	fail := func(msg string) {
		_, _ = e.db.Exec(ctx, `UPDATE discovery_runs SET status='failed', error=$2, finished_at=now() WHERE id=$1`, runID, msg)
		realtime.Publish(ctx, e.rdb, "discovery", map[string]any{"run_id": runID, "status": "failed"})
	}
	var cidr string
	var credID *int64
	if err := e.db.QueryRow(ctx, `SELECT cidr::text, credential_id FROM discovery_ranges WHERE id=$1`, rangeID).Scan(&cidr, &credID); err != nil {
		fail("diapazon topilmadi")
		return
	}
	prefix, err := domain.ValidDiscoveryCIDR(cidr)
	if err != nil {
		fail(err.Error())
		return
	}
	var cred *SNMPCred
	if credID != nil {
		e.mu.Lock()
		cred = e.creds[*credID]
		e.mu.Unlock()
	}

	hosts := domain.HostsIn(prefix)
	type found struct {
		ip   string
		snmp *SNMPData
	}
	var mu sync.Mutex
	var alive []found
	var scanned atomic.Int64
	sem := make(chan struct{}, 64)
	var wg sync.WaitGroup
	for _, h := range hosts {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			scanned.Add(1)
			r, err := Ping(ctx, ip, 1, 1200*time.Millisecond)
			var sd *SNMPData
			if cred != nil {
				sd, _ = PollSNMP(ctx, ip, 161, cred, 1500*time.Millisecond, false)
			}
			if (err == nil && r.Loss < 100) || sd != nil {
				mu.Lock()
				alive = append(alive, found{ip: ip, snmp: sd})
				mu.Unlock()
			}
		}(h.String())
	}
	wg.Wait()

	arp := arpTable()
	newCount := 0
	for _, f := range alive {
		var macPtr *string
		if m, ok := arp[f.ip]; ok {
			if nm, err := domain.NormalizeMAC(m); err == nil {
				macPtr = &nm
			}
		}
		var existing int64
		err := e.db.QueryRow(ctx, `SELECT id FROM devices WHERE (ip=$1::inet AND snmp_port=161) OR (mac IS NOT NULL AND mac=$2::macaddr) LIMIT 1`, f.ip, macPtr).Scan(&existing)
		if err == nil {
			_, _ = e.db.Exec(ctx, `UPDATE devices SET mac=COALESCE(mac,$2::macaddr) WHERE id=$1`, existing, macPtr)
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		name, typ := f.ip, "other"
		var descr, vendor *string
		snmpOK := false
		if f.snmp != nil {
			snmpOK = true
			if f.snmp.SysName != "" {
				name = f.snmp.SysName
			}
			d := f.snmp.SysDescr
			descr = &d
			typ = domain.Classify(d)
			if w := strings.Fields(d); len(w) > 0 {
				v := w[0]
				vendor = &v
			}
		}
		var id int64
		err = e.db.QueryRow(ctx, `
			INSERT INTO devices (name, type, ip, mac, vendor, sys_descr, approval, monitoring_enabled, monitor_snmp, credential_id, discovered_at, status)
			VALUES ($1,$2,$3::inet,$4::macaddr,$5,$6,'pending',false,$7,$8,now(),'unmonitored') RETURNING id`,
			name, typ, f.ip, macPtr, vendor, descr, snmpOK, credID).Scan(&id)
		if err != nil {
			slog.Warn("discovery insert", "ip", f.ip, "err", err)
			continue
		}
		newCount++
		_, _, _ = alerts.Open(ctx, e.db, e.rdb, alerts.Alert{
			DedupKey: fmt.Sprintf("unauthorized_device:%d", id), DeviceID: &id, Type: "unauthorized_device",
			Severity: "medium", Title: fmt.Sprintf("Tasdiqlanmagan yangi qurilma: %s", f.ip),
			Description: fmt.Sprintf("Discovery %s diapazonida yangi qurilma topdi (%s). Administrator tasdiqlashi kerak.", cidr, name),
		})
	}
	_, _ = e.db.Exec(ctx, `UPDATE discovery_runs SET status='done', finished_at=now(), hosts_scanned=$2, hosts_alive=$3, new_devices=$4 WHERE id=$1`,
		runID, scanned.Load(), len(alive), newCount)
	b, _ := json.Marshal(map[string]any{"run_id": runID, "status": "done", "new": newCount})
	slog.Info("discovery finished", "run", string(b))
	realtime.Publish(ctx, e.rdb, "discovery", map[string]any{"run_id": runID, "status": "done", "new_devices": newCount})
}
