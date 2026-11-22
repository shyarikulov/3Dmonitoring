package monitor

import (
	"context"
	"crypto/tls"
	"net"
	"net/smtp"
	"strconv"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

type ICMPResult struct {
	RTTms float64
	Loss  float64
}

// Ping uses unprivileged ICMP sockets (container sysctl net.ipv4.ping_group_range).
func Ping(ctx context.Context, ip string, count int, timeout time.Duration) (*ICMPResult, error) {
	p, err := probing.NewPinger(ip)
	if err != nil {
		return nil, err
	}
	p.SetPrivileged(false)
	p.Count = count
	p.Interval = 200 * time.Millisecond
	p.Timeout = timeout
	if err := p.RunWithContext(ctx); err != nil {
		return nil, err
	}
	st := p.Statistics()
	return &ICMPResult{RTTms: float64(st.AvgRtt.Microseconds()) / 1000, Loss: st.PacketLoss}, nil
}

func TCPCheck(ctx context.Context, ip string, port int, timeout time.Duration) (bool, float64) {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return false, 0
	}
	c.Close()
	return true, float64(time.Since(start).Microseconds()) / 1000
}

type SMTPResult struct {
	OK           bool
	ResponseMs   float64
	TLS          bool
	CertDaysLeft *float64
	Err          string
}

// SMTPCheck verifies banner/EHLO and inspects the TLS certificate (implicit TLS on 465,
// STARTTLS otherwise). It never sends mail and never authenticates.
func SMTPCheck(ctx context.Context, ip string, port int, timeout time.Duration) SMTPResult {
	start := time.Now()
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return SMTPResult{Err: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	tlsCfg := &tls.Config{InsecureSkipVerify: true, ServerName: ip} // we inspect, not trust
	res := SMTPResult{}
	if port == 465 {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			return SMTPResult{Err: err.Error()}
		}
		res.TLS = true
		certDays(&res, tc.ConnectionState())
		conn = tc
	}
	c, err := smtp.NewClient(conn, ip)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	defer c.Close()
	if err := c.Hello("infra3d-monitor"); err != nil {
		res.Err = err.Error()
		return res
	}
	if !res.TLS {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsCfg); err == nil {
				res.TLS = true
				if st, ok := c.TLSConnectionState(); ok {
					certDays(&res, st)
				}
			}
		}
	}
	_ = c.Quit()
	res.OK = true
	res.ResponseMs = float64(time.Since(start).Microseconds()) / 1000
	return res
}

func certDays(r *SMTPResult, st tls.ConnectionState) {
	if len(st.PeerCertificates) > 0 {
		d := time.Until(st.PeerCertificates[0].NotAfter).Hours() / 24
		r.CertDaysLeft = &d
	}
}

func isSMTPPort(p int) bool { return p == 25 || p == 465 || p == 587 }
