// Package sipcall places outbound alarm phone calls through an IP PBX (Grandstream UCM,
// Asterisk, FreePBX ...) as an ordinary SIP extension: REGISTER, INVITE with digest auth,
// G.711 audio over RTP, DTMF (RFC 4733 or SIP INFO) to acknowledge, BYE.
//
// Only what an alarm dialer needs is implemented (UDP, one call at a time, no re-INVITE
// media changes). The PBX does the routing: internal extensions or outbound trunks, exactly
// as for a desk phone registered on the same extension.
package sipcall

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Msg is one parsed SIP request or response.
type Msg struct {
	// request
	Method, URI string
	// response
	Code   int
	Reason string

	hdr  []header
	Body []byte
}

type header struct{ name, value string }

var compact = map[string]string{
	"v": "Via", "f": "From", "t": "To", "i": "Call-ID", "m": "Contact", "l": "Content-Length",
	"c": "Content-Type", "k": "Supported",
}

func canon(name string) string {
	n := strings.TrimSpace(name)
	if c, ok := compact[strings.ToLower(n)]; ok {
		return c
	}
	return n
}

func (m *Msg) IsRequest() bool { return m.Method != "" }

// Get returns the first value of a header (case-insensitive).
func (m *Msg) Get(name string) string {
	for _, h := range m.hdr {
		if strings.EqualFold(h.name, name) {
			return h.value
		}
	}
	return ""
}

// All returns every value of a header, in order.
func (m *Msg) All(name string) []string {
	var out []string
	for _, h := range m.hdr {
		if strings.EqualFold(h.name, name) {
			out = append(out, h.value)
		}
	}
	return out
}

func (m *Msg) Add(name, value string) { m.hdr = append(m.hdr, header{name, value}) }

func (m *Msg) Set(name, value string) {
	for i, h := range m.hdr {
		if strings.EqualFold(h.name, name) {
			m.hdr[i].value = value
			// drop duplicates
			out := m.hdr[:i+1]
			for _, x := range m.hdr[i+1:] {
				if !strings.EqualFold(x.name, name) {
					out = append(out, x)
				}
			}
			m.hdr = out
			return
		}
	}
	m.Add(name, value)
}

// CSeq returns the sequence number and method.
func (m *Msg) CSeq() (int, string) {
	f := strings.Fields(m.Get("CSeq"))
	if len(f) != 2 {
		return 0, ""
	}
	n, _ := strconv.Atoi(f[0])
	return n, strings.ToUpper(f[1])
}

// Bytes serialises the message (Content-Length always set).
func (m *Msg) Bytes() []byte {
	var b bytes.Buffer
	if m.IsRequest() {
		fmt.Fprintf(&b, "%s %s SIP/2.0\r\n", m.Method, m.URI)
	} else {
		fmt.Fprintf(&b, "SIP/2.0 %d %s\r\n", m.Code, m.Reason)
	}
	for _, h := range m.hdr {
		if strings.EqualFold(h.name, "Content-Length") {
			continue
		}
		fmt.Fprintf(&b, "%s: %s\r\n", h.name, h.value)
	}
	fmt.Fprintf(&b, "Content-Length: %d\r\n\r\n", len(m.Body))
	b.Write(m.Body)
	return b.Bytes()
}

// Parse reads one SIP message from a datagram.
func Parse(data []byte) (*Msg, error) {
	head, body, ok := bytes.Cut(data, []byte("\r\n\r\n"))
	if !ok {
		head, body, ok = bytes.Cut(data, []byte("\n\n"))
		if !ok {
			return nil, errors.New("sip: no header end")
		}
	}
	lines := strings.Split(strings.ReplaceAll(string(head), "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		return nil, errors.New("sip: empty")
	}
	m := &Msg{}
	start := strings.TrimSpace(lines[0])
	if strings.HasPrefix(start, "SIP/2.0 ") {
		parts := strings.SplitN(start, " ", 3)
		code, err := strconv.Atoi(parts[1])
		if err != nil || code < 100 || code > 699 {
			return nil, errors.New("sip: bad status line")
		}
		m.Code = code
		if len(parts) == 3 {
			m.Reason = parts[2]
		}
	} else {
		parts := strings.Fields(start)
		if len(parts) != 3 || parts[2] != "SIP/2.0" {
			return nil, errors.New("sip: bad request line")
		}
		m.Method, m.URI = strings.ToUpper(parts[0]), parts[1]
	}
	for _, ln := range lines[1:] {
		if ln == "" {
			continue
		}
		if (ln[0] == ' ' || ln[0] == '\t') && len(m.hdr) > 0 { // folded header
			m.hdr[len(m.hdr)-1].value += " " + strings.TrimSpace(ln)
			continue
		}
		name, value, ok := strings.Cut(ln, ":")
		if !ok {
			continue
		}
		name = canon(name)
		value = strings.TrimSpace(value)
		// Via / Contact / Record-Route may carry several comma-separated values
		if strings.EqualFold(name, "Via") || strings.EqualFold(name, "Record-Route") || strings.EqualFold(name, "Route") {
			for _, v := range splitList(value) {
				m.Add(name, v)
			}
			continue
		}
		m.Add(name, value)
	}
	if cl := m.Get("Content-Length"); cl != "" {
		n, err := strconv.Atoi(strings.TrimSpace(cl))
		if err == nil && n >= 0 && n <= len(body) {
			body = body[:n]
		}
	}
	m.Body = body
	return m, nil
}

// splitList splits a header value on commas that are not inside <> or quotes.
func splitList(s string) []string {
	var out []string
	depth, quoted, last := 0, false, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			quoted = !quoted
		case '<':
			if !quoted {
				depth++
			}
		case '>':
			if !quoted && depth > 0 {
				depth--
			}
		case ',':
			if !quoted && depth == 0 {
				out = append(out, strings.TrimSpace(s[last:i]))
				last = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[last:]))
}

// Param returns a ;name=value parameter of a header value (outside the <uri>).
func Param(v, name string) string {
	if i := strings.LastIndexByte(v, '>'); i >= 0 {
		v = v[i+1:]
	}
	for _, p := range strings.Split(v, ";")[1:] {
		k, val, _ := strings.Cut(strings.TrimSpace(p), "=")
		if strings.EqualFold(k, name) {
			return strings.Trim(val, `"`)
		}
	}
	return ""
}

// AddrURI returns the URI inside <...> of a name-addr, or the bare URI.
func AddrURI(v string) string {
	if i := strings.IndexByte(v, '<'); i >= 0 {
		if j := strings.IndexByte(v[i:], '>'); j > 0 {
			return v[i+1 : i+j]
		}
	}
	u, _, _ := strings.Cut(strings.TrimSpace(v), ";")
	return u
}

// Response builds a response to a request, copying the dialog headers.
func Response(req *Msg, code int, reason string) *Msg {
	r := &Msg{Code: code, Reason: reason}
	for _, v := range req.All("Via") {
		r.Add("Via", v)
	}
	for _, h := range []string{"From", "To", "Call-ID", "CSeq"} {
		r.Add(h, req.Get(h))
	}
	return r
}

// authParams parses a WWW-/Proxy-Authenticate challenge.
func authParams(v string) map[string]string {
	out := map[string]string{}
	scheme, rest, _ := strings.Cut(strings.TrimSpace(v), " ")
	out["scheme"] = scheme
	for _, p := range splitList(rest) {
		k, val, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(val), `"`)
	}
	return out
}
