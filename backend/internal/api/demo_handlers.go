package api

import (
	"net/http"

	"infra3d/internal/demo"
)

// Demo mode: a clearly labeled simulated factory for presentations. The API only queues
// the request; the worker (on the monitoring network, next to the simulator) executes it.

// getDemo is readable by every signed-in user so the UI can show a "DEMO" marker.
func (s *Server) getDemo(w http.ResponseWriter, r *http.Request) {
	in, err := demo.Status(r.Context(), s.DB, s.RDB)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	writeJSON(w, 200, in)
}

func (s *Server) setDemo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Enabled == nil {
		fail(w, 400, "enabled: true yoki false")
		return
	}
	cur, err := demo.Status(r.Context(), s.DB, s.RDB)
	if err != nil {
		s.dbErr(w, err)
		return
	}
	if cur.State == "working" {
		fail(w, 409, "Oldingi amal hali tugamadi, biroz kuting")
		return
	}
	if err := demo.Request(r.Context(), s.RDB, *body.Enabled); err != nil {
		fail(w, 500, "internal_error")
		return
	}
	action := "demo_disabled"
	if *body.Enabled {
		action = "demo_enabled"
	}
	s.audit(r, action, "demo", nil)
	in, _ := demo.Status(r.Context(), s.DB, s.RDB)
	writeJSON(w, 202, in)
}
