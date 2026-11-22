// Package notify delivers alert notifications (Telegram, e-mail, webhook, PBX phone call).
// Channel secrets are stored encrypted and never leave the backend.
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"infra3d/internal/sipcall"
)

// Config is the decrypted channel configuration (one struct for all kinds).
type Config struct {
	// telegram
	BotToken string `json:"bot_token,omitempty"`
	ChatID   string `json:"chat_id,omitempty"`
	APIBase  string `json:"api_base,omitempty"` // default https://api.telegram.org (override: proxy / tests)
	// email
	Host       string   `json:"host,omitempty"`
	Port       int      `json:"port,omitempty"`
	Username   string   `json:"username,omitempty"`
	Password   string   `json:"password,omitempty"`
	From       string   `json:"from,omitempty"`
	To         []string `json:"to,omitempty"`
	Security   string   `json:"security,omitempty"` // starttls | tls | none
	SkipVerify bool     `json:"skip_verify,omitempty"`
	// webhook
	URL    string `json:"url,omitempty"`
	Secret string `json:"secret,omitempty"`
	// voice (phone call through the PBX as a SIP extension)
	SipHost     string   `json:"sip_host,omitempty"`
	SipPort     int      `json:"sip_port,omitempty"`
	SipUser     string   `json:"sip_user,omitempty"`
	SipPassword string   `json:"sip_password,omitempty"`
	Numbers     []string `json:"numbers,omitempty"`     // responsible staff, called in this order
	RingSec     int      `json:"ring_sec,omitempty"`    // per attempt
	Rounds      int      `json:"rounds,omitempty"`      // how many times to go through the list
	RequireAck  bool     `json:"require_ack,omitempty"` // keep calling until someone presses 1
}

var sipUserRe = regexp.MustCompile(`^[A-Za-z0-9_.+-]{1,64}$`)

var (
	tokenRe  = regexp.MustCompile(`^\d{5,12}:[A-Za-z0-9_-]{30,64}$`)
	chatIDRe = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z0-9_]{5,64})$`)
	hostRe   = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`)
)

// Validate normalizes and checks a configuration for the given kind.
func (c *Config) Validate(kind string) error {
	switch kind {
	case "telegram":
		c.BotToken, c.ChatID = strings.TrimSpace(c.BotToken), strings.TrimSpace(c.ChatID)
		if !tokenRe.MatchString(c.BotToken) {
			return errors.New("Telegram bot token formati noto'g'ri (123456:ABC...)")
		}
		if !chatIDRe.MatchString(c.ChatID) {
			return errors.New("Chat ID raqam (guruh uchun -100...) yoki @kanal bo'lsin")
		}
		if c.APIBase != "" {
			if err := checkHTTPURL(c.APIBase); err != nil {
				return err
			}
		}
		c.clear("telegram")
	case "email":
		c.Host = strings.TrimSpace(c.Host)
		if !hostRe.MatchString(c.Host) {
			return errors.New("SMTP server manzili noto'g'ri")
		}
		if c.Port == 0 {
			c.Port = 587
		}
		if c.Port < 1 || c.Port > 65535 {
			return errors.New("SMTP port noto'g'ri")
		}
		if c.Security == "" {
			c.Security = "starttls"
		}
		if c.Security != "starttls" && c.Security != "tls" && c.Security != "none" {
			return errors.New("Xavfsizlik: starttls, tls yoki none")
		}
		if _, err := mail.ParseAddress(c.From); err != nil {
			return errors.New("Jo'natuvchi (From) manzili noto'g'ri")
		}
		if len(c.To) == 0 || len(c.To) > 20 {
			return errors.New("1–20 ta qabul qiluvchi manzil kiriting")
		}
		for i, t := range c.To {
			a, err := mail.ParseAddress(strings.TrimSpace(t))
			if err != nil {
				return fmt.Errorf("Qabul qiluvchi manzil noto'g'ri: %q", t)
			}
			c.To[i] = a.Address
		}
		c.clear("email")
	case "webhook":
		if err := checkHTTPURL(c.URL); err != nil {
			return err
		}
		c.clear("webhook")
	case "voice":
		c.SipHost = strings.TrimSpace(c.SipHost)
		if !hostRe.MatchString(c.SipHost) {
			return errors.New("ATS manzili noto'g'ri (IP yoki host nomi)")
		}
		if c.SipPort == 0 {
			c.SipPort = 5060
		}
		if c.SipPort < 1 || c.SipPort > 65535 {
			return errors.New("SIP port noto'g'ri")
		}
		c.SipUser = strings.TrimSpace(c.SipUser)
		if !sipUserRe.MatchString(c.SipUser) {
			return errors.New("Extension (abonent raqami) noto'g'ri")
		}
		if c.SipPassword == "" || len(c.SipPassword) > 128 {
			return errors.New("Extension SIP parolini kiriting")
		}
		if len(c.Numbers) == 0 || len(c.Numbers) > 10 {
			return errors.New("1–10 ta mas'ul xodim raqamini kiriting")
		}
		seen := map[string]bool{}
		nums := c.Numbers[:0]
		for _, n := range c.Numbers {
			n = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(n)
			if n == "" || seen[n] {
				continue
			}
			if !sipcall.NumberRe.MatchString(n) {
				return fmt.Errorf("Raqam noto'g'ri: %q (faqat raqamlar, boshida + bo'lishi mumkin)", n)
			}
			seen[n] = true
			nums = append(nums, n)
		}
		if len(nums) == 0 {
			return errors.New("1–10 ta mas'ul xodim raqamini kiriting")
		}
		c.Numbers = nums
		if c.RingSec == 0 {
			c.RingSec = 30
		}
		if c.RingSec < 10 || c.RingSec > 90 {
			return errors.New("Jiringlash vaqti 10–90 soniya")
		}
		if c.Rounds == 0 {
			c.Rounds = 2
		}
		if c.Rounds < 1 || c.Rounds > 5 {
			return errors.New("Takrorlash 1–5 marta")
		}
		c.clear("voice")
	default:
		return errors.New("noto'g'ri kanal turi")
	}
	return nil
}

func (c *Config) clear(kind string) {
	if kind != "telegram" {
		c.BotToken, c.ChatID, c.APIBase = "", "", ""
	}
	if kind != "email" {
		c.Host, c.Port, c.Username, c.Password, c.From, c.To, c.Security, c.SkipVerify = "", 0, "", "", "", nil, "", false
	}
	if kind != "webhook" {
		c.URL, c.Secret = "", ""
	}
	if kind != "voice" {
		c.SipHost, c.SipPort, c.SipUser, c.SipPassword, c.Numbers, c.RingSec, c.Rounds, c.RequireAck = "", 0, "", "", nil, 0, 0, false
	}
}

// SIP returns the PBX extension configuration of a voice channel.
func (c Config) SIP(app string) sipcall.Config {
	return sipcall.Config{Server: c.SipHost, Port: c.SipPort, User: c.SipUser, Password: c.SipPassword, Display: app + " NOC"}
}

func checkHTTPURL(s string) error {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return errors.New("URL http(s)://host/... ko'rinishida bo'lsin (login/parolsiz)")
	}
	return nil
}

// MergeSecrets keeps stored secrets when the admin submits an edit without re-entering them.
func (c *Config) MergeSecrets(old Config) {
	if c.BotToken == "" {
		c.BotToken = old.BotToken
	}
	if c.Password == "" {
		c.Password = old.Password
	}
	if c.Secret == "" {
		c.Secret = old.Secret
	}
	if c.URL == "" {
		c.URL = old.URL
	}
	if c.SipPassword == "" {
		c.SipPassword = old.SipPassword
	}
}

func mask(s string) string {
	if len(s) <= 4 {
		return "••••"
	}
	return "••••" + s[len(s)-4:]
}

// Public is the configuration safe to show in the UI (no secrets).
func (c Config) Public(kind string) map[string]any {
	switch kind {
	case "telegram":
		return map[string]any{"chat_id": c.ChatID, "bot_token": mask(c.BotToken), "api_base": c.APIBase}
	case "email":
		return map[string]any{"host": c.Host, "port": c.Port, "username": c.Username, "has_password": c.Password != "",
			"from": c.From, "to": c.To, "security": c.Security, "skip_verify": c.SkipVerify}
	case "webhook":
		u, _ := url.Parse(c.URL)
		shown := ""
		if u != nil {
			shown = u.Scheme + "://" + u.Host + "/…"
		}
		return map[string]any{"url": shown, "has_secret": c.Secret != ""}
	case "voice":
		return map[string]any{"sip_host": c.SipHost, "sip_port": c.SipPort, "sip_user": c.SipUser, "has_password": c.SipPassword != "",
			"numbers": c.Numbers, "ring_sec": c.RingSec, "rounds": c.Rounds, "require_ack": c.RequireAck}
	}
	return map[string]any{}
}

// Message is one notification. Text is plain text (Telegram + e-mail body).
type Message struct {
	Subject string
	Text    string
	Payload any // webhook JSON body
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

// Send delivers a message with up to 3 attempts.
func Send(ctx context.Context, kind string, c Config, m Message) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		switch kind {
		case "telegram":
			err = sendTelegram(ctx, c, m)
		case "email":
			err = sendEmail(ctx, c, m)
		case "webhook":
			err = sendWebhook(ctx, c, m)
		case "voice":
			return permanent{errors.New("qo'ng'iroq kanali Notifier navbati orqali ishlaydi")}
		default:
			return errors.New("unknown channel kind")
		}
		var perm permanent
		if err == nil || errors.As(err, &perm) {
			return err
		}
	}
	return err
}

type permanent struct{ error }

func sendTelegram(ctx context.Context, c Config, m Message) error {
	base := c.APIBase
	if base == "" {
		base = "https://api.telegram.org"
	}
	text := m.Text
	if len(text) > 4000 {
		text = text[:4000] + "\n…"
	}
	body, _ := json.Marshal(map[string]any{"chat_id": c.ChatID, "text": text, "disable_web_page_preview": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/bot"+c.BotToken+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		// never include the URL (it contains the bot token) in errors/logs
		return errors.New("Telegram API'ga ulanib bo'lmadi")
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&r)
	if !r.OK {
		e := fmt.Errorf("Telegram xatosi: HTTP %d %s", resp.StatusCode, r.Description)
		if resp.StatusCode == 400 || resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404 {
			return permanent{e}
		}
		return e
	}
	return nil
}

func sendWebhook(ctx context.Context, c Config, m Message) error {
	payload := m.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"subject": m.Subject, "text": m.Text, "data": payload, "sent_at": time.Now().UTC()})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return permanent{err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "infra3d-notifier/1.0")
	if c.Secret != "" {
		h := hmac.New(sha256.New, []byte(c.Secret))
		h.Write(body)
		req.Header.Set("X-Infra3d-Signature", "sha256="+hex.EncodeToString(h.Sum(nil)))
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return errors.New("webhook manziliga ulanib bo'lmadi")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		e := fmt.Errorf("webhook HTTP %d", resp.StatusCode)
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 429 {
			return permanent{e}
		}
		return e
	}
	return nil
}

func sendEmail(ctx context.Context, c Config, m Message) error {
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	tlsCfg := &tls.Config{ServerName: c.Host, InsecureSkipVerify: c.SkipVerify, MinVersion: tls.VersionTLS12} //nolint:gosec // admin opt-in for internal relays
	d := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if c.Security == "tls" {
		conn, err = tls.DialWithDialer(&d, "tcp", addr, tlsCfg)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("SMTP serverga ulanib bo'lmadi: %s", addr)
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("SMTP: %w", err)
	}
	defer cl.Close()
	if c.Security == "starttls" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return permanent{errors.New("SMTP server STARTTLS ni qo'llamaydi (security=none tanlang yoki serverni sozlang)")}
		}
		if err := cl.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return permanent{errors.New("SMTP autentifikatsiya xatosi")}
		}
	}
	from, _ := mail.ParseAddress(c.From)
	if err := cl.Mail(from.Address); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	for _, t := range c.To {
		if err := cl.Rcpt(t); err != nil {
			return fmt.Errorf("RCPT TO %s: %w", t, err)
		}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	subj := strings.NewReplacer("\r", " ", "\n", " ").Replace(m.Subject)
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\nX-Mailer: infra3d\r\n\r\n",
		from.String(), strings.Join(c.To, ", "), mimeWord(subj), time.Now().Format(time.RFC1123Z))
	b.WriteString(strings.ReplaceAll(m.Text, "\n", "\r\n"))
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

// mimeWord encodes non-ASCII subjects (RFC 2047, B-encoding).
func mimeWord(s string) string { return mime.BEncoding.Encode("UTF-8", s) }
