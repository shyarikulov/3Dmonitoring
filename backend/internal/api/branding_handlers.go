package api

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"infra3d/internal/brand"
)

// ================= Branding (organisation logo) =================

const maxLogoBytes = 1 << 20

// sniffLogo returns the MIME type of an accepted logo image, or "" if rejected.
// Only raster formats are accepted: SVG can carry script and is refused on purpose.
func sniffLogo(b []byte) string {
	switch {
	case len(b) > 8 && bytes.Equal(b[:8], []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(b) > 3 && bytes.Equal(b[:3], []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

var logoEffects = map[string]bool{"shine": true, "glow": true, "none": true}

type brandingInfo struct {
	OrgName   *string   `json:"org_name"`
	AppName   string    `json:"app_name"`
	Custom    bool      `json:"app_name_custom"`
	HasLogo   bool      `json:"has_logo"`
	Effect    string    `json:"effect"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Server) loadBranding(r *http.Request) (brandingInfo, error) {
	var b brandingInfo
	var app *string
	err := s.DB.QueryRow(r.Context(), `SELECT org_name, app_name, logo IS NOT NULL, effect, updated_at FROM branding WHERE id=1`).
		Scan(&b.OrgName, &app, &b.HasLogo, &b.Effect, &b.UpdatedAt)
	b.AppName, b.Custom = brand.Default, false
	if app != nil && *app != "" {
		b.AppName, b.Custom = *app, true
	}
	return b, err
}

// getBranding is public: the login page shows the logo before anyone signs in.
func (s *Server) getBranding(w http.ResponseWriter, r *http.Request) {
	b, err := s.loadBranding(r)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, b)
}

// serveLogo is public and cacheable; the client busts the cache with ?v=<updated_at>.
func (s *Server) serveLogo(w http.ResponseWriter, r *http.Request) {
	var data []byte
	var typ *string
	if err := s.DB.QueryRow(r.Context(), `SELECT logo, logo_type FROM branding WHERE id=1`).Scan(&data, &typ); err != nil || data == nil || typ == nil {
		fail(w, 404, "not_found")
		return
	}
	// nosniff comes from the API middleware (server.go) and nginx; CSP from nginx
	w.Header().Set("Content-Type", *typ)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (s *Server) putBranding(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrgName *string `json:"org_name"`
		AppName *string `json:"app_name"` // absent = unchanged, "" = back to the default
		Effect  string  `json:"effect"`
	}
	if !decode(w, r, &in) {
		return
	}
	var app *string
	if in.AppName != nil {
		v, err := brand.Validate(*in.AppName)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if v != "" {
			app = &v
		}
	}
	if !logoEffects[in.Effect] {
		fail(w, 400, "Effekt: shine, glow yoki none")
		return
	}
	var name *string
	if in.OrgName != nil {
		n := strings.TrimSpace(*in.OrgName)
		if utf8.RuneCountInString(n) > 80 {
			fail(w, 400, "Tashkilot nomi 80 belgidan oshmasin")
			return
		}
		if n != "" {
			name = &n
		}
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE branding SET org_name=$1, effect=$2,
		app_name = CASE WHEN $3 THEN $4 ELSE app_name END, updated_at=now() WHERE id=1`, name, in.Effect, in.AppName != nil, app); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "branding_updated", "1", map[string]any{"org_name": name, "app_name": app, "effect": in.Effect})
	s.getBranding(w, r)
}

func (s *Server) uploadLogo(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxLogoBytes+1)
	data, err := io.ReadAll(r.Body)
	if err != nil || len(data) > maxLogoBytes {
		fail(w, 413, "Logotip 1 MB dan katta bo'lmasin")
		return
	}
	typ := sniffLogo(data)
	if typ == "" {
		fail(w, 400, "Faqat PNG, JPEG yoki WebP rasm qabul qilinadi (SVG xavfsizlik sababli qabul qilinmaydi)")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE branding SET logo=$1, logo_type=$2, updated_at=now() WHERE id=1`, data, typ); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "branding_logo_uploaded", "1", map[string]any{"bytes": len(data), "type": typ})
	s.getBranding(w, r)
}

func (s *Server) deleteLogo(w http.ResponseWriter, r *http.Request) {
	if _, err := s.DB.Exec(r.Context(), `UPDATE branding SET logo=NULL, logo_type=NULL, updated_at=now() WHERE id=1`); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "branding_logo_deleted", "1", nil)
	s.getBranding(w, r)
}
