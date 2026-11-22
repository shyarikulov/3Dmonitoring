package sipcall

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config is one SIP extension on the PBX that the platform uses to place calls.
type Config struct {
	Server   string // PBX host or IP
	Port     int    // default 5060 (UDP)
	User     string // extension number / auth id
	Password string
	Display  string // caller name shown on the phone
}

// Outcome of one call attempt.
type Outcome int

const (
	Failed   Outcome = iota // network / auth / PBX error
	NoAnswer                // rang out, nobody picked up
	Busy                    // busy or declined
	Answered                // picked up, did not press 1
	Acked                   // picked up and pressed 1
)

func (o Outcome) String() string {
	switch o {
	case NoAnswer:
		return "javob berilmadi"
	case Busy:
		return "band yoki rad etildi"
	case Answered:
		return "javob berdi, tasdiqlamadi"
	case Acked:
		return "javob berdi, 1 bosildi (tasdiqlandi)"
	}
	return "xato"
}

// Result describes one call attempt.
type Result struct {
	Outcome Outcome
	Code    int    // final SIP status (0 if none)
	Detail  string // human readable reason for Failed
	Talk    time.Duration
}

// CallOpts tunes one call.
type CallOpts struct {
	Ring    time.Duration // how long to let it ring (default 30 s)
	MaxTalk time.Duration // how long to keep playing the prompt (default 45 s)
	WantAck bool          // keep repeating the prompt until 1 is pressed (else play once)
	Prompt  []int16       // 8 kHz prompt; nil = AlarmTone
}

var NumberRe = regexp.MustCompile(`^\+?[0-9*#]{2,24}$`)

// ---------------------------------------------------------------- transport

type ua struct {
	cfg     Config
	conn    *net.UDPConn
	local   *net.UDPAddr
	domain  string
	tag     string
	inbox   chan *Msg
	reqs    chan *Msg
	mu      sync.Mutex
	closing bool
}

func dialUA(ctx context.Context, cfg Config) (*ua, error) {
	if cfg.Port == 0 {
		cfg.Port = 5060
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "udp", net.JoinHostPort(cfg.Server, strconv.Itoa(cfg.Port)))
	if err != nil {
		return nil, fmt.Errorf("ATS manzili aniqlanmadi: %s", cfg.Server)
	}
	conn := c.(*net.UDPConn)
	u := &ua{cfg: cfg, conn: conn, local: conn.LocalAddr().(*net.UDPAddr), domain: cfg.Server, tag: token(8),
		inbox: make(chan *Msg, 32), reqs: make(chan *Msg, 32)}
	if cfg.Port != 5060 {
		u.domain = net.JoinHostPort(cfg.Server, strconv.Itoa(cfg.Port))
	}
	go u.read()
	return u, nil
}

func (u *ua) close() {
	u.mu.Lock()
	u.closing = true
	u.mu.Unlock()
	_ = u.conn.Close()
}

func (u *ua) read() {
	buf := make([]byte, 65535)
	for {
		n, err := u.conn.Read(buf)
		if err != nil {
			close(u.inbox)
			return
		}
		m, err := Parse(append([]byte(nil), buf[:n]...))
		if err != nil {
			continue
		}
		if m.IsRequest() {
			select {
			case u.reqs <- m:
			default:
			}
			continue
		}
		select {
		case u.inbox <- m:
		default:
		}
	}
}

func (u *ua) send(m *Msg) error {
	_, err := u.conn.Write(m.Bytes())
	return err
}

func token(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (u *ua) via(branch string) string {
	return fmt.Sprintf("SIP/2.0/UDP %s;branch=z9hG4bK%s;rport", u.local.String(), branch)
}

func (u *ua) from() string {
	name := u.cfg.Display
	if name == "" {
		name = "Infra3D"
	}
	return fmt.Sprintf(`"%s" <sip:%s@%s>;tag=%s`, strings.ReplaceAll(name, `"`, ""), u.cfg.User, u.domain, u.tag)
}

func (u *ua) contact() string {
	return fmt.Sprintf("<sip:%s@%s;transport=udp>", u.cfg.User, u.local.String())
}

// transact sends a request (retransmitting on UDP, RFC 3261 timer A/E) and returns the
// first final response, passing provisional ones to onProv. Retransmission stops on the
// first provisional response; ctx bounds the whole wait.
func (u *ua) transact(ctx context.Context, req *Msg, onProv func(*Msg) bool) (*Msg, error) {
	branch := Param(req.Get("Via"), "branch")
	cseq, method := req.CSeq()
	if err := u.send(req); err != nil {
		return nil, fmt.Errorf("ATS'ga yuborib bo'lmadi: %w", err)
	}
	interval := 500 * time.Millisecond
	retrans := time.NewTimer(interval)
	defer retrans.Stop()
	gotProv := false
	deadline := time.NewTimer(32 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			if !gotProv {
				return nil, errors.New("ATS javob bermadi (manzil, port yoki tarmoqni tekshiring)")
			}
			deadline.Reset(time.Hour) // ringing: the caller's ctx/ring timer decides
		case <-retrans.C:
			if !gotProv {
				_ = u.send(req)
				if interval < 4*time.Second {
					interval *= 2
				}
				retrans.Reset(interval)
			}
		case m, ok := <-u.inbox:
			if !ok {
				return nil, errors.New("SIP ulanish yopildi")
			}
			if Param(m.Get("Via"), "branch") != branch {
				continue
			}
			if n, meth := m.CSeq(); n != cseq || meth != method {
				continue
			}
			if m.Code < 200 {
				gotProv = true
				if onProv != nil && !onProv(m) {
					return m, nil
				}
				continue
			}
			return m, nil
		}
	}
}

// ---------------------------------------------------------------- digest auth

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// authorize answers a 401/407 challenge for the given method and request URI.
func authorize(resp *Msg, user, pass, method, uri string) (hdr, value string, err error) {
	name, chal := "Authorization", resp.Get("WWW-Authenticate")
	if resp.Code == 407 {
		name, chal = "Proxy-Authorization", resp.Get("Proxy-Authenticate")
	}
	p := authParams(chal)
	if !strings.EqualFold(p["scheme"], "Digest") || p["nonce"] == "" {
		return "", "", errors.New("ATS noma'lum autentifikatsiya talab qildi")
	}
	if a := p["algorithm"]; a != "" && !strings.EqualFold(a, "MD5") {
		return "", "", fmt.Errorf("ATS %s algoritmini talab qildi (faqat MD5 qo'llanadi)", a)
	}
	ha1 := md5hex(user + ":" + p["realm"] + ":" + pass)
	ha2 := md5hex(method + ":" + uri)
	v := fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", algorithm=MD5`, user, p["realm"], p["nonce"], uri)
	if qop := p["qop"]; qop != "" {
		hasAuth := false
		for _, q := range strings.Split(qop, ",") {
			if strings.TrimSpace(q) == "auth" {
				hasAuth = true
			}
		}
		if !hasAuth {
			return "", "", errors.New("ATS qo'llanmaydigan qop talab qildi")
		}
		cn, nc := token(8), "00000001"
		v += fmt.Sprintf(`, response="%s", qop=auth, nc=%s, cnonce="%s"`, md5hex(ha1+":"+p["nonce"]+":"+nc+":"+cn+":auth:"+ha2), nc, cn)
	} else {
		v += fmt.Sprintf(`, response="%s"`, md5hex(ha1+":"+p["nonce"]+":"+ha2))
	}
	if op := p["opaque"]; op != "" {
		v += fmt.Sprintf(`, opaque="%s"`, op)
	}
	return name, v, nil
}

func authError(code int) string {
	switch code {
	case 401, 407, 403:
		return "ATS login yoki parolni qabul qilmadi (extension raqami va SIP parolini tekshiring)"
	}
	return ""
}

// ---------------------------------------------------------------- REGISTER

func (u *ua) register(ctx context.Context, callID string, cseq *int, expires int) error {
	uri := "sip:" + u.domain
	build := func() *Msg {
		*cseq++
		m := &Msg{Method: "REGISTER", URI: uri}
		m.Add("Via", u.via(token(6)))
		m.Add("Max-Forwards", "70")
		m.Add("From", fmt.Sprintf("<sip:%s@%s>;tag=%s", u.cfg.User, u.domain, u.tag))
		m.Add("To", fmt.Sprintf("<sip:%s@%s>", u.cfg.User, u.domain))
		m.Add("Call-ID", callID)
		m.Add("CSeq", fmt.Sprintf("%d REGISTER", *cseq))
		m.Add("Contact", u.contact())
		m.Add("Expires", strconv.Itoa(expires))
		m.Add("User-Agent", "infra3d-dialer/1.0")
		return m
	}
	req := build()
	resp, err := u.transact(ctx, req, nil)
	if err != nil {
		return err
	}
	if resp.Code == 401 || resp.Code == 407 {
		h, v, err := authorize(resp, u.cfg.User, u.cfg.Password, "REGISTER", uri)
		if err != nil {
			return err
		}
		req = build()
		req.Add(h, v)
		if resp, err = u.transact(ctx, req, nil); err != nil {
			return err
		}
	}
	if resp.Code >= 300 {
		if e := authError(resp.Code); e != "" {
			return errors.New(e)
		}
		return fmt.Errorf("ATS ro'yxatdan o'tkazmadi: %d %s", resp.Code, resp.Reason)
	}
	return nil
}

// Check registers the extension once (credential / reachability test, no call).
func Check(ctx context.Context, cfg Config) error {
	u, err := dialUA(ctx, cfg)
	if err != nil {
		return err
	}
	defer u.close()
	cseq := 0
	callID := token(12) + "@infra3d"
	if err := u.register(ctx, callID, &cseq, 60); err != nil {
		return err
	}
	_ = u.register(ctx, callID, &cseq, 0)
	return nil
}

// ---------------------------------------------------------------- SDP

type media struct {
	addr  *net.UDPAddr
	pt    int // 0 PCMU / 8 PCMA
	dtmf  int // telephone-event payload type, -1 if none
	valid bool
}

func offer(ip net.IP, port int) []byte {
	sid := strconv.FormatInt(time.Now().Unix(), 10)
	return []byte("v=0\r\n" +
		"o=infra3d " + sid + " " + sid + " IN IP4 " + ip.String() + "\r\n" +
		"s=infra3d\r\n" +
		"c=IN IP4 " + ip.String() + "\r\n" +
		"t=0 0\r\n" +
		"m=audio " + strconv.Itoa(port) + " RTP/AVP 0 8 101\r\n" +
		"a=rtpmap:0 PCMU/8000\r\n" +
		"a=rtpmap:8 PCMA/8000\r\n" +
		"a=rtpmap:101 telephone-event/8000\r\n" +
		"a=fmtp:101 0-16\r\n" +
		"a=ptime:20\r\n" +
		"a=sendrecv\r\n")
}

func parseSDP(b []byte) media {
	m := media{pt: -1, dtmf: -1}
	var ip string
	var port int
	var pts []int
	for _, ln := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(ln, "c=IN IP4 "):
			ip = strings.Fields(strings.TrimPrefix(ln, "c=IN IP4 "))[0]
		case strings.HasPrefix(ln, "m=audio "):
			f := strings.Fields(ln)
			if len(f) >= 4 {
				port, _ = strconv.Atoi(f[1])
				for _, p := range f[3:] {
					if n, err := strconv.Atoi(p); err == nil {
						pts = append(pts, n)
					}
				}
			}
		case strings.HasPrefix(ln, "a=rtpmap:"):
			f := strings.Fields(strings.TrimPrefix(ln, "a=rtpmap:"))
			if len(f) == 2 && strings.HasPrefix(strings.ToLower(f[1]), "telephone-event/") {
				m.dtmf, _ = strconv.Atoi(f[0])
			}
		}
	}
	for _, p := range pts {
		if p == 0 || p == 8 {
			m.pt = p
			break
		}
	}
	if a := net.ParseIP(ip); a != nil && port > 0 && m.pt >= 0 {
		m.addr = &net.UDPAddr{IP: a, Port: port}
		m.valid = true
	}
	return m
}

// ---------------------------------------------------------------- call

type dialog struct {
	callID    string
	cseq      int
	remoteTag string
	target    string   // remote Contact URI
	routes    []string // route set
	toHdr     string
}

func (u *ua) inDialog(d *dialog, method string) *Msg {
	d.cseq++
	m := &Msg{Method: method, URI: d.target}
	m.Add("Via", u.via(token(6)))
	m.Add("Max-Forwards", "70")
	for _, r := range d.routes {
		m.Add("Route", r)
	}
	m.Add("From", u.from())
	m.Add("To", d.toHdr)
	m.Add("Call-ID", d.callID)
	m.Add("CSeq", fmt.Sprintf("%d %s", d.cseq, method))
	m.Add("User-Agent", "infra3d-dialer/1.0")
	return m
}

// ackFor builds the ACK of an INVITE transaction (non-2xx: same branch; 2xx: new branch).
func (u *ua) ackFor(inv, resp *Msg, d *dialog) *Msg {
	n, _ := inv.CSeq()
	m := &Msg{Method: "ACK", URI: inv.URI}
	if resp.Code >= 200 && resp.Code < 300 {
		m.URI = d.target
		m.Add("Via", u.via(token(6)))
		for _, r := range d.routes {
			m.Add("Route", r)
		}
	} else {
		m.Add("Via", inv.Get("Via"))
	}
	m.Add("Max-Forwards", "70")
	m.Add("From", inv.Get("From"))
	m.Add("To", resp.Get("To"))
	m.Add("Call-ID", inv.Get("Call-ID"))
	m.Add("CSeq", fmt.Sprintf("%d ACK", n))
	return m
}

// Call dials number through the PBX, plays the prompt and waits for DTMF 1.
func Call(ctx context.Context, cfg Config, number string, o CallOpts) Result {
	if !NumberRe.MatchString(number) {
		return Result{Detail: "raqam formati noto'g'ri"}
	}
	if o.Ring <= 0 {
		o.Ring = 30 * time.Second
	}
	if o.MaxTalk <= 0 {
		o.MaxTalk = 45 * time.Second
	}
	if len(o.Prompt) == 0 {
		o.Prompt = AlarmTone()
	}
	u, err := dialUA(ctx, cfg)
	if err != nil {
		return Result{Detail: err.Error()}
	}
	defer u.close()

	regID := token(12) + "@infra3d"
	regSeq := 0
	if err := u.register(ctx, regID, &regSeq, 300); err != nil {
		return Result{Detail: err.Error()}
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		_ = u.register(c, regID, &regSeq, 0)
		cancel()
	}()

	rtp, err := net.ListenUDP("udp", &net.UDPAddr{IP: u.local.IP})
	if err != nil {
		return Result{Detail: "RTP port ochilmadi: " + err.Error()}
	}
	defer rtp.Close()

	uri := "sip:" + number + "@" + u.domain
	d := &dialog{callID: token(12) + "@infra3d", toHdr: "<" + uri + ">", target: uri}
	sdp := offer(u.local.IP, rtp.LocalAddr().(*net.UDPAddr).Port)
	build := func() *Msg {
		d.cseq++
		m := &Msg{Method: "INVITE", URI: uri}
		m.Add("Via", u.via(token(6)))
		m.Add("Max-Forwards", "70")
		m.Add("From", u.from())
		m.Add("To", d.toHdr)
		m.Add("Call-ID", d.callID)
		m.Add("CSeq", fmt.Sprintf("%d INVITE", d.cseq))
		m.Add("Contact", u.contact())
		m.Add("Allow", "INVITE, ACK, CANCEL, BYE, OPTIONS, INFO")
		m.Add("User-Agent", "infra3d-dialer/1.0")
		m.Add("Content-Type", "application/sdp")
		m.Body = sdp
		return m
	}

	ringCtx, cancelRing := context.WithTimeout(ctx, o.Ring+40*time.Second)
	defer cancelRing()
	inv := build()
	// first attempt returns on the first response (usually the 401/407 challenge); a PBX
	// that does not challenge is handed to ringing(), which owns the ring timer + CANCEL
	resp, err := u.transact(ringCtx, inv, func(*Msg) bool { return false })
	if err == nil && (resp.Code == 401 || resp.Code == 407) {
		_ = u.send(u.ackFor(inv, resp, d))
		h, v, aerr := authorize(resp, cfg.User, cfg.Password, "INVITE", uri)
		if aerr != nil {
			return Result{Code: resp.Code, Detail: aerr.Error()}
		}
		inv = build()
		inv.Add(h, v)
		resp, err = u.ringing(ringCtx, inv, o.Ring)
	} else if err == nil && resp.Code < 200 {
		resp, err = u.ringing(ringCtx, inv, o.Ring)
	}
	if err != nil {
		return Result{Detail: err.Error()}
	}
	if resp.Code >= 300 {
		_ = u.send(u.ackFor(inv, resp, d))
		r := Result{Code: resp.Code}
		switch {
		case resp.Code == 487 || resp.Code == 408 || resp.Code == 480:
			r.Outcome = NoAnswer
		case resp.Code == 486 || resp.Code == 600 || resp.Code == 603:
			r.Outcome = Busy
		default:
			r.Detail = describe(resp)
		}
		return r
	}

	// 200 OK: establish the dialog
	d.remoteTag = Param(resp.Get("To"), "tag")
	d.toHdr = resp.Get("To")
	if c := resp.Get("Contact"); c != "" {
		d.target = AddrURI(c)
	}
	rr := resp.All("Record-Route")
	for i := len(rr) - 1; i >= 0; i-- {
		d.routes = append(d.routes, rr[i])
	}
	ack := u.ackFor(inv, resp, d)
	_ = u.send(ack)
	md := parseSDP(resp.Body)
	if !md.valid {
		u.bye(d)
		return Result{Code: 200, Detail: "ATS G.711 (PCMU/PCMA) kodekini taklif qilmadi"}
	}
	start := time.Now()
	acked := u.talk(ctx, rtp, md, d, ack, o)
	u.bye(d)
	r := Result{Outcome: Answered, Code: 200, Talk: time.Since(start)}
	if acked {
		r.Outcome = Acked
	}
	return r
}

// ringing waits for the final response while the phone rings; on timeout it CANCELs.
func (u *ua) ringing(ctx context.Context, inv *Msg, ring time.Duration) (*Msg, error) {
	timer := time.NewTimer(ring)
	defer timer.Stop()
	type res struct {
		m   *Msg
		err error
	}
	done := make(chan res, 1)
	tctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		m, err := u.transact(tctx, inv, nil)
		done <- res{m, err}
	}()
	select {
	case r := <-done:
		return r.m, r.err
	case <-timer.C:
	}
	// ring time over: CANCEL (same branch/CSeq number as the INVITE)
	n, _ := inv.CSeq()
	c := &Msg{Method: "CANCEL", URI: inv.URI}
	c.Add("Via", inv.Get("Via"))
	c.Add("Max-Forwards", "70")
	c.Add("From", inv.Get("From"))
	c.Add("To", inv.Get("To"))
	c.Add("Call-ID", inv.Get("Call-ID"))
	c.Add("CSeq", fmt.Sprintf("%d CANCEL", n))
	_ = u.send(c)
	select {
	case r := <-done: // normally 487 Request Terminated
		return r.m, r.err
	case <-time.After(5 * time.Second):
		return &Msg{Code: 408, Reason: "Ring timeout"}, nil
	}
}

func describe(m *Msg) string {
	switch m.Code {
	case 403:
		return "ATS qo'ng'iroqqa ruxsat bermadi (403): extension'ga tashqi liniyaga chiqish huquqini bering"
	case 404, 484:
		return fmt.Sprintf("ATS raqamni topmadi (%d): raqam yoki chiquvchi yo'nalish prefiksini tekshiring", m.Code)
	case 488, 415:
		return fmt.Sprintf("ATS audio kodekni qabul qilmadi (%d): extension'da PCMU yoki PCMA yoqing", m.Code)
	case 503:
		return "ATS hozir qo'ng'iroq qila olmaydi (503): liniya yoki trunk band"
	}
	if e := authError(m.Code); e != "" {
		return e
	}
	return fmt.Sprintf("ATS rad etdi: %d %s", m.Code, m.Reason)
}

func (u *ua) bye(d *dialog) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	_, _ = u.transact(ctx, u.inDialog(d, "BYE"), nil)
}

// talk streams the prompt over RTP until DTMF 1, the remote BYE, or MaxTalk.
func (u *ua) talk(ctx context.Context, rtp *net.UDPConn, md media, d *dialog, ack *Msg, o CallOpts) bool {
	digits := make(chan byte, 8)
	stop := make(chan struct{})
	defer close(stop)
	go func() { // inbound RTP: RFC 4733 telephone-event
		buf := make([]byte, 2048)
		var lastTS uint32
		for {
			_ = rtp.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			n, _, err := rtp.ReadFromUDP(buf)
			select {
			case <-stop:
				return
			default:
			}
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					continue
				}
				return
			}
			if n < 16 || buf[0]>>6 != 2 {
				continue
			}
			pt := int(buf[1] & 0x7f)
			if md.dtmf < 0 || pt != md.dtmf {
				continue
			}
			cc := int(buf[0] & 0x0f)
			off := 12 + 4*cc
			if n < off+4 {
				continue
			}
			ts := binary.BigEndian.Uint32(buf[4:8])
			if ts == lastTS { // one event = several packets with the same timestamp
				continue
			}
			lastTS = ts
			select {
			case digits <- eventDigit(buf[off]):
			case <-stop:
				return
			}
		}
	}()

	hungUp := make(chan struct{})
	go func() { // inbound SIP requests during the call
		for {
			select {
			case <-stop:
				return
			case m, ok := <-u.reqs:
				if !ok {
					return
				}
				switch m.Method {
				case "BYE":
					_ = u.send(Response(m, 200, "OK"))
					select {
					case <-hungUp:
					default:
						close(hungUp)
					}
				case "INFO":
					_ = u.send(Response(m, 200, "OK"))
					if dg := infoDigit(m); dg != 0 {
						select {
						case digits <- dg:
						default:
						}
					}
				case "INVITE": // session refresh / re-INVITE: keep our media as is
					r := Response(m, 200, "OK")
					r.Set("To", m.Get("To"))
					r.Add("Contact", u.contact())
					r.Add("Content-Type", "application/sdp")
					r.Body = offer(u.local.IP, rtp.LocalAddr().(*net.UDPAddr).Port)
					_ = u.send(r)
				case "ACK":
				case "OPTIONS", "NOTIFY", "UPDATE":
					_ = u.send(Response(m, 200, "OK"))
				default:
					_ = u.send(Response(m, 501, "Not Implemented"))
				}
			case m, ok := <-u.inbox: // retransmitted 200 OK -> repeat ACK
				if !ok {
					return
				}
				if _, meth := m.CSeq(); meth == "INVITE" && m.Code == 200 {
					_ = u.send(ack)
				}
			}
		}
	}()

	seq := uint16(time.Now().UnixNano())
	ts := uint32(time.Now().UnixNano())
	ssrc := uint32(time.Now().UnixNano() >> 3)
	payload := Encode(md.pt, o.Prompt)
	ackTone := Encode(md.pt, AckTone())
	gap := Encode(md.pt, make([]int16, Rate/2)) // 0.5 s pause between repeats
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	deadline := time.Now().Add(o.MaxTalk)
	stream := append(append([]byte{}, payload...), gap...)
	pos, played := 0, 0
	send := func(frame []byte, mark bool) {
		pkt := make([]byte, 12+len(frame))
		pkt[0] = 0x80
		pkt[1] = byte(md.pt)
		if mark {
			pkt[1] |= 0x80
		}
		binary.BigEndian.PutUint16(pkt[2:], seq)
		binary.BigEndian.PutUint32(pkt[4:], ts)
		binary.BigEndian.PutUint32(pkt[8:], ssrc)
		copy(pkt[12:], frame)
		_, _ = rtp.WriteToUDP(pkt, md.addr)
		seq++
		ts += uint32(len(frame))
	}
	first := true
	for {
		select {
		case <-ctx.Done():
			return false
		case <-hungUp:
			return false
		case dg := <-digits:
			if dg == '1' {
				for p := 0; p < len(ackTone); p += 160 {
					end := min(p+160, len(ackTone))
					send(ackTone[p:end], false)
					time.Sleep(20 * time.Millisecond)
				}
				return true
			}
		case <-tick.C:
			if time.Now().After(deadline) {
				return false
			}
			end := min(pos+160, len(stream))
			send(stream[pos:end], first)
			first = false
			pos = end
			if pos >= len(stream) {
				pos = 0
				played++
				if !o.WantAck && played >= 1 {
					return false
				}
			}
		}
	}
}

func eventDigit(e byte) byte {
	switch {
	case e <= 9:
		return '0' + e
	case e == 10:
		return '*'
	case e == 11:
		return '#'
	}
	return '?'
}

// infoDigit reads DTMF from a SIP INFO (application/dtmf-relay or application/dtmf).
func infoDigit(m *Msg) byte {
	body := strings.TrimSpace(string(m.Body))
	ct := strings.ToLower(m.Get("Content-Type"))
	if strings.Contains(ct, "dtmf-relay") {
		for _, ln := range strings.Split(body, "\n") {
			k, v, ok := strings.Cut(ln, "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "Signal") {
				v = strings.TrimSpace(v)
				if len(v) == 1 {
					return v[0]
				}
			}
		}
		return 0
	}
	if strings.Contains(ct, "dtmf") && len(body) == 1 {
		return body[0]
	}
	return 0
}
