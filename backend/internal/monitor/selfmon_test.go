package monitor

import (
	"errors"
	"testing"
)

func TestQueueFullTrackerHysteresis(t *testing.T) {
	var q queueFullTracker
	for i := 1; i < qfOpenAfter; i++ {
		if a := q.observe(5); a != qfNone {
			t.Fatalf("tick %d: opened too early", i)
		}
	}
	if a := q.observe(5); a != qfOpen {
		t.Fatalf("want open after %d busy ticks, got %v", qfOpenAfter, a)
	}
	if a := q.observe(5); a != qfNone {
		t.Fatal("must not reopen while open")
	}
	// short calm, then busy again: stays open, no resolve
	for i := 0; i < qfResolveAfter-1; i++ {
		if a := q.observe(0); a != qfNone {
			t.Fatalf("calm tick %d: resolved too early", i)
		}
	}
	q.observe(1)
	for i := 1; i < qfResolveAfter; i++ {
		q.observe(0)
	}
	if a := q.observe(0); a != qfResolve {
		t.Fatalf("want resolve after %d calm ticks, got %v", qfResolveAfter, a)
	}
}

func TestQueueFullTrackerBurstDoesNotOpen(t *testing.T) {
	var q queueFullTracker
	for round := 0; round < 10; round++ {
		for i := 0; i < qfOpenAfter-1; i++ {
			if q.observe(3) != qfNone {
				t.Fatal("burst shorter than the threshold must not open")
			}
		}
		q.observe(0)
	}
}

func TestTopologyFailed(t *testing.T) {
	cases := []struct {
		err  error
		st   topoStats
		want bool
	}{
		{nil, topoStats{}, false},                   // nothing to scan is not a failure
		{nil, topoStats{Switches: 5, OK: 1}, false}, // partial success
		{nil, topoStats{Switches: 5, OK: 0}, true},  // no switch answered
		{errors.New("db down"), topoStats{}, true},  // error
	}
	for i, c := range cases {
		if got := topologyFailed(c.err, c.st); got != c.want {
			t.Errorf("case %d: got %v want %v", i, got, c.want)
		}
	}
}
