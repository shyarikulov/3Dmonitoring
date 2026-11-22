package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// offlineTypes are the alert types produced for an unreachable device.
var offlineTypes = []string{"device_offline", "camera_offline", "nvr_failure", "phone_offline"}

// PortFacts is what we know about the switch port a device is plugged into.
type PortFacts struct {
	Linked     bool
	Switch     string
	SwitchOK   bool // switch online/degraded
	Fresh      bool // switch polled recently, so port state is current
	Port       string
	Oper       string // up | down | lowerLayerDown | notPresent | "" (unknown)
	Admin      string
	Source     string
	Confidence string
}

// ExplainPort turns port evidence into a root cause sentence. Empty = no evidence, no claim.
func ExplainPort(f PortFacts) string {
	if !f.Linked {
		return ""
	}
	where := fmt.Sprintf("%s, port %s", f.Switch, orQ(f.Port))
	if f.Confidence == "low" {
		where += " (ulanish past ishonchlilik bilan aniqlangan)"
	}
	switch {
	case !f.SwitchOK:
		return fmt.Sprintf("Ulangan switch %s ham javob bermayapti", f.Switch)
	case !f.Fresh || f.Oper == "":
		return fmt.Sprintf("Ulanish: %s. Port holati hozircha ma'lum emas (switch SNMP ma'lumoti yangi emas)", where)
	case f.Admin == "down":
		return fmt.Sprintf("%s administrativ o'chirilgan (shutdown)", where)
	case f.Oper == "down" || f.Oper == "lowerLayerDown" || f.Oper == "notPresent":
		return fmt.Sprintf("%s: link yo'q — kabel uzilgan, PoE/quvvat yo'q yoki qurilma o'chgan", where)
	case f.Oper == "up":
		return fmt.Sprintf("%s faol (link bor), lekin qurilma javob bermayapti — IP sozlamasi, dasturiy osilish yoki qurilmaning ichki nosozligi", where)
	}
	return fmt.Sprintf("Ulanish: %s, port holati: %s", where, f.Oper)
}

func orQ(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

type ancestor struct {
	id      int64
	name    string
	status  string
	alertID *int64
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func ancestors(ctx context.Context, db querier, id int64) ([]ancestor, error) {
	rows, err := db.Query(ctx, `
		WITH RECURSIVE up(dev, depth, seen) AS (
			SELECT $1::bigint, 0, ARRAY[$1::bigint]
			UNION ALL
			SELECT l.b_device_id, up.depth + 1, up.seen || l.b_device_id
			FROM up JOIN effective_links l ON l.a_device_id = up.dev
			WHERE up.depth < 12 AND NOT l.b_device_id = ANY(up.seen))
		SELECT d.id, d.name, d.status,
		       (SELECT a.id FROM alerts a WHERE a.dedup_key = 'device_offline:' || d.id AND a.status <> 'resolved')
		FROM up JOIN devices d ON d.id = up.dev WHERE up.depth > 0 ORDER BY up.depth`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ancestor
	for rows.Next() {
		var a ancestor
		if err := rows.Scan(&a.id, &a.name, &a.status, &a.alertID); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func portFacts(ctx context.Context, db querier, id int64) PortFacts {
	var f PortFacts
	var swStatus string
	var lastSeen *time.Time
	var interval int32
	var port, oper, admin *string
	err := db.QueryRow(ctx, `
		SELECT sw.name, sw.status, sw.last_seen, sw.poll_interval_sec, l.b_port_name, i.oper_status, i.admin_status, l.source, l.confidence
		FROM effective_links l JOIN devices sw ON sw.id = l.b_device_id
		LEFT JOIN interfaces i ON i.device_id = l.b_device_id AND i.if_index = l.b_port
		WHERE l.a_device_id = $1`, id).Scan(&f.Switch, &swStatus, &lastSeen, &interval, &port, &oper, &admin, &f.Source, &f.Confidence)
	if err != nil {
		return f
	}
	f.Linked = true
	f.SwitchOK = swStatus == "online" || swStatus == "degraded"
	f.Fresh = lastSeen != nil && time.Since(*lastSeen) < 2*time.Duration(interval)*time.Second+30*time.Second
	if port != nil {
		f.Port = *port
	}
	if oper != nil {
		f.Oper = *oper
	}
	if admin != nil {
		f.Admin = *admin
	}
	return f
}

// RootCause explains why a device is unreachable using only evidence:
// nearest offline ancestor (switch chain) > own switch port state > legacy network point.
// It returns the explanation and the alert of the failed ancestor (to group under), if any.
func RootCause(ctx context.Context, db querier, id int64) (*string, *int64) {
	anc, err := ancestors(ctx, db, id)
	if err == nil {
		for _, a := range anc {
			if a.status == "offline" {
				s := fmt.Sprintf("Yuqoridagi tarmoq qurilmasi '%s' offline — bu qurilma unga bog'liq (ulanish zanjiri bo'yicha)", a.name)
				return &s, a.alertID
			}
		}
	}
	if s := ExplainPort(portFacts(ctx, db, id)); s != "" {
		return &s, nil
	}
	var swName string
	if db.QueryRow(ctx, `SELECT sw.name FROM network_points np JOIN devices sw ON sw.id = np.switch_device_id
		WHERE np.connected_device_id=$1 AND sw.status='offline' LIMIT 1`, id).Scan(&swName) == nil {
		s := fmt.Sprintf("Ulangan switch '%s' ham offline (network point bog'lanishi bo'yicha)", swName)
		return &s, nil
	}
	return nil, nil
}

// adoptChildren groups the open offline alerts of every device downstream of `id`
// under its alert, so one switch failure produces one notification.
func adoptChildren(ctx context.Context, db *pgxpool.Pool, id, alertID int64, name string) (int64, error) {
	tag, err := db.Exec(ctx, `
		WITH RECURSIVE dn(dev, depth, seen) AS (
			SELECT $1::bigint, 0, ARRAY[$1::bigint]
			UNION ALL
			SELECT l.a_device_id, dn.depth + 1, dn.seen || l.a_device_id
			FROM dn JOIN effective_links l ON l.b_device_id = dn.dev
			WHERE dn.depth < 12 AND NOT l.a_device_id = ANY(dn.seen))
		UPDATE alerts a SET parent_alert_id = $2,
			root_cause = format('Yuqoridagi tarmoq qurilmasi ''%s'' offline — bu qurilma unga bog''liq (ulanish zanjiri bo''yicha)', $3::text)
		FROM dn
		WHERE dn.depth > 0 AND a.device_id = dn.dev AND a.status <> 'resolved' AND a.type = ANY($4) AND a.id <> $2
		  AND (a.parent_alert_id IS NULL OR a.parent_alert_id <> $2)`, id, alertID, name, offlineTypes)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// refreshPortCause updates the root cause of an open offline alert when the port the device is
// plugged into changes state (e.g. switch poll arrives after the device poll).
func refreshPortCause(ctx context.Context, db *pgxpool.Pool, switchID int64, ifIndex int) {
	var devID int64
	if db.QueryRow(ctx, `SELECT a_device_id FROM effective_links WHERE b_device_id=$1 AND b_port=$2 LIMIT 1`, switchID, ifIndex).Scan(&devID) != nil {
		return
	}
	rc, parent := RootCause(ctx, db, devID)
	if rc == nil {
		return
	}
	_, _ = db.Exec(ctx, `UPDATE alerts SET root_cause=$2, parent_alert_id=COALESCE($3, parent_alert_id)
		WHERE dedup_key=$1 AND status <> 'resolved'`, fmt.Sprintf("device_offline:%d", devID), *rc, parent)
}
