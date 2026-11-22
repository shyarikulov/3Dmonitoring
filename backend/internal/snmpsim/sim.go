// Package snmpsim is a lightweight SNMPv2c agent simulator used ONLY for testing and
// load testing. Each UDP port is one virtual switch. Every device it creates in the
// database is flagged is_simulated=true and all data it produces is labeled "simulated".
package snmpsim

import (
	"context"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
)

const Ports = 24

type Sim struct {
	Community string
	start     time.Time
	oids      []string // sorted template
	parsed    [][]int
	mu        sync.Mutex
	flips     map[int]map[int]bool // device -> port -> forced down
	fac       *factorySim          // factory mode (nil = lab mode)
}

func New(community string) *Sim {
	s := &Sim{Community: community, start: time.Now(), flips: map[int]map[int]bool{}}
	base := []string{
		".1.3.6.1.2.1.1.1.0", ".1.3.6.1.2.1.1.2.0", ".1.3.6.1.2.1.1.3.0", ".1.3.6.1.2.1.1.5.0",
		".1.3.6.1.2.1.2.1.0",
		".1.3.6.1.4.1.2021.4.5.0", ".1.3.6.1.4.1.2021.4.6.0", ".1.3.6.1.4.1.2021.11.11.0",
	}
	for _, col := range []int{1, 2, 5, 7, 8, 14, 20} {
		for p := 1; p <= Ports; p++ {
			base = append(base, fmt.Sprintf(".1.3.6.1.2.1.2.2.1.%d.%d", col, p))
		}
	}
	type pair struct {
		s string
		p []int
	}
	ps := make([]pair, len(base))
	for i, o := range base {
		ps[i] = pair{o, parseOID(o)}
	}
	sort.Slice(ps, func(i, j int) bool { return cmpOID(ps[i].p, ps[j].p) < 0 })
	for _, p := range ps {
		s.oids = append(s.oids, p.s)
		s.parsed = append(s.parsed, p.p)
	}
	return s
}

func parseOID(s string) []int {
	parts := strings.Split(strings.Trim(s, "."), ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

func cmpOID(a, b []int) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return len(a) - len(b)
}

func hash(dev int, salt string) uint32 {
	h := fnv.New32a()
	fmt.Fprintf(h, "%d:%s", dev, salt)
	return h.Sum32()
}

// Dead reports devices that never answer (1%), to exercise timeouts and breakers.
func Dead(dev int) bool { return dev%100 == 99 }

func (s *Sim) portUp(dev, port int) bool {
	s.mu.Lock()
	f := s.flips[dev][port]
	s.mu.Unlock()
	up := (dev+port)%5 != 0
	if f {
		return !up
	}
	return up
}

// Flip toggles random ports over time so occupancy changes are observable.
func (s *Sim) Flip(dev, port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.flips[dev] == nil {
		s.flips[dev] = map[int]bool{}
	}
	s.flips[dev][port] = !s.flips[dev][port]
}

func (s *Sim) value(dev int, oid string) (gosnmp.SnmpPDU, bool) {
	pdu := gosnmp.SnmpPDU{Name: oid}
	elapsed := time.Since(s.start)
	switch oid {
	case ".1.3.6.1.2.1.1.1.0":
		pdu.Type, pdu.Value = gosnmp.OctetString, "Simulated Switch SIM-24 (infra3d snmpsim, NOT a real device)"
		return pdu, true
	case ".1.3.6.1.2.1.1.2.0":
		pdu.Type, pdu.Value = gosnmp.ObjectIdentifier, ".1.3.6.1.4.1.8072.3.2.10"
		return pdu, true
	case ".1.3.6.1.2.1.1.3.0":
		up := uint32((time.Duration(hash(dev, "up")%864000)*time.Second + elapsed) / (10 * time.Millisecond))
		pdu.Type, pdu.Value = gosnmp.TimeTicks, up
		return pdu, true
	case ".1.3.6.1.2.1.1.5.0":
		pdu.Type, pdu.Value = gosnmp.OctetString, fmt.Sprintf("sim-sw-%04d", dev)
		return pdu, true
	case ".1.3.6.1.2.1.2.1.0":
		pdu.Type, pdu.Value = gosnmp.Integer, Ports
		return pdu, true
	case ".1.3.6.1.4.1.2021.4.5.0":
		pdu.Type, pdu.Value = gosnmp.Integer, 1048576
		return pdu, true
	case ".1.3.6.1.4.1.2021.4.6.0":
		used := 30 + int(hash(dev, "mem")%50)
		pdu.Type, pdu.Value = gosnmp.Integer, 1048576*(100-used)/100
		return pdu, true
	case ".1.3.6.1.4.1.2021.11.11.0":
		// CPU wanders slowly; ~2% of devices periodically spike above 90%.
		minute := int(elapsed.Minutes())
		busy := 5 + int(hash(dev, "cpu"+strconv.Itoa(minute/3))%45)
		if dev%50 == 7 && (minute/5)%2 == 1 {
			busy = 95
		}
		pdu.Type, pdu.Value = gosnmp.Integer, 100-busy
		return pdu, true
	}
	if strings.HasPrefix(oid, ".1.3.6.1.2.1.2.2.1.") {
		p := parseOID(oid)
		if len(p) != 11 {
			return pdu, false
		}
		col, port := p[9], p[10]
		if port < 1 || port > Ports {
			return pdu, false
		}
		switch col {
		case 1:
			pdu.Type, pdu.Value = gosnmp.Integer, port
		case 2:
			pdu.Type, pdu.Value = gosnmp.OctetString, fmt.Sprintf("GigabitEthernet0/%d", port)
		case 5:
			pdu.Type, pdu.Value = gosnmp.Gauge32, uint32(1_000_000_000)
		case 7:
			pdu.Type, pdu.Value = gosnmp.Integer, 1
		case 8:
			st := 2
			if s.portUp(dev, port) {
				st = 1
			}
			pdu.Type, pdu.Value = gosnmp.Integer, st
		case 14, 20:
			pdu.Type, pdu.Value = gosnmp.Counter32, uint32(hash(dev, oid)%20)
		default:
			return pdu, false
		}
		return pdu, true
	}
	return pdu, false
}

func (s *Sim) next(oid string) (string, bool) {
	q := parseOID(oid)
	i := sort.Search(len(s.parsed), func(i int) bool { return cmpOID(s.parsed[i], q) > 0 })
	if i >= len(s.oids) {
		return "", false
	}
	return s.oids[i], true
}

func norm(o string) string {
	if !strings.HasPrefix(o, ".") {
		return "." + o
	}
	return o
}

// lookup/step dispatch to the lab template or to the per-device factory model.
func (s *Sim) lookup(dev int, oid string) (gosnmp.SnmpPDU, bool) {
	if s.fac != nil {
		return s.fac.get(dev, oid)
	}
	return s.value(dev, oid)
}

func (s *Sim) step(dev int, oid string) (gosnmp.SnmpPDU, bool) {
	if s.fac != nil {
		return s.fac.next(dev, oid)
	}
	n, ok := s.next(oid)
	if !ok {
		return gosnmp.SnmpPDU{}, false
	}
	v, _ := s.value(dev, n)
	return v, true
}

// NewFactory creates a simulator answering for the factory lab layout.
func NewFactory(community string, f *Factory) *Sim {
	s := New(community)
	s.fac = newFactorySim(f)
	return s
}

// Handle answers one decoded request for a device. Returns nil to drop.
func (s *Sim) Handle(dev int, req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
	if req.Community != s.Community || req.Version != gosnmp.Version2c {
		return nil
	}
	resp := &gosnmp.SnmpPacket{
		Version:   gosnmp.Version2c,
		Community: req.Community,
		PDUType:   gosnmp.GetResponse,
		RequestID: req.RequestID,
	}
	switch req.PDUType {
	case gosnmp.GetRequest:
		for _, v := range req.Variables {
			name := norm(v.Name)
			if val, ok := s.lookup(dev, name); ok {
				resp.Variables = append(resp.Variables, val)
			} else {
				resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: name, Type: gosnmp.NoSuchObject})
			}
		}
	case gosnmp.GetNextRequest:
		for _, v := range req.Variables {
			val, ok := s.step(dev, norm(v.Name))
			if !ok {
				resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: norm(v.Name), Type: gosnmp.EndOfMibView})
				continue
			}
			resp.Variables = append(resp.Variables, val)
		}
	case gosnmp.GetBulkRequest:
		reps := int(req.MaxRepetitions)
		if reps <= 0 {
			reps = int(req.ErrorIndex)
		}
		if reps <= 0 || reps > 50 {
			reps = 25
		}
		for _, v := range req.Variables {
			cur := norm(v.Name)
			for r := 0; r < reps; r++ {
				val, ok := s.step(dev, cur)
				if !ok {
					resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: cur, Type: gosnmp.EndOfMibView})
					break
				}
				resp.Variables = append(resp.Variables, val)
				cur = val.Name
			}
		}
	default:
		return nil
	}
	return resp
}

// Serve listens on basePort..basePort+count-1; port basePort+i is device i+1.
func (s *Sim) Serve(ctx context.Context, host string, basePort, count int) error {
	if s.fac != nil {
		count = len(s.fac.f.Devices)
	}
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		dev := i + 1
		addr := net.JoinHostPort(host, strconv.Itoa(basePort+i))
		pc, err := net.ListenPacket("udp", addr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", addr, err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ctx.Done()
			pc.Close()
		}()
		go s.loop(pc, dev)
	}
	mode := "lab"
	if s.fac != nil {
		mode = "factory"
		go s.fac.chaos(ctx.Done())
	} else {
		go s.flipper(ctx, count)
	}
	slog.Info("snmpsim ready", "mode", mode, "devices", count, "ports", fmt.Sprintf("%d-%d", basePort, basePort+count-1))
	wg.Wait()
	return nil
}

func (s *Sim) loop(pc net.PacketConn, dev int) {
	buf := make([]byte, 4096)
	g := &gosnmp.GoSNMP{}
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if s.fac != nil {
			if !s.fac.reachable(dev) {
				continue
			}
		} else if Dead(dev) {
			continue
		}
		req, err := g.SnmpDecodePacket(buf[:n])
		if err != nil {
			continue
		}
		resp := s.Handle(dev, req)
		if resp == nil {
			continue
		}
		out, err := resp.MarshalMsg()
		if err != nil {
			continue
		}
		_, _ = pc.WriteTo(out, from)
	}
}

func (s *Sim) flipper(ctx context.Context, count int) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	i := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for k := 0; k < count/100+1; k++ {
				i++
				s.Flip(int(hash(i, "fd")%uint32(count))+1, int(hash(i, "fp")%Ports)+1)
			}
		}
	}
}
