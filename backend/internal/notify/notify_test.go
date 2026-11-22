package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }
func ip(i int64) *int64   { return &i }

func TestRuleMatches(t *testing.T) {
	cam := AlertInfo{Severity: "high", DeviceType: sp("ip_camera"), BuildingID: ip(1), FloorID: ip(2)}
	sw := AlertInfo{Severity: "critical", DeviceType: sp("switch"), ChildTypes: map[string]int{"ip_camera": 20}, Children: 20}
	sim := AlertInfo{Severity: "critical", DeviceType: sp("ip_camera"), Simulated: true}
	cases := []struct {
		name string
		r    Rule
		a    AlertInfo
		want bool
	}{
		{"severity ok", Rule{MinSeverity: "high"}, cam, true},
		{"severity too low", Rule{MinSeverity: "critical"}, cam, false},
		{"type filter", Rule{MinSeverity: "low", DeviceTypes: []string{"ip_camera"}}, cam, true},
		{"type filter other", Rule{MinSeverity: "low", DeviceTypes: []string{"printer"}}, cam, false},
		{"switch outage hits cameras", Rule{MinSeverity: "low", DeviceTypes: []string{"ip_camera"}}, sw, true},
		{"floor filter", Rule{MinSeverity: "low", FloorID: ip(2)}, cam, true},
		{"floor filter other", Rule{MinSeverity: "low", FloorID: ip(3)}, cam, false},
		{"simulated excluded by default", Rule{MinSeverity: "low"}, sim, false},
		{"simulated opt-in", Rule{MinSeverity: "low", IncludeSimulated: true}, sim, true},
	}
	for _, c := range cases {
		if got := c.r.Matches(c.a); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestFormatContainsActionableFacts(t *testing.T) {
	a := AlertInfo{ID: 42, Severity: "critical", Title: "Qurilma offline: SW-ACC-07", DeviceName: sp("SW-ACC-07"), DeviceType: sp("switch"),
		DeviceIP: sp("10.10.7.2"), Location: sp("Zavod / 1-qavat / P1 Qandolat sexi"), Uplink: sp("SW-DIST-01, port Gi1/0/7"),
		RootCause: sp("Port link yo'q"), Children: 22, ChildTypes: map[string]int{"ip_camera": 20, "desktop": 2},
		FirstAt: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)}
	m := Format("opened", a, "https://noc.local", time.UTC)
	for _, want := range []string{"KRITIK", "SW-ACC-07", "10.10.7.2", "P1 Qandolat sexi", "Gi1/0/7", "Port link yo'q", "22 ta qurilma", "ip kamera: 20", "https://noc.local/alerts?id=42"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("message lacks %q:\n%s", want, m.Text)
		}
	}
	res := time.Date(2026, 11, 22, 10, 12, 0, 0, time.UTC)
	a.ResolvedAt = &res
	r := Format("resolved", a, "", time.UTC)
	if !strings.Contains(r.Text, "TIKLANDI") || !strings.Contains(r.Text, "12 daq") {
		t.Errorf("resolved message: %s", r.Text)
	}
	a.Simulated = true
	if s := Format("opened", a, "", time.UTC); !strings.HasPrefix(s.Text, "[SIMULYATSIYA]") {
		t.Errorf("simulated alerts must be labeled: %s", s.Text)
	}
}

func TestPlanDigestAndDedup(t *testing.T) {
	n := &Notifier{Loc: time.UTC}
	chans := map[int64]channel{1: {id: 1, kind: "telegram"}, 2: {id: 2, kind: "email"}}
	rules := []Rule{{ID: 1, ChannelID: 1, MinSeverity: "low"}, {ID: 2, ChannelID: 1, MinSeverity: "high"}, {ID: 3, ChannelID: 2, MinSeverity: "critical"}}
	var as []AlertInfo
	for i := 0; i < 3; i++ {
		as = append(as, AlertInfo{ID: int64(i + 1), Severity: "high", Title: "x"})
	}
	out := n.plan("opened", as, rules, chans, "")
	if len(out) != 3 {
		t.Fatalf("two rules on one channel must not duplicate messages: %d", len(out))
	}
	for i := 0; i < 20; i++ {
		as = append(as, AlertInfo{ID: int64(100 + i), Severity: "medium", Title: "y"})
	}
	out = n.plan("opened", as, rules, chans, "")
	if len(out) != 1 || out[0].kind != "digest" || len(out[0].ids) != 23 {
		t.Fatalf("burst must collapse into one digest, got %d messages", len(out))
	}
	if !strings.Contains(out[0].msg.Text, "23 ta yangi hodisa") {
		t.Errorf("digest text: %s", out[0].msg.Text)
	}
}

func TestTelegramSend(t *testing.T) {
	var got map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()
	c := Config{BotToken: "123456:ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh", ChatID: "-1001234567", APIBase: srv.URL}
	if err := c.Validate("telegram"); err != nil {
		t.Fatal(err)
	}
	if err := Send(context.Background(), "telegram", c, Message{Text: "salom"}); err != nil {
		t.Fatal(err)
	}
	if path != "/bot"+c.BotToken+"/sendMessage" || got["chat_id"] != "-1001234567" || got["text"] != "salom" {
		t.Errorf("request: %s %v", path, got)
	}
	// permanent errors are not retried and never leak the token
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
	}))
	defer bad.Close()
	c.APIBase = bad.URL
	err := Send(context.Background(), "telegram", c, Message{Text: "x"})
	if err == nil || strings.Contains(err.Error(), c.BotToken) {
		t.Errorf("error must exist and not contain the token: %v", err)
	}
	pub := c.Public("telegram")
	if strings.Contains(pub["bot_token"].(string), "ABCDEF") {
		t.Errorf("public config leaks token: %v", pub)
	}
}

func TestWebhookSignature(t *testing.T) {
	var sig string
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sig = r.Header.Get("X-Infra3d-Signature")
		body, _ = io.ReadAll(r.Body)
	}))
	defer srv.Close()
	c := Config{URL: srv.URL + "/hook", Secret: "s3cret"}
	if err := c.Validate("webhook"); err != nil {
		t.Fatal(err)
	}
	if err := Send(context.Background(), "webhook", c, Message{Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
	h := hmac.New(sha256.New, []byte("s3cret"))
	h.Write(body)
	if sig != "sha256="+hex.EncodeToString(h.Sum(nil)) {
		t.Errorf("bad signature %q", sig)
	}
	if strings.Contains(c.Public("webhook")["url"].(string), "/hook") {
		t.Error("webhook path (may contain a token) must be masked")
	}
}

func TestValidate(t *testing.T) {
	bad := []struct {
		kind string
		c    Config
	}{
		{"telegram", Config{BotToken: "nope", ChatID: "1"}},
		{"email", Config{Host: "smtp.local", From: "x", To: []string{"a@b.c"}}},
		{"email", Config{Host: "smtp.local", From: "noc@zavod.uz"}},
		{"webhook", Config{URL: "file:///etc/passwd"}},
		{"webhook", Config{URL: "https://user:pw@host/x"}},
	}
	for _, b := range bad {
		if err := b.c.Validate(b.kind); err == nil {
			t.Errorf("%s %+v must be rejected", b.kind, b.c)
		}
	}
	ok := Config{Host: "mail.zavod.local", From: "NOC <noc@zavod.uz>", To: []string{"it@zavod.uz"}, BotToken: "leftover"}
	if err := ok.Validate("email"); err != nil || ok.Port != 587 || ok.Security != "starttls" || ok.BotToken != "" {
		t.Errorf("email defaults/cleanup: %v %+v", err, ok)
	}
}
