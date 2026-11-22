package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

const CookieName = "infra3d_session"

var ErrNoSession = errors.New("no session")

type Session struct {
	UserID     int64  `json:"uid"`
	Username   string `json:"u"`
	Role       string `json:"r"`
	CSRF       string `json:"c"`
	MFAPending bool   `json:"m"`
	MustChange bool   `json:"mc"`
}

type Manager struct {
	rdb *redis.Client
	TTL time.Duration
}

func NewManager(rdb *redis.Client) *Manager { return &Manager{rdb: rdb, TTL: 8 * time.Hour} }

func RandomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) Create(ctx context.Context, s Session) (string, error) {
	tok := RandomToken(32)
	if s.CSRF == "" {
		s.CSRF = RandomToken(16)
	}
	return tok, m.save(ctx, tok, s)
}

func (m *Manager) save(ctx context.Context, tok string, s Session) error {
	b, _ := json.Marshal(s)
	pipe := m.rdb.TxPipeline()
	pipe.Set(ctx, "sess:"+tok, b, m.TTL)
	pipe.SAdd(ctx, fmt.Sprintf("user_sess:%d", s.UserID), tok)
	pipe.Expire(ctx, fmt.Sprintf("user_sess:%d", s.UserID), m.TTL)
	_, err := pipe.Exec(ctx)
	return err
}

func (m *Manager) Update(ctx context.Context, tok string, s Session) error {
	return m.save(ctx, tok, s)
}

// Get loads a session and slides its expiry.
func (m *Manager) Get(ctx context.Context, tok string) (*Session, error) {
	if len(tok) != 64 {
		return nil, ErrNoSession
	}
	b, err := m.rdb.GetEx(ctx, "sess:"+tok, m.TTL).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (m *Manager) Delete(ctx context.Context, tok string) error {
	return m.rdb.Del(ctx, "sess:"+tok).Err()
}

// DeleteUser revokes every session of a user (role change, disable, password reset).
func (m *Manager) DeleteUser(ctx context.Context, uid int64) error {
	key := fmt.Sprintf("user_sess:%d", uid)
	toks, err := m.rdb.SMembers(ctx, key).Result()
	if err != nil {
		return err
	}
	for _, t := range toks {
		m.rdb.Del(ctx, "sess:"+t)
	}
	return m.rdb.Del(ctx, key).Err()
}

// Allow is a fixed-window rate limiter.
func (m *Manager) Allow(ctx context.Context, key string, limit int64, window time.Duration) bool {
	k := "rl:" + key
	n, err := m.rdb.Incr(ctx, k).Result()
	if err != nil {
		return true // fail open on cache outage; auth itself still enforced
	}
	if n == 1 {
		m.rdb.Expire(ctx, k, window)
	}
	return n <= limit
}

// UseOnce returns false if the key was already used within ttl (TOTP replay protection).
func (m *Manager) UseOnce(ctx context.Context, key string, ttl time.Duration) bool {
	ok, err := m.rdb.SetNX(ctx, "once:"+key, 1, ttl).Result()
	return err == nil && ok
}

func (m *Manager) SetTemp(ctx context.Context, key, val string, ttl time.Duration) error {
	return m.rdb.Set(ctx, "tmp:"+key, val, ttl).Err()
}

func (m *Manager) GetTemp(ctx context.Context, key string) (string, error) {
	return m.rdb.Get(ctx, "tmp:"+key).Result()
}

// ---------- passwords / roles ----------

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), 12)

func HashPassword(p string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(p), 12)
	return string(h), err
}

func CheckPassword(hash, p string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(p))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(p)) == nil
}

func ValidatePassword(p string) error {
	if len(p) < 12 || len(p) > 128 {
		return errors.New("parol 12–128 belgidan iborat bo'lishi kerak")
	}
	var up, low, dig, oth bool
	for _, r := range p {
		switch {
		case unicode.IsUpper(r):
			up = true
		case unicode.IsLower(r):
			low = true
		case unicode.IsDigit(r):
			dig = true
		default:
			oth = true
		}
	}
	n := 0
	for _, b := range []bool{up, low, dig, oth} {
		if b {
			n++
		}
	}
	if n < 3 {
		return errors.New("parolda kamida 3 turdagi belgi bo'lishi kerak (katta, kichik, raqam, maxsus)")
	}
	return nil
}

var roleRank = map[string]int{"viewer": 1, "operator": 2, "admin": 3}

func ValidRole(r string) bool { _, ok := roleRank[r]; return ok }

func HasRole(have, need string) bool {
	h, ok := roleRank[have]
	return ok && h >= roleRank[need]
}
