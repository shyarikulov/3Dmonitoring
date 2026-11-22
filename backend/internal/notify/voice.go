package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"infra3d/internal/brand"
	"infra3d/internal/realtime"
	"infra3d/internal/sipcall"
)

// Phone calls through the PBX. A call can take minutes (ringing, escalation to the next
// person), so voice deliveries never run inside Cycle: they go to a queue served by one
// goroutine, one call at a time (the PBX extension is a single line).

// dial is replaceable in tests.
var dial = sipcall.Call

// RoundPause is the wait before going through the number list again.
var RoundPause = 30 * time.Second

func (n *Notifier) enqueueVoice(ctx context.Context, o outgoing) {
	if n.voice == nil { // tests / no loop: synchronous
		n.escalate(ctx, o)
		return
	}
	select {
	case n.voice <- o:
	default:
		e := "qo'ng'iroq navbati to'la (64 ta), bu hodisa uchun qo'ng'iroq qilinmadi"
		_, _ = n.DB.Exec(ctx, `INSERT INTO notify_log (channel_id, rule_id, alert_ids, kind, status, error, message) VALUES ($1,$2,$3,$4,'failed',$5,$6)`,
			o.ch.id, o.rule, o.ids, o.kind, e, o.msg.Text)
	}
}

func (n *Notifier) voiceLoop(ctx context.Context) {
	for {
		var first outgoing
		select {
		case <-ctx.Done():
			return
		case first = <-n.voice:
		}
		// several alerts waiting for the same channel = one call, not a call per alert
		batch := map[int64][]outgoing{first.ch.id: {first}}
	drain:
		for {
			select {
			case o := <-n.voice:
				batch[o.ch.id] = append(batch[o.ch.id], o)
			default:
				break drain
			}
		}
		ids := make([]int64, 0, len(batch))
		for id := range batch {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			n.escalate(ctx, mergeVoice(batch[id]))
		}
	}
}

func mergeVoice(os []outgoing) outgoing {
	if len(os) == 1 {
		return os[0]
	}
	m := os[0]
	seen := map[int64]bool{}
	var ids []int64
	var texts []string
	for _, o := range os {
		for _, id := range o.ids {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		texts = append(texts, o.msg.Text)
	}
	m.ids = ids
	m.kind = "digest"
	m.msg = Message{Subject: fmt.Sprintf("%d ta hodisa", len(ids)), Text: strings.Join(texts, "\n\n")}
	return m
}

// stillOpen: is any of the alerts still waiting for someone (not acknowledged / resolved)?
func (n *Notifier) stillOpen(ctx context.Context, ids []int64) bool {
	var c int
	if err := n.DB.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE id = ANY($1) AND status='open'`, ids).Scan(&c); err != nil {
		return true // cannot tell: better one call too many than a missed one
	}
	return c > 0
}

// escalate calls the responsible staff in order, Rounds times, until someone acknowledges
// (presses 1) or, when acknowledgement is not required, simply answers.
func (n *Notifier) escalate(ctx context.Context, o outgoing) {
	cfg := o.ch.cfg
	app := brand.Name(ctx, n.DB)
	rounds := max(cfg.Rounds, 1)
	var lines []string
	done, stopped, reached := false, false, false
	who := ""
	loc := n.Loc
	if loc == nil {
		loc = time.Local
	}
outer:
	for r := 0; r < rounds; r++ {
		if r > 0 {
			select {
			case <-ctx.Done():
				break outer
			case <-time.After(RoundPause):
			}
		}
		for _, num := range cfg.Numbers {
			if ctx.Err() != nil {
				break outer
			}
			if len(o.ids) > 0 && !n.stillOpen(ctx, o.ids) {
				lines = append(lines, "Hodisa tizimda tasdiqlangan yoki yopilgan: qo'ng'iroqlar to'xtatildi")
				stopped = true
				break outer
			}
			res := dial(ctx, cfg.SIP(app), num, sipcall.CallOpts{
				Ring: time.Duration(cfg.RingSec) * time.Second, WantAck: cfg.RequireAck, Prompt: o.ch.audio,
			})
			line := fmt.Sprintf("%s · %s · %s", time.Now().In(loc).Format("15:04:05"), num, res.Outcome)
			if res.Outcome == sipcall.Failed && res.Detail != "" {
				line += ": " + res.Detail
			}
			lines = append(lines, line)
			reached = reached || res.Outcome != sipcall.Failed
			if res.Outcome == sipcall.Acked {
				done, who = true, num
				break outer
			}
			if res.Outcome == sipcall.Answered && !cfg.RequireAck {
				done = true
				break outer
			}
		}
	}
	if who != "" && len(o.ids) > 0 {
		n.ackByPhone(ctx, o.ids, who)
	}
	status, emsg := "sent", (*string)(nil)
	if !done && !stopped {
		status = "failed"
		e := "Hech kim tasdiqlamadi"
		if !cfg.RequireAck {
			e = "Hech kim javob bermadi"
		}
		if len(lines) > 0 && !reached { // never got through to a phone: technical failure
			e = "Qo'ng'iroq amalga oshmadi: " + lines[len(lines)-1]
		}
		emsg = &e
		slog.Warn("voice escalation failed", "channel", o.ch.id, "alerts", o.ids)
	}
	text := o.msg.Text + "\n\nQo'ng'iroqlar:\n" + strings.Join(lines, "\n")
	bg, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = n.DB.Exec(bg, `INSERT INTO notify_log (channel_id, rule_id, alert_ids, kind, status, error, message) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		o.ch.id, o.rule, o.ids, o.kind, status, emsg, text)
}

// ackByPhone acknowledges the alerts on behalf of whoever pressed 1.
func (n *Notifier) ackByPhone(ctx context.Context, ids []int64, number string) {
	rows, err := n.DB.Query(ctx, `UPDATE alerts SET status='acknowledged' WHERE id = ANY($1) AND status='open' RETURNING id`, ids)
	if err != nil {
		slog.Error("phone ack", "err", err)
		return
	}
	var acked []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			acked = append(acked, id)
		}
	}
	rows.Close()
	for _, id := range acked {
		_, _ = n.DB.Exec(ctx, `INSERT INTO alert_history (alert_id, username, action, note) VALUES ($1,$2,'acknowledged',$3)`,
			id, "telefon "+number, "Qo'ng'iroqda 1 tugmasi bosildi")
		if n.RDB != nil {
			realtime.Publish(ctx, n.RDB, "alert", map[string]any{"id": id, "action": "acknowledged"})
		}
	}
}

// TestVoice calls the first number once and plays the prompt (no escalation, no ack).
func TestVoice(ctx context.Context, c Config, prompt []int16, app string) error {
	if len(c.Numbers) == 0 {
		return errors.New("raqam kiritilmagan")
	}
	ring := time.Duration(min(c.RingSec, 25)) * time.Second
	res := dial(ctx, c.SIP(app), c.Numbers[0], sipcall.CallOpts{Ring: ring, MaxTalk: 12 * time.Second, Prompt: prompt})
	switch res.Outcome {
	case sipcall.Answered, sipcall.Acked:
		return nil
	case sipcall.NoAnswer, sipcall.Busy:
		return fmt.Errorf("ATS ulanishi ishlaydi, lekin %s %s", c.Numbers[0], res.Outcome)
	}
	return errors.New(res.Detail)
}
