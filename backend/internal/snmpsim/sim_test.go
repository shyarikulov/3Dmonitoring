package snmpsim

import (
	"context"
	"net"
	"testing"
	"time"

	"infra3d/internal/monitor"
)

// Integration test: real SNMP over UDP between the poller and the simulator.
func TestPollerAgainstSimulator(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	s := New("testcomm")
	go s.loop(pc, 3)
	defer pc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cred := &monitor.SNMPCred{Version: "v2c", Community: "testcomm"}
	d, err := monitor.PollSNMP(ctx, "127.0.0.1", port, cred, 2*time.Second, true)
	if err != nil {
		t.Fatal(err)
	}
	if d.SysName != "sim-sw-0003" {
		t.Fatalf("sysName = %q", d.SysName)
	}
	if len(d.Ifaces) != Ports {
		t.Fatalf("ifaces = %d", len(d.Ifaces))
	}
	if d.CPU == nil || d.Mem == nil {
		t.Fatal("cpu/mem missing")
	}
	up, down := 0, 0
	for _, i := range d.Ifaces {
		if i.Oper == "up" {
			up++
		} else if i.Oper == "down" {
			down++
		}
		if i.SpeedMbps != 1000 {
			t.Fatalf("speed = %d", i.SpeedMbps)
		}
	}
	if up == 0 || down == 0 {
		t.Fatalf("expected mixed port states, up=%d down=%d", up, down)
	}

	// wrong community must time out (no response)
	bad := &monitor.SNMPCred{Version: "v2c", Community: "wrong"}
	if _, err := monitor.PollSNMP(ctx, "127.0.0.1", port, bad, 300*time.Millisecond, false); err == nil {
		t.Fatal("wrong community accepted")
	}
}

func TestDeadDeviceTimesOut(t *testing.T) {
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	port := pc.LocalAddr().(*net.UDPAddr).Port
	s := New("c")
	go s.loop(pc, 99) // Dead(99) == true
	defer pc.Close()
	start := time.Now()
	_, err := monitor.PollSNMP(context.Background(), "127.0.0.1", port, &monitor.SNMPCred{Version: "v2c", Community: "c"}, 300*time.Millisecond, false)
	if err == nil {
		t.Fatal("dead device answered")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("timeout not bounded")
	}
}
