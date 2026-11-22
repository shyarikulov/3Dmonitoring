package sipcall

import (
	"context"
	"encoding/binary"
	"math"
	"net"
	"testing"
	"time"
)

func startSim(t *testing.T) (*Sim, Config) {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s := &Sim{User: "6099", Password: "s3cret-pass"}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = s.Serve(ctx, conn) }()
	a := conn.LocalAddr().(*net.UDPAddr)
	return s, Config{Server: "127.0.0.1", Port: a.Port, User: "6099", Password: "s3cret-pass"}
}

func TestParseAndSerialise(t *testing.T) {
	raw := "INVITE sip:100@pbx SIP/2.0\r\nv: SIP/2.0/UDP 10.0.0.1:5060;branch=z9hG4bKa, SIP/2.0/UDP 10.0.0.2;branch=z9hG4bKb\r\n" +
		"f: <sip:6099@pbx>;tag=x\r\nt: <sip:100@pbx>\r\ni: abc\r\nCSeq: 2 INVITE\r\nl: 4\r\n\r\nbodyEXTRA"
	m, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "INVITE" || len(m.All("Via")) != 2 || m.Get("Call-ID") != "abc" || string(m.Body) != "body" {
		t.Fatalf("parse: %+v body=%q", m, m.Body)
	}
	if n, meth := m.CSeq(); n != 2 || meth != "INVITE" {
		t.Fatal("cseq")
	}
	if Param(m.Get("From"), "tag") != "x" || AddrURI(m.Get("From")) != "sip:6099@pbx" {
		t.Fatal("param/uri")
	}
	again, err := Parse(m.Bytes())
	if err != nil || again.Get("Call-ID") != "abc" || string(again.Body) != "body" {
		t.Fatal("round trip")
	}
	if _, err := Parse([]byte("garbage")); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestDigestKnownVector(t *testing.T) {
	// RFC 2617 §3.5 example (HTTP digest, same algorithm)
	resp := &Msg{Code: 401}
	resp.Add("WWW-Authenticate", `Digest realm="testrealm@host.com", qop="auth,auth-int", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", opaque="5ccc069c403ebaf9f0171e9517f40e41"`)
	_, v, err := authorize(resp, "Mufasa", "Circle Of Life", "GET", "/dir/index.html")
	if err != nil {
		t.Fatal(err)
	}
	p := authParams(v)
	ha1 := md5hex("Mufasa:testrealm@host.com:Circle Of Life")
	want := md5hex(ha1 + ":dcd98b7102dd2f0e8b11d0f600bfb0c093:" + p["nc"] + ":" + p["cnonce"] + ":auth:" + md5hex("GET:/dir/index.html"))
	if p["response"] != want || p["opaque"] != "5ccc069c403ebaf9f0171e9517f40e41" {
		t.Fatalf("digest mismatch: %s", v)
	}
	resp2 := &Msg{Code: 401}
	resp2.Add("WWW-Authenticate", `Digest realm="r", nonce="n", algorithm=SHA-256`)
	if _, _, err := authorize(resp2, "u", "p", "INVITE", "sip:x"); err == nil {
		t.Fatal("unsupported algorithm accepted")
	}
}

func TestG711(t *testing.T) {
	for _, s := range []int16{0, 100, -100, 1000, -1000, 8000, -8000, 32000, -32000} {
		got := ULawToLinear(linearToULaw(s))
		if math.Abs(float64(got-s)) > math.Max(64, math.Abs(float64(s))*0.07) {
			t.Fatalf("ulaw %d -> %d", s, got)
		}
	}
	// A-law reference points (ITU-T G.711 tables)
	if linearToALaw(0) != 0xd5 || linearToALaw(-8) != 0x55 || linearToALaw(32767) != 0xaa || linearToALaw(-32768) != 0x2a {
		t.Fatalf("alaw refs: %x %x %x %x", linearToALaw(0), linearToALaw(-8), linearToALaw(32767), linearToALaw(-32768))
	}
}

func TestWAVDecodeResample(t *testing.T) {
	// 16 kHz stereo, 0.5 s of 440 Hz -> 4000 mono samples at 8 kHz
	const rate, n = 16000, 8000
	pcm := make([]int16, n)
	for i := range pcm {
		pcm[i] = int16(math.Sin(2*math.Pi*440*float64(i)/rate) * 10000)
	}
	data := make([]byte, n*4)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(data[i*4:], uint16(s))
		binary.LittleEndian.PutUint16(data[i*4+2:], uint16(s))
	}
	wav := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	fmtc := make([]byte, 20)
	binary.LittleEndian.PutUint32(fmtc[0:], 16)
	binary.LittleEndian.PutUint16(fmtc[4:], 1)
	binary.LittleEndian.PutUint16(fmtc[6:], 2)
	binary.LittleEndian.PutUint32(fmtc[8:], rate)
	binary.LittleEndian.PutUint32(fmtc[12:], rate*4)
	binary.LittleEndian.PutUint16(fmtc[16:], 4)
	binary.LittleEndian.PutUint16(fmtc[18:], 16)
	wav = append(wav, fmtc...)
	wav = append(wav, []byte("data")...)
	sz := make([]byte, 4)
	binary.LittleEndian.PutUint32(sz, uint32(len(data)))
	wav = append(append(wav, sz...), data...)
	out, err := DecodeWAV(wav)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 4000 {
		t.Fatalf("len %d", len(out))
	}
	peak := 0
	for _, s := range out {
		peak = max(peak, int(math.Abs(float64(s))))
	}
	if peak < 8000 || peak > 10500 {
		t.Fatalf("peak %d", peak)
	}
	back, err := DecodeWAV(WAV(out))
	if err != nil || len(back) != len(out) {
		t.Fatal("WAV round trip")
	}
	if _, err := DecodeWAV([]byte("ID3 not a wav file at all, just bytes...........................")); err == nil {
		t.Fatal("mp3 accepted")
	}
}

func TestSDP(t *testing.T) {
	m := parseSDP([]byte("v=0\r\nc=IN IP4 192.168.1.10\r\nm=audio 10000 RTP/AVP 18 8 0 96\r\na=rtpmap:96 telephone-event/8000\r\n"))
	if !m.valid || m.pt != 8 || m.dtmf != 96 || m.addr.String() != "192.168.1.10:10000" {
		t.Fatalf("%+v", m)
	}
	if parseSDP([]byte("v=0\r\nc=IN IP4 1.2.3.4\r\nm=audio 1 RTP/AVP 18\r\n")).valid {
		t.Fatal("G.729-only accepted")
	}
}

func TestCallsAgainstSimulator(t *testing.T) {
	s, cfg := startSim(t)
	ctx := context.Background()
	opts := CallOpts{Ring: 2 * time.Second, MaxTalk: 4 * time.Second, WantAck: true}

	if err := Check(ctx, cfg); err != nil {
		t.Fatalf("register: %v", err)
	}
	bad := cfg
	bad.Password = "wrong"
	if err := Check(ctx, bad); err == nil {
		t.Fatal("wrong password accepted")
	}

	cases := []struct {
		number string
		want   Outcome
	}{
		{"100", Acked},    // RFC 4733
		{"101", Acked},    // SIP INFO
		{"200", Answered}, // never presses 1
		{"486", Busy},
		{"408", NoAnswer}, // CANCEL after ring time
	}
	for _, c := range cases {
		r := Call(ctx, cfg, c.number, opts)
		if r.Outcome != c.want {
			t.Fatalf("%s: got %v (%d %s), want %v", c.number, r.Outcome, r.Code, r.Detail, c.want)
		}
	}
	r := Call(ctx, cfg, "555", opts)
	if r.Outcome != Failed || r.Code != 404 {
		t.Fatalf("unknown number: %+v", r)
	}
	if r := Call(ctx, cfg, "12; DROP", opts); r.Outcome != Failed {
		t.Fatal("bad number accepted")
	}
	if r := Call(ctx, bad, "100", opts); r.Outcome != Failed || r.Detail == "" {
		t.Fatalf("bad credentials: %+v", r)
	}
	time.Sleep(300 * time.Millisecond)
	got := map[string]SimCall{}
	for _, c := range s.Calls() {
		got[c.Number] = c
	}
	if got["100"].RTPPackets < 30 || got["100"].Digit != "1" {
		t.Fatalf("sim did not receive audio: %+v", got["100"])
	}
	if got["408"].Result != "cancelled" || got["486"].Result != "busy" {
		t.Fatalf("sim log: %+v", got)
	}

	// play-once (test call): answered, hangs up after the prompt
	r = Call(ctx, cfg, "200", CallOpts{Ring: 2 * time.Second, MaxTalk: 10 * time.Second})
	if r.Outcome != Answered || r.Talk > 5*time.Second {
		t.Fatalf("play once: %+v", r)
	}
}

func TestUnreachablePBX(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// a bound-but-silent socket: nobody answers
	silent, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer silent.Close()
	r := Call(ctx, Config{Server: "127.0.0.1", Port: silent.LocalAddr().(*net.UDPAddr).Port, User: "1", Password: "x"}, "100", CallOpts{})
	if r.Outcome != Failed {
		t.Fatalf("%+v", r)
	}
}
