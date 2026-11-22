package monitor

import (
	"context"
	"sync"
	"testing"
	"time"

	"infra3d/internal/snmpsim"
)

// End-to-end over UDP: the factory simulator answers LLDP/FDB/ifTable, ScanSwitch reads it,
// InferLinks must reproduce the true cabling of the layout.
func TestTopologyDiscoveryAgainstFactorySim(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	f := snmpsim.BuildFactory()
	const base = 41000
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sim := snmpsim.NewFactory("topo-test", f)
	go func() { _ = sim.Serve(ctx, "127.0.0.1", base, 0) }()
	time.Sleep(300 * time.Millisecond)

	cred := &SNMPCred{Version: "v2c", Community: "topo-test"}
	var mu sync.Mutex
	var scans []SwitchScan
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	start := time.Now()
	for _, d := range f.Devices {
		if d.Type != "switch" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(d snmpsim.SimDevice) {
			defer wg.Done()
			defer func() { <-sem }()
			sc, err := ScanSwitch(ctx, int64(d.Index), "127.0.0.1", base+d.Index-1, cred, 3*time.Second)
			if err != nil {
				t.Errorf("scan %s: %v", d.Name, err)
				return
			}
			mu.Lock()
			scans = append(scans, *sc)
			mu.Unlock()
		}(d)
	}
	wg.Wait()
	t.Logf("scanned %d switches in %s", len(scans), time.Since(start).Round(time.Millisecond))

	known := make([]KnownDevice, 0, len(f.Devices))
	for _, d := range f.Devices {
		known = append(known, KnownDevice{ID: int64(d.Index), Type: d.Type, Name: d.Name, MAC: d.MAC, Criticality: d.Criticality})
	}
	res := InferLinks(scans, known)

	got := map[int64]InferredLink{}
	for _, l := range res.Links {
		if _, dup := got[l.A]; dup {
			t.Errorf("device %d attached twice", l.A)
		}
		got[l.A] = l
	}
	var ends, endsOK, sws, swsOK, wrong int
	for _, d := range f.Devices {
		if d.Parent == 0 {
			if _, ok := got[int64(d.Index)]; ok {
				t.Errorf("root %s must have no uplink", d.Name)
			}
			continue
		}
		l, ok := got[int64(d.Index)]
		correct := ok && l.B == int64(d.Parent) && l.BPort == d.ParentPort
		if ok && !correct {
			wrong++
			if wrong < 5 {
				t.Logf("wrong: %s -> %d:%d (want %d:%d, %s)", d.Name, l.B, l.BPort, d.Parent, d.ParentPort, l.Source)
			}
		}
		if d.Type == "switch" {
			sws++
			if correct {
				swsOK++
			}
			if ok && (l.APort == nil || *l.APort != d.UplinkPort) {
				t.Errorf("%s uplink port: got %v want %d", d.Name, l.APort, d.UplinkPort)
			}
		} else {
			ends++
			if correct {
				endsOK++
			}
		}
	}
	t.Logf("switch uplinks %d/%d, end devices %d/%d, wrong %d, ambiguous %d", swsOK, sws, endsOK, ends, wrong, res.Ambiguous)
	if swsOK != sws {
		t.Errorf("all switch uplinks must be found via LLDP: %d/%d", swsOK, sws)
	}
	if float64(endsOK) < 0.95*float64(ends) {
		t.Errorf("end device attachment below 95%%: %d/%d", endsOK, ends)
	}
	if wrong > 0 {
		t.Errorf("%d attachments point to a wrong switch port (must be 0 — no guessing)", wrong)
	}
	for _, l := range res.Links {
		if l.Source == "fdb" && res.TrunkPorts[l.B][l.BPort] {
			t.Errorf("end device %d attached to trunk port %d:%d", l.A, l.B, l.BPort)
		}
	}
}

func TestInferLinksARPAndUnmanagedSwitch(t *testing.T) {
	// switch 1 port 5 has 6 MACs (unmanaged switch behind it) -> low confidence;
	// port 7 has 2 MACs -> medium; device 12 has no MAC but is in the ARP table
	scans := []SwitchScan{{
		DeviceID: 1,
		PortName: map[int]string{5: "Gi0/5", 7: "Gi0/7", 9: "Gi0/9"},
		FDB: map[string][]int{
			"aa:00:00:00:00:01": {5}, "aa:00:00:00:00:02": {5}, "aa:00:00:00:00:03": {5},
			"aa:00:00:00:00:04": {5}, "aa:00:00:00:00:05": {5}, "aa:00:00:00:00:06": {5},
			"bb:00:00:00:00:01": {7}, "bb:00:00:00:00:02": {7},
			"cc:00:00:00:00:01": {9},
		},
		ARP: map[string]string{"10.0.0.12": "cc:00:00:00:00:01"},
	}}
	known := []KnownDevice{
		{ID: 1, Type: "switch", Name: "sw1"},
		{ID: 10, Type: "ip_camera", MAC: "aa:00:00:00:00:01"},
		{ID: 11, Type: "desktop", MAC: "bb:00:00:00:00:01"},
		{ID: 12, Type: "printer", IP: "10.0.0.12"},
		{ID: 13, Type: "printer", MAC: "dd:00:00:00:00:99"}, // not in any table -> no link
	}
	res := InferLinks(scans, known)
	by := map[int64]InferredLink{}
	for _, l := range res.Links {
		by[l.A] = l
	}
	if by[10].Confidence != "low" || by[10].BPort != 5 {
		t.Errorf("unmanaged port: %+v", by[10])
	}
	if by[11].Confidence != "medium" || by[11].BPort != 7 {
		t.Errorf("two MACs: %+v", by[11])
	}
	if res.LearnedMAC[12] != "cc:00:00:00:00:01" || by[12].BPort != 9 || by[12].Confidence != "high" {
		t.Errorf("ARP-learned device: mac=%q link=%+v", res.LearnedMAC[12], by[12])
	}
	if _, ok := by[13]; ok {
		t.Error("device without evidence must not be linked")
	}
}

func TestExplainPort(t *testing.T) {
	cases := []struct {
		f    PortFacts
		want string
	}{
		{PortFacts{}, ""},
		{PortFacts{Linked: true, Switch: "SW1", SwitchOK: false}, "ham javob bermayapti"},
		{PortFacts{Linked: true, Switch: "SW1", SwitchOK: true, Fresh: false, Oper: "up"}, "ma'lum emas"},
		{PortFacts{Linked: true, Switch: "SW1", SwitchOK: true, Fresh: true, Port: "Gi0/3", Oper: "down"}, "link yo'q"},
		{PortFacts{Linked: true, Switch: "SW1", SwitchOK: true, Fresh: true, Port: "Gi0/3", Oper: "up", Admin: "down"}, "administrativ"},
		{PortFacts{Linked: true, Switch: "SW1", SwitchOK: true, Fresh: true, Port: "Gi0/3", Oper: "up"}, "faol (link bor)"},
	}
	for _, c := range cases {
		got := ExplainPort(c.f)
		if c.want == "" && got != "" || c.want != "" && !contains(got, c.want) {
			t.Errorf("%+v: got %q want substring %q", c.f, got, c.want)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
