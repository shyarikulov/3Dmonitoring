package monitor

import (
	"testing"
	"time"
)

func TestBreaker(t *testing.T) {
	var b breaker
	now := time.Now()
	base := time.Minute
	b.failure(now, base)
	b.failure(now, base)
	if !b.allow(now) {
		t.Fatal("breaker opened too early")
	}
	b.failure(now, base) // 3rd failure opens
	if b.allow(now.Add(30 * time.Second)) {
		t.Fatal("breaker should be open")
	}
	if !b.allow(now.Add(base)) {
		t.Fatal("breaker should half-open after backoff")
	}
	for i := 0; i < 20; i++ {
		b.failure(now, base)
	}
	if b.openUntil.Sub(now) != maxBackoff {
		t.Fatalf("backoff not capped: %v", b.openUntil.Sub(now))
	}
	b.success()
	if !b.allow(now) || b.fails != 0 {
		t.Fatal("success did not reset")
	}
}

func TestJitterBounds(t *testing.T) {
	d := 60 * time.Second
	for i := 0; i < 1000; i++ {
		j := jitter(d)
		if j < 54*time.Second || j > 66*time.Second {
			t.Fatalf("jitter out of bounds: %v", j)
		}
	}
}

func TestDeriveStatus(t *testing.T) {
	cases := []struct {
		name string
		in   pollOutcome
		want string
	}{
		{"nothing enabled", pollOutcome{}, "unmonitored"},
		{"icmp ok", pollOutcome{icmpTried: true, icmpUp: true}, "online"},
		{"icmp lossy", pollOutcome{icmpTried: true, icmpUp: true, loss: 40}, "degraded"},
		{"icmp down", pollOutcome{icmpTried: true}, "offline"},
		{"icmp ok snmp fail", pollOutcome{icmpTried: true, icmpUp: true, snmpTried: true}, "degraded"},
		{"snmp only ok", pollOutcome{snmpTried: true, snmpUp: true}, "online"},
		{"tcp partial", pollOutcome{tcpTried: 2, tcpUp: 1}, "degraded"},
		{"tcp none", pollOutcome{tcpTried: 2}, "offline"},
	}
	for _, c := range cases {
		if got := c.in.status(); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}
