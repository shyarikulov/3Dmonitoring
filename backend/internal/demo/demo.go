package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/secret"
)

// Options describe where the simulator runs and what to seed.
type Options struct {
	Host      string // simulator hostname on the monitoring network
	Base      int    // first SNMP UDP port
	Interval  int    // poll interval of the simulated devices
	Count     int    // lab mode: number of switches
	Points    int    // lab mode: network points
	Community string
	Mode      string // factory | lab
}

// OptionsFromEnv reads SIM_COMMUNITY / SIM_MODE / SIM_COUNT / DEMO_SIM_HOST.
func OptionsFromEnv() Options {
	o := Options{Host: os.Getenv("DEMO_SIM_HOST"), Base: 20000, Interval: 60, Count: 3000, Points: 600,
		Community: os.Getenv("SIM_COMMUNITY"), Mode: "factory"}
	if o.Host == "" {
		o.Host = "snmpsim"
	}
	if os.Getenv("SIM_MODE") == "lab" {
		o.Mode = "lab"
	}
	if n, err := strconv.Atoi(os.Getenv("SIM_COUNT")); err == nil && n > 0 {
		o.Count = n
	}
	return o
}

var ErrNoSimulator = errors.New("Demo simulyatori ishlamayapti: serverda 'docker compose up -d snmpsim' ni bajaring")

// Enable seeds the simulated factory (replacing any previous demo data) and the simulated
// Uptime Kuma. The simulator must be reachable: demo devices without it would only show
// as offline.
func Enable(ctx context.Context, db *pgxpool.Pool, box *secret.Box, o Options) error {
	if o.Community == "" {
		return errors.New("SIM_COMMUNITY .env faylida sozlanmagan")
	}
	ips, err := net.DefaultResolver.LookupHost(ctx, o.Host)
	if err != nil || len(ips) == 0 {
		return ErrNoSimulator
	}
	if err := probe(ctx, o.Host); err != nil {
		return ErrNoSimulator
	}
	if o.Mode == "lab" {
		err = SeedLab(ctx, db, box, ips[0], o.Base, o.Count, o.Interval, o.Points, o.Community)
	} else {
		err = SeedFactory(ctx, db, box, ips[0], o.Base, o.Interval, o.Community)
	}
	if err != nil {
		return err
	}
	return SeedKuma(ctx, db, box, o.Host, o.Community)
}

// probe: the simulator's Uptime Kuma endpoint answers 401 without a key.
func probe(ctx context.Context, host string) error {
	c := &http.Client{Timeout: 3 * time.Second}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, "3001")+"/metrics", nil)
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Info is the demo status shown in the UI.
type Info struct {
	Enabled   bool       `json:"enabled"`
	Devices   int64      `json:"devices"`
	Buildings int64      `json:"buildings"`
	Alerts    int64      `json:"alerts"`
	State     string     `json:"state"` // idle | working
	Action    string     `json:"action,omitempty"`
	Error     string     `json:"error,omitempty"`
	At        *time.Time `json:"at,omitempty"`
}

// Queue / state keys shared by the API (requests) and the worker (executes).
const (
	CmdQueue = "infra3d:demo:cmd"
	StateKey = "infra3d:demo:state"
)

type state struct {
	State  string    `json:"state"`
	Action string    `json:"action"`
	Error  string    `json:"error,omitempty"`
	At     time.Time `json:"at"`
}

// Status combines what the database holds with the worker's last action.
func Status(ctx context.Context, db *pgxpool.Pool, rdb *redis.Client) (Info, error) {
	var in Info
	err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM devices WHERE is_simulated), (SELECT count(*) FROM buildings WHERE is_simulated),
		(SELECT count(*) FROM alerts WHERE source='simulated' AND status <> 'resolved')`).Scan(&in.Devices, &in.Buildings, &in.Alerts)
	if err != nil {
		return in, err
	}
	in.Enabled = in.Devices > 0 || in.Buildings > 0
	in.State = "idle"
	if b, err := rdb.Get(ctx, StateKey).Bytes(); err == nil {
		var s state
		if json.Unmarshal(b, &s) == nil {
			in.State, in.Action, in.Error = s.State, s.Action, s.Error
			at := s.At
			in.At = &at
			// a worker that died mid-job must not block the switch forever
			if s.State == "working" && time.Since(s.At) > 10*time.Minute {
				in.State, in.Error = "idle", "oldingi amal tugallanmadi (worker qayta ishga tushgan bo'lishi mumkin)"
			}
		}
	}
	return in, nil
}

// Request queues "on" / "off" for the worker and marks the state as working.
func Request(ctx context.Context, rdb *redis.Client, on bool) error {
	action := "off"
	if on {
		action = "on"
	}
	b, _ := json.Marshal(state{State: "working", Action: action, At: time.Now()})
	if err := rdb.Set(ctx, StateKey, b, 0).Err(); err != nil {
		return err
	}
	return rdb.LPush(ctx, CmdQueue, action).Err()
}

// Runner executes demo requests in the worker (the only service on the monitoring
// network, so the only one that can reach the simulator).
type Runner struct {
	DB   *pgxpool.Pool
	RDB  *redis.Client
	Box  *secret.Box
	Opts Options
}

// follow re-points demo devices at the simulator's current address: after a server
// reboot Docker may give the simulator container a different IP.
func (r *Runner) follow(ctx context.Context) {
	ips, err := net.DefaultResolver.LookupHost(ctx, r.Opts.Host)
	if err != nil || len(ips) == 0 {
		return
	}
	tag, err := r.DB.Exec(ctx, `UPDATE devices SET ip=$1::inet WHERE is_simulated AND vendor='infra3d-sim' AND ip <> $1::inet`, ips[0])
	if err == nil && tag.RowsAffected() > 0 {
		slog.Info("demo devices re-pointed to the simulator", "ip", ips[0], "devices", tag.RowsAffected())
	}
}

func (r *Runner) Run(ctx context.Context) {
	r.follow(ctx)
	lastFollow := time.Now()
	for ctx.Err() == nil {
		if time.Since(lastFollow) > 5*time.Minute {
			r.follow(ctx)
			lastFollow = time.Now()
		}
		res, err := r.RDB.BRPop(ctx, 5*time.Second, CmdQueue).Result()
		if err != nil || len(res) < 2 {
			continue
		}
		action := res[1]
		jctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		var jerr error
		switch action {
		case "on":
			jerr = Enable(jctx, r.DB, r.Box, r.Opts)
		case "off":
			jerr = Remove(jctx, r.DB)
		default:
			jerr = fmt.Errorf("noma'lum buyruq %q", action)
		}
		cancel()
		s := state{State: "idle", Action: action, At: time.Now()}
		if jerr != nil {
			s.Error = jerr.Error()
			slog.Error("demo", "action", action, "err", jerr)
		} else {
			slog.Info("demo", "action", action)
		}
		b, _ := json.Marshal(s)
		r.RDB.Set(context.Background(), StateKey, b, 0)
	}
}
