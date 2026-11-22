package health

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/alerts"
)

// Grace before a loop that never reported is treated as stalled.
const startGrace = 3 * time.Minute

// Inside the worker process a stalled loop is fatal: the process exits and
// Docker's restart policy starts a fresh one (a plain unhealthy status does not restart).
const (
	engineFatal   = 2 * time.Minute
	notifierFatal = 15 * time.Minute
)

// WorkerWatchdog exits the worker via exit() when the scheduler or the notifier stops advancing.
func WorkerWatchdog(ctx context.Context, rdb *redis.Client, lastDispatch func() time.Time, exit func(reason string)) {
	start := time.Now()
	const every = 15 * time.Second
	t := time.NewTicker(every)
	defer t.Stop()
	prev := start
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			// the whole process was suspended (docker pause, host sleep): every loop is
			// equally behind, so give them one interval to catch up instead of exiting
			suspended := now.Sub(prev) > 2*every
			prev = now
			if suspended {
				continue
			}
			d := lastDispatch()
			if Stale(now, d, !d.IsZero(), engineFatal, start, startGrace) {
				exit(fmt.Sprintf("monitoring scheduler stalled (last pass %s)", fmtLast(d)))
				return
			}
			n, ok, err := Last(ctx, rdb, Notifier)
			if err == nil && Stale(now, n, ok, notifierFatal, start, startGrace) {
				exit(fmt.Sprintf("notifier stalled (last cycle %s)", fmtLast(n)))
				return
			}
		}
	}
}

func fmtLast(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.UTC().Format(time.RFC3339)
}

// WorkerHealthy is the container healthcheck for the worker: both loops reported recently.
func WorkerHealthy(ctx context.Context, rdb *redis.Client) error {
	now := time.Now()
	for _, c := range []struct {
		key   string
		limit time.Duration
	}{{Engine, EngineStale}, {Notifier, NotifierStale}} {
		last, ok, err := Last(ctx, rdb, c.key)
		if err != nil {
			return fmt.Errorf("redis: %w", err)
		}
		if !ok {
			return fmt.Errorf("%s: no heartbeat yet", c.key)
		}
		if age := now.Sub(last); age > c.limit {
			return fmt.Errorf("%s: last heartbeat %s ago", c.key, age.Round(time.Second))
		}
	}
	return nil
}

// DeadMan calls url every interval while healthy() holds. The external receiver
// (e.g. an HTTP push monitor in Zabbix/Uptime Kuma) raises its own alert when
// calls stop, which covers the case where this platform cannot notify anyone.
// The URL often carries a token, so it is never logged.
func DeadMan(ctx context.Context, url string, interval time.Duration, healthy func() bool) {
	if url == "" {
		return
	}
	c := &http.Client{Timeout: 10 * time.Second}
	t := time.NewTicker(interval)
	defer t.Stop()
	fails := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !healthy() {
				continue // silence is the signal
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				slog.Error("heartbeat: invalid HEARTBEAT_URL")
				return
			}
			req.Header.Set("User-Agent", "infra3d-heartbeat")
			resp, err := c.Do(req)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode >= 300 {
					err = fmt.Errorf("status %d", resp.StatusCode)
				}
			}
			if err != nil {
				fails++
				if fails == 1 || fails%12 == 0 {
					slog.Warn("heartbeat delivery failed", "fails", fails, "err", redact(err))
				}
				continue
			}
			fails = 0
		}
	}
}

// redact drops the URL that net/http embeds in transport errors.
func redact(err error) string {
	type unwrap interface{ Unwrap() error }
	if u, ok := err.(unwrap); ok && u.Unwrap() != nil {
		return u.Unwrap().Error()
	}
	return err.Error()
}

// APIWatch runs in the API process and opens system alerts when the worker's
// loops stop reporting, so operators see it in the alert list even though the
// notifier (which lives in the worker) cannot send anything.
func APIWatch(ctx context.Context, db *pgxpool.Pool, rdb *redis.Client) {
	start := time.Now()
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	checks := []struct {
		key, dedup, typ, title string
		limit                  time.Duration
		severity               string
	}{
		{Engine, "system:worker_down", "system_worker_down", "Monitoring worker javob bermayapti", 90 * time.Second, "critical"},
		{Notifier, "system:notifier_down", "system_notifier_down", "Bildirishnoma xizmati to'xtagan", NotifierStale, "high"},
	}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			for _, c := range checks {
				last, ok, err := Last(ctx, rdb, c.key)
				if err != nil {
					continue // redis down: the API itself is degraded, nothing reliable to say
				}
				if Stale(now, last, ok, c.limit, start, startGrace) {
					desc := c.title + ": hech qachon signal bermagan."
					if ok {
						desc = fmt.Sprintf("%s: oxirgi signal %s oldin (%s). Qurilmalar holati yangilanmayapti va xabarlar yuborilmayapti. `docker compose ps worker` va `docker compose logs worker` ni tekshiring.",
							c.title, now.Sub(last).Round(time.Second), last.Format("2006-01-02 15:04:05"))
					}
					_, _, _ = alerts.Open(ctx, db, rdb, alerts.Alert{DedupKey: c.dedup, Type: c.typ, Severity: c.severity, Title: c.title, Description: desc})
				} else if ok {
					_ = alerts.ResolveByKey(ctx, db, rdb, c.dedup, "Signal qayta kela boshladi")
				}
			}
		}
	}
}
