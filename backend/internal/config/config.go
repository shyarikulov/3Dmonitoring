package config

import (
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL          string
	RedisAddr            string
	RedisPassword        string
	SecretKey            string
	ListenAddr           string
	TrapAddr             string
	SyslogAddr           string
	Workers              int
	QueueSize            int
	AdminInitialPassword string
	CookieSecure         bool
	ModelDir             string
	TopologyMinutes      int
	// optional dead-man heartbeat: the worker calls this URL every HeartbeatMinutes
	// while its loops are healthy; the receiver alerts when calls stop.
	HeartbeatURL     string
	HeartbeatMinutes int
}

func Load() Config {
	return Config{
		DatabaseURL:          env("DATABASE_URL", "postgres://infra3d:infra3d@postgres:5432/infra3d?sslmode=disable"),
		RedisAddr:            env("REDIS_ADDR", "redis:6379"),
		RedisPassword:        os.Getenv("REDIS_PASSWORD"),
		SecretKey:            os.Getenv("SECRET_KEY"),
		ListenAddr:           env("LISTEN_ADDR", ":8080"),
		TrapAddr:             env("TRAP_ADDR", ":1162"),
		SyslogAddr:           env("SYSLOG_ADDR", ":1514"),
		Workers:              envInt("MONITOR_WORKERS", 128),
		QueueSize:            envInt("MONITOR_QUEUE", 4096),
		AdminInitialPassword: os.Getenv("ADMIN_INITIAL_PASSWORD"),
		CookieSecure:         env("COOKIE_SECURE", "true") == "true",
		ModelDir:             env("MODEL_DIR", "/data/models"),
		TopologyMinutes:      envInt("TOPOLOGY_MINUTES", 15),
		HeartbeatURL:         os.Getenv("HEARTBEAT_URL"),
		HeartbeatMinutes:     envInt("HEARTBEAT_MINUTES", 5),
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
		return v
	}
	return d
}
