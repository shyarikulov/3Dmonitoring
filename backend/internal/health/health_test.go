package health

import (
	"testing"
	"time"
)

func TestAge(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	if Age(now, time.Time{}, false) != nil {
		t.Fatal("never reported must give nil age")
	}
	if a := Age(now, now.Add(-42*time.Second), true); a == nil || *a != 42 {
		t.Fatalf("age = %v, want 42", a)
	}
	if a := Age(now, now.Add(3*time.Second), true); a == nil || *a != 0 {
		t.Fatalf("clock skew must clamp to 0, got %v", a)
	}
}

func TestStale(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	start := now.Add(-time.Minute)
	cases := []struct {
		name  string
		last  time.Time
		ok    bool
		start time.Time
		want  bool
	}{
		{"fresh", now.Add(-10 * time.Second), true, start, false},
		{"exactly at limit", now.Add(-EngineStale), true, start, false},
		{"past limit", now.Add(-EngineStale - time.Second), true, start, true},
		{"never reported, observer just started", time.Time{}, false, now.Add(-30 * time.Second), false},
		{"never reported, grace elapsed", time.Time{}, false, now.Add(-10 * time.Minute), true},
	}
	for _, c := range cases {
		if got := Stale(now, c.last, c.ok, EngineStale, c.start, 3*time.Minute); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
