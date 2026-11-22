package snmpsim

import (
	"testing"
	"time"
)

func farFuture() time.Time { return time.Now().Add(time.Hour) }

func TestFactoryLayoutIsConsistent(t *testing.T) {
	f := BuildFactory()
	count := map[string]int{}
	used := map[[2]int]bool{}
	names := map[string]bool{}
	macs := map[string]bool{}
	for i, d := range f.Devices {
		if d.Index != i+1 {
			t.Fatalf("index gap at %d", i)
		}
		count[d.Type]++
		if names[d.Name] || macs[d.MAC] {
			t.Errorf("duplicate name/mac %s %s", d.Name, d.MAC)
		}
		names[d.Name], macs[d.MAC] = true, true
		if d.X < 0 || d.Z < 0 || d.X > FactoryW || d.Z > FactoryD {
			t.Errorf("%s outside building: %.1f,%.1f", d.Name, d.X, d.Z)
		}
		if d.Parent == 0 {
			if d.Name != "SIM-CORE-01" {
				t.Errorf("only the core has no parent: %s", d.Name)
			}
			continue
		}
		p := f.Dev(d.Parent)
		if p == nil || p.Type != "switch" || d.ParentPort < 1 || d.ParentPort > p.Ports || (p.Parent > 0 && d.ParentPort == p.UplinkPort) {
			t.Errorf("%s bad attachment %d:%d", d.Name, d.Parent, d.ParentPort)
		}
		k := [2]int{d.Parent, d.ParentPort}
		if used[k] {
			t.Errorf("port %v used twice", k)
		}
		used[k] = true
		if d.Type == "ip_camera" && (d.FOV <= 0 || d.Range <= 0 || d.Heading < 0 || d.Heading >= 360) {
			t.Errorf("%s has no valid sector", d.Name)
		}
	}
	if count["ip_camera"] != 1000 {
		t.Errorf("cameras: %d", count["ip_camera"])
	}
	t.Logf("devices %d: %v, zones %d, shapes %d", len(f.Devices), count, len(f.Zones), len(f.Shapes))
}

// Cameras must look into the building: the far end of every sector's centre line stays inside.
func TestFactoryCamerasLookInside(t *testing.T) {
	f := BuildFactory()
	bad := 0
	for _, d := range f.Devices {
		if d.Type != "ip_camera" {
			continue
		}
		// whole sector (both edges and the arc), 5% slack for 0.1 m / 0.1° rounding
		if !SectorInside(d.Floor, d.X, d.Z, d.Heading, d.FOV, d.Range*0.95) {
			bad++
			if bad < 5 {
				t.Logf("%s at %.1f,%.1f heading %.0f fov %.0f range %.0f leaves the building", d.Name, d.X, d.Z, d.Heading, d.FOV, d.Range)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d cameras look outside the building", bad)
	}
}

func TestFactoryFailureChains(t *testing.T) {
	f := BuildFactory()
	fs := newFactorySim(f)
	var cam *SimDevice
	for i := range f.Devices {
		if f.Devices[i].Type == "ip_camera" {
			cam = &f.Devices[i]
			break
		}
	}
	acc := f.Dev(cam.Parent)
	if !fs.reachable(cam.Index) || !fs.linkUp(acc.Index, cam.ParentPort) {
		t.Fatal("healthy camera must be reachable with link up")
	}
	// cable failure: link down, camera unreachable, switch fine
	fs.portDown[[2]int{acc.Index, cam.ParentPort}] = farFuture()
	if fs.reachable(cam.Index) || fs.linkUp(acc.Index, cam.ParentPort) || !fs.reachable(acc.Index) {
		t.Error("port down chain")
	}
	delete(fs.portDown, [2]int{acc.Index, cam.ParentPort})
	// hung camera: link stays up, no answer
	fs.hung[cam.Index] = farFuture()
	if fs.reachable(cam.Index) || !fs.linkUp(acc.Index, cam.ParentPort) {
		t.Error("hung chain")
	}
	delete(fs.hung, cam.Index)
	// access switch power loss: switch + camera unreachable, distribution port down
	fs.swDown[acc.Index] = farFuture()
	if fs.reachable(acc.Index) || fs.reachable(cam.Index) || fs.linkUp(acc.Parent, acc.ParentPort) {
		t.Error("switch outage chain")
	}
}

// Outer wall of floor 1 must be open exactly where dock gates, entrances and exits are,
// and every access element must sit on the outer wall line.
func TestFactoryOpeningsCutTheOuterWall(t *testing.T) {
	f := BuildFactory()
	kinds := map[string]int{}
	var gates []Shape
	var wallLen float64
	for _, s := range f.Shapes {
		if s.Floor != 1 {
			continue
		}
		switch s.Kind {
		case "dock_in", "dock_out", "entrance", "exit":
			kinds[s.Kind]++
			gates = append(gates, s)
			cx, cz := s.X+s.W/2, s.Z+s.D/2
			onWall := cx < 0.01 || cx > FactoryW-0.01 || cz < 0.01 || cz > FactoryD-0.01
			if !onWall || s.Label == "" || s.H <= 0 {
				t.Errorf("%s %q not on the outer wall or unlabeled (%.1f,%.1f)", s.Kind, s.Label, cx, cz)
			}
		case "wall":
			for i := 1; i < len(s.Points); i++ {
				a, b := s.Points[i-1], s.Points[i]
				onOuter := (a[0] == b[0] && (a[0] == 0 || a[0] == FactoryW)) || (a[1] == b[1] && (a[1] == 0 || a[1] == FactoryD))
				if onOuter {
					wallLen += abs(a[0]-b[0]) + abs(a[1]-b[1])
				}
			}
		}
	}
	if kinds["dock_in"] != 4 || kinds["dock_out"] != 4 || kinds["entrance"] != 2 || kinds["exit"] != 5 {
		t.Fatalf("access elements: %v", kinds)
	}
	var open float64
	for _, g := range gates {
		open += max(g.W, g.D)
	}
	perimeter := 2 * (FactoryW + FactoryD)
	if d := perimeter - open - wallLen; d < -0.5 || d > 0.5 {
		t.Errorf("outer wall %.1f m + openings %.1f m != perimeter %.1f m", wallLen, open, perimeter)
	}
	// no two gates overlap
	for i := range gates {
		for j := i + 1; j < len(gates); j++ {
			a, b := gates[i], gates[j]
			if a.X < b.X+b.W && b.X < a.X+a.W && a.Z < b.Z+b.D && b.Z < a.Z+a.D {
				t.Errorf("%q overlaps %q", a.Label, b.Label)
			}
		}
	}
}

// Every machine is named (the 3D view chooses its model by name) and stays inside its hall.
func TestFactoryMachinesNamed(t *testing.T) {
	for _, s := range BuildFactory().Shapes {
		if s.Kind != "machine" {
			continue
		}
		if s.Label == "" {
			t.Errorf("unnamed machine at %.1f,%.1f", s.X, s.Z)
		}
		if s.X < 0 || s.Z < 0 || s.X+s.W > FactoryW || s.Z+s.D > 80 {
			t.Errorf("%s outside the production halls: %.1f,%.1f %.1fx%.1f", s.Label, s.X, s.Z, s.W, s.D)
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
