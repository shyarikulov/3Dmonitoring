package domain

import (
	"net/netip"
	"testing"
)

func TestMonitorableIP(t *testing.T) {
	for _, bad := range []string{"127.0.0.1", "0.0.0.0", "224.0.0.1", "169.254.1.1", "::1", "abc"} {
		if _, err := MonitorableIP(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	for _, ok := range []string{"10.1.2.3", "192.168.0.10", "8.8.8.8"} {
		if _, err := MonitorableIP(ok); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
}

func TestDiscoveryCIDR(t *testing.T) {
	for _, bad := range []string{"8.8.8.0/24", "10.0.0.0/16", "127.0.0.0/24", "fd00::/120", "x"} {
		if _, err := ValidDiscoveryCIDR(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	p, err := ValidDiscoveryCIDR("192.168.10.77/24")
	if err != nil || p.String() != "192.168.10.0/24" {
		t.Fatalf("got %v %v", p, err)
	}
	if n := len(HostsIn(p)); n != 254 {
		t.Fatalf("hosts = %d", n)
	}
	if n := len(HostsIn(netip.MustParsePrefix("10.0.0.5/32"))); n != 1 {
		t.Fatalf("/32 hosts = %d", n)
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"HP LaserJet Pro M404":                    "printer",
		"Cisco IOS Software, Catalyst 2960":       "switch",
		"Hardware: Intel64 - Windows Server 2022": "windows_server",
		"Linux web01 6.1.0":                       "linux_server",
		"RouterOS RB4011":                         "router",
		"":                                        "other",
	}
	for in, want := range cases {
		if got := Classify(in); got != want {
			t.Errorf("%q: got %s want %s", in, got, want)
		}
	}
}

func TestNormalizeMAC(t *testing.T) {
	m, err := NormalizeMAC("AA-BB-CC-00-11-22")
	if err != nil || m != "aa:bb:cc:00:11:22" {
		t.Fatalf("%s %v", m, err)
	}
	if _, err := NormalizeMAC("zz"); err == nil {
		t.Fatal("bad mac accepted")
	}
}
