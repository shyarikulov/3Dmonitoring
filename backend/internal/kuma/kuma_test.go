package kuma

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Captured from Uptime Kuma 1.23 /metrics (labels shortened), including an escaped quote.
const sample = `# HELP monitor_cert_days_remaining The number of days remaining until the certificate expires
# TYPE monitor_cert_days_remaining gauge
monitor_cert_days_remaining{monitor_name="Sayt \"asosiy\"",monitor_type="http",monitor_url="https://example.uz",monitor_hostname="null",monitor_port="null"} 9
monitor_cert_is_valid{monitor_name="Sayt \"asosiy\"",monitor_type="http",monitor_url="https://example.uz",monitor_hostname="null",monitor_port="null"} 1
# HELP monitor_response_time Monitor Response Time (ms)
# TYPE monitor_response_time gauge
monitor_response_time{monitor_name="Sayt \"asosiy\"",monitor_type="http",monitor_url="https://example.uz",monitor_hostname="null",monitor_port="null"} 231
monitor_response_time{monitor_name="DB",monitor_type="port",monitor_url="https://",monitor_hostname="10.0.0.5",monitor_port="5432"} -1
# HELP monitor_status Monitor Status (1 = UP, 0= DOWN, 2= PENDING, 3= MAINTENANCE)
# TYPE monitor_status gauge
monitor_status{monitor_name="Sayt \"asosiy\"",monitor_type="http",monitor_url="https://example.uz",monitor_hostname="null",monitor_port="null"} 1
monitor_status{monitor_name="DB",monitor_type="port",monitor_url="https://",monitor_hostname="10.0.0.5",monitor_port="5432"} 0
process_cpu_seconds_total 12.5
`

func TestParseMetrics(t *testing.T) {
	ms, err := ParseMetrics(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 {
		t.Fatalf("want 2 monitors, got %d: %+v", len(ms), ms)
	}
	db, site := ms[0], ms[1]
	if db.Name != "DB" || db.Status != Down || db.Target != "10.0.0.5:5432" || db.ResponseMs != nil || db.CertDays != nil {
		t.Errorf("DB parsed wrong: %+v", db)
	}
	if site.Name != `Sayt "asosiy"` || site.Status != Up || site.Target != "https://example.uz" || *site.ResponseMs != 231 || *site.CertDays != 9 || !*site.CertValid {
		t.Errorf("site parsed wrong: %+v", site)
	}
}

func TestDecide(t *testing.T) {
	days := 9
	ok := 120
	down := Decide(1, 7, Monitor{Name: "DB", Status: Down, Target: "10.0.0.5:5432"})
	if len(down) != 1 || !down[0].Open || down[0].Key != "kuma:1:7" || down[0].Type != "kuma_down" {
		t.Errorf("down: %+v", down)
	}
	up := Decide(1, 7, Monitor{Name: "Sayt", Status: Up, CertDays: &days})
	if len(up) != 2 || up[0].Open || !up[1].Open || up[1].Key != "kuma:1:7:cert" {
		t.Errorf("up with expiring cert: %+v", up)
	}
	if a := Decide(1, 7, Monitor{Status: Up, CertDays: &ok}); len(a) != 2 || a[1].Open {
		t.Errorf("valid cert must resolve: %+v", a)
	}
	for _, st := range []int{Pending, Maintenance} {
		if a := Decide(1, 7, Monitor{Status: st}); len(a) != 0 {
			t.Errorf("status %d must not touch alerts: %+v", st, a)
		}
	}
}

func TestClientAgainstSimulator(t *testing.T) {
	srv := httptest.NewServer(SimHandler("secret-key"))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	bad, _ := New(srv.URL, "wrong", true)
	if _, err := bad.Monitors(ctx); err == nil || !strings.Contains(err.Error(), "API kalit") {
		t.Fatalf("wrong key must be refused, got %v", err)
	}
	c, err := New(srv.URL+"/", "secret-key", true)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := c.Monitors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != len(simMonitors) {
		t.Fatalf("want %d monitors, got %d", len(simMonitors), len(ms))
	}
	seen := map[int]bool{}
	for _, m := range ms {
		seen[m.Status] = true
	}
	if !seen[Maintenance] {
		t.Error("maintenance monitor missing")
	}
}

func TestSimulatorStatesOverTime(t *testing.T) {
	var nvr simMonitor
	for _, m := range simMonitors {
		if m.mode == "flap" {
			nvr = m
		}
	}
	down := 0
	base := time.Unix(1_700_000_000/600*600, 0) // start of a 10-minute window
	for i := 0; i < 10; i++ {
		if st, _ := simState(nvr, base.Add(time.Duration(i)*time.Minute)); st == Down {
			down++
		}
	}
	if down != 2 {
		t.Errorf("flapping monitor: want 2 of 10 minutes down, got %d", down)
	}
}

func TestNewRejectsBadURLs(t *testing.T) {
	for _, u := range []string{"", "ftp://x", "http://", "https://user:pw@host", "javascript:alert(1)"} {
		if _, err := New(u, "k", true); err == nil {
			t.Errorf("%q must be rejected", u)
		}
	}
}

func TestHostIP(t *testing.T) {
	cases := map[string]string{"https://10.1.2.3:8443/x": "10.1.2.3", "10.0.0.5:5432": "10.0.0.5", "10.0.0.9": "10.0.0.9", "https://erp.local": "", "": ""}
	for in, want := range cases {
		a, ok := hostIP(in)
		got := ""
		if ok {
			got = a.String()
		}
		if got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
