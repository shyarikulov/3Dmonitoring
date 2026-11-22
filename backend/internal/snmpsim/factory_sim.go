package snmpsim

import (
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
)

// factorySim answers per-device MIB views of the simulated factory: switches expose
// ifTable/ifName, BRIDGE/Q-BRIDGE FDB and LLDP; end devices only the system group.
// A device answers only if its whole path to the core works (realistic failure chains).
type factorySim struct {
	f     *Factory
	start time.Time

	mu       sync.Mutex
	portDown map[[2]int]time.Time // (switch, ifIndex) -> until (cable/PoE failure)
	hung     map[int]time.Time    // device -> until (no answer, link stays up)
	swDown   map[int]time.Time    // switch -> until (power loss)

	childAt map[[2]int]int // (switch, port) -> device
	subtree map[int][]int  // device -> all devices below (incl. itself)
	models  map[int]*model
}

type entry struct {
	oid string
	p   []int
	val func() gosnmp.SnmpPDU
}

type model struct{ entries []entry }

func newFactorySim(f *Factory) *factorySim {
	fs := &factorySim{f: f, start: time.Now(), portDown: map[[2]int]time.Time{}, hung: map[int]time.Time{}, swDown: map[int]time.Time{},
		childAt: map[[2]int]int{}, subtree: map[int][]int{}, models: map[int]*model{}}
	kids := map[int][]int{}
	for _, d := range f.Devices {
		if d.Parent > 0 {
			fs.childAt[[2]int{d.Parent, d.ParentPort}] = d.Index
			kids[d.Parent] = append(kids[d.Parent], d.Index)
		}
	}
	var walk func(int) []int
	walk = func(i int) []int {
		if s, ok := fs.subtree[i]; ok {
			return s
		}
		out := []int{i}
		for _, k := range kids[i] {
			out = append(out, walk(k)...)
		}
		fs.subtree[i] = out
		return out
	}
	for _, d := range f.Devices {
		walk(d.Index)
	}
	for _, d := range f.Devices {
		fs.models[d.Index] = fs.build(d)
	}
	return fs
}

func pdu(name string, t gosnmp.Asn1BER, v any) gosnmp.SnmpPDU {
	return gosnmp.SnmpPDU{Name: name, Type: t, Value: v}
}

func macBytes(m string) []byte {
	hw, _ := net.ParseMAC(m)
	return hw
}

func (fs *factorySim) build(d SimDevice) *model {
	m := &model{}
	add := func(oid string, fn func() gosnmp.SnmpPDU) {
		m.entries = append(m.entries, entry{oid: oid, p: parseOID(oid), val: fn})
	}
	static := func(oid string, t gosnmp.Asn1BER, v any) { add(oid, func() gosnmp.SnmpPDU { return pdu(oid, t, v) }) }
	descr := map[string]string{
		"switch":       fmt.Sprintf("Simulated Switch SIM-%d (infra3d snmpsim, NOT a real device)", d.Ports),
		"ip_camera":    "Simulated IP camera (infra3d snmpsim, NOT a real device)",
		"desktop":      "Simulated workstation (infra3d snmpsim, NOT a real device)",
		"printer":      "Simulated printer (infra3d snmpsim, NOT a real device)",
		"access_point": "Simulated wireless access point (infra3d snmpsim, NOT a real device)",
	}[d.Type]
	idx := d.Index
	static(".1.3.6.1.2.1.1.1.0", gosnmp.OctetString, descr)
	static(".1.3.6.1.2.1.1.2.0", gosnmp.ObjectIdentifier, ".1.3.6.1.4.1.8072.3.2.10")
	add(".1.3.6.1.2.1.1.3.0", func() gosnmp.SnmpPDU {
		up := uint32((time.Duration(hash(idx, "up")%864000)*time.Second + time.Since(fs.start)) / (10 * time.Millisecond))
		return pdu(".1.3.6.1.2.1.1.3.0", gosnmp.TimeTicks, up)
	})
	static(".1.3.6.1.2.1.1.5.0", gosnmp.OctetString, d.Name)
	ports := d.Ports
	if d.Type != "switch" {
		ports = 0
	}
	static(".1.3.6.1.2.1.2.1.0", gosnmp.Integer, max(ports, 1))
	if d.Type == "switch" || d.Type == "desktop" {
		static(".1.3.6.1.4.1.2021.4.5.0", gosnmp.Integer, 1048576)
		add(".1.3.6.1.4.1.2021.4.6.0", func() gosnmp.SnmpPDU {
			used := 30 + int(hash(idx, "mem")%45)
			return pdu(".1.3.6.1.4.1.2021.4.6.0", gosnmp.Integer, 1048576*(100-used)/100)
		})
		add(".1.3.6.1.4.1.2021.11.11.0", func() gosnmp.SnmpPDU {
			minute := int(time.Since(fs.start).Minutes())
			busy := 5 + int(hash(idx, "cpu"+strconv.Itoa(minute/3))%40)
			if idx%97 == 13 && (minute/7)%2 == 1 {
				busy = 96
			}
			return pdu(".1.3.6.1.4.1.2021.11.11.0", gosnmp.Integer, 100-busy)
		})
	}
	if ports == 0 {
		sortModel(m)
		return m
	}
	ifName := func(p int) string { return fmt.Sprintf("Gi1/0/%d", p) }
	for p := 1; p <= ports; p++ {
		p := p
		static(fmt.Sprintf(".1.3.6.1.2.1.2.2.1.1.%d", p), gosnmp.Integer, p)
		static(fmt.Sprintf(".1.3.6.1.2.1.2.2.1.2.%d", p), gosnmp.OctetString, ifName(p))
		static(fmt.Sprintf(".1.3.6.1.2.1.2.2.1.5.%d", p), gosnmp.Gauge32, uint32(1_000_000_000))
		static(fmt.Sprintf(".1.3.6.1.2.1.2.2.1.7.%d", p), gosnmp.Integer, 1)
		oper := fmt.Sprintf(".1.3.6.1.2.1.2.2.1.8.%d", p)
		add(oper, func() gosnmp.SnmpPDU {
			st := 2
			if fs.linkUp(idx, p) {
				st = 1
			}
			return pdu(oper, gosnmp.Integer, st)
		})
		for _, col := range []int{14, 20} {
			o := fmt.Sprintf(".1.3.6.1.2.1.2.2.1.%d.%d", col, p)
			static(o, gosnmp.Counter32, uint32(hash(idx, o)%15))
		}
		static(fmt.Sprintf(".1.3.6.1.2.1.31.1.1.1.1.%d", p), gosnmp.OctetString, ifName(p))
		static(fmt.Sprintf(".1.3.6.1.2.1.17.1.4.1.2.%d", p), gosnmp.Integer, p)
		static(fmt.Sprintf(".1.0.8802.1.1.2.1.3.7.1.3.%d", p), gosnmp.OctetString, ifName(p))
		static(fmt.Sprintf(".1.0.8802.1.1.2.1.3.7.1.4.%d", p), gosnmp.OctetString, ifName(p))
	}
	// FDB: downstream MACs per port; uplink sees upstream switches + a sample of other traffic
	fdb := map[string]int{}
	for p := 1; p <= ports; p++ {
		if c, ok := fs.childAt[[2]int{idx, p}]; ok {
			for _, x := range fs.subtree[c] {
				fdb[fs.f.Dev(x).MAC] = p
			}
		}
	}
	if d.Parent > 0 {
		mine := map[int]bool{}
		for _, x := range fs.subtree[idx] {
			mine[x] = true
		}
		for up := d.Parent; up > 0; up = fs.f.Dev(up).Parent {
			fdb[fs.f.Dev(up).MAC] = d.UplinkPort
		}
		n := 0
		for _, o := range fs.f.Devices {
			if !mine[o.Index] && o.Index%37 == idx%37 && n < 40 {
				fdb[o.MAC] = d.UplinkPort
				n++
			}
		}
	}
	for mac, p := range fdb {
		hw := macBytes(mac)
		suffix := fmt.Sprintf("1.%d.%d.%d.%d.%d.%d", hw[0], hw[1], hw[2], hw[3], hw[4], hw[5])
		static(".1.3.6.1.2.1.17.7.1.2.2.1.2."+suffix, gosnmp.Integer, p)
		static(".1.3.6.1.2.1.17.7.1.2.2.1.3."+suffix, gosnmp.Integer, 3) // learned
	}
	// LLDP neighbours: parent switch on the uplink, child switches and APs on their ports
	type nb struct {
		local int
		dev   *SimDevice
		port  int
	}
	var nbs []nb
	if d.Parent > 0 {
		nbs = append(nbs, nb{d.UplinkPort, fs.f.Dev(d.Parent), d.ParentPort})
	}
	for p := 1; p <= ports; p++ {
		if c, ok := fs.childAt[[2]int{idx, p}]; ok {
			cd := fs.f.Dev(c)
			if cd.Type == "switch" {
				nbs = append(nbs, nb{p, cd, cd.UplinkPort})
			} else if cd.Type == "access_point" {
				nbs = append(nbs, nb{p, cd, 0})
			}
		}
	}
	for _, n := range nbs {
		k := fmt.Sprintf("0.%d.1", n.local)
		rp := "eth0"
		if n.port > 0 {
			rp = ifName(n.port)
		}
		static(".1.0.8802.1.1.2.1.4.1.1.5."+k, gosnmp.OctetString, macBytes(n.dev.MAC))
		static(".1.0.8802.1.1.2.1.4.1.1.7."+k, gosnmp.OctetString, rp)
		static(".1.0.8802.1.1.2.1.4.1.1.8."+k, gosnmp.OctetString, rp)
		static(".1.0.8802.1.1.2.1.4.1.1.9."+k, gosnmp.OctetString, n.dev.Name)
	}
	sortModel(m)
	return m
}

func sortModel(m *model) {
	sort.Slice(m.entries, func(i, j int) bool { return cmpOID(m.entries[i].p, m.entries[j].p) < 0 })
}

// ---------- failure model ----------

func (fs *factorySim) active(m map[int]time.Time, k int, now time.Time) bool {
	t, ok := m[k]
	return ok && now.Before(t)
}

// linkUp: oper status of a switch port.
func (fs *factorySim) linkUp(sw, port int) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.linkUpLocked(sw, port, time.Now())
}

func (fs *factorySim) linkUpLocked(sw, port int, now time.Time) bool {
	d := fs.f.Dev(sw)
	if d.Parent > 0 && port == d.UplinkPort {
		t, ok := fs.portDown[[2]int{d.Parent, d.ParentPort}]
		return !(ok && now.Before(t)) && !fs.active(fs.swDown, d.Parent, now)
	}
	c, ok := fs.childAt[[2]int{sw, port}]
	if !ok {
		return false
	}
	if t, ok := fs.portDown[[2]int{sw, port}]; ok && now.Before(t) {
		return false
	}
	return !fs.active(fs.swDown, c, now)
}

// reachable: the device and every hop up to the core work.
func (fs *factorySim) reachable(idx int) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	now := time.Now()
	for cur := idx; cur > 0; {
		d := fs.f.Dev(cur)
		if fs.active(fs.swDown, cur, now) || fs.active(fs.hung, cur, now) {
			return false
		}
		if d.Parent == 0 {
			return true
		}
		if !fs.linkUpLocked(d.Parent, d.ParentPort, now) {
			return false
		}
		cur = d.Parent
	}
	return true
}

// chaos injects realistic faults: cable/PoE failures, hung devices, an access switch outage.
func (fs *factorySim) chaos(stop <-chan struct{}) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	var access, ends []int
	for _, d := range fs.f.Devices {
		if d.Type == "switch" && d.Ports == 24 {
			access = append(access, d.Index)
		} else if d.Type != "switch" {
			ends = append(ends, d.Index)
		}
	}
	lastSw := time.Now()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		now := time.Now()
		fs.mu.Lock()
		count := func(m map[int]time.Time) int {
			n := 0
			for k, v := range m {
				if now.After(v) {
					delete(m, k)
				} else {
					n++
				}
			}
			return n
		}
		pd := 0
		for k, v := range fs.portDown {
			if now.After(v) {
				delete(fs.portDown, k)
			} else {
				pd++
			}
		}
		hung, swd := count(fs.hung), count(fs.swDown)
		if pd < 10 && rand.IntN(100) < 60 {
			d := fs.f.Dev(ends[rand.IntN(len(ends))])
			fs.portDown[[2]int{d.Parent, d.ParentPort}] = now.Add(time.Duration(120+rand.IntN(360)) * time.Second)
			slog.Info("snmpsim fault: port down", "device", d.Name, "switch", fs.f.Dev(d.Parent).Name, "port", d.ParentPort)
		}
		if hung < 5 && rand.IntN(100) < 25 {
			d := fs.f.Dev(ends[rand.IntN(len(ends))])
			fs.hung[d.Index] = now.Add(time.Duration(180+rand.IntN(180)) * time.Second)
			slog.Info("snmpsim fault: device hung", "device", d.Name)
		}
		if swd == 0 && now.Sub(lastSw) > 7*time.Minute {
			d := fs.f.Dev(access[rand.IntN(len(access))])
			fs.swDown[d.Index] = now.Add(3 * time.Minute)
			lastSw = now
			slog.Info("snmpsim fault: switch power loss", "switch", d.Name, "devices", len(fs.subtree[d.Index])-1)
		}
		fs.mu.Unlock()
	}
}

// ---------- SNMP lookups ----------

func (fs *factorySim) get(idx int, oid string) (gosnmp.SnmpPDU, bool) {
	m := fs.models[idx]
	if m == nil {
		return gosnmp.SnmpPDU{}, false
	}
	q := parseOID(oid)
	i := sort.Search(len(m.entries), func(i int) bool { return cmpOID(m.entries[i].p, q) >= 0 })
	if i < len(m.entries) && cmpOID(m.entries[i].p, q) == 0 {
		return m.entries[i].val(), true
	}
	return gosnmp.SnmpPDU{}, false
}

func (fs *factorySim) next(idx int, oid string) (gosnmp.SnmpPDU, bool) {
	m := fs.models[idx]
	if m == nil {
		return gosnmp.SnmpPDU{}, false
	}
	q := parseOID(oid)
	i := sort.Search(len(m.entries), func(i int) bool { return cmpOID(m.entries[i].p, q) > 0 })
	if i >= len(m.entries) {
		return gosnmp.SnmpPDU{}, false
	}
	return m.entries[i].val(), true
}
