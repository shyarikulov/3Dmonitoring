package api

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"

	"infra3d/internal/brand"
)

type reportDef struct {
	title  string
	header []string
	widths []float64 // mm, for PDF (landscape A4 = 277 usable)
	sql    string
}

var reports = map[string]reportDef{
	"devices": {
		title:  "Qurilmalar inventari",
		header: []string{"ID", "Nomi", "Turi", "IP", "MAC", "Holat", "Joylashuv", "Oxirgi faollik", "Manba"},
		widths: []float64{12, 48, 26, 28, 32, 20, 55, 34, 22},
		sql: `SELECT d.id::text, d.name, d.type, COALESCE(host(d.ip),''), COALESCE(d.mac::text,''), d.status,
			COALESCE(concat_ws(' / ', b.name, f.name, r.number),''), COALESCE(to_char(d.last_seen,'YYYY-MM-DD HH24:MI'),''),
			CASE WHEN d.is_simulated THEN 'simulyatsiya' WHEN NOT d.monitoring_enabled THEN 'monitoringsiz' ELSE 'real' END
			FROM devices d LEFT JOIN buildings b ON b.id=d.building_id LEFT JOIN floors f ON f.id=d.floor_id LEFT JOIN rooms r ON r.id=d.room_id
			WHERE d.approval='approved' ORDER BY d.name LIMIT 20000`,
	},
	"network-points": {
		title:  "Network point'lar",
		header: []string{"Nuqta", "Qavat", "Xona", "Switch", "Port", "Patch panel", "VLAN", "Ulangan qurilma", "Holat"},
		widths: []float64{24, 16, 18, 45, 40, 32, 14, 50, 38},
		sql: `SELECT point_number, COALESCE(floor_level::text,''), COALESCE(room_number,''), COALESCE(switch_name,''),
			COALESCE(port_name, switch_port_index::text, ''), COALESCE(patch_panel || ':' || patch_panel_port, patch_panel, ''),
			COALESCE(vlan::text,''), COALESCE(connected_device_name,''), occupancy
			FROM network_points_v ORDER BY floor_level NULLS LAST, room_number NULLS LAST, point_number LIMIT 20000`,
	},
	"alerts": {
		title:  "Hodisalar (oxirgi 30 kun)",
		header: []string{"ID", "Daraja", "Sarlavha", "Qurilma", "Holat", "Takror", "Boshlangan", "Hal qilingan", "Manba"},
		widths: []float64{12, 20, 75, 40, 24, 14, 32, 32, 22},
		sql: `SELECT a.id::text, a.severity, a.title, COALESCE(d.name,''), a.status, a.occurrences::text,
			to_char(a.first_at,'YYYY-MM-DD HH24:MI'), COALESCE(to_char(a.resolved_at,'YYYY-MM-DD HH24:MI'),''), a.source
			FROM alerts a LEFT JOIN devices d ON d.id=a.device_id WHERE a.first_at > now() - interval '30 days'
			ORDER BY a.first_at DESC LIMIT 20000`,
	},
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	def, ok := reports[chi.URLParam(r, "kind")]
	if !ok {
		fail(w, 404, "not_found")
		return
	}
	rows, err := s.DB.Query(r.Context(), def.sql)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	var data [][]string
	for rows.Next() {
		vals := make([]string, len(def.header))
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			rows.Close()
			s.dbErr(w, err)
			return
		}
		data = append(data, vals)
	}
	rows.Close()
	s.audit(r, "report_exported", chi.URLParam(r, "kind"), map[string]any{"format": r.URL.Query().Get("format"), "rows": len(data)})

	stamp := time.Now().Format("20060102-1504")
	base := chi.URLParam(r, "kind") + "-" + stamp
	switch r.URL.Query().Get("format") {
	case "xlsx":
		f := excelize.NewFile()
		defer f.Close()
		sh := "Sheet1"
		_ = f.SetSheetName(sh, "Report")
		sh = "Report"
		hdr := make([]any, len(def.header))
		for i, h := range def.header {
			hdr[i] = h
		}
		_ = f.SetSheetRow(sh, "A1", &hdr)
		for i, row := range data {
			vals := make([]any, len(row))
			for j, v := range row {
				vals[j] = v
			}
			cell, _ := excelize.CoordinatesToCellName(1, i+2)
			_ = f.SetSheetRow(sh, cell, &vals)
		}
		style, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"DCE6F1"}, Pattern: 1}})
		last, _ := excelize.CoordinatesToCellName(len(def.header), 1)
		_ = f.SetCellStyle(sh, "A1", last, style)
		_ = f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.xlsx"`, base))
		_ = f.Write(w)
	case "pdf":
		pdf := fpdf.New("L", "mm", "A4", "")
		tr := pdf.UnicodeTranslatorFromDescriptor("")
		appName := brand.Name(r.Context(), s.DB)
		pdf.SetTitle(def.title, true)
		pdf.SetAutoPageBreak(true, 12)
		pdf.SetFooterFunc(func() {
			pdf.SetY(-10)
			pdf.SetFont("Helvetica", "", 7)
			pdf.CellFormat(0, 5, tr(fmt.Sprintf("%s — %s — %d-sahifa", appName, time.Now().Format("2006-01-02 15:04"), pdf.PageNo())), "", 0, "R", false, 0, "")
		})
		header := func() {
			pdf.SetFont("Helvetica", "B", 8)
			pdf.SetFillColor(220, 230, 241)
			for i, h := range def.header {
				pdf.CellFormat(def.widths[i], 6, tr(h), "1", 0, "L", true, 0, "")
			}
			pdf.Ln(-1)
			pdf.SetFont("Helvetica", "", 7)
		}
		pdf.AddPage()
		pdf.SetFont("Helvetica", "B", 13)
		pdf.CellFormat(0, 8, tr(def.title), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8)
		pdf.CellFormat(0, 5, tr(fmt.Sprintf("Yaratilgan: %s · Yozuvlar: %d", time.Now().Format("2006-01-02 15:04"), len(data))), "", 1, "L", false, 0, "")
		pdf.Ln(2)
		header()
		for _, row := range data {
			if pdf.GetY() > 190 {
				pdf.AddPage()
				header()
			}
			for i, v := range row {
				txt := v
				maxChars := int(def.widths[i] / 1.55)
				if len([]rune(txt)) > maxChars && maxChars > 3 {
					txt = string([]rune(txt)[:maxChars-1]) + "…"
				}
				pdf.CellFormat(def.widths[i], 5, tr(txt), "1", 0, "L", false, 0, "")
			}
			pdf.Ln(-1)
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, base))
		if err := pdf.Output(w); err != nil {
			fail(w, 500, "pdf_error")
		}
	default:
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, base))
		_, _ = w.Write([]byte("\xEF\xBB\xBF")) // BOM so Excel detects UTF-8
		cw := csv.NewWriter(w)
		_ = cw.Write(def.header)
		for _, row := range data {
			for i, v := range row { // neutralize spreadsheet formula injection
				if len(v) > 0 && (v[0] == '=' || v[0] == '+' || v[0] == '-' || v[0] == '@') {
					row[i] = "'" + v
				}
			}
			_ = cw.Write(row)
		}
		cw.Flush()
	}
}
