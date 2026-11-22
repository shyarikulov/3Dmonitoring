package kuma

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/alerts"
	"infra3d/internal/secret"
)

// SyncQueue receives integration ids for an immediate sync ("Hozir sinxronlash").
const SyncQueue = "infra3d:kuma:sync"

// CertWarnDays: certificates expiring sooner open an alert.
const CertWarnDays = 14

type Syncer struct {
	DB  *pgxpool.Pool
	RDB *redis.Client
	Box *secret.Box
}

type integration struct {
	id       int64
	name     string
	url      string
	key      string
	verify   bool
	interval time.Duration
	sim      bool
	lastSync *time.Time
}

func (s *Syncer) Run(ctx context.Context) {
	go s.serveTests(ctx)
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	manual := map[int64]bool{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for {
			v, err := s.RDB.RPop(ctx, SyncQueue).Result()
			if err != nil {
				break
			}
			id, _ := strconv.ParseInt(v, 10, 64)
			manual[id] = true
		}
		list, err := s.load(ctx)
		if err != nil {
			slog.Error("uptime kuma integrations", "err", err)
			continue
		}
		for _, in := range list {
			if !manual[in.id] && in.lastSync != nil && time.Since(*in.lastSync) < in.interval {
				continue
			}
			delete(manual, in.id)
			sctx, cancel := context.WithTimeout(ctx, time.Minute)
			if err := s.SyncOne(sctx, in); err != nil {
				slog.Warn("uptime kuma sync failed", "integration", in.name, "err", err)
			}
			cancel()
		}
	}
}

func (s *Syncer) load(ctx context.Context) ([]integration, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, name, url, secret_enc, verify_tls, interval_sec, is_simulated, last_sync_at
		FROM integrations WHERE kind='uptime_kuma' AND enabled`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []integration
	for rows.Next() {
		var in integration
		var enc []byte
		var iv int32
		if err := rows.Scan(&in.id, &in.name, &in.url, &enc, &in.verify, &iv, &in.sim, &in.lastSync); err != nil {
			return nil, err
		}
		plain, err := s.Box.Open(enc)
		if err != nil {
			slog.Error("uptime kuma key decrypt failed", "integration", in.id)
			continue
		}
		in.key = string(plain)
		in.interval = time.Duration(iv) * time.Second
		out = append(out, in)
	}
	return out, rows.Err()
}

// SyncOne reads one Kuma instance and stores monitors, samples and alerts.
func (s *Syncer) SyncOne(ctx context.Context, in integration) error {
	c, err := New(in.url, in.key, in.verify)
	if err == nil {
		var ms []Monitor
		if ms, err = c.Monitors(ctx); err == nil {
			err = s.apply(ctx, in, ms)
		}
	}
	if err != nil {
		e := err.Error()
		_, _ = s.DB.Exec(context.Background(), `UPDATE integrations SET last_sync_at=now(), last_error=$2 WHERE id=$1`, in.id, e)
	}
	return err
}

// hostIP returns the IP a monitor checks, if its target is an IP address (for device linking).
func hostIP(target string) (netip.Addr, bool) {
	h := target
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		h = u.Hostname()
	} else if i := strings.LastIndexByte(target, ':'); i > 0 && !strings.Contains(target[:i], ":") {
		h = target[:i]
	}
	a, err := netip.ParseAddr(h)
	return a, err == nil
}

func (s *Syncer) apply(ctx context.Context, in integration, ms []Monitor) error {
	now := time.Now()
	ids := make([]int64, len(ms))
	linked := 0
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		keys := make([]string, 0, len(ms))
		for i, m := range ms {
			var dev *int64
			if ip, ok := hostIP(m.Target); ok {
				var id int64
				if tx.QueryRow(ctx, `SELECT id FROM devices WHERE ip=$1 AND approval='approved' ORDER BY id LIMIT 1`, ip.String()).Scan(&id) == nil {
					dev = &id
					linked++
				}
			}
			if err := tx.QueryRow(ctx, `
				INSERT INTO kuma_monitors (integration_id, mkey, name, type, target, status, response_ms, cert_days, cert_valid, device_id, updated_at, gone)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,false)
				ON CONFLICT (integration_id, mkey) DO UPDATE SET
				  name=EXCLUDED.name, type=EXCLUDED.type, target=EXCLUDED.target,
				  last_change = CASE WHEN kuma_monitors.status <> EXCLUDED.status OR kuma_monitors.gone THEN EXCLUDED.updated_at ELSE kuma_monitors.last_change END,
				  status=EXCLUDED.status, response_ms=EXCLUDED.response_ms, cert_days=EXCLUDED.cert_days, cert_valid=EXCLUDED.cert_valid,
				  device_id=EXCLUDED.device_id, updated_at=EXCLUDED.updated_at, gone=false
				RETURNING id`,
				in.id, m.Key, m.Name, m.Type, nullable(m.Target), m.Status, m.ResponseMs, m.CertDays, m.CertValid, dev, now).Scan(&ids[i]); err != nil {
				return err
			}
			keys = append(keys, m.Key)
		}
		if _, err := tx.Exec(ctx, `UPDATE kuma_monitors SET gone=true WHERE integration_id=$1 AND NOT gone AND NOT (mkey = ANY($2))`, in.id, keys); err != nil {
			return err
		}
		rows := make([][]any, len(ms))
		for i, m := range ms {
			rows[i] = []any{now, ids[i], int16(m.Status), m.ResponseMs}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"kuma_samples"}, []string{"time", "monitor_id", "status", "response_ms"}, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE integrations SET last_sync_at=now(), last_ok_at=now(), last_error=NULL, version='Uptime Kuma',
			hosts_total=$2, hosts_matched=$3 WHERE id=$1`, in.id, len(ms), linked)
		return err
	})
	if err != nil {
		return err
	}
	// alerts outside the transaction: they publish realtime events and notify
	for i, m := range ms {
		var dev *int64
		_ = s.DB.QueryRow(ctx, `SELECT device_id FROM kuma_monitors WHERE id=$1`, ids[i]).Scan(&dev)
		for _, a := range Decide(in.id, ids[i], m) {
			if a.Open {
				_, _, _ = alerts.Open(ctx, s.DB, s.RDB, alerts.Alert{DedupKey: a.Key, DeviceID: dev, Type: a.Type, Severity: a.Severity,
					Title: a.Title, Description: a.Description, Simulated: in.sim})
			} else {
				_ = alerts.ResolveByKey(ctx, s.DB, s.RDB, a.Key, a.Description)
			}
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Action is an alert to open (Open) or resolve for one monitor.
type Action struct {
	Open                bool
	Key, Type, Severity string
	Title, Description  string
}

// Decide maps a monitor's state to alert actions. Down opens, Up resolves; pending and
// maintenance change nothing (Kuma itself is still deciding / the outage is planned).
// A certificate expiring within CertWarnDays opens a separate alert.
func Decide(integrationID, monitorID int64, m Monitor) []Action {
	key := fmt.Sprintf("kuma:%d:%d", integrationID, monitorID)
	var out []Action
	switch m.Status {
	case Down:
		t := fmt.Sprintf("Uptime Kuma: %s ishlamayapti", m.Name)
		desc := t
		if m.Target != "" {
			desc += " (" + m.Target + ")"
		}
		out = append(out, Action{Open: true, Key: key, Type: "kuma_down", Severity: "high", Title: t, Description: desc})
	case Up:
		out = append(out, Action{Key: key, Description: "Uptime Kuma: yana ishlayapti"})
	}
	ck := key + ":cert"
	if m.CertDays != nil && *m.CertDays < CertWarnDays {
		t := fmt.Sprintf("Uptime Kuma: %s sertifikati %d kunda tugaydi", m.Name, *m.CertDays)
		if *m.CertDays < 0 {
			t = fmt.Sprintf("Uptime Kuma: %s sertifikati muddati o'tgan", m.Name)
		}
		out = append(out, Action{Open: true, Key: ck, Type: "kuma_cert", Severity: "medium", Title: t, Description: t})
	} else if m.CertDays != nil {
		out = append(out, Action{Key: ck, Description: "Sertifikat yangilandi"})
	}
	return out
}

// TestQueue relays "Sinov" (connection test) requests from the API to the worker: the API
// container is deliberately not on the monitoring network, the worker is.
const TestQueue = "infra3d:kuma:test"

// TestResult is what the worker answers for one connection test.
type TestResult struct {
	Monitors int    `json:"monitors"`
	Error    string `json:"error,omitempty"`
}

func (s *Syncer) serveTests(ctx context.Context) {
	for ctx.Err() == nil {
		res, err := s.RDB.BRPop(ctx, 5*time.Second, TestQueue).Result()
		if err != nil || len(res) < 2 {
			continue
		}
		req := res[1]
		var id int64
		_, _ = fmt.Sscanf(req, "%d:", &id)
		out := TestResult{}
		var u string
		var enc []byte
		var verify bool
		if err := s.DB.QueryRow(ctx, `SELECT url, secret_enc, verify_tls FROM integrations WHERE id=$1 AND kind='uptime_kuma'`, id).Scan(&u, &enc, &verify); err != nil {
			out.Error = "integratsiya topilmadi"
		} else if key, err := s.Box.Open(enc); err != nil {
			out.Error = "kalitni ochib bo'lmadi"
		} else if c, err := New(u, string(key), verify); err != nil {
			out.Error = err.Error()
		} else {
			tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			ms, err := c.Monitors(tctx)
			cancel()
			if err != nil {
				out.Error = err.Error()
			} else {
				out.Monitors = len(ms)
			}
		}
		b, _ := json.Marshal(out)
		k := TestQueue + ":res:" + req
		s.RDB.LPush(ctx, k, b)
		s.RDB.Expire(ctx, k, 2*time.Minute)
	}
}
