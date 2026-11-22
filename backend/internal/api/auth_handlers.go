package api

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"infra3d/internal/auth"

	"infra3d/internal/brand"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,64}$`)

func (s *Server) setCookie(w http.ResponseWriter, tok string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.CookieName, Value: tok, Path: "/", HttpOnly: true,
		Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	})
}

type meResp struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	Role       string `json:"role"`
	MFAEnabled bool   `json:"mfa_enabled"`
	MustChange bool   `json:"must_change_password"`
	CSRF       string `json:"csrf"`
}

func (s *Server) meFor(r *http.Request, sess *auth.Session) (meResp, error) {
	m := meResp{ID: sess.UserID, Username: sess.Username, Role: sess.Role, CSRF: sess.CSRF, MustChange: sess.MustChange}
	err := s.DB.QueryRow(r.Context(), `SELECT totp_enabled FROM users WHERE id=$1`, sess.UserID).Scan(&m.MFAEnabled)
	return m, err
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct{ Username, Password string }
	if !decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	ip := clientIP(r)
	uname := strings.TrimSpace(req.Username)
	if !s.Sess.Allow(ctx, "login_ip:"+ip, 20, 15*time.Minute) || !s.Sess.Allow(ctx, "login_user:"+strings.ToLower(uname), 8, 15*time.Minute) {
		s.audit(r, "login_rate_limited", uname, nil)
		fail(w, 429, "too_many_attempts")
		return
	}
	var id int64
	var hash, role string
	var totp, must, disabled bool
	err := s.DB.QueryRow(ctx, `SELECT id, password_hash, role, totp_enabled, must_change_password, disabled FROM users WHERE username=$1`, uname).
		Scan(&id, &hash, &role, &totp, &must, &disabled)
	if err != nil {
		auth.CheckPassword("", req.Password) // equalize timing
		s.audit(r, "login_failed", uname, map[string]string{"reason": "unknown_user"})
		fail(w, 401, "invalid_credentials")
		return
	}
	if !auth.CheckPassword(hash, req.Password) || disabled {
		s.audit(r, "login_failed", uname, map[string]string{"reason": "bad_password_or_disabled"})
		fail(w, 401, "invalid_credentials")
		return
	}
	sess := auth.Session{UserID: id, Username: uname, Role: role, MFAPending: totp, MustChange: must, CSRF: auth.RandomToken(16)}
	tok, err := s.Sess.Create(ctx, sess)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	s.setCookie(w, tok, int(s.Sess.TTL.Seconds()))
	if totp {
		s.RDB.Expire(ctx, "sess:"+tok, 5*time.Minute)
		writeJSON(w, 200, map[string]any{"mfa_required": true})
		return
	}
	_, _ = s.DB.Exec(ctx, `UPDATE users SET last_login_at=now() WHERE id=$1`, id)
	r = r.WithContext(withSess(ctx, &sess))
	s.audit(r, "login", uname, nil)
	m, _ := s.meFor(r, &sess)
	writeJSON(w, 200, map[string]any{"mfa_required": false, "user": m})
}

func (s *Server) loginMFA(w http.ResponseWriter, r *http.Request) {
	var req struct{ Code string }
	if !decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	c, err := r.Cookie(auth.CookieName)
	if err != nil {
		fail(w, 401, "unauthenticated")
		return
	}
	sess, err := s.Sess.Get(ctx, c.Value)
	if err != nil || !sess.MFAPending {
		fail(w, 401, "unauthenticated")
		return
	}
	uid := strconv.FormatInt(sess.UserID, 10)
	if !s.Sess.Allow(ctx, "mfa:"+uid, 5, 5*time.Minute) {
		fail(w, 429, "too_many_attempts")
		return
	}
	var enc string
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(totp_secret_enc,'') FROM users WHERE id=$1 AND NOT disabled`, sess.UserID).Scan(&enc); err != nil || enc == "" {
		fail(w, 401, "unauthenticated")
		return
	}
	secret, err := s.Box.OpenString(enc)
	if err != nil || !auth.VerifyTOTP(secret, req.Code, time.Now()) || !s.Sess.UseOnce(ctx, "totp:"+uid+":"+req.Code, 2*time.Minute) {
		r = r.WithContext(withSess(ctx, sess))
		s.audit(r, "mfa_failed", sess.Username, nil)
		fail(w, 401, "invalid_code")
		return
	}
	sess.MFAPending = false
	_ = s.Sess.Delete(ctx, c.Value)
	tok, err := s.Sess.Create(ctx, *sess) // rotate token after MFA
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	s.setCookie(w, tok, int(s.Sess.TTL.Seconds()))
	_, _ = s.DB.Exec(ctx, `UPDATE users SET last_login_at=now() WHERE id=$1`, sess.UserID)
	r = r.WithContext(withSess(ctx, sess))
	s.audit(r, "login", sess.Username, map[string]bool{"mfa": true})
	m, _ := s.meFor(r, sess)
	writeJSON(w, 200, map[string]any{"user": m})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	m, err := s.meFor(r, sessionFrom(r))
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.CookieName); err == nil {
		_ = s.Sess.Delete(r.Context(), c.Value)
	}
	s.audit(r, "logout", sessionFrom(r).Username, nil)
	s.setCookie(w, "", -1)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	sess := sessionFrom(r)
	var hash string
	if err := s.DB.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, sess.UserID).Scan(&hash); err != nil {
		s.dbErr(w, err)
		return
	}
	if !auth.CheckPassword(hash, req.Current) {
		fail(w, 400, "wrong_current_password")
		return
	}
	if err := auth.ValidatePassword(req.New); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if req.New == req.Current {
		fail(w, 400, "Yangi parol eskisidan farq qilishi kerak")
		return
	}
	nh, err := auth.HashPassword(req.New)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	if _, err := s.DB.Exec(ctx, `UPDATE users SET password_hash=$2, must_change_password=false WHERE id=$1`, sess.UserID, nh); err != nil {
		s.dbErr(w, err)
		return
	}
	_ = s.Sess.DeleteUser(ctx, sess.UserID)
	ns := *sess
	ns.MustChange = false
	ns.CSRF = auth.RandomToken(16)
	tok, err := s.Sess.Create(ctx, ns)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	s.setCookie(w, tok, int(s.Sess.TTL.Seconds()))
	s.audit(r, "password_changed", sess.Username, nil)
	m, _ := s.meFor(r, &ns)
	writeJSON(w, 200, m)
}

func (s *Server) mfaSetup(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	secret := auth.GenerateTOTPSecret()
	if err := s.Sess.SetTemp(r.Context(), "mfa_setup:"+strconv.FormatInt(sess.UserID, 10), secret, 10*time.Minute); err != nil {
		fail(w, 500, "internal_error")
		return
	}
	writeJSON(w, 200, map[string]string{"secret": secret, "uri": auth.TOTPURI(secret, sess.Username, brand.Name(r.Context(), s.DB))})
}

func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request) {
	var req struct{ Code string }
	if !decode(w, r, &req) {
		return
	}
	sess := sessionFrom(r)
	secret, err := s.Sess.GetTemp(r.Context(), "mfa_setup:"+strconv.FormatInt(sess.UserID, 10))
	if err != nil {
		fail(w, 400, "setup_expired")
		return
	}
	if !auth.VerifyTOTP(secret, req.Code, time.Now()) {
		fail(w, 400, "invalid_code")
		return
	}
	enc, err := s.Box.SealString(secret)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET totp_secret_enc=$2, totp_enabled=true WHERE id=$1`, sess.UserID, enc); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "mfa_enabled", sess.Username, nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) mfaDisable(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password string }
	if !decode(w, r, &req) {
		return
	}
	sess := sessionFrom(r)
	var hash string
	if err := s.DB.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id=$1`, sess.UserID).Scan(&hash); err != nil || !auth.CheckPassword(hash, req.Password) {
		fail(w, 400, "wrong_current_password")
		return
	}
	_, _ = s.DB.Exec(r.Context(), `UPDATE users SET totp_secret_enc=NULL, totp_enabled=false WHERE id=$1`, sess.UserID)
	s.audit(r, "mfa_disabled", sess.Username, nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- user administration ----------

type userRow struct {
	ID          int64      `db:"id" json:"id"`
	Username    string     `db:"username" json:"username"`
	Role        string     `db:"role" json:"role"`
	TOTPEnabled bool       `db:"totp_enabled" json:"mfa_enabled"`
	MustChange  bool       `db:"must_change_password" json:"must_change_password"`
	Disabled    bool       `db:"disabled" json:"disabled"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	LastLoginAt *time.Time `db:"last_login_at" json:"last_login_at"`
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	out, err := list[userRow](r.Context(), s.DB, `SELECT id, username, role, totp_enabled, must_change_password, disabled, created_at, last_login_at FROM users ORDER BY username`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) usersBrief(w http.ResponseWriter, r *http.Request) {
	type b struct {
		ID       int64  `db:"id" json:"id"`
		Username string `db:"username" json:"username"`
	}
	out, err := list[b](r.Context(), s.DB, `SELECT id, username FROM users WHERE NOT disabled AND role IN ('admin','operator') ORDER BY username`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req struct{ Username, Password, Role string }
	if !decode(w, r, &req) {
		return
	}
	if !usernameRe.MatchString(req.Username) {
		fail(w, 400, "Login 3–64 belgi: harf, raqam, . _ -")
		return
	}
	if !auth.ValidRole(req.Role) {
		fail(w, 400, "invalid_role")
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	h, err := auth.HashPassword(req.Password)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO users (username, password_hash, role, must_change_password) VALUES ($1,$2,$3,true) RETURNING id`,
		req.Username, h, req.Role).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "user_created", req.Username, map[string]string{"role": req.Role})
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req struct {
		Role     string `json:"role"`
		Disabled bool   `json:"disabled"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !auth.ValidRole(req.Role) {
		fail(w, 400, "invalid_role")
		return
	}
	if id == sessionFrom(r).UserID && (req.Role != "admin" || req.Disabled) {
		fail(w, 400, "O'z hisobingizni bloklash yoki admin huquqini olib tashlash mumkin emas")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE users SET role=$2, disabled=$3 WHERE id=$1`, id, req.Role, req.Disabled)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	_ = s.Sess.DeleteUser(r.Context(), id)
	s.audit(r, "user_updated", strconv.FormatInt(id, 10), req)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req struct{ Password string }
	if !decode(w, r, &req) {
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		fail(w, 400, err.Error())
		return
	}
	h, _ := auth.HashPassword(req.Password)
	tag, err := s.DB.Exec(r.Context(), `UPDATE users SET password_hash=$2, must_change_password=true WHERE id=$1`, id, h)
	if err != nil || tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	_ = s.Sess.DeleteUser(r.Context(), id)
	s.audit(r, "password_reset", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) resetMFA(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE users SET totp_secret_enc=NULL, totp_enabled=false WHERE id=$1`, id)
	if err != nil || tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	_ = s.Sess.DeleteUser(r.Context(), id)
	s.audit(r, "mfa_reset", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	type a struct {
		ID       int64     `db:"id" json:"id"`
		At       time.Time `db:"at" json:"at"`
		Username *string   `db:"username" json:"username"`
		Action   string    `db:"action" json:"action"`
		Target   *string   `db:"target" json:"target"`
		Details  any       `db:"details" json:"details"`
		IP       *string   `db:"ip" json:"ip"`
	}
	limit := qInt(r, "limit", 200, 1000)
	out, err := list[a](r.Context(), s.DB, `SELECT id, at, username, action, target, details, ip FROM audit_log ORDER BY at DESC LIMIT $1`, limit)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}
