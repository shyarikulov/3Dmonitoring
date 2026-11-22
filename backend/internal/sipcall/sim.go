package sipcall

import (
	"context"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"net"
	"strings"
	"sync"
	"time"
)

// Simulated PBX for the lab and tests. It authenticates one extension with digest auth and
// behaves by the dialled number:
//
//	100  answers, presses 1 (RFC 4733 RTP event) after ~0.6 s of audio
//	101  answers, presses 1 via SIP INFO
//	200  answers, never presses anything (hangs up after 20 s)
//	486  busy
//	408  rings until cancelled
//	other numbers: 404
type Sim struct {
	User, Password string
	Realm          string

	mu    sync.Mutex
	calls map[string]*simCall
	Log   []SimCall
}

// SimCall is what the simulator observed for one call (for assertions).
type SimCall struct {
	Number     string
	Result     string // answered | busy | cancelled | not_found | rejected_auth
	RTPPackets int
	Digit      string
	At         time.Time
}

type simCall struct {
	number   string
	from     *net.UDPAddr
	inv      *Msg
	rtp      *net.UDPConn
	toTag    string
	done     chan struct{}
	once     sync.Once
	packets  int
	digit    string
	answered bool
}

// SimPassword derives the lab extension password from the simulator community.
func SimPassword(community string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte("sip:" + community))
	return fmt.Sprintf("sip_sim_%08x", h.Sum32())
}

// SimUser is the lab extension number.
const SimUser = "6099"

func (s *Sim) record(c SimCall) {
	s.mu.Lock()
	c.At = time.Now()
	s.Log = append(s.Log, c)
	if len(s.Log) > 200 {
		s.Log = s.Log[len(s.Log)-200:]
	}
	s.mu.Unlock()
}

// Calls returns a copy of the call log.
func (s *Sim) Calls() []SimCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SimCall(nil), s.Log...)
}

func (s *Sim) nonce() string { return fmt.Sprintf("%x", time.Now().UnixNano()/int64(time.Minute)) }

func (s *Sim) checkAuth(m *Msg, hdr string) bool {
	v := m.Get(hdr)
	if v == "" {
		return false
	}
	p := authParams(v)
	if p["username"] != s.User {
		return false
	}
	ha1 := md5hex(s.User + ":" + s.Realm + ":" + s.Password)
	ha2 := md5hex(m.Method + ":" + p["uri"])
	want := md5hex(ha1 + ":" + p["nonce"] + ":" + ha2)
	if p["qop"] == "auth" {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + p["nc"] + ":" + p["cnonce"] + ":auth:" + ha2)
	}
	return p["response"] == want
}

// Serve answers SIP on conn until ctx ends.
func (s *Sim) Serve(ctx context.Context, conn *net.UDPConn) error {
	if s.Realm == "" {
		s.Realm = "infra3d-lab"
	}
	s.mu.Lock()
	if s.calls == nil {
		s.calls = map[string]*simCall{}
	}
	s.mu.Unlock()
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	buf := make([]byte, 65535)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		m, err := Parse(append([]byte(nil), buf[:n]...))
		if err != nil || !m.IsRequest() {
			continue
		}
		s.handle(ctx, conn, from, m)
	}
}

func (s *Sim) reply(conn *net.UDPConn, to *net.UDPAddr, r *Msg) {
	_, _ = conn.WriteToUDP(r.Bytes(), to)
}

func (s *Sim) challenge(conn *net.UDPConn, to *net.UDPAddr, m *Msg, code int) {
	hdr, reason := "WWW-Authenticate", "Unauthorized"
	if code == 407 {
		hdr, reason = "Proxy-Authenticate", "Proxy Authentication Required"
	}
	r := Response(m, code, reason)
	r.Set("To", m.Get("To")+";tag=sim"+token(3))
	r.Add(hdr, fmt.Sprintf(`Digest realm="%s", nonce="%s", qop="auth", algorithm=MD5`, s.Realm, s.nonce()))
	s.reply(conn, to, r)
}

func (s *Sim) handle(ctx context.Context, conn *net.UDPConn, from *net.UDPAddr, m *Msg) {
	callID := m.Get("Call-ID")
	switch m.Method {
	case "REGISTER":
		if m.Get("Authorization") == "" {
			s.challenge(conn, from, m, 401)
			return
		}
		if !s.checkAuth(m, "Authorization") {
			s.reply(conn, from, Response(m, 403, "Forbidden"))
			return
		}
		r := Response(m, 200, "OK")
		r.Add("Contact", m.Get("Contact")+";expires="+m.Get("Expires"))
		s.reply(conn, from, r)
	case "INVITE":
		s.mu.Lock()
		existing := s.calls[callID]
		s.mu.Unlock()
		if existing != nil { // retransmission
			return
		}
		if m.Get("Proxy-Authorization") == "" {
			s.challenge(conn, from, m, 407)
			return
		}
		if !s.checkAuth(m, "Proxy-Authorization") {
			s.reply(conn, from, Response(m, 403, "Forbidden"))
			s.record(SimCall{Result: "rejected_auth"})
			return
		}
		number := strings.TrimPrefix(AddrURI(m.URI), "sip:")
		number, _, _ = strings.Cut(number, "@")
		c := &simCall{number: number, from: from, inv: m, toTag: "sim" + token(4), done: make(chan struct{})}
		s.mu.Lock()
		s.calls[callID] = c
		s.mu.Unlock()
		s.reply(conn, from, Response(m, 100, "Trying"))
		go s.runCall(ctx, conn, c)
	case "CANCEL":
		s.reply(conn, from, Response(m, 200, "OK"))
		s.mu.Lock()
		c := s.calls[callID]
		s.mu.Unlock()
		if c != nil && !c.answered {
			r := Response(c.inv, 487, "Request Terminated")
			r.Set("To", c.inv.Get("To")+";tag="+c.toTag)
			s.reply(conn, from, r)
			s.finish(callID, c, SimCall{Number: c.number, Result: "cancelled"})
		}
	case "BYE":
		s.reply(conn, from, Response(m, 200, "OK"))
		s.mu.Lock()
		c := s.calls[callID]
		s.mu.Unlock()
		if c != nil {
			s.finish(callID, c, SimCall{Number: c.number, Result: "answered"})
		}
	case "ACK":
	default:
		s.reply(conn, from, Response(m, 200, "OK"))
	}
}

func (s *Sim) finish(callID string, c *simCall, rec SimCall) {
	c.once.Do(func() {
		s.mu.Lock()
		rec.RTPPackets = c.packets
		rec.Digit = c.digit
		delete(s.calls, callID)
		s.mu.Unlock()
		close(c.done)
		if c.rtp != nil {
			_ = c.rtp.Close()
		}
		s.record(rec)
	})
}

func (s *Sim) final(conn *net.UDPConn, c *simCall, code int, reason string) {
	r := Response(c.inv, code, reason)
	r.Set("To", c.inv.Get("To")+";tag="+c.toTag)
	s.reply(conn, c.from, r)
}

func (s *Sim) runCall(ctx context.Context, conn *net.UDPConn, c *simCall) {
	callID := c.inv.Get("Call-ID")
	switch c.number {
	case "486":
		s.final(conn, c, 486, "Busy Here")
		s.finish(callID, c, SimCall{Number: c.number, Result: "busy"})
		return
	case "100", "101", "200", "408":
	default:
		s.final(conn, c, 404, "Not Found")
		s.finish(callID, c, SimCall{Number: c.number, Result: "not_found"})
		return
	}
	ringing := Response(c.inv, 180, "Ringing")
	ringing.Set("To", c.inv.Get("To")+";tag="+c.toTag)
	s.reply(conn, c.from, ringing)
	if c.number == "408" {
		select { // rings until CANCEL (or 2 min safety)
		case <-c.done:
		case <-time.After(2 * time.Minute):
			s.finish(callID, c, SimCall{Number: c.number, Result: "cancelled"})
		case <-ctx.Done():
		}
		return
	}
	select {
	case <-time.After(400 * time.Millisecond):
	case <-c.done:
		return
	}
	rtp, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		s.final(conn, c, 500, "Server Error")
		return
	}
	s.mu.Lock()
	c.rtp = rtp
	c.answered = true
	s.mu.Unlock()
	local := conn.LocalAddr().(*net.UDPAddr).IP
	if local == nil || local.IsUnspecified() {
		local = net.IPv4(127, 0, 0, 1)
		if c.from.IP.To4() != nil && !c.from.IP.IsLoopback() {
			if a, err := net.Dial("udp", c.from.String()); err == nil {
				local = a.LocalAddr().(*net.UDPAddr).IP
				_ = a.Close()
			}
		}
	}
	ok := Response(c.inv, 200, "OK")
	ok.Set("To", c.inv.Get("To")+";tag="+c.toTag)
	ok.Add("Contact", fmt.Sprintf("<sip:%s@%s>", c.number, conn.LocalAddr().(*net.UDPAddr).String()))
	if l := conn.LocalAddr().(*net.UDPAddr); l.IP == nil || l.IP.IsUnspecified() {
		ok.Set("Contact", fmt.Sprintf("<sip:%s@%s>", c.number, net.JoinHostPort(local.String(), fmt.Sprint(l.Port))))
	}
	ok.Add("Content-Type", "application/sdp")
	ok.Body = []byte(fmt.Sprintf("v=0\r\no=sim 1 1 IN IP4 %s\r\ns=sim\r\nc=IN IP4 %s\r\nt=0 0\r\nm=audio %d RTP/AVP 0 101\r\na=rtpmap:0 PCMU/8000\r\na=rtpmap:101 telephone-event/8000\r\na=sendrecv\r\n",
		local, local, rtp.LocalAddr().(*net.UDPAddr).Port))
	s.reply(conn, c.from, ok)

	// receive caller audio; symmetric RTP (send events back to where audio comes from)
	var peer *net.UDPAddr
	buf := make([]byte, 2048)
	sentDigit := false
	limit := time.Now().Add(20 * time.Second)
	for time.Now().Before(limit) {
		_ = rtp.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		n, src, err := rtp.ReadFromUDP(buf)
		select {
		case <-c.done:
			return
		default:
		}
		if err == nil && n > 12 {
			s.mu.Lock()
			c.packets++
			pk := c.packets
			s.mu.Unlock()
			peer = src
			if !sentDigit && pk >= 30 {
				sentDigit = true
				switch c.number {
				case "100":
					s.sendEvent(rtp, peer, 1)
					s.mu.Lock()
					c.digit = "1"
					s.mu.Unlock()
				case "101":
					info := &Msg{Method: "INFO", URI: AddrURI(c.inv.Get("Contact"))}
					info.Add("Via", fmt.Sprintf("SIP/2.0/UDP %s;branch=z9hG4bK%s", conn.LocalAddr().String(), token(5)))
					info.Add("From", c.inv.Get("To")+";tag="+c.toTag)
					info.Add("To", c.inv.Get("From"))
					info.Add("Call-ID", callID)
					info.Add("CSeq", "1 INFO")
					info.Add("Content-Type", "application/dtmf-relay")
					info.Body = []byte("Signal=1\r\nDuration=160\r\n")
					s.reply(conn, c.from, info)
					s.mu.Lock()
					c.digit = "1"
					s.mu.Unlock()
				}
			}
		}
	}
	// nobody hung up within 20 s: the "phone" hangs up
	bye := &Msg{Method: "BYE", URI: AddrURI(c.inv.Get("Contact"))}
	bye.Add("Via", fmt.Sprintf("SIP/2.0/UDP %s;branch=z9hG4bK%s", conn.LocalAddr().String(), token(5)))
	bye.Add("From", c.inv.Get("To")+";tag="+c.toTag)
	bye.Add("To", c.inv.Get("From"))
	bye.Add("Call-ID", callID)
	bye.Add("CSeq", "2 BYE")
	s.reply(conn, c.from, bye)
	s.finish(callID, c, SimCall{Number: c.number, Result: "answered"})
}

// sendEvent sends one RFC 4733 DTMF event (3 packets, last with the end bit).
func (s *Sim) sendEvent(rtp *net.UDPConn, to *net.UDPAddr, digit byte) {
	ts := uint32(time.Now().UnixNano())
	for i := 0; i < 3; i++ {
		p := make([]byte, 16)
		p[0] = 0x80
		p[1] = 101
		if i == 0 {
			p[1] |= 0x80
		}
		binary.BigEndian.PutUint16(p[2:], uint16(1000+i))
		binary.BigEndian.PutUint32(p[4:], ts)
		binary.BigEndian.PutUint32(p[8:], 0x51e1)
		p[12] = digit
		p[13] = 10
		if i == 2 {
			p[13] |= 0x80
		}
		binary.BigEndian.PutUint16(p[14:], uint16(160*(i+1)))
		_, _ = rtp.WriteToUDP(p, to)
		time.Sleep(20 * time.Millisecond)
	}
}
