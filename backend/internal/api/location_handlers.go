package api

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"infra3d/internal/auth"
	"infra3d/internal/domain"
)

type building struct {
	ID          int64   `db:"id" json:"id"`
	Name        string  `db:"name" json:"name"`
	Address     *string `db:"address" json:"address"`
	Width       float64 `db:"width" json:"width"`
	Depth       float64 `db:"depth" json:"depth"`
	ModelFile   *string `db:"model_file" json:"model_file"`
	IsSimulated bool    `db:"is_simulated" json:"is_simulated"`
	Floors      int64   `db:"floors" json:"floors"`
	Devices     int64   `db:"devices" json:"devices"`
}

func (s *Server) listBuildings(w http.ResponseWriter, r *http.Request) {
	out, err := list[building](r.Context(), s.DB, `
		SELECT b.id, b.name, b.address, b.width, b.depth, b.model_file, b.is_simulated,
		       (SELECT count(*) FROM floors f WHERE f.building_id=b.id) AS floors,
		       (SELECT count(*) FROM devices d WHERE d.building_id=b.id) AS devices
		FROM buildings b ORDER BY b.is_simulated, b.name`)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type buildingIn struct {
	Name    string  `json:"name"`
	Address *string `json:"address"`
	Width   float64 `json:"width"`
	Depth   float64 `json:"depth"`
}

func (b *buildingIn) valid() string {
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" || len(b.Name) > 128 {
		return "Nom 1–128 belgi"
	}
	if b.Width < 5 || b.Width > 1000 || b.Depth < 5 || b.Depth > 1000 {
		return "O'lchamlar 5–1000 m oralig'ida"
	}
	return ""
}

func (s *Server) createBuilding(w http.ResponseWriter, r *http.Request) {
	var in buildingIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO buildings (name, address, width, depth) VALUES ($1,$2,$3,$4) RETURNING id`,
		in.Name, in.Address, in.Width, in.Depth).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "building_created", in.Name, in)
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateBuilding(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in buildingIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE buildings SET name=$2, address=$3, width=$4, depth=$5 WHERE id=$1`, id, in.Name, in.Address, in.Width, in.Depth)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "building_updated", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteBuilding(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var model *string
	if err := s.DB.QueryRow(r.Context(), `DELETE FROM buildings WHERE id=$1 RETURNING model_file`, id).Scan(&model); err != nil {
		s.dbErr(w, err)
		return
	}
	if model != nil {
		_ = os.Remove(filepath.Join(s.Cfg.ModelDir, *model))
	}
	s.audit(r, "building_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

type floor struct {
	ID         int64   `db:"id" json:"id"`
	BuildingID int64   `db:"building_id" json:"building_id"`
	Level      int32   `db:"level" json:"level"`
	Name       string  `db:"name" json:"name"`
	Height     float64 `db:"height" json:"height"`
	Rooms      int64   `db:"rooms" json:"rooms"`
	Devices    int64   `db:"devices" json:"devices"`
}

func (s *Server) listFloors(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	out, err := list[floor](r.Context(), s.DB, `
		SELECT f.id, f.building_id, f.level, f.name, f.height,
		       (SELECT count(*) FROM rooms r WHERE r.floor_id=f.id) AS rooms,
		       (SELECT count(*) FROM devices d WHERE d.floor_id=f.id) AS devices
		FROM floors f WHERE f.building_id=$1 ORDER BY f.level`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type floorIn struct {
	Level  int32   `json:"level"`
	Name   string  `json:"name"`
	Height float64 `json:"height"`
}

func (f *floorIn) valid() string {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" || len(f.Name) > 64 {
		return "Nom 1–64 belgi"
	}
	if f.Level < -10 || f.Level > 200 {
		return "Qavat raqami -10..200"
	}
	if f.Height <= 0 {
		f.Height = 3.5
	}
	if f.Height > 20 {
		return "Balandlik 20 m dan oshmasin"
	}
	return ""
}

func (s *Server) createFloor(w http.ResponseWriter, r *http.Request) {
	bid, ok := idParam(w, r)
	if !ok {
		return
	}
	var in floorIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO floors (building_id, level, name, height) VALUES ($1,$2,$3,$4) RETURNING id`,
		bid, in.Level, in.Name, in.Height).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "floor_created", in.Name, in)
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateFloor(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in floorIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE floors SET level=$2, name=$3, height=$4 WHERE id=$1`, id, in.Level, in.Name, in.Height)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "floor_updated", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteFloor(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	// devices on this floor lose their (now invalid) coordinates rather than keep a guessed spot
	_, _ = s.DB.Exec(ctx, `UPDATE devices SET pos_x=NULL, pos_z=NULL, room_id=NULL WHERE floor_id=$1`, id)
	tag, err := s.DB.Exec(ctx, `DELETE FROM floors WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "floor_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

type room struct {
	ID         int64   `db:"id" json:"id"`
	FloorID    int64   `db:"floor_id" json:"floor_id"`
	Number     string  `db:"number" json:"number"`
	Name       *string `db:"name" json:"name"`
	Department *string `db:"department" json:"department"`
	Kind       string  `db:"kind" json:"kind"`
	X          float64 `db:"x" json:"x"`
	Z          float64 `db:"z" json:"z"`
	W          float64 `db:"w" json:"w"`
	D          float64 `db:"d" json:"d"`
	Devices    int64   `db:"devices" json:"devices"`
}

const roomSelect = `SELECT r.id, r.floor_id, r.number, r.name, r.department, r.kind, r.x, r.z, r.w, r.d,
	(SELECT count(*) FROM devices d WHERE d.room_id=r.id) AS devices FROM rooms r`

func (s *Server) listRooms(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	out, err := list[room](r.Context(), s.DB, roomSelect+` WHERE r.floor_id=$1 ORDER BY r.number`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

type roomIn struct {
	Number     string  `json:"number"`
	Name       *string `json:"name"`
	Department *string `json:"department"`
	Kind       string  `json:"kind"`
	X          float64 `json:"x"`
	Z          float64 `json:"z"`
	W          float64 `json:"w"`
	D          float64 `json:"d"`
}

func (in *roomIn) valid() string {
	in.Number = strings.TrimSpace(in.Number)
	if in.Number == "" || len(in.Number) > 32 {
		return "Xona raqami 1–32 belgi"
	}
	if !domain.RoomKinds[in.Kind] {
		return "Noto'g'ri xona turi"
	}
	if in.W < 0.5 || in.D < 0.5 || in.W > 500 || in.D > 500 || in.X < 0 || in.Z < 0 || in.X > 1000 || in.Z > 1000 {
		return "Xona o'lchamlari/koordinatalari noto'g'ri"
	}
	return ""
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request) {
	fid, ok := idParam(w, r)
	if !ok {
		return
	}
	var in roomIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO rooms (floor_id, number, name, department, kind, x, z, w, d) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		fid, in.Number, in.Name, in.Department, in.Kind, in.X, in.Z, in.W, in.D).Scan(&id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "room_created", in.Number, in)
	writeJSON(w, 201, map[string]int64{"id": id})
}

func (s *Server) updateRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in roomIn
	if !decode(w, r, &in) {
		return
	}
	if m := in.valid(); m != "" {
		fail(w, 400, m)
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE rooms SET number=$2, name=$3, department=$4, kind=$5, x=$6, z=$7, w=$8, d=$9 WHERE id=$1`,
		id, in.Number, in.Name, in.Department, in.Kind, in.X, in.Z, in.W, in.D)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "room_updated", strconv.FormatInt(id, 10), in)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM rooms WHERE id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 404, "not_found")
		return
	}
	s.audit(r, "room_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// floorScene returns everything the 3D view needs for one floor in one request.
func (s *Server) floorScene(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	type fl struct {
		ID          int64    `db:"id" json:"id"`
		Level       int32    `db:"level" json:"level"`
		Name        string   `db:"name" json:"name"`
		Height      float64  `db:"height" json:"height"`
		BuildingID  int64    `db:"building_id" json:"building_id"`
		Width       float64  `db:"width" json:"width"`
		Depth       float64  `db:"depth" json:"depth"`
		ModelFile   *string  `db:"model_file" json:"model_file"`
		PlanImage   *string  `db:"plan_image" json:"plan_image"`
		PlanX       float64  `db:"plan_x" json:"plan_x"`
		PlanZ       float64  `db:"plan_z" json:"plan_z"`
		PlanW       *float64 `db:"plan_w" json:"plan_w"`
		PlanD       *float64 `db:"plan_d" json:"plan_d"`
		PlanOpacity float64  `db:"plan_opacity" json:"plan_opacity"`
	}
	f, err := one[fl](ctx, s.DB, `SELECT f.id, f.level, f.name, f.height, f.building_id, b.width, b.depth, b.model_file,
		f.plan_image, f.plan_x, f.plan_z, f.plan_w, f.plan_d, f.plan_opacity
		FROM floors f JOIN buildings b ON b.id=f.building_id WHERE f.id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	rooms, err := list[room](ctx, s.DB, roomSelect+` WHERE r.floor_id=$1`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	type dev struct {
		ID          int64    `db:"id" json:"id"`
		Name        string   `db:"name" json:"name"`
		Type        string   `db:"type" json:"type"`
		Status      string   `db:"status" json:"status"`
		X           float64  `db:"pos_x" json:"x"`
		Z           float64  `db:"pos_z" json:"z"`
		RoomID      *int64   `db:"room_id" json:"room_id"`
		IsSimulated bool     `db:"is_simulated" json:"sim"`
		IP          *string  `db:"ip" json:"ip"`
		MountH      *float64 `db:"mount_h" json:"mount_h"`
		Heading     *float64 `db:"heading_deg" json:"heading"`
		FOV         *float64 `db:"fov_deg" json:"fov"`
		Range       *float64 `db:"range_m" json:"range"`
	}
	devs, err := list[dev](ctx, s.DB, `SELECT id, name, type, status, pos_x, pos_z, room_id, is_simulated, host(ip) AS ip,
		mount_h, heading_deg, fov_deg, range_m FROM devices
		WHERE floor_id=$1 AND pos_x IS NOT NULL AND pos_z IS NOT NULL AND approval='approved'`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	shapes, err := list[shape](ctx, s.DB, shapeSelect+` WHERE floor_id=$1 ORDER BY id`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	// physical links where at least one end is placed on this floor (drawn as cables)
	type lk struct {
		A      int64   `db:"a" json:"a"`
		B      int64   `db:"b" json:"b"`
		BPort  *string `db:"b_port_name" json:"b_port"`
		Source string  `db:"source" json:"source"`
	}
	links, err := list[lk](ctx, s.DB, `SELECT l.a_device_id AS a, l.b_device_id AS b, l.b_port_name, l.source
		FROM effective_links l JOIN devices da ON da.id=l.a_device_id JOIN devices db ON db.id=l.b_device_id
		WHERE da.floor_id=$1 AND db.floor_id=$1 AND da.pos_x IS NOT NULL AND db.pos_x IS NOT NULL`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	type np struct {
		ID          int64   `db:"id" json:"id"`
		PointNumber string  `db:"point_number" json:"point_number"`
		X           float64 `db:"pos_x" json:"x"`
		Z           float64 `db:"pos_z" json:"z"`
		Occupancy   string  `db:"occupancy" json:"occupancy"`
	}
	nps, err := list[np](ctx, s.DB, `SELECT id, point_number, pos_x, pos_z, occupancy FROM network_points_v
		WHERE floor_id=$1 AND pos_x IS NOT NULL AND pos_z IS NOT NULL`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"floor": f, "rooms": rooms, "devices": devs, "points": nps, "shapes": shapes, "links": links})
}

// ---------- GLB/GLTF model upload ----------

var modelNameRe = regexp.MustCompile(`^b\d+-[a-f0-9]{16}\.glb$`)

func (s *Server) uploadModel(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 60<<20)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		fail(w, 413, "Fayl 60 MB dan katta")
		return
	}
	if len(data) < 12 || !bytes.Equal(data[:4], []byte("glTF")) {
		fail(w, 400, "Faqat binary glTF (.glb) fayl qabul qilinadi")
		return
	}
	if err := os.MkdirAll(s.Cfg.ModelDir, 0o750); err != nil {
		fail(w, 500, "storage_error")
		return
	}
	name := "b" + strconv.FormatInt(id, 10) + "-" + auth.RandomToken(8) + ".glb"
	if err := os.WriteFile(filepath.Join(s.Cfg.ModelDir, name), data, 0o640); err != nil {
		fail(w, 500, "storage_error")
		return
	}
	var old *string
	err = s.DB.QueryRow(r.Context(), `UPDATE buildings b SET model_file=$2 FROM (SELECT model_file FROM buildings WHERE id=$1) o
		WHERE b.id=$1 RETURNING o.model_file`, id, name).Scan(&old)
	if err != nil {
		_ = os.Remove(filepath.Join(s.Cfg.ModelDir, name))
		s.dbErr(w, err)
		return
	}
	if old != nil && modelNameRe.MatchString(*old) {
		_ = os.Remove(filepath.Join(s.Cfg.ModelDir, *old))
	}
	s.audit(r, "model_uploaded", strconv.FormatInt(id, 10), map[string]int{"bytes": len(data)})
	writeJSON(w, 200, map[string]string{"model_file": name})
}

func (s *Server) serveModel(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "file")
	if !modelNameRe.MatchString(name) {
		fail(w, 404, "not_found")
		return
	}
	w.Header().Set("Content-Type", "model/gltf-binary")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, filepath.Join(s.Cfg.ModelDir, name))
}
