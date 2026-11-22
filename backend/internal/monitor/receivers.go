package monitor

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"

	"infra3d/internal/alerts"
	"infra3d/internal/realtime"
)

// ipLimiter is a token bucket per source IP so one noisy device can't flood the system.
type ipLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64
	burst   float64
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newIPLimiter(rate, burst float64) *ipLimiter {
	return &ipLimiter{buckets: map[string]*bucket{}, rate: rate, burst: burst}
}

func (l *ipLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) > 100000 {
			l.buckets = map[string]*bucket{}
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[ip] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func ParseSyslog(b []byte) (int, string) {
	s := strings.TrimSpace(string(b))
	sev := 6
	if strings.HasPrefix(s, "<") {
		if i := strings.IndexByte(s, '>'); i > 1 && i <= 4 {
			if pri, err := strconv.Atoi(s[1:i]); err == nil && pri >= 0 && pri <= 191 {
				sev = pri % 8
				s = s[i+1:]
			}
		}
	}
	if len(s) > 2048 {
		s = s[:2048]
	}
	return sev, strings.ToValidUTF8(s, "?")
}

func (e *Engine) RunSyslog(ctx context.Context, addr string) error {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); pc.Close() }()
	lim := newIPLimiter(200, 400)
	buf := make([]byte, 8192)
	slog.Info("syslog receiver listening", "addr", addr)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			continue
		}
		ip := from.(*net.UDPAddr).IP.String()
		if !lim.allow(ip) {
			e.rateLimited.Add(1)
			continue
		}
		e.syslogs.Add(1)
		sev, msg := ParseSyslog(buf[:n])
		ref, known := e.lookupIP(ip)
		var dev any
		src := "real"
		if known {
			dev = ref.id
			if ref.simulated {
				src = "simulated"
			}
		}
		e.emit(e.eventCh, []any{time.Now(), dev, "syslog", sev, ip, msg, src})
		if known && sev <= 2 {
			h := sha1.Sum([]byte(msg[:min(len(msg), 80)]))
			id := ref.id
			_, _, _ = alerts.Open(ctx, e.db, e.rdb, alerts.Alert{
				DedupKey: fmt.Sprintf("syslog:%d:%s", id, hex.EncodeToString(h[:6])), DeviceID: &id,
				Type: "syslog_critical", Severity: "high", Title: "Kritik syslog xabari",
				Description: msg, Simulated: ref.simulated,
			})
		}
	}
}

const (
	oidTrapOID  = ".1.3.6.1.6.3.1.1.4.1.0"
	oidLinkDown = ".1.3.6.1.6.3.1.1.5.3"
	oidLinkUp   = ".1.3.6.1.6.3.1.1.5.4"
	oidIfIndex  = ".1.3.6.1.2.1.2.2.1.1."
)

func (e *Engine) RunTraps(ctx context.Context, addr string) error {
	community := os.Getenv("TRAP_COMMUNITY")
	lim := newIPLimiter(200, 400)
	tl := gosnmp.NewTrapListener()
	tl.Params = gosnmp.Default
	tl.OnNewTrap = func(p *gosnmp.SnmpPacket, from *net.UDPAddr) {
		ip := from.IP.String()
		if !lim.allow(ip) {
			e.rateLimited.Add(1)
			return
		}
		if community != "" && p.Version != gosnmp.Version3 && p.Community != community {
			return
		}
		e.traps.Add(1)
		trapOID := ""
		ifIndex := -1
		var parts []string
		for _, v := range p.Variables {
			if v.Name == oidTrapOID {
				trapOID = str(v.Value)
			}
			if strings.HasPrefix(v.Name, oidIfIndex) {
				ifIndex = int(gosnmp.ToBigInt(v.Value).Int64())
			}
			if len(parts) < 20 {
				parts = append(parts, fmt.Sprintf("%s=%s", v.Name, str(v.Value)))
			}
		}
		if p.Version == gosnmp.Version1 {
			switch p.GenericTrap {
			case 2:
				trapOID = oidLinkDown
			case 3:
				trapOID = oidLinkUp
			}
		}
		msg := strings.Join(parts, "; ")
		if trapOID != "" {
			msg = "trap " + trapOID + ": " + msg
		}
		if len(msg) > 2048 {
			msg = msg[:2048]
		}
		ref, known := e.lookupIP(ip)
		var dev any
		src := "real"
		if known {
			dev = ref.id
			if ref.simulated {
				src = "simulated"
			}
		}
		sev := 5
		if trapOID == oidLinkDown {
			sev = 3
		}
		e.emit(e.eventCh, []any{time.Now(), dev, "trap", sev, ip, msg, src})
		if !known || ifIndex < 0 || (trapOID != oidLinkDown && trapOID != oidLinkUp) {
			return
		}
		oper := "up"
		if trapOID == oidLinkDown {
			oper = "down"
		}
		_, _ = e.db.Exec(ctx, `UPDATE interfaces SET oper_status=$3, updated_at=now() WHERE device_id=$1 AND if_index=$2`, ref.id, ifIndex, oper)
		realtime.Publish(ctx, e.rdb, "port_status", []map[string]any{{"device_id": ref.id, "if_index": ifIndex, "oper": oper}})
		key := fmt.Sprintf("interface_down:%d:%d", ref.id, ifIndex)
		if oper == "down" {
			id := ref.id
			_, _, _ = alerts.Open(ctx, e.db, e.rdb, alerts.Alert{DedupKey: key, DeviceID: &id, Type: "interface_down",
				Severity: "medium", Title: fmt.Sprintf("Interfeys o'chdi (ifIndex %d)", ifIndex),
				Description: "SNMP linkDown trap qabul qilindi", Simulated: ref.simulated})
		} else {
			_ = alerts.ResolveByKey(ctx, e.db, e.rdb, key, "Avtomatik: linkUp trap qabul qilindi")
		}
	}
	go func() { <-ctx.Done(); tl.Close() }()
	slog.Info("snmp trap receiver listening", "addr", addr)
	return tl.Listen(addr)
}
