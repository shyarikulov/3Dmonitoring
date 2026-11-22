package api

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png" // decode the snapshot to validate it and read its size
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-pdf/fpdf"

	"infra3d/internal/brand"
)

const maxSnapshotBytes = 12 << 20

// floorSnapshotPDF turns a 3D view captured in the browser into a printable A4 report.
// Only the picture comes from the client; every number on the page (device counts,
// problem list, building and floor names) is read from the database, so a printout
// cannot claim states the platform does not have.
func (s *Server) floorSnapshotPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	// body = the PNG itself (same raw-upload style as plans and logos)
	r.Body = http.MaxBytesReader(w, r.Body, maxSnapshotBytes+1)
	raw, err := io.ReadAll(r.Body)
	if err != nil || len(raw) == 0 || len(raw) > maxSnapshotBytes {
		fail(w, 413, "Rasm 12 MB dan oshmasligi kerak")
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || format != "png" || cfg.Width < 16 || cfg.Height < 16 || cfg.Width > 8192 || cfg.Height > 8192 {
		fail(w, 400, "Rasm PNG formatida emas yoki o'lchami noto'g'ri")
		return
	}
	view := "3D ko'rinish"
	if r.URL.Query().Get("view") == "walk" {
		view = "Yurish rejimi"
	}

	ctx := r.Context()
	var building, floor string
	var sim bool
	if err := s.DB.QueryRow(ctx, `SELECT b.name, f.name, b.is_simulated FROM floors f JOIN buildings b ON b.id=f.building_id WHERE f.id=$1`, id).
		Scan(&building, &floor, &sim); err != nil {
		s.dbErr(w, err)
		return
	}
	type count struct {
		Status string `db:"status"`
		N      int64  `db:"n"`
	}
	counts, err := list[count](ctx, s.DB, `SELECT status, count(*) AS n FROM devices WHERE floor_id=$1 AND approval='approved' GROUP BY status`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	type problem struct {
		Name     string  `db:"name"`
		Type     string  `db:"type"`
		Status   string  `db:"status"`
		IP       *string `db:"ip"`
		Location *string `db:"location"`
	}
	problems, err := list[problem](ctx, s.DB, `SELECT d.name, d.type, d.status, host(d.ip) AS ip,
		NULLIF(concat_ws(' / ', rm.number, rm.name), '') AS location
		FROM devices d LEFT JOIN rooms rm ON rm.id=d.room_id
		WHERE d.floor_id=$1 AND d.approval='approved' AND d.status IN ('offline','degraded')
		ORDER BY d.status DESC, d.criticality DESC, d.name LIMIT 40`, id)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	var org *string
	var logo []byte
	var logoType *string
	_ = s.DB.QueryRow(ctx, `SELECT org_name, logo, logo_type FROM branding WHERE id=1`).Scan(&org, &logo, &logoType)
	appName := brand.Name(ctx, s.DB)

	pdf := fpdf.New("L", "mm", "A4", "")
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	title := fmt.Sprintf("%s — %s", building, floor)
	pdf.SetTitle(title, true)
	pdf.SetAutoPageBreak(true, 12)
	now := time.Now()
	pdf.SetFooterFunc(func() {
		pdf.SetY(-9)
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(0, 5, tr(fmt.Sprintf("%s · %s · %s · %d-sahifa", appName, sessionFrom(r).Username, now.Format("2006-01-02 15:04"), pdf.PageNo())), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	// header: organisation logo + name, title line
	x := 10.0
	if len(logo) > 0 && logoType != nil && (*logoType == "image/png" || *logoType == "image/jpeg") {
		typ := "PNG"
		if *logoType == "image/jpeg" {
			typ = "JPG"
		}
		pdf.RegisterImageOptionsReader("logo", fpdf.ImageOptions{ImageType: typ}, bytes.NewReader(logo))
		if pdf.Ok() {
			pdf.ImageOptions("logo", 10, 8, 0, 14, false, fpdf.ImageOptions{ImageType: typ}, 0, "")
			x = 28
		}
		pdf.ClearError() // a logo fpdf cannot read must not break the report
	}
	pdf.SetXY(x, 8)
	pdf.SetFont("Helvetica", "B", 14)
	pdf.SetTextColor(20, 24, 32)
	name := appName
	if org != nil {
		name = *org
	}
	pdf.CellFormat(0, 7, tr(name), "", 2, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(80, 86, 98)
	pdf.CellFormat(0, 5, tr(fmt.Sprintf("%s · %s · %s", title, view, now.Format("2006-01-02 15:04"))), "", 2, "L", false, 0, "")
	if sim {
		pdf.SetTextColor(126, 34, 206)
		pdf.SetFont("Helvetica", "B", 8)
		pdf.CellFormat(0, 4, tr("SIMULYATSIYA — real bino emas, ma'lumotlar sinov uchun"), "", 2, "L", false, 0, "")
	}
	pdf.SetDrawColor(200, 205, 212)
	pdf.Line(10, 25, 287, 25)

	// the picture, fitted into the page width and at most 118 mm high
	pdf.RegisterImageOptionsReader("view", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(raw))
	if !pdf.Ok() {
		fail(w, 400, "Rasmni PDF ga joylab bo'lmadi")
		return
	}
	iw, ih := 277.0, 277.0*float64(cfg.Height)/float64(cfg.Width)
	if ih > 118 {
		ih = 118
		iw = ih * float64(cfg.Width) / float64(cfg.Height)
	}
	pdf.ImageOptions("view", 10+(277-iw)/2, 28, iw, ih, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	pdf.SetY(28 + ih + 4)

	// status summary from the database
	label := map[string]string{"online": "Onlayn", "degraded": "Muammoli", "offline": "Oflayn", "unknown": "Noma'lum", "unmonitored": "Monitoringsiz"}
	color := map[string][3]int{"online": {66, 214, 160}, "degraded": {255, 180, 84}, "offline": {255, 93, 98}, "unknown": {124, 135, 153}, "unmonitored": {74, 84, 104}}
	var total int64
	for _, c := range counts {
		total += c.N
	}
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetTextColor(20, 24, 32)
	pdf.CellFormat(40, 6, tr(fmt.Sprintf("Qurilmalar: %d", total)), "", 0, "L", false, 0, "")
	for _, st := range []string{"online", "degraded", "offline", "unknown", "unmonitored"} {
		var n int64
		for _, c := range counts {
			if c.Status == st {
				n = c.N
			}
		}
		col := color[st]
		pdf.SetFillColor(col[0], col[1], col[2])
		pdf.Rect(pdf.GetX(), pdf.GetY()+1.5, 3, 3, "F")
		pdf.SetX(pdf.GetX() + 4)
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(40, 6, tr(label[st]+": "+strconv.FormatInt(n, 10)), "", 0, "L", false, 0, "")
	}
	pdf.Ln(8)

	if len(problems) > 0 {
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(0, 6, tr(fmt.Sprintf("Muammoli qurilmalar (%d ta ko'rsatilgan)", len(problems))), "", 1, "L", false, 0, "")
		widths := []float64{60, 35, 30, 40, 112}
		pdf.SetFillColor(225, 230, 240)
		pdf.SetFont("Helvetica", "B", 8)
		for i, h := range []string{"Qurilma", "Turi", "Holat", "IP", "Joylashuv"} {
			pdf.CellFormat(widths[i], 6, tr(h), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Helvetica", "", 8)
		for _, p := range problems {
			ip, loc := "—", "—"
			if p.IP != nil {
				ip = *p.IP
			}
			if p.Location != nil {
				loc = *p.Location
			}
			for i, v := range []string{p.Name, p.Type, label[p.Status], ip, loc} {
				pdf.CellFormat(widths[i], 5.5, tr(v), "1", 0, "L", false, 0, "")
			}
			pdf.Ln(-1)
		}
	} else {
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(0, 6, tr("Bu qavatda oflayn yoki muammoli qurilma yo'q."), "", 1, "L", false, 0, "")
	}

	if err := pdf.Error(); err != nil {
		fail(w, 500, "pdf_error")
		return
	}
	s.audit(r, "floor_snapshot_pdf", strconv.FormatInt(id, 10), map[string]any{"bytes": len(raw), "w": cfg.Width, "h": cfg.Height})
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="infra3d-qavat-%d-%s.pdf"`, id, now.Format("20060102-1504")))
	if err := pdf.Output(w); err != nil {
		fail(w, 500, "pdf_error")
	}
}
