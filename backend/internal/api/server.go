package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"infra3d/internal/auth"
	"infra3d/internal/config"
	"infra3d/internal/realtime"
	"infra3d/internal/secret"
)

type Server struct {
	DB   *pgxpool.Pool
	RDB  *redis.Client
	Sess *auth.Manager
	Box  *secret.Box
	Cfg  config.Config
	Hub  *realtime.Hub
}

type ctxKey int

const sessKey ctxKey = 1

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			next.ServeHTTP(w, r)
		})
	})

	r.Get("/api/health", s.health)
	r.Post("/api/auth/login", s.login)
	r.Post("/api/auth/mfa", s.loginMFA)
	// public branding: the login page shows the organisation logo before sign-in
	r.Get("/api/branding", s.getBranding)
	r.Get("/api/branding/logo", s.serveLogo)

	r.Group(func(r chi.Router) {
		r.Use(s.authn)
		r.Get("/api/ws", s.Hub.ServeWS)
		r.Get("/api/auth/me", s.me)
		r.Post("/api/auth/logout", s.logout)
		r.Post("/api/auth/password", s.changePassword)
		r.Post("/api/auth/mfa/setup", s.mfaSetup)
		r.Post("/api/auth/mfa/enable", s.mfaEnable)
		r.Post("/api/auth/mfa/disable", s.mfaDisable)

		// ---- read (viewer+) ----
		r.Get("/api/meta", s.meta)
		r.Get("/api/overview", s.overview)
		r.Get("/api/analytics", s.analytics)
		r.Get("/api/system", s.system)
		r.Get("/api/buildings", s.listBuildings)
		r.Get("/api/buildings/{id}/floors", s.listFloors)
		r.Get("/api/floors/{id}/rooms", s.listRooms)
		r.Get("/api/floors/{id}/scene", s.floorScene)
		r.Get("/api/floors/{id}/shapes", s.listShapes)
		r.Get("/api/kuma/summary", s.kumaSummary)
		r.Get("/api/kuma/monitors", s.kumaMonitors)
		r.Get("/api/kuma/monitors/{id}/history", s.kumaHistory)
		// read-only export: any signed-in role may print what it can already see
		r.Post("/api/floors/{id}/snapshot.pdf", s.floorSnapshotPDF)
		r.Get("/api/plans/{file}", s.servePlan)
		r.Get("/api/models/{file}", s.serveModel)
		r.Get("/api/devices/{id}/path", s.devicePath)
		r.Get("/api/devices/{id}/ports", s.devicePorts)
		r.Get("/api/links", s.listLinks)
		r.Get("/api/topology/runs", s.listTopologyRuns)
		r.Get("/api/devices", s.listDevices)
		r.Get("/api/devices/{id}", s.getDevice)
		r.Get("/api/devices/{id}/metrics", s.deviceMetrics)
		r.Get("/api/devices/{id}/interfaces", s.deviceInterfaces)
		r.Get("/api/devices/{id}/events", s.deviceEvents)
		r.Get("/api/network-points", s.listNetworkPoints)
		r.Get("/api/network-points/summary", s.networkPointSummary)
		r.Get("/api/alerts", s.listAlerts)
		r.Get("/api/demo", s.getDemo)
		r.Get("/api/alerts/{id}/history", s.alertHistory)
		r.Get("/api/events", s.listEvents)
		r.Get("/api/topology", s.topology)
		r.Get("/api/reports/{kind}", s.report)
		r.Get("/api/users/brief", s.usersBrief)
		r.Get("/api/credentials", s.listCredentials)

		// ---- operate (operator+) ----
		r.Group(func(r chi.Router) {
			r.Use(s.requireRole("operator"))
			r.Post("/api/buildings", s.createBuilding)
			r.Put("/api/buildings/{id}", s.updateBuilding)
			r.Post("/api/buildings/{id}/model", s.uploadModel)
			r.Post("/api/buildings/{id}/floors", s.createFloor)
			r.Put("/api/floors/{id}", s.updateFloor)
			r.Put("/api/floors/{id}/shapes", s.replaceShapes)
			r.Post("/api/floors/{id}/plan", s.uploadPlan)
			r.Put("/api/floors/{id}/plan-geometry", s.updatePlanGeometry)
			r.Put("/api/devices/{id}/sector", s.updateSector)
			r.Put("/api/devices/{id}/uplink", s.setUplink)
			r.Delete("/api/devices/{id}/uplink", s.deleteUplink)
			r.Post("/api/floors/{id}/rooms", s.createRoom)
			r.Put("/api/rooms/{id}", s.updateRoom)
			r.Delete("/api/rooms/{id}", s.deleteRoom)
			r.Post("/api/devices", s.createDevice)
			r.Put("/api/devices/{id}", s.updateDevice)
			r.Put("/api/devices/{id}/position", s.positionDevice)
			r.Post("/api/network-points", s.createNetworkPoint)
			r.Put("/api/network-points/{id}", s.updateNetworkPoint)
			r.Delete("/api/network-points/{id}", s.deleteNetworkPoint)
			r.Post("/api/alerts/{id}/ack", s.ackAlert)
			r.Post("/api/alerts/{id}/resolve", s.resolveAlert)
			r.Post("/api/alerts/{id}/assign", s.assignAlert)
			r.Post("/api/alerts/{id}/note", s.noteAlert)
		})

		// ---- administer (admin) ----
		r.Group(func(r chi.Router) {
			r.Use(s.requireRole("admin"))
			r.Delete("/api/buildings/{id}", s.deleteBuilding)
			r.Delete("/api/floors/{id}", s.deleteFloor)
			r.Delete("/api/devices/{id}", s.deleteDevice)
			r.Post("/api/devices/{id}/approve", s.approveDevice)
			r.Post("/api/devices/{id}/reject", s.rejectDevice)
			r.Post("/api/credentials", s.createCredential)
			r.Delete("/api/credentials/{id}", s.deleteCredential)
			r.Get("/api/discovery/ranges", s.listRanges)
			r.Post("/api/discovery/ranges", s.createRange)
			r.Delete("/api/discovery/ranges/{id}", s.deleteRange)
			r.Post("/api/discovery/ranges/{id}/run", s.runRange)
			r.Get("/api/discovery/runs", s.listRuns)
			r.Get("/api/users", s.listUsers)
			r.Post("/api/users", s.createUser)
			r.Put("/api/users/{id}", s.updateUser)
			r.Post("/api/users/{id}/reset-password", s.resetPassword)
			r.Post("/api/users/{id}/reset-mfa", s.resetMFA)
			r.Get("/api/audit", s.listAudit)
			r.Post("/api/topology/discover", s.runTopology)
			r.Put("/api/demo", s.setDemo)
			r.Get("/api/notify/channels", s.listChannels)
			r.Post("/api/notify/channels", s.createChannel)
			r.Put("/api/notify/channels/{id}", s.updateChannel)
			r.Delete("/api/notify/channels/{id}", s.deleteChannel)
			r.Post("/api/notify/channels/{id}/test", s.testChannel)
			r.Get("/api/notify/channels/{id}/audio", s.getVoiceAudio)
			r.Post("/api/notify/channels/{id}/audio", s.uploadVoiceAudio)
			r.Delete("/api/notify/channels/{id}/audio", s.deleteVoiceAudio)
			r.Get("/api/notify/rules", s.listRules)
			r.Post("/api/notify/rules", s.createRule)
			r.Put("/api/notify/rules/{id}", s.updateRule)
			r.Delete("/api/notify/rules/{id}", s.deleteRule)
			r.Get("/api/notify/log", s.notifyLog)
			r.Get("/api/notify/settings", s.getNotifySettings)
			r.Put("/api/notify/settings", s.putNotifySettings)
			r.Get("/api/integrations", s.listIntegrations)
			r.Post("/api/integrations", s.createIntegration)
			r.Put("/api/integrations/{id}", s.updateIntegration)
			r.Delete("/api/integrations/{id}", s.deleteIntegration)
			r.Post("/api/integrations/{id}/test", s.testIntegration)
			r.Post("/api/integrations/{id}/sync", s.syncIntegration)
			r.Get("/api/integrations/{id}/hosts", s.integrationHosts)
			r.Post("/api/integrations/{id}/hosts/{hostid}/import", s.importZabbixHost)
			r.Post("/api/integrations/{id}/hosts/{hostid}/link", s.linkZabbixHost)
			r.Put("/api/branding", s.putBranding)
			r.Post("/api/branding/logo", s.uploadLogo)
			r.Delete("/api/branding/logo", s.deleteLogo)
		})
	})
	return r
}

// ---------- middleware ----------

func (s *Server) authn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(auth.CookieName)
		if err != nil {
			fail(w, 401, "unauthenticated")
			return
		}
		sess, err := s.Sess.Get(r.Context(), c.Value)
		if err != nil {
			fail(w, 401, "unauthenticated")
			return
		}
		if sess.MFAPending {
			fail(w, 401, "mfa_required")
			return
		}
		if !s.Sess.Allow(r.Context(), "api:"+strconv.FormatInt(sess.UserID, 10), 3000, time.Minute) {
			fail(w, 429, "rate_limited")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRF)) != 1 {
				fail(w, 403, "csrf")
				return
			}
		}
		if sess.MustChange && !strings.HasPrefix(r.URL.Path, "/api/auth/") {
			fail(w, 403, "password_change_required")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessKey, sess)))
	})
}

func (s *Server) requireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !auth.HasRole(sessionFrom(r).Role, role) {
				fail(w, 403, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ---------- helpers ----------

func sessionFrom(r *http.Request) *auth.Session {
	s, _ := r.Context().Value(sessKey).(*auth.Session)
	if s == nil {
		return &auth.Session{}
	}
	return s
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, 400, "invalid_json")
		return false
	}
	return true
}

func idParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 400, "invalid_id")
		return 0, false
	}
	return id, true
}

func qInt(r *http.Request, k string, def, max int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(k))
	if err != nil || v < 0 {
		return def
	}
	if max > 0 && v > max {
		return max
	}
	return v
}

func qInt64(r *http.Request, k string) *int64 {
	v, err := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func (s *Server) dbErr(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "not_found")
		return
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "SQLSTATE 23505"):
		fail(w, 409, "already_exists")
	case strings.Contains(msg, "SQLSTATE 23503"):
		fail(w, 409, "referenced_object_invalid")
	case strings.Contains(msg, "SQLSTATE 23514"), strings.Contains(msg, "SQLSTATE 22"):
		fail(w, 400, "invalid_value")
	default:
		slog.Error("db error", "err", err)
		fail(w, 500, "internal_error")
	}
}

func list[T any](ctx context.Context, db *pgxpool.Pool, sql string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[T])
	if out == nil {
		out = []T{}
	}
	return out, err
}

func one[T any](ctx context.Context, db *pgxpool.Pool, sql string, args ...any) (T, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		var z T
		return z, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[T])
}

func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Real-IP"); v != "" {
		return v
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}

func (s *Server) audit(r *http.Request, action, target string, details any) {
	sess := sessionFrom(r)
	var uid *int64
	var uname *string
	if sess.UserID != 0 {
		uid, uname = &sess.UserID, &sess.Username
	}
	b, _ := json.Marshal(details)
	if _, err := s.DB.Exec(context.Background(),
		`INSERT INTO audit_log (user_id, username, action, target, details, ip) VALUES ($1,$2,$3,$4,$5,$6)`,
		uid, uname, action, target, b, clientIP(r)); err != nil {
		slog.Error("audit write failed", "err", err)
	}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	dbOK := s.DB.Ping(ctx) == nil
	redisOK := s.RDB.Ping(ctx).Err() == nil
	code := 200
	if !dbOK || !redisOK {
		code = 503
	}
	writeJSON(w, code, map[string]bool{"db": dbOK, "redis": redisOK})
}
