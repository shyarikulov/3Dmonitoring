package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"infra3d/internal/api"
	"infra3d/internal/auth"
	"infra3d/internal/config"
	"infra3d/internal/demo"
	"infra3d/internal/health"
	"infra3d/internal/kuma"
	"infra3d/internal/monitor"
	"infra3d/internal/notify"
	"infra3d/internal/realtime"
	"infra3d/internal/secret"
	"infra3d/internal/sipcall"
	"infra3d/internal/snmpsim"
	"infra3d/internal/store"
	"infra3d/internal/zabbix"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if len(os.Args) < 2 {
		fmt.Println("usage: infra3d api|worker|migrate|healthcheck|snmpsim|seed-sim")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "api":
		err = runAPI(ctx)
	case "worker":
		err = runWorker(ctx)
	case "migrate":
		err = runMigrate(ctx)
	case "healthcheck":
		if len(os.Args) > 2 && os.Args[2] == "worker" {
			err = workerHealthcheck()
		} else {
			err = healthcheck()
		}
	case "snmpsim":
		err = runSim(ctx, os.Args[2:])
	case "seed-sim":
		err = seedSim(ctx, os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func deps(ctx context.Context, cfg config.Config, maxConns int32) (*secret.Box, *redis.Client, func(), error) {
	box, err := secret.New(cfg.SecretKey)
	if err != nil {
		return nil, nil, nil, err
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, PoolSize: 50})
	for i := 0; i < 60; i++ {
		if err = rdb.Ping(ctx).Err(); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("redis: %w", err)
	}
	return box, rdb, func() { rdb.Close() }, nil
}

func runMigrate(ctx context.Context) error {
	cfg := config.Load()
	db, err := store.Open(ctx, cfg.DatabaseURL, 4)
	if err != nil {
		return err
	}
	defer db.Close()
	return store.Migrate(ctx, db)
}

func runAPI(ctx context.Context) error {
	cfg := config.Load()
	box, rdb, closeR, err := deps(ctx, cfg, 40)
	if err != nil {
		return err
	}
	defer closeR()
	db, err := store.Open(ctx, cfg.DatabaseURL, 40)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := store.Migrate(ctx, db); err != nil {
		return err
	}
	if err := bootstrapAdmin(ctx, cfg, db); err != nil {
		return err
	}
	hub := realtime.NewHub()
	go hub.Run(ctx, rdb)
	go health.APIWatch(ctx, db, rdb)
	srv := &api.Server{DB: db, RDB: rdb, Sess: auth.NewManager(rdb), Box: box, Cfg: cfg, Hub: hub}
	hs := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	slog.Info("api listening", "addr", cfg.ListenAddr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func runWorker(ctx context.Context) error {
	cfg := config.Load()
	box, rdb, closeR, err := deps(ctx, cfg, 30)
	if err != nil {
		return err
	}
	defer closeR()
	db, err := store.Open(ctx, cfg.DatabaseURL, 30)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := store.Migrate(ctx, db); err != nil {
		return err
	}
	eng := monitor.NewEngine(db, rdb, box, cfg)
	go func() {
		if err := eng.RunSyslog(ctx, cfg.SyslogAddr); err != nil {
			slog.Error("syslog receiver", "err", err)
		}
	}()
	go func() {
		if err := eng.RunTraps(ctx, cfg.TrapAddr); err != nil && ctx.Err() == nil {
			slog.Error("trap receiver", "err", err)
		}
	}()
	loc, err := time.LoadLocation(os.Getenv("TZ"))
	if err != nil {
		loc = time.Local
	}
	go (&notify.Notifier{DB: db, RDB: rdb, Box: box, Loc: loc}).Run(ctx)
	go (&zabbix.Syncer{DB: db, RDB: rdb, Box: box}).Run(ctx)
	go (&kuma.Syncer{DB: db, RDB: rdb, Box: box}).Run(ctx)
	go (&demo.Runner{DB: db, RDB: rdb, Box: box, Opts: demo.OptionsFromEnv()}).Run(ctx)
	go health.WorkerWatchdog(ctx, rdb, eng.LastDispatch, func(reason string) {
		slog.Error("watchdog: exiting so the container is restarted", "reason", reason)
		os.Exit(1)
	})
	if cfg.HeartbeatURL != "" {
		go health.DeadMan(ctx, cfg.HeartbeatURL, time.Duration(cfg.HeartbeatMinutes)*time.Minute, func() bool {
			return health.WorkerHealthy(ctx, rdb) == nil
		})
		slog.Info("dead-man heartbeat enabled", "every_min", cfg.HeartbeatMinutes)
	}
	slog.Info("worker started", "workers", cfg.Workers, "queue", cfg.QueueSize)
	eng.Run(ctx)
	return nil
}

// workerHealthcheck: the worker is healthy only while its scheduler and notifier loops keep reporting.
func workerHealthcheck() error {
	cfg := config.Load()
	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword})
	defer rdb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return health.WorkerHealthy(ctx, rdb)
}

func healthcheck() error {
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:8080/api/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func runSim(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("snmpsim", flag.ExitOnError)
	host := fs.String("host", "0.0.0.0", "listen host")
	base := fs.Int("base-port", 20000, "first UDP port")
	count := fs.Int("count", 3000, "number of simulated devices")
	community := fs.String("community", os.Getenv("SIM_COMMUNITY"), "v2c community")
	_ = fs.Parse(args)
	if *community == "" {
		return errors.New("SIM_COMMUNITY required")
	}
	// simulated Uptime Kuma (/metrics) next to the SNMP simulator, same lab network
	kumaSrv := &http.Server{Addr: net.JoinHostPort(*host, "3001"), Handler: kuma.SimHandler(kuma.SimKey(*community)), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := kumaSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("uptime kuma simulator", "err", err)
		}
	}()
	go func() {
		<-ctx.Done()
		_ = kumaSrv.Close()
	}()
	// simulated PBX (SIP/UDP 5060) for phone-call notification tests: extension 6099
	if pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP(*host), Port: 5060}); err != nil {
		slog.Error("pbx simulator", "err", err)
	} else {
		pbx := &sipcall.Sim{User: sipcall.SimUser, Password: sipcall.SimPassword(*community)}
		go func() { _ = pbx.Serve(ctx, pc) }()
	}
	if simMode() == "factory" {
		return snmpsim.NewFactory(*community, snmpsim.BuildFactory()).Serve(ctx, *host, *base, 0)
	}
	return snmpsim.New(*community).Serve(ctx, *host, *base, *count)
}

func seedSim(ctx context.Context, args []string) error {
	env := demo.OptionsFromEnv()
	fs := flag.NewFlagSet("seed-sim", flag.ExitOnError)
	host := fs.String("host", env.Host, "simulator hostname")
	base := fs.Int("base-port", env.Base, "first UDP port")
	count := fs.Int("count", env.Count, "number of devices (lab mode)")
	interval := fs.Int("interval", env.Interval, "poll interval seconds")
	points := fs.Int("points", env.Points, "simulated network points (lab mode)")
	community := fs.String("community", env.Community, "v2c community")
	remove := fs.Bool("remove", false, "remove all simulated data instead")
	kumaOnly := fs.Bool("kuma-only", false, "only register the simulated Uptime Kuma (keep the rest of the lab)")
	_ = fs.Parse(args)

	cfg := config.Load()
	box, err := secret.New(cfg.SecretKey)
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg.DatabaseURL, 4)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := store.Migrate(ctx, db); err != nil {
		return err
	}
	if *remove {
		return demo.Remove(ctx, db)
	}
	if *community == "" {
		return errors.New("SIM_COMMUNITY required")
	}
	if *kumaOnly {
		return demo.SeedKuma(ctx, db, box, *host, *community)
	}
	return demo.Enable(ctx, db, box, demo.Options{Host: *host, Base: *base, Interval: *interval, Count: *count, Points: *points,
		Community: *community, Mode: simMode()})
}

// simMode: "factory" (default — simulated confectionery plant) or "lab" (3000 identical switches for load tests).
func simMode() string {
	if os.Getenv("SIM_MODE") == "lab" {
		return "lab"
	}
	return "factory"
}
