package zabbix

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// fake Zabbix JSON-RPC endpoint
func fakeZabbix(t *testing.T, version string, sawAuth *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
			Auth   string `json:"auth"`
			ID     int    `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/zabbix/api_jsonrpc.php" {
			t.Errorf("path %s", r.URL.Path)
		}
		reply := func(v any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": v, "id": req.ID})
		}
		if req.Method != "apiinfo.version" {
			if h := r.Header.Get("Authorization"); h != "" {
				*sawAuth = "bearer:" + h[len("Bearer "):]
			} else if req.Auth != "" {
				*sawAuth = "field:" + req.Auth
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "error": map[string]any{"code": -32602, "message": "Not authorised"}, "id": req.ID})
				return
			}
		}
		now := time.Now().Unix()
		switch req.Method {
		case "apiinfo.version":
			reply(version)
		case "host.get":
			reply([]map[string]any{
				{"hostid": "10101", "host": "cam-01", "name": "Kamera 01", "status": "0", "interfaces": []map[string]any{{"ip": "10.0.0.11", "type": "2", "main": "1", "available": "1"}}, "inventory": map[string]any{"macaddress_a": "AA-BB-CC-00-00-01"}},
				{"hostid": "10102", "host": "pc-07", "name": "", "status": "0", "interfaces": []map[string]any{{"ip": "10.0.0.17", "type": "1", "main": "1", "available": "2"}}, "inventory": []any{}},
			})
		case "item.get":
			reply([]map[string]any{
				{"hostid": "10101", "key_": "icmpping", "lastvalue": "1", "lastclock": strconv.FormatInt(now-30, 10), "delay": "1m"},
				{"hostid": "10101", "key_": "icmppingsec", "lastvalue": "0.002", "lastclock": strconv.FormatInt(now-30, 10), "delay": "1m"},
			})
		case "trigger.get":
			reply([]map[string]any{{"triggerid": "555", "description": "High CPU on cam-01", "priority": "4", "lastchange": "1", "hosts": []map[string]any{{"hostid": "10101"}}}})
		default:
			t.Errorf("unexpected (write?) method %s", req.Method)
		}
	}))
}

func TestClientAuthSchemesAndFetch(t *testing.T) {
	for _, c := range []struct{ version, want string }{{"7.0.5", "bearer:tok123"}, {"6.0.30", "field:tok123"}} {
		var saw string
		srv := fakeZabbix(t, c.version, &saw)
		cl, err := New(srv.URL+"/zabbix/", "tok123", true)
		if err != nil {
			t.Fatal(err)
		}
		sn, err := Fetch(context.Background(), cl)
		srv.Close()
		if err != nil {
			t.Fatalf("%s: %v", c.version, err)
		}
		if saw != c.want {
			t.Errorf("%s: auth %q want %q", c.version, saw, c.want)
		}
		if len(sn.Hosts) != 2 || sn.Ping["10101"] == nil || sn.Ping["10101"].Key != "icmpping" || len(sn.Problems["10101"]) != 1 {
			t.Fatalf("snapshot: %+v", sn)
		}
		if sn.Hosts[0].MainIP() != "10.0.0.11" || sn.Hosts[0].MAC() != "AA-BB-CC-00-00-01" || sn.Hosts[1].MAC() != "" {
			t.Errorf("host parsing")
		}
		st := Evaluate(sn.Hosts[0], sn.Ping["10101"], 4, time.Now())
		if st.Status != "degraded" {
			t.Errorf("icmp ok + high trigger => degraded, got %s", st.Status)
		}
		st = Evaluate(sn.Hosts[1], nil, -1, time.Now())
		if st.Status != "offline" {
			t.Errorf("interface unavailable => offline, got %s", st.Status)
		}
	}
}

func TestEvaluateStaleIsNeverOnline(t *testing.T) {
	h := Host{Interfaces: []Interface{{Main: "1", Available: "1"}}}
	old := strconv.FormatInt(time.Now().Add(-2*time.Hour).Unix(), 10)
	st := Evaluate(h, &Item{LastValue: "1", LastClock: old, Delay: "60s"}, -1, time.Now())
	if st.Status != "unknown" || !st.Stale {
		t.Errorf("2 h old ping must be unknown/stale, got %+v", st)
	}
	fresh := strconv.FormatInt(time.Now().Add(-20*time.Second).Unix(), 10)
	if st := Evaluate(h, &Item{LastValue: "0", LastClock: fresh, Delay: "30s"}, -1, time.Now()); st.Status != "offline" {
		t.Errorf("fresh ping 0 => offline, got %s", st.Status)
	}
}

func TestParseDelayAndMAC(t *testing.T) {
	for in, want := range map[string]time.Duration{"60": time.Minute, "30s": 30 * time.Second, "5m": 5 * time.Minute, "1h": time.Hour, "{$PING}": time.Minute, "": time.Minute} {
		if got := ParseDelay(in); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
	for in, want := range map[string]string{"AA-BB-CC-00-00-01": "aa:bb:cc:00:00:01", "aabbcc000002": "aa:bb:cc:00:00:02"} {
		if got, err := normalizeMAC(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}
