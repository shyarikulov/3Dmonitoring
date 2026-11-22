package monitor

import (
	"sort"
	"strings"
)

// SwitchScan is everything read (read-only SNMP) from one switch during topology discovery.
type SwitchScan struct {
	DeviceID int64
	PortName map[int]string   // ifIndex -> ifName/ifDescr
	FDB      map[string][]int // MAC (lowercase aa:bb:..) -> ifIndex list
	LLDP     []LLDPNeighbor
	ARP      map[string]string // IP -> MAC
}

type LLDPNeighbor struct {
	LocalIf     int // resolved ifIndex (0 = unknown)
	RemSysName  string
	RemPortID   string
	RemPortDesc string
	RemChassis  string // MAC if chassis subtype is macAddress
}

// KnownDevice is an inventory record used to resolve MACs and LLDP names.
type KnownDevice struct {
	ID          int64
	Type        string
	Name        string
	SysName     string
	MAC         string
	IP          string
	Criticality string
}

type InferredLink struct {
	A          int64
	APort      *int
	APortName  *string
	B          int64
	BPort      int
	BPortName  string
	Source     string // lldp | fdb
	Confidence string // high | medium | low
}

type InferResult struct {
	Links      []InferredLink
	LearnedMAC map[int64]string // device id -> MAC learned from ARP (only for devices without a MAC)
	TrunkPorts map[int64]map[int]bool
	Ambiguous  int // MACs seen on several equally-specific edge ports (not linked)
}

// MaxEdgeMACs: an access port with more MACs than this is probably an uplink to an unmanaged
// switch; links through it are kept only with low confidence.
const MaxEdgeMACs = 4

func infraType(t string) bool { return t == "switch" || t == "router" || t == "firewall" }

func normName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(s, '.'); i > 0 {
		s = s[:i] // strip DNS domain
	}
	return s
}

// InferLinks derives physical attachments from LLDP and MAC tables. It never guesses:
// an attachment is produced only when a MAC or LLDP identity matches an inventory record.
func InferLinks(scans []SwitchScan, devices []KnownDevice) InferResult {
	res := InferResult{LearnedMAC: map[int64]string{}, TrunkPorts: map[int64]map[int]bool{}}
	byID := map[int64]*KnownDevice{}
	byMAC := map[string]*KnownDevice{}
	byName := map[string]*KnownDevice{}
	ipCount := map[string]int{}
	for i := range devices {
		d := &devices[i]
		byID[d.ID] = d
		if d.IP != "" {
			ipCount[d.IP]++
		}
	}
	// 1) ARP: IP -> MAC for inventory devices that have no MAC yet (unique IP only)
	arp := map[string]string{}
	conflict := map[string]bool{}
	for _, sc := range scans {
		for ip, mac := range sc.ARP {
			if old, ok := arp[ip]; ok && old != mac {
				conflict[ip] = true
			}
			arp[ip] = mac
		}
	}
	for i := range devices {
		d := &devices[i]
		if d.MAC == "" && d.IP != "" && ipCount[d.IP] == 1 && !conflict[d.IP] {
			if m, ok := arp[d.IP]; ok {
				d.MAC = m
				res.LearnedMAC[d.ID] = m
			}
		}
	}
	for i := range devices {
		d := &devices[i]
		if d.MAC != "" {
			byMAC[strings.ToLower(d.MAC)] = d
		}
		for _, n := range []string{d.SysName, d.Name} {
			if k := normName(n); k != "" {
				if _, dup := byName[k]; !dup {
					byName[k] = d
				}
			}
		}
	}
	scanned := map[int64]*SwitchScan{}
	for i := range scans {
		scanned[scans[i].DeviceID] = &scans[i]
	}
	trunk := func(sw int64, port int) {
		if res.TrunkPorts[sw] == nil {
			res.TrunkPorts[sw] = map[int]bool{}
		}
		res.TrunkPorts[sw][port] = true
	}

	// 2) LLDP adjacency
	graph := map[int64][]adj{}
	hasUplink := map[int64]bool{}
	resolve := func(n LLDPNeighbor) *KnownDevice {
		if d := byName[normName(n.RemSysName)]; d != nil {
			return d
		}
		if n.RemChassis != "" {
			return byMAC[strings.ToLower(n.RemChassis)]
		}
		return nil
	}
	for _, sc := range scans {
		for _, n := range sc.LLDP {
			if n.LocalIf <= 0 {
				continue
			}
			peer := resolve(n)
			if peer == nil || peer.ID == sc.DeviceID {
				continue
			}
			localName := sc.PortName[n.LocalIf]
			if infraType(peer.Type) {
				trunk(sc.DeviceID, n.LocalIf)
				remPort := 0
				if ps := scanned[peer.ID]; ps != nil {
					remPort = portIndexByName(ps.PortName, n.RemPortID, n.RemPortDesc)
				}
				graph[sc.DeviceID] = append(graph[sc.DeviceID], adj{peer.ID, n.LocalIf, remPort, localName, firstNonEmpty(n.RemPortDesc, n.RemPortID)})
				continue
			}
			// end device announcing itself via LLDP (APs, phones, many cameras): downstream for sure
			res.Links = append(res.Links, InferredLink{A: peer.ID, B: sc.DeviceID, BPort: n.LocalIf, BPortName: localName, Source: "lldp", Confidence: "high"})
			hasUplink[peer.ID] = true
		}
	}
	// orient switch-to-switch adjacencies as a tree rooted at the most central infrastructure device
	if len(graph) > 0 {
		root := pickRoot(graph, byID)
		seen := map[int64]bool{root: true}
		queue := []int64{root}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			nb := graph[cur]
			// also edges where only the peer reported the adjacency
			for id, edges := range graph {
				for _, e := range edges {
					if e.peer == cur {
						nb = append(nb, adj{peer: id, localPort: e.remPort, remPort: e.localPort, localName: e.remName, remName: e.localName})
					}
				}
			}
			sort.Slice(nb, func(i, j int) bool { return nb[i].peer < nb[j].peer })
			for _, e := range nb {
				if seen[e.peer] {
					continue
				}
				seen[e.peer] = true
				queue = append(queue, e.peer)
				l := InferredLink{A: e.peer, B: cur, BPort: e.localPort, BPortName: e.localName, Source: "lldp", Confidence: "high"}
				if e.remPort > 0 {
					p := e.remPort
					l.APort = &p
				}
				if e.remName != "" {
					n := e.remName
					l.APortName = &n
				}
				res.Links = append(res.Links, l) // BPort 0 = upstream port unknown (only the child reported it)
				hasUplink[e.peer] = true
				if e.remPort > 0 {
					trunk(e.peer, e.remPort)
				}
				if e.localPort > 0 {
					trunk(cur, e.localPort)
				}
			}
		}
		hasUplink[root] = true // the root has no upstream by definition
	}

	// 3) FDB: MAC -> edge port. Choose the most specific (fewest MACs) non-trunk port.
	macsOnPort := map[int64]map[int]int{}
	for _, sc := range scans {
		m := map[int]int{}
		for _, ports := range sc.FDB {
			for _, p := range ports {
				m[p]++
			}
		}
		macsOnPort[sc.DeviceID] = m
	}
	type cand struct {
		sw    int64
		port  int
		count int
	}
	macs := make([]string, 0, len(byMAC))
	for m := range byMAC {
		macs = append(macs, m)
	}
	sort.Strings(macs)
	for _, mac := range macs {
		d := byMAC[mac]
		if hasUplink[d.ID] {
			continue
		}
		var cs []cand
		for _, sc := range scans {
			if sc.DeviceID == d.ID {
				continue
			}
			for _, p := range sc.FDB[mac] {
				if res.TrunkPorts[sc.DeviceID][p] {
					continue
				}
				cs = append(cs, cand{sc.DeviceID, p, macsOnPort[sc.DeviceID][p]})
			}
		}
		if len(cs) == 0 {
			continue
		}
		sort.Slice(cs, func(i, j int) bool {
			if cs[i].count != cs[j].count {
				return cs[i].count < cs[j].count
			}
			return cs[i].sw < cs[j].sw
		})
		if len(cs) > 1 && cs[0].count == cs[1].count && cs[0].sw != cs[1].sw {
			res.Ambiguous++
			continue
		}
		c := cs[0]
		conf := "high"
		switch {
		case c.count > MaxEdgeMACs:
			conf = "low"
		case c.count > 1:
			conf = "medium"
		}
		res.Links = append(res.Links, InferredLink{A: d.ID, B: c.sw, BPort: c.port, BPortName: scanned[c.sw].PortName[c.port], Source: "fdb", Confidence: conf})
	}
	return res
}

func pickRoot(graph map[int64][]adj, byID map[int64]*KnownDevice) int64 {
	rank := map[string]int{"critical": 3, "high": 2, "normal": 1, "low": 0}
	deg := map[int64]int{}
	for id, es := range graph {
		deg[id] += len(es)
		for _, e := range es {
			deg[e.peer]++
		}
	}
	ids := make([]int64, 0, len(deg))
	for id := range deg {
		ids = append(ids, id)
	}
	score := func(id int64) (int, int, int) {
		d := byID[id]
		r, t := 0, 0
		if d != nil {
			r = rank[d.Criticality]
			if d.Type == "router" || d.Type == "firewall" {
				t = 1
			}
		}
		return t, r, deg[id]
	}
	sort.Slice(ids, func(i, j int) bool {
		a1, a2, a3 := score(ids[i])
		b1, b2, b3 := score(ids[j])
		if a1 != b1 {
			return a1 > b1
		}
		if a2 != b2 {
			return a2 > b2
		}
		if a3 != b3 {
			return a3 > b3
		}
		return ids[i] < ids[j]
	})
	return ids[0]
}

// adj is one LLDP switch-to-switch adjacency as seen from one side.
type adj struct {
	peer               int64
	localPort, remPort int
	localName, remName string
}

func portIndexByName(names map[int]string, candidates ...string) int {
	for _, c := range candidates {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" {
			continue
		}
		for idx, n := range names {
			if strings.ToLower(n) == c {
				return idx
			}
		}
	}
	return 0
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}
