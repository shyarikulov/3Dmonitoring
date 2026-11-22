package kuma

import (
	"crypto/subtle"
	"fmt"
	"hash/fnv"
	"math"
	"net/http"
	"strings"
	"time"
)

// Simulated Uptime Kuma for the lab ("SIMULYATSIYA"): serves /metrics in the same
// Prometheus format as Kuma 1.23, protected by an API key. States change over time
// deterministically so alerts, uptime % and charts can be verified end to end.

type simMonitor struct {
	name, typ, url, host, port string
	baseMs                     float64
	certDays                   int // -1 = no certificate (non-TLS)
	mode                       string
}

var simMonitors = []simMonitor{
	{"ERP (1C) veb", "http", "https://erp.zavod.local", "null", "null", 180, 96, "stable"},
	{"Korporativ sayt", "keyword", "https://www.zavod.uz", "null", "null", 320, 9, "stable"},
	{"Pochta (SMTP)", "port", "null", "10.10.0.25", "587", 12, -1, "stable"},
	{"Pochta (IMAP)", "port", "null", "10.10.0.25", "993", 14, -1, "stable"},
	{"DNS ichki", "dns", "null", "10.10.0.2", "53", 3, -1, "stable"},
	{"Internet kanal (Google DNS)", "ping", "null", "8.8.8.8", "null", 28, -1, "jitter"},
	{"VPN shlyuz", "ping", "null", "10.10.0.1", "null", 2, -1, "stable"},
	{"Video kuzatuv serveri (NVR)", "http", "http://10.20.0.10", "null", "null", 45, -1, "flap"},
	{"Zabbix veb", "http", "https://zabbix.zavod.local", "null", "null", 95, 41, "stable"},
	{"Omborxona WMS API", "http", "https://wms.zavod.local/api/health", "null", "null", 140, 63, "slow"},
	{"Kassa serveri", "port", "null", "10.10.0.40", "1433", 6, -1, "maintenance"},
	{"Elektron hujjat aylanishi", "http", "https://edo.zavod.local", "null", "null", 210, 22, "down-window"},
	{"Telefoniya (Asterisk SIP)", "port", "null", "10.10.0.50", "5060", 4, -1, "stable"},
	{"Printer serveri", "ping", "null", "10.10.0.60", "null", 1, -1, "pending"},
}

func h32(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

// simState returns status and response time of a simulated monitor at time t.
func simState(m simMonitor, t time.Time) (int, float64) {
	slot := t.Unix() / 60 // one decision per minute
	r := float64(h32(fmt.Sprint(m.name, slot))%1000) / 1000
	ms := m.baseMs * (0.8 + 0.5*r)
	switch m.mode {
	case "jitter":
		ms = m.baseMs * (0.6 + 2.2*r*r)
	case "slow":
		ms = m.baseMs * (1 + 3*math.Abs(math.Sin(float64(slot)/9)))
	case "flap":
		// down for 2 minutes out of every 10
		if slot%10 < 2 {
			return Down, -1
		}
	case "down-window":
		// down for 4 minutes out of every 30
		if slot%30 < 4 {
			return Down, -1
		}
	case "maintenance":
		return Maintenance, -1
	case "pending":
		if slot%6 == 0 {
			return Pending, -1
		}
	}
	return Up, math.Round(ms)
}

func esc(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

// RenderSim writes the simulated /metrics document for time t.
func RenderSim(t time.Time) string {
	var b strings.Builder
	write := func(metric, help string, val func(m simMonitor) (float64, bool)) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", metric, help, metric)
		for _, m := range simMonitors {
			v, ok := val(m)
			if !ok {
				continue
			}
			fmt.Fprintf(&b, "%s{monitor_name=\"%s\",monitor_type=\"%s\",monitor_url=\"%s\",monitor_hostname=\"%s\",monitor_port=\"%s\"} %g\n",
				metric, esc(m.name), m.typ, esc(m.url), m.host, m.port, v)
		}
	}
	write("monitor_cert_days_remaining", "The number of days remaining until the certificate expires", func(m simMonitor) (float64, bool) {
		return float64(m.certDays), m.certDays >= 0
	})
	write("monitor_cert_is_valid", "Is the certificate still valid? (1 = Yes, 0= No)", func(m simMonitor) (float64, bool) {
		return 1, m.certDays >= 0
	})
	write("monitor_response_time", "Monitor Response Time (ms)", func(m simMonitor) (float64, bool) {
		_, ms := simState(m, t)
		return ms, true
	})
	write("monitor_status", "Monitor Status (1 = UP, 0= DOWN, 2= PENDING, 3= MAINTENANCE)", func(m simMonitor) (float64, bool) {
		st, _ := simState(m, t)
		return float64(st), true
	})
	return b.String()
}

// SimHandler serves /metrics like Uptime Kuma, accepting only the given API key as basic-auth password.
func SimHandler(apiKey string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		_, pass, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(pass), []byte(apiKey)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="Uptime Kuma (SIMULYATSIYA)"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(RenderSim(time.Now())))
	})
	return mux
}

// SimKey derives the lab's API key from the lab's SNMP community, so seeder and simulator agree
// without another secret in .env.
func SimKey(community string) string {
	return fmt.Sprintf("uk_sim_%08x", h32("kuma:"+community))
}
