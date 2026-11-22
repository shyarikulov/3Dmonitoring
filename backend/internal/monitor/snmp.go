package monitor

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

// SNMPCred is stored encrypted in credential_profiles.secret_enc.
type SNMPCred struct {
	Version   string `json:"version"` // v2c | v3
	Community string `json:"community,omitempty"`
	Username  string `json:"username,omitempty"`
	Level     string `json:"level,omitempty"` // noAuthNoPriv | authNoPriv | authPriv
	AuthProto string `json:"auth_proto,omitempty"`
	AuthPass  string `json:"auth_pass,omitempty"`
	PrivProto string `json:"priv_proto,omitempty"`
	PrivPass  string `json:"priv_pass,omitempty"`
}

func (c *SNMPCred) Validate() error {
	switch c.Version {
	case "v2c":
		if c.Community == "" {
			return errors.New("community kerak")
		}
	case "v3":
		if c.Username == "" {
			return errors.New("username kerak")
		}
		switch c.Level {
		case "noAuthNoPriv":
		case "authNoPriv", "authPriv":
			if len(c.AuthPass) < 8 {
				return errors.New("auth parol kamida 8 belgi")
			}
			if c.Level == "authPriv" && len(c.PrivPass) < 8 {
				return errors.New("priv parol kamida 8 belgi")
			}
		default:
			return errors.New("noto'g'ri security level")
		}
	default:
		return errors.New("version v2c yoki v3 bo'lishi kerak")
	}
	return nil
}

type IfState struct {
	Index     int
	Name      string
	Admin     string
	Oper      string
	SpeedMbps int64
	InErr     int64
	OutErr    int64
}

type SNMPData struct {
	SysName     string
	SysDescr    string
	SysObjectID string
	UptimeSec   int64
	CPU         *float64
	Mem         *float64
	Ifaces      []IfState
}

const (
	oidSysDescr    = ".1.3.6.1.2.1.1.1.0"
	oidSysObjectID = ".1.3.6.1.2.1.1.2.0"
	oidSysUpTime   = ".1.3.6.1.2.1.1.3.0"
	oidSysName     = ".1.3.6.1.2.1.1.5.0"
	oidMemTotal    = ".1.3.6.1.4.1.2021.4.5.0"
	oidMemAvail    = ".1.3.6.1.4.1.2021.4.6.0"
	oidCPUIdle     = ".1.3.6.1.4.1.2021.11.11.0"
	oidIfDescr     = ".1.3.6.1.2.1.2.2.1.2"
	oidIfSpeed     = ".1.3.6.1.2.1.2.2.1.5"
	oidIfAdmin     = ".1.3.6.1.2.1.2.2.1.7"
	oidIfOper      = ".1.3.6.1.2.1.2.2.1.8"
	oidIfInErr     = ".1.3.6.1.2.1.2.2.1.14"
	oidIfOutErr    = ".1.3.6.1.2.1.2.2.1.20"
)

var operNames = map[int64]string{1: "up", 2: "down", 3: "testing", 4: "unknown", 5: "dormant", 6: "notPresent", 7: "lowerLayerDown"}

func client(ctx context.Context, ip string, port int, c *SNMPCred, timeout time.Duration) (*gosnmp.GoSNMP, error) {
	g := &gosnmp.GoSNMP{
		Target:         ip,
		Port:           uint16(port),
		Timeout:        timeout,
		Retries:        1,
		MaxOids:        gosnmp.MaxOids,
		MaxRepetitions: 25,
		Context:        ctx,
	}
	switch c.Version {
	case "v2c":
		g.Version = gosnmp.Version2c
		g.Community = c.Community
	case "v3":
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		usm := &gosnmp.UsmSecurityParameters{UserName: c.Username}
		switch c.Level {
		case "authPriv":
			g.MsgFlags = gosnmp.AuthPriv
		case "authNoPriv":
			g.MsgFlags = gosnmp.AuthNoPriv
		default:
			g.MsgFlags = gosnmp.NoAuthNoPriv
		}
		if g.MsgFlags != gosnmp.NoAuthNoPriv {
			usm.AuthenticationPassphrase = c.AuthPass
			switch strings.ToUpper(c.AuthProto) {
			case "MD5":
				usm.AuthenticationProtocol = gosnmp.MD5
			case "SHA256":
				usm.AuthenticationProtocol = gosnmp.SHA256
			case "SHA512":
				usm.AuthenticationProtocol = gosnmp.SHA512
			default:
				usm.AuthenticationProtocol = gosnmp.SHA
			}
		}
		if g.MsgFlags == gosnmp.AuthPriv {
			usm.PrivacyPassphrase = c.PrivPass
			switch strings.ToUpper(c.PrivProto) {
			case "DES":
				usm.PrivacyProtocol = gosnmp.DES
			case "AES256":
				usm.PrivacyProtocol = gosnmp.AES256
			default:
				usm.PrivacyProtocol = gosnmp.AES
			}
		}
		g.SecurityParameters = usm
	default:
		return nil, fmt.Errorf("unsupported snmp version %q", c.Version)
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return g, nil
}

// PollSNMP reads system info, host resources and (if walk) the interface table.
// It is strictly read-only.
func PollSNMP(ctx context.Context, ip string, port int, c *SNMPCred, timeout time.Duration, walk bool) (*SNMPData, error) {
	g, err := client(ctx, ip, port, c, timeout)
	if err != nil {
		return nil, err
	}
	defer g.Conn.Close()

	res, err := g.Get([]string{oidSysDescr, oidSysObjectID, oidSysUpTime, oidSysName, oidMemTotal, oidMemAvail, oidCPUIdle})
	if err != nil {
		return nil, err
	}
	if res.Error != gosnmp.NoError {
		return nil, fmt.Errorf("snmp error %v", res.Error)
	}
	d := &SNMPData{}
	var memTotal, memAvail *float64
	for _, v := range res.Variables {
		if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance || v.Type == gosnmp.Null {
			continue
		}
		switch v.Name {
		case oidSysDescr:
			d.SysDescr = str(v.Value)
		case oidSysObjectID:
			d.SysObjectID = str(v.Value)
		case oidSysName:
			d.SysName = str(v.Value)
		case oidSysUpTime:
			d.UptimeSec = gosnmp.ToBigInt(v.Value).Int64() / 100
		case oidMemTotal:
			f := float64(gosnmp.ToBigInt(v.Value).Int64())
			memTotal = &f
		case oidMemAvail:
			f := float64(gosnmp.ToBigInt(v.Value).Int64())
			memAvail = &f
		case oidCPUIdle:
			f := 100 - float64(gosnmp.ToBigInt(v.Value).Int64())
			if f >= 0 && f <= 100 {
				d.CPU = &f
			}
		}
	}
	if memTotal != nil && memAvail != nil && *memTotal > 0 {
		f := (1 - *memAvail / *memTotal) * 100
		d.Mem = &f
	}
	if !walk {
		return d, nil
	}

	ifs := map[int]*IfState{}
	get := func(i int) *IfState {
		s, ok := ifs[i]
		if !ok {
			s = &IfState{Index: i}
			ifs[i] = s
		}
		return s
	}
	cols := []string{oidIfDescr, oidIfSpeed, oidIfAdmin, oidIfOper, oidIfInErr, oidIfOutErr}
	for _, col := range cols {
		pdus, err := g.BulkWalkAll(col)
		if err != nil {
			return d, fmt.Errorf("walk %s: %w", col, err)
		}
		for _, p := range pdus {
			idx, err := strconv.Atoi(p.Name[strings.LastIndex(p.Name, ".")+1:])
			if err != nil {
				continue
			}
			s := get(idx)
			switch col {
			case oidIfDescr:
				s.Name = str(p.Value)
			case oidIfSpeed:
				s.SpeedMbps = gosnmp.ToBigInt(p.Value).Int64() / 1_000_000
			case oidIfAdmin:
				s.Admin = operNames[gosnmp.ToBigInt(p.Value).Int64()]
			case oidIfOper:
				s.Oper = operNames[gosnmp.ToBigInt(p.Value).Int64()]
			case oidIfInErr:
				s.InErr = gosnmp.ToBigInt(p.Value).Int64()
			case oidIfOutErr:
				s.OutErr = gosnmp.ToBigInt(p.Value).Int64()
			}
		}
	}
	for _, s := range ifs {
		d.Ifaces = append(d.Ifaces, *s)
	}
	return d, nil
}

func str(v any) string {
	switch x := v.(type) {
	case []byte:
		return strings.ToValidUTF8(string(x), "?")
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}
