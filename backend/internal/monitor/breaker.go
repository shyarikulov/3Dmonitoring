package monitor

import (
	"math/rand/v2"
	"time"
)

// breaker is a per-device circuit breaker: after 3 consecutive failures the device
// is polled with exponential backoff (capped) so dead devices cost almost nothing.
type breaker struct {
	fails     int
	openUntil time.Time
}

const maxBackoff = 10 * time.Minute

func (b *breaker) allow(now time.Time) bool { return !now.Before(b.openUntil) }

func (b *breaker) success() {
	b.fails = 0
	b.openUntil = time.Time{}
}

func (b *breaker) failure(now time.Time, base time.Duration) {
	b.fails++
	if b.fails < 3 {
		return
	}
	shift := b.fails - 3
	if shift > 10 {
		shift = 10
	}
	back := base << shift
	if back > maxBackoff || back <= 0 {
		back = maxBackoff
	}
	b.openUntil = now.Add(back)
}

// jitter spreads polls ±10% so thousands of devices never fire in lockstep.
func jitter(d time.Duration) time.Duration {
	j := int64(d) / 10
	if j <= 0 {
		return d
	}
	return d + time.Duration(rand.Int64N(2*j)-j)
}
