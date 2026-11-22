// Package domain holds shared enums and validation rules.
package domain

import (
	"errors"
	"net"
	"net/netip"
	"strings"
)

var DeviceTypes = []string{
	"desktop", "laptop", "windows_server", "linux_server", "switch", "router", "firewall",
	"access_point", "ip_phone", "ip_camera", "nvr", "printer", "ups", "storage", "smtp_server", "iot", "other",
}

func ValidDeviceType(t string) bool {
	for _, x := range DeviceTypes {
		if x == t {
			return true
		}
	}
	return false
}

var Criticalities = map[string]bool{"low": true, "normal": true, "high": true, "critical": true}
var RoomKindList = []string{"production", "warehouse", "cold_storage", "packaging", "loading", "lab", "canteen",
	"office", "server", "technical", "corridor", "other"}

var RoomKinds = toSet(RoomKindList)

// ShapeKinds: plan elements. dock_in/dock_out = receiving/shipping dock gates,
// entrance = personnel entrance, exit = emergency exit (migration 003).
var ShapeKinds = toSet([]string{"wall", "column", "machine", "conveyor", "rack", "door", "label",
	"dock_in", "dock_out", "entrance", "exit", "stairs"})

// HasSector: devices with a viewing sector (cameras). HasRadius: coverage circle (Wi-Fi APs).
func HasSector(t string) bool { return t == "ip_camera" }
func HasRadius(t string) bool { return t == "access_point" }

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// MonitorableIP rejects addresses that must never be probed (SSRF guard).
func MonitorableIP(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return a, errors.New("noto'g'ri IP manzil")
	}
	if a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a == netip.MustParseAddr("255.255.255.255") {
		return a, errors.New("bu IP manzilni monitoring qilish taqiqlangan")
	}
	return a, nil
}

var privateNets = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
}

// ValidDiscoveryCIDR allows only private IPv4 ranges up to /22 (1022 hosts).
func ValidDiscoveryCIDR(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(s))
	if err != nil {
		return p, errors.New("noto'g'ri CIDR")
	}
	p = p.Masked()
	if !p.Addr().Is4() {
		return p, errors.New("faqat IPv4 diapazon qo'llab-quvvatlanadi")
	}
	if p.Bits() < 22 {
		return p, errors.New("diapazon /22 dan katta bo'lmasligi kerak")
	}
	for _, n := range privateNets {
		if n.Contains(p.Addr()) && n.Bits() <= p.Bits() {
			return p, nil
		}
	}
	return p, errors.New("faqat xususiy (RFC1918) tarmoqlarni skanerlash mumkin")
}

func NormalizeMAC(s string) (string, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(hw) != 6 {
		return "", errors.New("noto'g'ri MAC manzil")
	}
	return hw.String(), nil
}

// HostsIn enumerates usable host addresses of an IPv4 prefix.
func HostsIn(p netip.Prefix) []netip.Addr {
	var out []netip.Addr
	a := p.Masked().Addr()
	last := a
	for x := a; p.Contains(x); x = x.Next() {
		last = x
		out = append(out, x)
	}
	if p.Bits() <= 30 && len(out) >= 2 {
		out = out[1 : len(out)-1] // drop network and broadcast
	}
	_ = last
	return out
}

// Classify guesses a device type from SNMP sysDescr. Used only for discovery
// suggestions; an administrator confirms before the device is monitored.
func Classify(descr string) string {
	d := strings.ToLower(descr)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(d, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("printer", "laserjet", "jetdirect", "officejet", "kyocera", "ricoh"):
		return "printer"
	case has("nvr", "dvr"):
		return "nvr"
	case has("camera", "ipcam", "hikvision", "dahua", "axis"):
		return "ip_camera"
	case has("ip phone", "voip", "yealink", "polycom", "grandstream", "cisco ip phone"):
		return "ip_phone"
	case has("ups", "powerware", "smart-ups"):
		return "ups"
	case has("firewall", "fortigate", "pfsense", "palo alto", "adaptive security"):
		return "firewall"
	case has("access point", "unifi", "wireless"):
		return "access_point"
	case has("routeros", "router", "mikrotik"):
		return "router"
	case has("switch", "catalyst", "procurve", "aruba", "simulated switch"):
		return "switch"
	case has("synology", "qnap", "storage", "nas"):
		return "storage"
	case has("windows") && has("server"):
		return "windows_server"
	case has("windows"):
		return "desktop"
	case has("linux"):
		return "linux_server"
	}
	return "other"
}
