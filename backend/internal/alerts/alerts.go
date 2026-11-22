// Package alerts opens, deduplicates and resolves alerts.
package alerts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/realtime"
)

type Alert struct {
	DedupKey    string
	DeviceID    *int64
	Type        string
	Severity    string
	Title       string
	Description string
	RootCause   *string
	ParentID    *int64 // alert of the upstream failure this one is caused by
	Simulated   bool
}

// Open creates an alert or, if an unresolved alert with the same key exists,
// increments its occurrence counter (deduplication).
func Open(ctx context.Context, db *pgxpool.Pool, rdb *redis.Client, a Alert) (int64, bool, error) {
	src := "real"
	if a.Simulated {
		src = "simulated"
	}
	var id int64
	var inserted bool
	err := db.QueryRow(ctx, `
		INSERT INTO alerts (dedup_key, device_id, type, severity, title, description, root_cause, source, parent_alert_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (dedup_key) WHERE status <> 'resolved'
		DO UPDATE SET occurrences = alerts.occurrences + 1, last_at = now(),
		              root_cause = COALESCE(EXCLUDED.root_cause, alerts.root_cause),
		              parent_alert_id = COALESCE(EXCLUDED.parent_alert_id, alerts.parent_alert_id)
		RETURNING id, (xmax = 0)`,
		a.DedupKey, a.DeviceID, a.Type, a.Severity, a.Title, a.Description, a.RootCause, src, a.ParentID).Scan(&id, &inserted)
	if err != nil {
		return 0, false, err
	}
	if inserted {
		_, _ = db.Exec(ctx, `INSERT INTO alert_history (alert_id, action, note) VALUES ($1,'opened',$2)`, id, a.Description)
		realtime.Publish(ctx, rdb, "alert", map[string]any{"id": id, "action": "opened", "severity": a.Severity, "title": a.Title, "device_id": a.DeviceID, "source": src})
	}
	return id, inserted, nil
}

// ResolveByKey auto-resolves the open alert with this key, if any.
func ResolveByKey(ctx context.Context, db *pgxpool.Pool, rdb *redis.Client, key, note string) error {
	var id int64
	err := db.QueryRow(ctx, `
		UPDATE alerts SET status='resolved', resolved_at=now(),
		       resolution_notes = COALESCE(resolution_notes, $2)
		WHERE dedup_key=$1 AND status <> 'resolved' RETURNING id`, key, note).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, _ = db.Exec(ctx, `INSERT INTO alert_history (alert_id, action, note) VALUES ($1,'auto_resolved',$2)`, id, note)
	realtime.Publish(ctx, rdb, "alert", map[string]any{"id": id, "action": "resolved"})
	return nil
}

func SeverityFor(criticality string) string {
	switch criticality {
	case "critical":
		return "critical"
	case "high":
		return "high"
	case "low":
		return "low"
	default:
		return "medium"
	}
}
