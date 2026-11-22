// Package zabbix is a strictly read-only Zabbix JSON-RPC client (host.get, item.get,
// trigger.get, apiinfo.version). Nothing is ever written to Zabbix.
package zabbix

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Client struct {
	URL     string // https://zabbix.local/api_jsonrpc.php (or base URL; path is appended)
	Token   string
	http    *http.Client
	version string
	bearer  bool
	seq     atomic.Int64
}

func New(rawURL, token string, verifyTLS bool) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errors.New("Zabbix URL http(s)://host/... ko'rinishida bo'lsin")
	}
	if !strings.HasSuffix(u.Path, "api_jsonrpc.php") {
		u.Path = strings.TrimRight(u.Path, "/") + "/api_jsonrpc.php"
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: !verifyTLS, MinVersion: tls.VersionTLS12} //nolint:gosec // admin opt-in for self-signed internal Zabbix
	return &Client{URL: u.String(), Token: token, http: &http.Client{Timeout: 30 * time.Second, Transport: tr}}, nil
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("Zabbix API xatosi %d: %s %s", e.Code, e.Message, e.Data)
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	req := map[string]any{"jsonrpc": "2.0", "method": method, "params": params, "id": c.seq.Add(1)}
	auth := method != "apiinfo.version"
	if auth && !c.bearer {
		req["auth"] = c.Token // Zabbix < 6.4
	}
	body, _ := json.Marshal(req)
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	hr.Header.Set("Content-Type", "application/json-rpc")
	if auth && c.bearer {
		hr.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.http.Do(hr)
	if err != nil {
		return fmt.Errorf("Zabbix serverga ulanib bo'lmadi: %s", hostOf(c.URL))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Zabbix HTTP %d", resp.StatusCode)
	}
	var r struct {
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<20)).Decode(&r); err != nil {
		return errors.New("Zabbix javobi JSON emas (URL to'g'rimi?)")
	}
	if r.Error != nil {
		return r.Error
	}
	return json.Unmarshal(r.Result, out)
}

func hostOf(s string) string {
	if u, err := url.Parse(s); err == nil {
		return u.Host
	}
	return "?"
}

// Version detects the API version and the matching auth scheme.
func (c *Client) Version(ctx context.Context) (string, error) {
	var v string
	if err := c.call(ctx, "apiinfo.version", []any{}, &v); err != nil {
		return "", err
	}
	c.version = v
	maj, min := parseVer(v)
	c.bearer = maj > 6 || (maj == 6 && min >= 4)
	return v, nil
}

func parseVer(v string) (int, int) {
	p := strings.SplitN(v, ".", 3)
	maj, _ := strconv.Atoi(p[0])
	min := 0
	if len(p) > 1 {
		min, _ = strconv.Atoi(p[1])
	}
	return maj, min
}

// ---------- data ----------

type Interface struct {
	IP        string `json:"ip"`
	DNS       string `json:"dns"`
	Type      string `json:"type"` // 1 agent, 2 SNMP, 3 IPMI, 4 JMX
	Main      string `json:"main"`
	Available string `json:"available"` // 0 unknown, 1 available, 2 unavailable (Zabbix ≥ 5.4)
}

type Host struct {
	HostID     string      `json:"hostid"`
	Host       string      `json:"host"`
	Name       string      `json:"name"`
	Status     string      `json:"status"`
	Available  string      `json:"available,omitempty"` // Zabbix < 5.4 (host level)
	Interfaces []Interface `json:"interfaces"`
	Inventory  any         `json:"inventory"` // object, or [] when inventory is disabled
}

type Item struct {
	HostID    string `json:"hostid"`
	Key       string `json:"key_"`
	LastValue string `json:"lastvalue"`
	LastClock string `json:"lastclock"`
	Delay     string `json:"delay"`
}

type Trigger struct {
	TriggerID   string `json:"triggerid"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	LastChange  string `json:"lastchange"`
	Hosts       []struct {
		HostID string `json:"hostid"`
	} `json:"hosts"`
}

func (h Host) MainIP() string {
	for _, want := range []string{"1", "2", "4", "3"} { // agent, SNMP, JMX, IPMI
		for _, i := range h.Interfaces {
			if i.Type == want && i.Main == "1" && i.IP != "" && i.IP != "127.0.0.1" {
				return i.IP
			}
		}
	}
	return ""
}

func (h Host) MAC() string {
	if m, ok := h.Inventory.(map[string]any); ok {
		if s, ok := m["macaddress_a"].(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// Availability: 1 available, 2 unavailable, 0 unknown — from the main interfaces.
func (h Host) Availability() int {
	best := 0
	if h.Available != "" {
		best, _ = strconv.Atoi(h.Available)
	}
	for _, i := range h.Interfaces {
		if i.Main != "1" {
			continue
		}
		v, _ := strconv.Atoi(i.Available)
		if v == 1 {
			return 1
		}
		if v == 2 {
			best = 2
		}
	}
	return best
}

func (c *Client) Hosts(ctx context.Context) ([]Host, error) {
	var out []Host
	err := c.call(ctx, "host.get", map[string]any{
		"output":           []string{"hostid", "host", "name", "status"},
		"selectInterfaces": []string{"ip", "dns", "type", "main", "available"},
		"selectInventory":  []string{"macaddress_a"},
		"monitored_hosts":  true,
	}, &out)
	return out, err
}

func (c *Client) PingItems(ctx context.Context) ([]Item, error) {
	var raw []Item
	err := c.call(ctx, "item.get", map[string]any{
		"output":      []string{"hostid", "key_", "lastvalue", "lastclock", "delay"},
		"search":      map[string]any{"key_": "icmpping"},
		"startSearch": true,
		"monitored":   true,
	}, &raw)
	if err != nil {
		return nil, err
	}
	out := raw[:0]
	for _, it := range raw {
		if it.Key == "icmpping" || strings.HasPrefix(it.Key, "icmpping[") {
			out = append(out, it) // not icmppingsec / icmppingloss
		}
	}
	return out, nil
}

func (c *Client) Problems(ctx context.Context) ([]Trigger, error) {
	var out []Trigger
	err := c.call(ctx, "trigger.get", map[string]any{
		"output":            []string{"triggerid", "description", "priority", "lastchange"},
		"selectHosts":       []string{"hostid"},
		"only_true":         true,
		"monitored":         true,
		"active":            true,
		"skipDependent":     true,
		"filter":            map[string]any{"value": 1},
		"expandDescription": true,
	}, &out)
	return out, err
}

// ---------- status (pure) ----------

// ParseDelay converts Zabbix item delay ("60", "1m", "30s", "1h") to a duration (default 60 s).
func ParseDelay(s string) time.Duration {
	s = strings.TrimSpace(strings.SplitN(s, ";", 2)[0])
	if s == "" || strings.HasPrefix(s, "{$") {
		return time.Minute
	}
	unit := time.Second
	switch s[len(s)-1] {
	case 's':
		s = s[:len(s)-1]
	case 'm':
		unit, s = time.Minute, s[:len(s)-1]
	case 'h':
		unit, s = time.Hour, s[:len(s)-1]
	case 'd':
		unit, s = 24*time.Hour, s[:len(s)-1]
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return time.Minute
	}
	return time.Duration(n) * unit
}

type Status struct {
	Status    string // online | offline | degraded | unknown
	Stale     bool
	ICMPValue *float64
	ICMPClock *time.Time
	Reason    string
}

// Evaluate derives a device status from Zabbix evidence. Stale data is reported as unknown,
// never as online — the platform must not present old values as current.
func Evaluate(h Host, ping *Item, maxPriority int, now time.Time) Status {
	st := Status{Status: "unknown"}
	if ping != nil {
		clock, _ := strconv.ParseInt(ping.LastClock, 10, 64)
		if clock > 0 {
			t := time.Unix(clock, 0)
			st.ICMPClock = &t
			v, err := strconv.ParseFloat(ping.LastValue, 64)
			if err == nil {
				st.ICMPValue = &v
			}
			maxAge := 3 * ParseDelay(ping.Delay)
			if maxAge < 10*time.Minute {
				maxAge = 10 * time.Minute
			}
			if now.Sub(t) > maxAge {
				st.Stale = true
				st.Reason = fmt.Sprintf("Zabbix icmpping qiymati eskirgan (%s oldin)", now.Sub(t).Round(time.Minute))
			} else if err == nil {
				if v >= 1 {
					st.Status = "online"
				} else {
					st.Status = "offline"
					st.Reason = "Zabbix ICMP ping: javob yo'q"
				}
			}
		}
	}
	if st.Status == "unknown" && !st.Stale {
		switch h.Availability() {
		case 1:
			st.Status = "online"
		case 2:
			st.Status = "offline"
			st.Reason = "Zabbix: interfeys mavjud emas (available=2)"
		}
	}
	if st.Status == "online" && maxPriority >= 4 {
		st.Status = "degraded"
	}
	return st
}

func SeverityOf(priority int) string {
	switch priority {
	case 5:
		return "critical"
	case 4:
		return "high"
	case 3:
		return "medium"
	case 2:
		return "low"
	}
	return "info"
}
