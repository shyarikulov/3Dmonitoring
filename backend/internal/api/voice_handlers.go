package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"infra3d/internal/sipcall"
)

// Voice prompt of a phone-call channel: the admin uploads a WAV recording ("Diqqat, ...
// tasdiqlash uchun 1 ni bosing"); it is converted to 8 kHz telephony audio and stored.

const maxVoiceUpload = 16 << 20

func (s *Server) voiceChannelKind(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := idParam(w, r)
	if !ok {
		return 0, false
	}
	var kind string
	if err := s.DB.QueryRow(r.Context(), `SELECT kind FROM notify_channels WHERE id=$1`, id).Scan(&kind); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			fail(w, 404, "not_found")
		} else {
			s.dbErr(w, err)
		}
		return 0, false
	}
	if kind != "voice" {
		fail(w, 400, "Ovozli xabar faqat qo'ng'iroq kanali uchun")
		return 0, false
	}
	return id, true
}

func (s *Server) uploadVoiceAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := s.voiceChannelKind(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceUpload+1)
	raw, err := io.ReadAll(r.Body)
	if err != nil || len(raw) == 0 || len(raw) > maxVoiceUpload {
		fail(w, 413, "Fayl 16 MB dan oshmasligi kerak")
		return
	}
	pcm, err := sipcall.DecodeWAV(raw)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if len(pcm) < sipcall.Rate/2 {
		fail(w, 400, "Yozuv juda qisqa (kamida 0,5 soniya)")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE notify_channels SET voice_audio=$2 WHERE id=$1`, id, sipcall.PCMBytes(pcm)); err != nil {
		s.dbErr(w, err)
		return
	}
	sec := float64(len(pcm)) / sipcall.Rate
	s.audit(r, "notify_voice_audio_uploaded", strconv.FormatInt(id, 10), map[string]any{"seconds": sec})
	writeJSON(w, 200, map[string]any{"seconds": sec})
}

func (s *Server) deleteVoiceAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := s.voiceChannelKind(w, r)
	if !ok {
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE notify_channels SET voice_audio=NULL WHERE id=$1`, id); err != nil {
		s.dbErr(w, err)
		return
	}
	s.audit(r, "notify_voice_audio_deleted", strconv.FormatInt(id, 10), nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// getVoiceAudio returns what the phone will play (the recording, or the built-in signal)
// as a WAV the browser can play.
func (s *Server) getVoiceAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := s.voiceChannelKind(w, r)
	if !ok {
		return
	}
	var raw []byte
	if err := s.DB.QueryRow(r.Context(), `SELECT voice_audio FROM notify_channels WHERE id=$1`, id).Scan(&raw); err != nil {
		s.dbErr(w, err)
		return
	}
	pcm, src := sipcall.AlarmTone(), "default"
	if len(raw) > 0 {
		pcm, src = sipcall.PCMFromBytes(raw), "recording"
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Audio-Source", src)
	_, _ = w.Write(sipcall.WAV(pcm))
}
