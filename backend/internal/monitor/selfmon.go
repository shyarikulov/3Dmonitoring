package monitor

import (
	"context"
	"fmt"

	"infra3d/internal/alerts"
)

// Self-monitoring: alerts about the monitoring platform itself (type system_*).
// They have no device and are always source=real.

type qfAction int

const (
	qfNone qfAction = iota
	qfOpen
	qfResolve
)

// queueFullTracker turns per-interval "skipped because the queue was full" deltas
// (one observation per 5 s stats tick) into open/resolve decisions with hysteresis,
// so a single burst does not raise an alert and a brief calm does not clear it.
type queueFullTracker struct {
	busy, calm int
	open       bool
}

const (
	qfOpenAfter    = 12 // 1 minute of consecutive skipping
	qfResolveAfter = 60 // 5 minutes without any skip
)

func (q *queueFullTracker) observe(skippedDelta int64) qfAction {
	if skippedDelta > 0 {
		q.busy++
		q.calm = 0
		if !q.open && q.busy >= qfOpenAfter {
			q.open = true
			return qfOpen
		}
		return qfNone
	}
	q.busy = 0
	q.calm++
	if q.open && q.calm >= qfResolveAfter {
		q.open = false
		return qfResolve
	}
	return qfNone
}

// topologyFailLimit consecutive failed runs open system_topology_failed.
const topologyFailLimit = 3

// topologyFailed reports whether a finished run counts as failed: an error, or
// switches to scan but none answered (e.g. SNMP credentials wrong or ACL blocks the worker).
func topologyFailed(err error, st topoStats) bool {
	return err != nil || (st.Switches > 0 && st.OK == 0)
}

func (e *Engine) noteTopologyResult(ctx context.Context, err error, st topoStats) {
	if !topologyFailed(err, st) {
		if e.topoFails.Swap(0) >= topologyFailLimit {
			_ = alerts.ResolveByKey(ctx, e.db, e.rdb, "system:topology_failed", "Topologiya tekshiruvi yana muvaffaqiyatli o'tdi")
		}
		return
	}
	n := e.topoFails.Add(1)
	if n < topologyFailLimit {
		return
	}
	reason := fmt.Sprintf("%d ta switchdan birortasi SNMP orqali javob bermadi", st.Switches)
	if err != nil {
		reason = err.Error()
	}
	title := "Topologiya tekshiruvi ketma-ket muvaffaqiyatsiz"
	_, _, _ = alerts.Open(ctx, e.db, e.rdb, alerts.Alert{DedupKey: "system:topology_failed", Type: "system_topology_failed", Severity: "medium",
		Title: title, Description: fmt.Sprintf("%s (%d marta): %s. Ulanishlar xaritasi eskirgan bo'lishi mumkin.", title, n, reason)})
}
