package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/brand"
	"infra3d/internal/health"
	"infra3d/internal/secret"
	"infra3d/internal/sipcall"
)

var sevRank = map[string]int{"info": 0, "low": 1, "medium": 2, "high": 3, "critical": 4}

var sevLabel = map[string]string{"critical": "🔴 KRITIK", "high": "🟠 YUQORI", "medium": "🟡 O'RTA", "low": "🔵 PAST", "info": "⚪ MA'LUMOT"}

var typeLabel = map[string]string{
	"desktop": "Kompyuter", "laptop": "Noutbuk", "windows_server": "Windows server", "linux_server": "Linux server",
	"switch": "Switch", "router": "Router", "firewall": "Firewall", "access_point": "Wi-Fi nuqta", "ip_phone": "IP telefon",
	"ip_camera": "IP kamera", "nvr": "NVR", "printer": "Printer", "ups": "UPS", "storage": "Saqlash tizimi",
	"smtp_server": "SMTP server", "iot": "IoT", "other": "Boshqa",
}

// AlertInfo is an alert enriched with everything a technician needs to act on it.
type AlertInfo struct {
	ID         int64
	Type       string
	Severity   string
	Title      string
	RootCause  *string
	Status     string
	Simulated  bool
	FirstAt    time.Time
	ResolvedAt *time.Time
	DeviceID   *int64
	DeviceName *string
	DeviceType *string
	DeviceIP   *string
	BuildingID *int64
	FloorID    *int64
	Location   *string
	Uplink     *string        // "SW-ACC-12, port Gi0/7"
	Children   int            // grouped downstream alerts
	ChildTypes map[string]int // device type -> count
}

type Rule struct {
	ID               int64
	Name             string
	ChannelID        int64
	MinSeverity      string
	DeviceTypes      []string
	BuildingID       *int64
	FloorID          *int64
	NotifyResolved   bool
	RepeatMin        int
	IncludeSimulated bool
}

// Matches decides whether a rule applies to an alert.
func (r Rule) Matches(a AlertInfo) bool {
	if sevRank[a.Severity] < sevRank[r.MinSeverity] {
		return false
	}
	if a.Simulated && !r.IncludeSimulated {
		return false
	}
	if len(r.DeviceTypes) > 0 {
		ok := false
		if a.DeviceType != nil {
			for _, t := range r.DeviceTypes {
				if t == *a.DeviceType {
					ok = true
					break
				}
			}
		}
		// an upstream switch failure that knocked out matching devices is relevant too
		for t := range a.ChildTypes {
			for _, rt := range r.DeviceTypes {
				if t == rt {
					ok = true
				}
			}
		}
		if !ok {
			return false
		}
	}
	if r.BuildingID != nil && (a.BuildingID == nil || *a.BuildingID != *r.BuildingID) {
		return false
	}
	if r.FloorID != nil && (a.FloorID == nil || *a.FloorID != *r.FloorID) {
		return false
	}
	return true
}

func deref(p *string, d string) string {
	if p == nil || *p == "" {
		return d
	}
	return *p
}

func dur(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d daq", int(d.Minutes()))
	}
	return fmt.Sprintf("%d soat %d daq", int(d.Hours()), int(d.Minutes())%60)
}

// Format renders one alert as a plain-text message.
func Format(kind string, a AlertInfo, publicURL string, loc *time.Location) Message {
	var b strings.Builder
	prefix := ""
	if a.Simulated {
		prefix = "[SIMULYATSIYA] "
	}
	head := sevLabel[a.Severity]
	switch kind {
	case "resolved":
		head = "✅ TIKLANDI"
	case "reminder":
		head = "⏰ ESLATMA · " + head
	}
	fmt.Fprintf(&b, "%s%s: %s\n", prefix, head, a.Title)
	if a.DeviceName != nil {
		fmt.Fprintf(&b, "Qurilma: %s", *a.DeviceName)
		if a.DeviceType != nil {
			fmt.Fprintf(&b, " (%s)", deref(&[]string{typeLabel[*a.DeviceType]}[0], *a.DeviceType))
		}
		if a.DeviceIP != nil {
			fmt.Fprintf(&b, " · IP %s", *a.DeviceIP)
		}
		b.WriteString("\n")
	}
	if a.Location != nil && *a.Location != "" {
		fmt.Fprintf(&b, "Joy: %s\n", *a.Location)
	} else if a.DeviceID != nil {
		b.WriteString("Joy: rejaga joylashtirilmagan\n")
	}
	if a.Uplink != nil {
		fmt.Fprintf(&b, "Ulanish: %s\n", *a.Uplink)
	}
	if kind != "resolved" {
		if a.RootCause != nil {
			fmt.Fprintf(&b, "Sabab: %s\n", *a.RootCause)
		}
		if a.Children > 0 {
			parts := make([]string, 0, len(a.ChildTypes))
			keys := make([]string, 0, len(a.ChildTypes))
			for t := range a.ChildTypes {
				keys = append(keys, t)
			}
			sort.Strings(keys)
			for _, t := range keys {
				l := typeLabel[t]
				if l == "" {
					l = t
				}
				parts = append(parts, fmt.Sprintf("%s: %d", strings.ToLower(l), a.ChildTypes[t]))
			}
			fmt.Fprintf(&b, "Ta'sirlangan: %d ta qurilma (%s)\n", a.Children, strings.Join(parts, ", "))
		}
	}
	fmt.Fprintf(&b, "Boshlangan: %s\n", a.FirstAt.In(loc).Format("2006-01-02 15:04:05"))
	if kind == "resolved" && a.ResolvedAt != nil {
		fmt.Fprintf(&b, "Tiklangan: %s (davomiyligi %s)\n", a.ResolvedAt.In(loc).Format("2006-01-02 15:04:05"), dur(a.ResolvedAt.Sub(a.FirstAt)))
	} else if kind == "reminder" {
		fmt.Fprintf(&b, "Davom etmoqda: %s, hali tasdiqlanmagan\n", dur(time.Since(a.FirstAt)))
	}
	if publicURL != "" {
		fmt.Fprintf(&b, "Havola: %s/alerts?id=%d\n", strings.TrimRight(publicURL, "/"), a.ID)
	}
	subj := strings.TrimSpace(strings.SplitN(b.String(), "\n", 2)[0]) // first line already carries the [SIMULYATSIYA] prefix
	return Message{Subject: subj, Text: strings.TrimSpace(b.String()), Payload: map[string]any{"event": kind, "alert": a}}
}

// Digest renders many alerts as one message (storm protection).
func Digest(as []AlertInfo, publicURL string) Message {
	var b strings.Builder
	sim := false
	bySev := map[string]int{}
	for _, a := range as {
		bySev[a.Severity]++
		sim = sim || a.Simulated
	}
	prefix := ""
	if sim {
		prefix = "[SIMULYATSIYA] "
	}
	fmt.Fprintf(&b, "%s⚠️ %d ta yangi hodisa", prefix, len(as))
	for _, s := range []string{"critical", "high", "medium", "low", "info"} {
		if bySev[s] > 0 {
			fmt.Fprintf(&b, " · %s %d", strings.ToLower(strings.Fields(sevLabel[s])[1]), bySev[s])
		}
	}
	b.WriteString("\n")
	sort.SliceStable(as, func(i, j int) bool { return sevRank[as[i].Severity] > sevRank[as[j].Severity] })
	for i, a := range as {
		if i == 15 {
			fmt.Fprintf(&b, "… yana %d ta\n", len(as)-15)
			break
		}
		line := "• " + a.Title
		if a.Location != nil && *a.Location != "" {
			line += " — " + *a.Location
		}
		if a.Children > 0 {
			line += fmt.Sprintf(" (+%d ta bog'liq)", a.Children)
		}
		b.WriteString(line + "\n")
	}
	if publicURL != "" {
		fmt.Fprintf(&b, "Barchasi: %s/alerts\n", strings.TrimRight(publicURL, "/"))
	}
	return Message{Subject: fmt.Sprintf("%s%d ta yangi hodisa", prefix, len(as)), Text: strings.TrimSpace(b.String()), Payload: map[string]any{"event": "digest", "alerts": as}}
}

const DigestThreshold = 10

// ---------------- loop ----------------

type Notifier struct {
	DB  *pgxpool.Pool
	RDB *redis.Client
	Box *secret.Box
	Loc *time.Location

	voice chan outgoing // phone calls (see voice.go); nil = synchronous
}

type channel struct {
	id    int64
	kind  string
	cfg   Config
	audio []int16 // voice: recorded prompt (8 kHz), nil = built-in alarm tone
}

const testQueue = "infra3d:notify:test"

// RequestTest asks the worker to send a test message through a channel and waits for the
// outcome. Returns the delivery error text ("" = delivered).
func RequestTest(ctx context.Context, rdb *redis.Client, channelID int64) (string, error) {
	req := fmt.Sprintf("%d:%d", channelID, time.Now().UnixNano())
	if err := rdb.LPush(ctx, testQueue, req).Err(); err != nil {
		return "", err
	}
	res, err := rdb.BLPop(ctx, 55*time.Second, testQueue+":res:"+req).Result()
	if err != nil {
		return "", fmt.Errorf("natija olinmadi")
	}
	return strings.TrimPrefix(res[1], "ok"), nil
}

func (n *Notifier) serveTests(ctx context.Context) {
	for ctx.Err() == nil {
		res, err := n.RDB.BRPop(ctx, 5*time.Second, testQueue).Result()
		if err != nil || len(res) < 2 {
			continue
		}
		req := res[1]
		var id int64
		fmt.Sscanf(req, "%d:", &id)
		out := "ok"
		var kind string
		var enc, audio []byte
		var c Config
		if err := n.DB.QueryRow(ctx, `SELECT kind, config_enc, voice_audio FROM notify_channels WHERE id=$1`, id).Scan(&kind, &enc, &audio); err != nil {
			out = "kanal topilmadi"
		} else if plain, err := n.Box.Open(enc); err != nil || json.Unmarshal(plain, &c) != nil {
			out = "kanal sozlamasini ochib bo'lmadi"
		} else {
			sctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			var err error
			if kind == "voice" {
				err = TestVoice(sctx, c, sipcall.PCMFromBytes(audio), brand.Name(ctx, n.DB))
			} else {
				err = Test(sctx, kind, c, brand.Name(ctx, n.DB))
			}
			cancel()
			status, emsg := "sent", (*string)(nil)
			if err != nil {
				status, out = "failed", err.Error()
				emsg = &out
			}
			_, _ = n.DB.Exec(ctx, `INSERT INTO notify_log (channel_id, kind, status, error, message) VALUES ($1,'test',$2,$3,'Sinov xabari')`, id, status, emsg)
		}
		key := testQueue + ":res:" + req
		n.RDB.LPush(ctx, key, out)
		n.RDB.Expire(ctx, key, 2*time.Minute)
	}
}

func (n *Notifier) Run(ctx context.Context) {
	if n.Loc == nil {
		n.Loc = time.Local
	}
	if n.RDB != nil {
		go n.serveTests(ctx)
	}
	n.voice = make(chan outgoing, 64)
	go n.voiceLoop(ctx)
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	health.Beat(ctx, n.RDB, health.Notifier, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := n.Cycle(ctx); err != nil && ctx.Err() == nil {
				slog.Error("notifier cycle", "err", err)
			}
			// a cycle that returned (even with an error) proves the loop is not stuck
			health.Beat(ctx, n.RDB, health.Notifier, time.Now())
		}
	}
}

const infoSelect = `
	SELECT a.id, a.type, a.severity, a.title, a.root_cause, a.status, a.source='simulated', a.first_at, a.resolved_at,
	       d.id, d.name, d.type, host(d.ip), d.building_id, d.floor_id,
	       NULLIF(concat_ws(' / ', b.name, f.name, NULLIF(concat_ws(' ', r.number, r.name), '')), ''),
	       (SELECT sw.name || COALESCE(', port ' || l.b_port_name, '') FROM effective_links l JOIN devices sw ON sw.id=l.b_device_id WHERE l.a_device_id=d.id),
	       (SELECT COALESCE(jsonb_object_agg(t, c), '{}') FROM (
	            SELECT cd.type AS t, count(*) AS c FROM alerts ca JOIN devices cd ON cd.id=ca.device_id
	            WHERE ca.parent_alert_id=a.id AND ca.status <> 'resolved' GROUP BY cd.type) x)
	FROM alerts a
	LEFT JOIN devices d ON d.id=a.device_id
	LEFT JOIN buildings b ON b.id=d.building_id
	LEFT JOIN floors f ON f.id=d.floor_id
	LEFT JOIN rooms r ON r.id=d.room_id`

func (n *Notifier) load(ctx context.Context, where string, args ...any) ([]AlertInfo, error) {
	rows, err := n.DB.Query(ctx, infoSelect+" WHERE "+where+" ORDER BY a.first_at LIMIT 500", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertInfo
	for rows.Next() {
		var a AlertInfo
		var child []byte
		if err := rows.Scan(&a.ID, &a.Type, &a.Severity, &a.Title, &a.RootCause, &a.Status, &a.Simulated, &a.FirstAt, &a.ResolvedAt,
			&a.DeviceID, &a.DeviceName, &a.DeviceType, &a.DeviceIP, &a.BuildingID, &a.FloorID, &a.Location, &a.Uplink, &child); err != nil {
			return nil, err
		}
		a.ChildTypes = map[string]int{}
		_ = json.Unmarshal(child, &a.ChildTypes)
		for _, c := range a.ChildTypes {
			a.Children += c
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (n *Notifier) setup(ctx context.Context) (hold int, publicURL string, rules []Rule, chans map[int64]channel, err error) {
	var pu *string
	if err = n.DB.QueryRow(ctx, `SELECT hold_sec, public_url FROM notify_settings WHERE id=1`).Scan(&hold, &pu); err != nil {
		return
	}
	if pu != nil {
		publicURL = *pu
	}
	chans = map[int64]channel{}
	crows, err := n.DB.Query(ctx, `SELECT id, kind, config_enc, voice_audio FROM notify_channels WHERE enabled`)
	if err != nil {
		return
	}
	for crows.Next() {
		var c channel
		var enc, audio []byte
		if crows.Scan(&c.id, &c.kind, &enc, &audio) != nil {
			continue
		}
		if len(audio) > 0 {
			c.audio = sipcall.PCMFromBytes(audio)
		}
		plain, e := n.Box.Open(enc)
		if e != nil || json.Unmarshal(plain, &c.cfg) != nil {
			slog.Error("notify channel decrypt failed", "channel", c.id)
			continue
		}
		chans[c.id] = c
	}
	crows.Close()
	rrows, err := n.DB.Query(ctx, `SELECT id, name, channel_id, min_severity, device_types, building_id, floor_id, notify_resolved, repeat_min, include_simulated
		FROM notify_rules WHERE enabled`)
	if err != nil {
		return
	}
	for rrows.Next() {
		var r Rule
		var rep int32
		if rrows.Scan(&r.ID, &r.Name, &r.ChannelID, &r.MinSeverity, &r.DeviceTypes, &r.BuildingID, &r.FloorID, &r.NotifyResolved, &rep, &r.IncludeSimulated) == nil {
			r.RepeatMin = int(rep)
			if _, ok := chans[r.ChannelID]; ok {
				rules = append(rules, r)
			}
		}
	}
	rrows.Close()
	return
}

type outgoing struct {
	ch   channel
	rule *int64
	kind string
	ids  []int64
	msg  Message
}

// Cycle processes due notifications once. Every processed alert is marked so a restart
// never re-sends, and alerts that resolved inside the hold window are never sent (flaps).
func (n *Notifier) Cycle(ctx context.Context) error {
	hold, publicURL, rules, chans, err := n.setup(ctx)
	if err != nil {
		return err
	}
	// flaps: resolved before anyone was told -> nothing to say
	if _, err := n.DB.Exec(ctx, `UPDATE alerts SET notified_at=now(), resolved_notified_at=now()
		WHERE notified_at IS NULL AND status='resolved'`); err != nil {
		return err
	}
	// grouped children: their parent's message covers them
	if _, err := n.DB.Exec(ctx, `UPDATE alerts c SET notified_at=now() FROM alerts p
		WHERE c.notified_at IS NULL AND c.parent_alert_id=p.id AND p.status <> 'resolved'`); err != nil {
		return err
	}
	var out []outgoing

	opened, err := n.load(ctx, `a.notified_at IS NULL AND a.status <> 'resolved' AND a.first_at < now() - make_interval(secs => $1)`, hold)
	if err != nil {
		return err
	}
	out = append(out, n.plan("opened", opened, rules, chans, publicURL)...)

	resolved, err := n.load(ctx, `a.resolved_notified_at IS NULL AND a.status='resolved' AND a.notified_at IS NOT NULL`)
	if err != nil {
		return err
	}
	var resRules []Rule
	for _, r := range rules {
		if r.NotifyResolved {
			resRules = append(resRules, r)
		}
	}
	var resSend []AlertInfo
	for _, a := range resolved {
		var parent *int64
		_ = n.DB.QueryRow(ctx, `SELECT parent_alert_id FROM alerts WHERE id=$1`, a.ID).Scan(&parent)
		if parent == nil {
			resSend = append(resSend, a)
		}
	}
	out = append(out, n.plan("resolved", resSend, resRules, chans, publicURL)...)

	var remind []AlertInfo
	var remRules []Rule
	for _, r := range rules {
		if r.RepeatMin > 0 {
			remRules = append(remRules, r)
		}
	}
	if len(remRules) > 0 {
		cand, err := n.load(ctx, `a.status='open' AND a.parent_alert_id IS NULL AND a.notified_at IS NOT NULL
			AND COALESCE(a.last_reminder_at, a.notified_at) < now() - interval '5 minutes'`)
		if err != nil {
			return err
		}
		for _, a := range cand {
			var last time.Time
			_ = n.DB.QueryRow(ctx, `SELECT COALESCE(last_reminder_at, notified_at) FROM alerts WHERE id=$1`, a.ID).Scan(&last)
			for _, r := range remRules {
				if r.Matches(a) && time.Since(last) >= time.Duration(r.RepeatMin)*time.Minute {
					remind = append(remind, a)
					break
				}
			}
		}
		var due []Rule
		for _, r := range remRules {
			due = append(due, r)
		}
		out = append(out, n.plan("reminder", remind, due, chans, publicURL)...)
	}

	// mark first (at-most-once): a crash must not cause a notification storm on restart
	mark := func(sql string, as []AlertInfo) {
		if len(as) == 0 {
			return
		}
		ids := make([]int64, len(as))
		for i, a := range as {
			ids[i] = a.ID
		}
		if _, err := n.DB.Exec(ctx, sql, ids); err != nil {
			slog.Error("notifier mark", "err", err)
		}
	}
	mark(`UPDATE alerts SET notified_at=now() WHERE id = ANY($1)`, opened)
	mark(`UPDATE alerts SET resolved_notified_at=now() WHERE id = ANY($1)`, resolved)
	mark(`UPDATE alerts SET last_reminder_at=now() WHERE id = ANY($1)`, remind)

	for _, o := range out {
		if o.ch.kind == "voice" {
			// "it works again" is not worth waking someone up: resolutions never ring a phone
			if o.kind != "resolved" {
				n.enqueueVoice(ctx, o)
			}
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		err := Send(sctx, o.ch.kind, o.ch.cfg, o.msg)
		cancel()
		status, emsg := "sent", (*string)(nil)
		if err != nil {
			status = "failed"
			e := err.Error()
			emsg = &e
			slog.Warn("notification failed", "channel", o.ch.id, "kind", o.kind, "err", e)
		}
		_, _ = n.DB.Exec(ctx, `INSERT INTO notify_log (channel_id, rule_id, alert_ids, kind, status, error, message) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			o.ch.id, o.rule, o.ids, o.kind, status, emsg, o.msg.Text)
	}
	return nil
}

// plan maps alerts to channels (one message per alert per channel, deduplicated across
// rules) and collapses bursts into a digest.
func (n *Notifier) plan(kind string, as []AlertInfo, rules []Rule, chans map[int64]channel, publicURL string) []outgoing {
	perCh := map[int64][]AlertInfo{}
	ruleOf := map[int64]int64{}
	seen := map[[2]int64]bool{}
	for _, a := range as {
		for _, r := range rules {
			if !r.Matches(a) {
				continue
			}
			k := [2]int64{r.ChannelID, a.ID}
			if seen[k] {
				continue
			}
			seen[k] = true
			perCh[r.ChannelID] = append(perCh[r.ChannelID], a)
			ruleOf[r.ChannelID] = r.ID
		}
	}
	var out []outgoing
	ids := func(xs []AlertInfo) []int64 {
		r := make([]int64, len(xs))
		for i, x := range xs {
			r[i] = x.ID
		}
		return r
	}
	chIDs := make([]int64, 0, len(perCh))
	for id := range perCh {
		chIDs = append(chIDs, id)
	}
	sort.Slice(chIDs, func(i, j int) bool { return chIDs[i] < chIDs[j] })
	for _, cid := range chIDs {
		list := perCh[cid]
		rid := ruleOf[cid]
		if kind == "opened" && len(list) > DigestThreshold {
			out = append(out, outgoing{ch: chans[cid], rule: &rid, kind: "digest", ids: ids(list), msg: Digest(list, publicURL)})
			continue
		}
		for _, a := range list {
			out = append(out, outgoing{ch: chans[cid], rule: &rid, kind: kind, ids: []int64{a.ID}, msg: Format(kind, a, publicURL, n.Loc)})
		}
	}
	return out
}

// Test sends a test message through a channel configuration.
func Test(ctx context.Context, kind string, c Config, app string) error {
	return Send(ctx, kind, c, Message{
		Subject: app + ": sinov xabari",
		Text:    "✅ " + app + " monitoring: sinov xabari.\nBu kanal orqali hodisalar haqida avtomatik xabar yuboriladi.\nVaqt: " + time.Now().Format("2006-01-02 15:04:05"),
		Payload: map[string]any{"event": "test"},
	})
}
