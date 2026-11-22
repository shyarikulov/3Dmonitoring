// Package health keeps heartbeats of the platform's own background loops
// (monitoring dispatcher, notifier) so that a stalled worker is detected
// by the container healthcheck, by the API watchdog and by an optional
// external dead-man receiver.
package health

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Heartbeat keys. Values are unix seconds of the last completed loop iteration.
// TTL is long on purpose: a missing key means "never reported", an old value
// means "stopped at that time" and lets the UI say for how long.
const (
	Engine   = "infra3d:hb:engine"
	Notifier = "infra3d:hb:notifier"
	ttl      = 7 * 24 * time.Hour
)

// Limits after which a loop is considered stalled. The engine dispatcher ticks
// every 200 ms and the stats loop publishes every 5 s; the notifier cycles every
// 10 s but one cycle may legitimately wait on slow SMTP/Telegram timeouts.
const (
	EngineStale   = 60 * time.Second
	NotifierStale = 5 * time.Minute
)

// Beat records that the loop behind key was alive at t.
func Beat(ctx context.Context, rdb *redis.Client, key string, t time.Time) {
	if rdb == nil {
		return
	}
	_ = rdb.Set(ctx, key, strconv.FormatInt(t.Unix(), 10), ttl).Err()
}

// Last returns when the loop behind key last reported; ok=false if it never did.
func Last(ctx context.Context, rdb *redis.Client, key string) (time.Time, bool, error) {
	v, err := rdb.Get(ctx, key).Result()
	if err == redis.Nil {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	sec, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return time.Time{}, false, nil
	}
	return time.Unix(sec, 0), true, nil
}

// Age is the number of whole seconds since last; nil when the loop never reported.
func Age(now, last time.Time, ok bool) *int64 {
	if !ok {
		return nil
	}
	a := int64(now.Sub(last) / time.Second)
	if a < 0 {
		a = 0
	}
	return &a
}

// Stale reports whether a loop that last reported at last (ok=false: never) is
// past limit. A loop that never reported is stale only once grace has elapsed
// since the observer started, so a fresh install is not flagged before the worker boots.
func Stale(now, last time.Time, ok bool, limit time.Duration, observerStart time.Time, grace time.Duration) bool {
	if !ok {
		return now.Sub(observerStart) > grace
	}
	return now.Sub(last) > limit
}
