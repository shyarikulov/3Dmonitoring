// Package kuma reads Uptime Kuma monitors through its Prometheus /metrics endpoint
// (read-only; authenticated with a Kuma API key). Nothing is ever written to Kuma.
package kuma

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Status values as Uptime Kuma reports them.
const (
	Down        = 0
	Up          = 1
	Pending     = 2
	Maintenance = 3
)

// Monitor is the current state of one Uptime Kuma monitor.
type Monitor struct {
	Key        string // stable identity: name|type|url|hostname|port
	Name       string
	Type       string
	Target     string // URL or host[:port], whatever the monitor checks
	Status     int
	HasStatus  bool
	ResponseMs *float64
	CertDays   *int
	CertValid  *bool
}

// ParseMetrics extracts monitors from Prometheus text exposition (Uptime Kuma 1.21+ /metrics).
func ParseMetrics(r io.Reader) ([]Monitor, error) {
	byKey := map[string]*Monitor{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, labels, value, ok := parseLine(line)
		if !ok || !strings.HasPrefix(name, "monitor_") {
			continue
		}
		key := strings.Join([]string{labels["monitor_name"], labels["monitor_type"], labels["monitor_url"], labels["monitor_hostname"], labels["monitor_port"]}, "|")
		if labels["monitor_name"] == "" {
			continue
		}
		m := byKey[key]
		if m == nil {
			m = &Monitor{Key: key, Name: labels["monitor_name"], Type: labels["monitor_type"], Target: target(labels)}
			byKey[key] = m
		}
		switch name {
		case "monitor_status":
			m.Status, m.HasStatus = int(value), true
		case "monitor_response_time":
			if value >= 0 {
				v := value
				m.ResponseMs = &v
			}
		case "monitor_cert_days_remaining":
			d := int(value)
			m.CertDays = &d
		case "monitor_cert_is_valid":
			b := value == 1
			m.CertValid = &b
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := make([]Monitor, 0, len(byKey))
	for _, m := range byKey {
		if m.HasStatus && m.Status >= Down && m.Status <= Maintenance {
			out = append(out, *m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// target picks what a person recognises: the URL for HTTP monitors, host[:port] otherwise.
func target(l map[string]string) string {
	nz := func(s string) string {
		if s == "null" || s == "undefined" {
			return ""
		}
		return s
	}
	if u := nz(l["monitor_url"]); u != "" && u != "https://" && u != "http://" {
		return u
	}
	h := nz(l["monitor_hostname"])
	if p := nz(l["monitor_port"]); h != "" && p != "" {
		return h + ":" + p
	}
	return h
}

// parseLine parses `name{a="x",b="y"} value [timestamp]`.
func parseLine(line string) (string, map[string]string, float64, bool) {
	labels := map[string]string{}
	i := strings.IndexAny(line, "{ ")
	if i <= 0 {
		return "", nil, 0, false
	}
	name := line[:i]
	rest := line[i:]
	if rest[0] == '{' {
		j := 1
		for j < len(rest) && rest[j] != '}' {
			// label name
			k := strings.IndexByte(rest[j:], '=')
			if k < 0 {
				return "", nil, 0, false
			}
			lname := strings.TrimSpace(strings.TrimLeft(rest[j:j+k], ","))
			j += k + 1
			if j >= len(rest) || rest[j] != '"' {
				return "", nil, 0, false
			}
			j++
			var b strings.Builder
			for j < len(rest) && rest[j] != '"' {
				if rest[j] == '\\' && j+1 < len(rest) {
					j++
					switch rest[j] {
					case 'n':
						b.WriteByte('\n')
					default:
						b.WriteByte(rest[j])
					}
				} else {
					b.WriteByte(rest[j])
				}
				j++
			}
			if j >= len(rest) {
				return "", nil, 0, false
			}
			labels[lname] = b.String()
			j++ // closing quote
			for j < len(rest) && (rest[j] == ',' || rest[j] == ' ') {
				j++
			}
		}
		if j >= len(rest) {
			return "", nil, 0, false
		}
		rest = rest[j+1:]
	}
	f := strings.Fields(rest)
	if len(f) == 0 {
		return "", nil, 0, false
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return "", nil, 0, false
	}
	return name, labels, v, true
}

// Client reads one Uptime Kuma instance.
type Client struct {
	base   *url.URL
	apiKey string
	http   *http.Client
}

// New validates the base URL (http/https, host required) and builds a client.
func New(base, apiKey string, verifyTLS bool) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errors.New("URL http(s)://host[:port] ko'rinishida bo'lsin")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: !verifyTLS} //nolint:gosec // admin's explicit choice for self-signed Kuma
	return &Client{base: u, apiKey: apiKey, http: &http.Client{Timeout: 15 * time.Second, Transport: tr,
		// never follow redirects: the API key must not leak to another host
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Monitors fetches /metrics. The API key is sent as the basic-auth password (Kuma convention).
func (c *Client) Monitors(ctx context.Context) ([]Monitor, error) {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + "/metrics"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("", c.apiKey)
	req.Header.Set("Accept", "text/plain")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ulanib bo'lmadi: %w", unwrap(err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, errors.New("API kalit qabul qilinmadi (Uptime Kuma → Settings → API Keys)")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("Uptime Kuma javobi: HTTP %d", resp.StatusCode)
	}
	ms, err := ParseMetrics(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return nil, errors.New("/metrics javobida monitor topilmadi (bu Uptime Kuma manzilimi?)")
	}
	return ms, nil
}

// unwrap keeps the network reason but drops the URL net/http puts into errors.
func unwrap(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
