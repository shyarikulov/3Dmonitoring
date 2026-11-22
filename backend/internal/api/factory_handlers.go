package api

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"infra3d/internal/auth"
	"infra3d/internal/domain"
)

// ---------- floor plan shapes (walls, columns, machines, conveyors, racks, doors, labels) ----------

type shape struct {
	ID        int64        `db:"id" json:"id"`
	Kind      string       `db:"kind" json:"kind"`
	Points    [][2]float64 `db:"points" json:"points,omitempty"`
	X         float64      `db:"x" json:"x"`
	Z         float64      `db:"z" json:"z"`
	W         float64      `db:"w" json:"w"`
	D         float64      `db:"d" json:"d"`
	H         float64      `db:"h" json:"h"`
	Rotation  float64      `db:"rotation" json:"rotation"`
	Thickness float64      `db:"thickness" json:"thickness"`
	Label     *string      `db:"label" json:"label"`
	Color     *string      `db:"color" json:"color"`
}

const shapeSelect = `SELECT id, kind, points, x, z, w, d, h, rotation, thickness, label, color FROM floor_shapes`

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const maxShapes = 5000

func finite(xs ...float64) bool {
	for _, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// validShape checks one shape against the building footprint (with a 1 m margin).
func validShape(s *shape, bw, bd float64) string {
	if !domain.ShapeKinds[s.Kind] {
		return "Noto'g'ri element turi"
	}
	in := func(x, z float64) bool { return x >= -1 && z >= -1 && x <= bw+1 && z <= bd+1 }
	if s.Label != nil {
		v := strings.TrimSpace(*s.Label)
		if len(v) > 80 {
			return "Yozuv 80 belgidan oshmasin"
		}
		if v == "" {
			s.Label = nil
		} else {
			s.Label = &v
		}
	}
	if s.Color != nil && !colorRe.MatchString(*s.Color) {
		return "Rang #RRGGBB ko'rinishida bo'lsin"
	}
	if !finite(s.X, s.Z, s.W, s.D, s.H, s.Rotation, s.Thickness) {
		return "Noto'g'ri son"
	}
	if s.Kind == "wall" {
		if len(s.Points) < 2 || len(s.Points) > 500 {
			return "Devor 2–500 nuqtadan iborat bo'lsin"
		}
		for _, p := range s.Points {
			if !finite(p[0], p[1]) || !in(p[0], p[1]) {
				return "Devor nuqtasi bino chegarasidan tashqarida"
			}
		}
		if s.Thickness <= 0 {
			s.Thickness = 0.25
		}
		if s.Thickness > 3 {
			return "Devor qalinligi 3 m dan oshmasin"
		}
		if s.H <= 0 {
			s.H = 0 // 0 = floor height
		}
		if s.H > 30 {
			return "Devor balandligi 30 m dan oshmasin"
		}
		s.X, s.Z, s.W, s.D, s.Rotation = 0, 0, 0, 0, 0
		return ""
	}
	s.Points = nil
	if !in(s.X, s.Z) {
		return "Element bino chegarasidan tashqarida"
	}
	if s.Kind == "label" {
		if s.Label == nil {
			return "Yozuv matni kerak"
		}
		return ""
	}
	if s.W < 0.1 || s.D < 0.1 || s.W > 500 || s.D > 500 {
		return "Element o'lchami 0.1–500 m"
	}
	if s.H <= 0 {
		s.H = map[string]float64{"column": 0, "machine": 2, "conveyor": 1, "rack": 4, "door": 2.2}[s.Kind]
	}
	if s.H > 30 {
		return "Balandlik 30 m dan oshmasin"
	}
	s.Rotation = math.Mod(s.Rotation, 360)
	return ""
}

func (s *Server) floorBounds(r *http.Request, floorID int64) (float64, float64, error) {
	var bw, bd float64
	err := s.DB.QueryRow(r.Context(), `SELECT b.width, b.depth FROM floors f JOIN buildings b ON b.id=f.building_id WHERE f.id=$1`, floorID).Scan(&bw, &bd)
	return bw, bd, err
}

func (s *Server) listShapes(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	out, err := list[shape](r.Context(), s.DB, shapeSelect+` WHERE floor_id=$1 ORDER BY id`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// replaceShapes atomically replaces every shape of a floor (the editor saves the whole plan).
func (s *Server) replaceShapes(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	var in []shape
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, 400, "invalid_json")
		return
	}
	if len(in) > maxShapes {
		fail(w, 400, "Bir qavatda ko'pi bilan 5000 ta element")
		return
	}
	bw, bd, err := s.floorBounds(r, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	counts := map[string]int{}
	for i := range in {
		if m := validShape(&in[i], bw, bd); m != "" {
			fail(w, 400, m+" (#"+strconv.Itoa(i+1)+")")
			return
		}
		counts[in[i].Kind]++
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM floor_shapes WHERE floor_id=$1`, id); err != nil {
			return err
		}
		rows := make([][]any, 0, len(in))
		for _, sh := range in {
			var pts any
			if sh.Points != nil {
				b, _ := json.Marshal(sh.Points)
				pts = json.RawMessage(b)
			}
			rows = append(rows, []any{id, sh.Kind, pts, sh.X, sh.Z, sh.W, sh.D, sh.H, sh.Rotation, sh.Thickness, sh.Label, sh.Color})
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"floor_shapes"},
			[]string{"floor_id", "kind", "points", "x", "z", "w", "d", "h", "rotation", "thickness", "label", "color"}, pgx.CopyFromRows(rows))
		return err
	})
	if err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "floor_plan_saved", strconv.FormatInt(id, 10), counts)
	writeJSON(w, 200, map[string]any{"ok": true, "count": len(in)})
}

// ---------- floor plan background image ----------

var planNameRe = regexp.MustCompile(`^f\d+-[a-f0-9]{16}\.(png|jpg)$`)

func (s *Server) uploadPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 15<<20)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		fail(w, 413, "Fayl 15 MB dan katta")
		return
	}
	ext := ""
	switch {
	case len(data) > 8 && bytes.Equal(data[:8], []byte("\x89PNG\r\n\x1a\n")):
		ext = "png"
	case len(data) > 3 && bytes.Equal(data[:3], []byte{0xFF, 0xD8, 0xFF}):
		ext = "jpg"
	default:
		fail(w, 400, "Faqat PNG yoki JPEG rasm qabul qilinadi (PDF/DWG ni avval rasmga eksport qiling)")
		return
	}
	if err := os.MkdirAll(s.Cfg.ModelDir, 0o750); err != nil {
		fail(w, 500, "storage_error")
		return
	}
	name := "f" + strconv.FormatInt(id, 10) + "-" + auth.RandomToken(8) + "." + ext
	if err := os.WriteFile(filepath.Join(s.Cfg.ModelDir, name), data, 0o640); err != nil {
		fail(w, 500, "storage_error")
		return
	}
	var old *string
	err = s.DB.QueryRow(r.Context(), `UPDATE floors f SET plan_image=$2,
		plan_w = COALESCE(f.plan_w, b.width), plan_d = COALESCE(f.plan_d, b.depth)
		FROM (SELECT plan_image FROM floors WHERE id=$1) o, buildings b
		WHERE f.id=$1 AND b.id=f.building_id RETURNING o.plan_image`, id, name).Scan(&old)
	if err != nil {
		_ = os.Remove(filepath.Join(s.Cfg.ModelDir, name))
		s.dbErr(w, err)
		return
	}
	if old != nil && planNameRe.MatchString(*old) {
		_ = os.Remove(filepath.Join(s.Cfg.ModelDir, *old))
	}
	s.audit(r, "floor_plan_image_uploaded", strconv.FormatInt(id, 10), map[string]int{"bytes": len(data)})
	writeJSON(w, 200, map[string]string{"plan_image": name})
}

func (s *Server) servePlan(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "file")
	if !planNameRe.MatchString(name) {
		fail(w, 404, "not_found")
		return
	}
	if strings.HasSuffix(name, ".png") {
		w.Header().Set("Content-Type", "image/png")
	} else {
		w.Header().Set("Content-Type", "image/jpeg")
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, filepath.Join(s.Cfg.ModelDir, name))
}

func (s *Server) updatePlanGeometry(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		X, Z, W, D, Opacity float64
		Remove              bool
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	if in.Remove {
		var old *string
		if err := s.DB.QueryRow(ctx, `UPDATE floors f SET plan_image=NULL FROM (SELECT plan_image FROM floors WHERE id=$1) o WHERE f.id=$1 RETURNING o.plan_image`, id).Scan(&old); err != nil {
			s.dbErr(w, err)
			return
		}
		if old != nil && planNameRe.MatchString(*old) {
			_ = os.Remove(filepath.Join(s.Cfg.ModelDir, *old))
		}
		s.audit(r, "floor_plan_image_removed", strconv.FormatInt(id, 10), nil)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if !finite(in.X, in.Z, in.W, in.D, in.Opacity) || in.W < 1 || in.D < 1 || in.W > 2000 || in.D > 2000 || in.Opacity < 0 || in.Opacity > 1 || math.Abs(in.X) > 1000 || math.Abs(in.Z) > 1000 {
		fail(w, 400, "Reja rasmi o'lchamlari noto'g'ri")
		return
	}
	tag, err := s.DB.Exec(ctx, `UPDATE floors SET plan_x=$2, plan_z=$3, plan_w=$4, plan_d=$5, plan_opacity=$6 WHERE id=$1`, id, in.X, in.Z, in.W, in.D, in.Opacity)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
