package snmpsim

import (
	"fmt"
	"math"
	"sort"
)

// Factory layout for the simulation lab ("SIMULYATSIYA: qandolat zavodi"). The same
// deterministic layout feeds the seeder (DB rows) and the SNMP simulator (LLDP/FDB answers),
// so topology discovery can be verified end-to-end. Nothing here is a real building.

const (
	FactoryW = 240.0
	FactoryD = 120.0
)

type Zone struct {
	Floor      int
	Number     string
	Name       string
	Kind       string
	X, Z, W, D float64
	Cameras    int
	PCs        int
	Printers   int
}

type Shape struct {
	Floor              int
	Kind               string
	Points             [][2]float64
	X, Z, W, D, H, Rot float64
	Label              string
}

type SimDevice struct {
	Index       int // 1-based; UDP port = base + Index - 1
	Name        string
	Type        string
	MAC         string
	Floor       int
	Zone        string
	X, Z        float64
	MountH      float64
	Heading     float64
	FOV         float64
	Range       float64
	Parent      int // index of upstream switch (0 = none)
	ParentPort  int // ifIndex on the parent switch
	UplinkPort  int // own ifIndex towards the parent (switches only)
	Ports       int // number of ports (switches)
	Criticality string
}

type Factory struct {
	Zones   []Zone
	Shapes  []Shape
	Devices []SimDevice // index i holds Index i+1
}

func (f *Factory) Dev(idx int) *SimDevice {
	if idx < 1 || idx > len(f.Devices) {
		return nil
	}
	return &f.Devices[idx-1]
}

func simMAC(idx int) string { return fmt.Sprintf("02:51:00:00:%02x:%02x", idx>>8, idx&0xff) }

var factoryZones = []Zone{
	// 1-qavat: ishlab chiqarish
	{1, "W1", "Xom ashyo ombori", "warehouse", 0, 0, 60, 50, 70, 0, 2},
	{1, "C1", "Sovutish kamerasi", "cold_storage", 0, 50, 30, 30, 24, 0, 0},
	{1, "L1", "Laboratoriya", "lab", 30, 50, 30, 30, 20, 14, 2},
	{1, "P1", "Qandolat sexi №1", "production", 60, 0, 80, 40, 140, 14, 3},
	{1, "P2", "Qandolat sexi №2", "production", 60, 40, 80, 40, 140, 14, 3},
	{1, "P3", "Shokolad sexi", "production", 140, 0, 60, 50, 110, 12, 3},
	{1, "K1", "Qadoqlash sexi", "packaging", 140, 50, 60, 30, 80, 12, 4},
	{1, "W2", "Tayyor mahsulot ombori", "warehouse", 200, 0, 40, 80, 80, 6, 3},
	{1, "R1", "Yuklash rampasi", "loading", 200, 80, 40, 40, 64, 6, 2},
	{1, "Y1", "Asosiy yo'lak", "corridor", 0, 80, 200, 8, 60, 0, 0},
	{1, "T1", "Server xonasi", "server", 0, 88, 20, 32, 8, 2, 1},
	{1, "O1", "Smena ofisi", "office", 20, 88, 60, 32, 28, 34, 6},
	{1, "E1", "Oshxona", "canteen", 80, 88, 60, 32, 24, 4, 1},
	{1, "T2", "Kompressor va qozonxona", "technical", 140, 88, 60, 32, 30, 4, 1},
	// 2-qavat: ma'muriy blok (yo'lak va ofislar ustida)
	{2, "201", "Boshqaruv", "office", 0, 88, 40, 32, 14, 24, 5},
	{2, "202", "Buxgalteriya", "office", 40, 88, 40, 32, 14, 30, 5},
	{2, "203", "IT bo'limi", "office", 80, 88, 30, 32, 12, 20, 4},
	{2, "204", "Video kuzatuv markazi", "office", 110, 88, 30, 32, 16, 16, 3},
	{2, "205", "Majlislar zali", "other", 140, 88, 40, 32, 14, 6, 2},
	{2, "206", "Kadrlar bo'limi", "office", 180, 88, 60, 32, 18, 24, 6},
	{2, "207", "2-qavat yo'lagi", "corridor", 0, 80, 240, 8, 34, 0, 0},
}

// BuildFactory returns the deterministic simulated factory.
func BuildFactory() *Factory {
	f := &Factory{Zones: factoryZones}
	f.Shapes = buildShapes()
	var ends []SimDevice
	for _, z := range f.Zones {
		ends = append(ends, zoneCameras(z)...)
		ends = append(ends, zoneGrid(z, "desktop", z.PCs, 0.9)...)
		ends = append(ends, zoneGrid(z, "printer", z.Printers, 0.9)...)
	}
	ends = append(ends, accessPoints()...)

	// numbering: core 1, distribution 2..5, then access switches, then end devices
	const dist = 4
	// group end devices spatially into access switches of 23 user ports
	sort.SliceStable(ends, func(i, j int) bool {
		a, b := ends[i], ends[j]
		if a.Floor != b.Floor {
			return a.Floor < b.Floor
		}
		ca, cb := int(a.X/40), int(b.X/40)
		if ca != cb {
			return ca < cb
		}
		ra, rb := int(a.Z/30), int(b.Z/30)
		if ra != rb {
			return ra < rb
		}
		return a.X+a.Z/1000 < b.X+b.Z/1000
	})
	accessN := (len(ends) + 22) / 23
	idx := 1
	core := SimDevice{Index: idx, Name: "SIM-CORE-01", Type: "switch", Floor: 1, Zone: "T1", X: 6, Z: 104, Ports: 48, Criticality: "critical"}
	f.Devices = append(f.Devices, core)
	idx++
	distX := []float64{30, 100, 170, 220}
	for d := 0; d < dist; d++ {
		f.Devices = append(f.Devices, SimDevice{Index: idx, Name: fmt.Sprintf("SIM-DIST-%02d", d+1), Type: "switch", Floor: 1, Zone: "Y1",
			X: distX[d], Z: 84, Ports: 48, Parent: 1, ParentPort: d + 1, UplinkPort: 48, Criticality: "high"})
		idx++
	}
	firstAccess := idx
	for a := 0; a < accessN; a++ {
		lo, hi := a*23, min((a+1)*23, len(ends))
		var cx, cz float64
		for _, e := range ends[lo:hi] {
			cx += e.X
			cz += e.Z
		}
		n := float64(hi - lo)
		d := 2 + a*dist/accessN // distribution switch index (2..5)
		f.Devices = append(f.Devices, SimDevice{Index: idx, Name: fmt.Sprintf("SIM-ACC-%02d", a+1), Type: "switch", Floor: ends[lo].Floor,
			Zone: ends[lo].Zone, X: round1(cx / n), Z: round1(cz / n), Ports: 24, Parent: d, UplinkPort: 24, Criticality: "high"})
		idx++
	}
	// distribution ports to access switches
	next := map[int]int{}
	for i := firstAccess - 1; i < len(f.Devices); i++ {
		p := f.Devices[i].Parent
		next[p]++
		f.Devices[i].ParentPort = next[p]
	}
	for a := 0; a < accessN; a++ {
		sw := firstAccess + a
		for k, e := range ends[a*23 : min((a+1)*23, len(ends))] {
			e.Index = idx
			e.Parent = sw
			e.ParentPort = k + 1
			f.Devices = append(f.Devices, e)
			idx++
		}
	}
	// names and MACs
	counter := map[string]int{}
	prefix := map[string]string{"ip_camera": "SIM-CAM", "desktop": "SIM-PC", "printer": "SIM-PRN", "access_point": "SIM-AP"}
	for i := range f.Devices {
		d := &f.Devices[i]
		d.MAC = simMAC(d.Index)
		if d.Name == "" {
			counter[d.Type]++
			d.Name = fmt.Sprintf("%s-%04d", prefix[d.Type], counter[d.Type])
		}
		if d.Criticality == "" {
			d.Criticality = "normal"
			if d.Type == "ip_camera" && (d.Zone == "R1" || d.Zone == "W2" || d.Zone == "T1") {
				d.Criticality = "high"
			}
		}
	}
	return f
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// SectorInside reports whether the whole viewing sector stays within the floor outline.
func SectorInside(floor int, x, z, heading, fov, rng float64) bool {
	for k := 0; k <= 8; k++ {
		a := (heading - fov/2 + fov*float64(k)/8) * math.Pi / 180
		if !insideFloor(floor, x+math.Sin(a)*rng, z-math.Cos(a)*rng) {
			return false
		}
	}
	return true
}

// fitSector turns a wall camera towards the zone centre (as an installer would in a corner),
// then narrows the lens and finally shortens the range until the sector stays indoors.
func fitSector(floor int, x, z, cx, cz, heading, fov, rng float64) (float64, float64, float64) {
	toC := math.Mod(math.Atan2(cx-x, -(cz-z))*180/math.Pi+360, 360)
	diff := math.Mod(toC-heading+540, 360) - 180
	for _, f := range []float64{fov, 60} {
		for step := 0.0; step <= 1.0; step += 0.125 {
			h := math.Mod(heading+diff*step+360, 360)
			if SectorInside(floor, x, z, h, f, rng) {
				return h, f, rng
			}
		}
	}
	h := toC
	for _, f := range []float64{60, 30} {
		for r := rng; r >= 3; r -= 1 {
			if SectorInside(floor, x, z, h, f, r) {
				return h, f, r
			}
		}
	}
	return h, 30, 3
}

func insideFloor(floor int, x, z float64) bool {
	minZ := 0.0
	if floor == 2 {
		minZ = 80
	}
	return x >= 0 && x <= FactoryW && z >= minZ && z <= FactoryD
}

// zoneCameras mounts cameras along the walls of a zone looking inwards, plus a few
// on inner columns of large halls looking along the production lines.
func zoneCameras(z Zone) []SimDevice {
	if z.Cameras == 0 {
		return nil
	}
	h := 6.0
	if z.Floor == 2 || z.Kind == "office" || z.Kind == "corridor" {
		h = 3.0
	}
	rng := math.Min(25, math.Max(10, math.Min(z.W, z.D)*0.7))
	per := 2 * (z.W + z.D)
	inner := 0
	if z.W*z.D > 2000 {
		inner = z.Cameras / 4
	}
	wall := z.Cameras - inner
	var out []SimDevice
	for i := 0; i < wall; i++ {
		t := (float64(i) + 0.5) / float64(wall) * per
		var x, zz, head float64
		switch {
		case t < z.W: // north wall (z = Z) looking +z (south)
			x, zz, head = z.X+t, z.Z+0.4, 180
		case t < z.W+z.D: // east wall looking -x (west)
			x, zz, head = z.X+z.W-0.4, z.Z+(t-z.W), 270
		case t < 2*z.W+z.D: // south wall looking -z (north)
			x, zz, head = z.X+z.W-(t-z.W-z.D), z.Z+z.D-0.4, 0
		default: // west wall looking +x (east)
			x, zz, head = z.X+0.4, z.Z+z.D-(t-2*z.W-z.D), 90
		}
		base := head
		head = math.Mod(head+float64((i*37)%41)-20+360, 360)
		// near corners the jitter could aim through the outer wall: keep the base direction then
		if r := head * math.Pi / 180; !insideFloor(z.Floor, x+math.Sin(r)*rng, zz-math.Cos(r)*rng) {
			head = base
		}
		fov := []float64{90, 60, 110, 90}[i%4]
		// a wall camera sees at most across its own zone (narrow corridors)
		span := z.D
		if base == 90 || base == 270 {
			span = z.W
		}
		hd, fv, rg := fitSector(z.Floor, x, zz, z.X+z.W/2, z.Z+z.D/2, head, fov, math.Min(rng, span))
		out = append(out, SimDevice{Type: "ip_camera", Floor: z.Floor, Zone: z.Number, X: round1(x), Z: round1(zz), MountH: h, Heading: round1(hd), FOV: fv, Range: rg})
	}
	cols := int(math.Ceil(math.Sqrt(float64(inner))))
	for i := 0; i < inner; i++ {
		cx := z.X + z.W*(float64(i%cols)+0.5)/float64(cols)
		cz := z.Z + z.D*(float64(i/cols)+0.5)/float64(int(math.Ceil(float64(inner)/float64(cols))))
		// look along the hall towards its centre line (never out through the outer wall)
		mx, mz := z.X+z.W/2, z.Z+z.D/2
		head := 90.0
		if z.W >= z.D {
			if cx > mx {
				head = 270
			}
		} else {
			head = 180
			if cz > mz {
				head = 0
			}
		}
		hd, fv, rg := fitSector(z.Floor, cx, cz, mx, mz, head, 90, math.Min(rng, math.Max(z.W, z.D)/2))
		out = append(out, SimDevice{Type: "ip_camera", Floor: z.Floor, Zone: z.Number, X: round1(cx), Z: round1(cz), MountH: h,
			Heading: round1(hd), FOV: fv, Range: rg})
	}
	return out
}

// zoneGrid spreads n devices on a regular grid inside a zone (desks, printer spots).
func zoneGrid(z Zone, typ string, n int, margin float64) []SimDevice {
	if n == 0 {
		return nil
	}
	cols := int(math.Ceil(math.Sqrt(float64(n) * z.W / z.D)))
	if cols < 1 {
		cols = 1
	}
	rows := int(math.Ceil(float64(n) / float64(cols)))
	off := 0.0
	if typ == "printer" {
		off = 0.37 // keep printers off the desk grid
	}
	var out []SimDevice
	for i := 0; i < n; i++ {
		x := z.X + margin + (z.W-2*margin)*(float64(i%cols)+0.5+off)/float64(cols)
		zz := z.Z + margin + (z.D-2*margin)*(float64(i/cols)+0.5)/float64(rows)
		x = math.Min(x, z.X+z.W-margin)
		out = append(out, SimDevice{Type: typ, Floor: z.Floor, Zone: z.Number, X: round1(x), Z: round1(zz)})
	}
	return out
}

func accessPoints() []SimDevice {
	var out []SimDevice
	// floor 1: 15 x 6 grid over the whole hall = 90; floor 2: 30 along the admin block
	for i := 0; i < 15; i++ {
		for j := 0; j < 6; j++ {
			out = append(out, SimDevice{Type: "access_point", Floor: 1, X: 8 + float64(i)*16, Z: 10 + float64(j)*19, MountH: 5, Range: 22})
		}
	}
	for i := 0; i < 15; i++ {
		for j := 0; j < 2; j++ {
			out = append(out, SimDevice{Type: "access_point", Floor: 2, X: 8 + float64(i)*16, Z: 94 + float64(j)*16, MountH: 2.8, Range: 18})
		}
	}
	for i := range out {
		out[i].Zone = zoneAt(out[i].Floor, out[i].X, out[i].Z)
	}
	return out
}

func zoneAt(floor int, x, z float64) string {
	for _, zn := range factoryZones {
		if zn.Floor == floor && x >= zn.X && x <= zn.X+zn.W && z >= zn.Z && z <= zn.Z+zn.D {
			return zn.Number
		}
	}
	return ""
}

// Opening is a gap in an outer wall: a dock gate, an entrance or an emergency exit.
// Side: N (z=0), E (x=FactoryW), S (z=FactoryD), W (x=0); C is the centre along the side.
type Opening struct {
	Side  byte
	C, W  float64
	Kind  string // dock_in, dock_out, entrance, exit
	H     float64
	Label string
}

// FactoryOpenings: receiving docks on the raw-material warehouse, shipping docks on the
// loading ramp, two personnel entrances on the office side and emergency exits from the halls.
func FactoryOpenings() []Opening {
	var o []Opening
	for k, z := range []float64{10, 20, 30, 40} {
		o = append(o, Opening{'W', z, 3.6, "dock_in", 4.2, fmt.Sprintf("Yuk qabul №%d", k+1)})
	}
	for k, z := range []float64{86, 94, 102, 110} {
		o = append(o, Opening{'E', z, 3.6, "dock_out", 4.2, fmt.Sprintf("Yuk jo'natish №%d", k+1)})
	}
	o = append(o,
		Opening{'S', 50, 3, "entrance", 3, "Asosiy kirish"},
		Opening{'S', 110, 2.4, "entrance", 2.6, "Xodimlar kirishi"},
		Opening{'N', 100, 1.6, "exit", 2.4, "Favqulodda chiqish"},
		Opening{'N', 170, 1.6, "exit", 2.4, "Favqulodda chiqish"},
		Opening{'S', 170, 1.6, "exit", 2.4, "Favqulodda chiqish"},
		Opening{'W', 65, 1.6, "exit", 2.4, "Favqulodda chiqish"},
		Opening{'E', 40, 1.6, "exit", 2.4, "Favqulodda chiqish"},
	)
	return o
}

// outerWall returns the floor-1 outer wall as polylines with gaps at the openings,
// plus one shape per opening (the gate/door itself, 0.3 m deep, centred on the wall line).
func outerWall(openings []Opening) []Shape {
	type side struct {
		id             byte
		x1, z1, x2, z2 float64
	}
	sides := []side{{'N', 0, 0, FactoryW, 0}, {'E', FactoryW, 0, FactoryW, FactoryD}, {'S', FactoryW, FactoryD, 0, FactoryD}, {'W', 0, FactoryD, 0, 0}}
	var out []Shape
	for _, sd := range sides {
		length := math.Hypot(sd.x2-sd.x1, sd.z2-sd.z1)
		ux, uz := (sd.x2-sd.x1)/length, (sd.z2-sd.z1)/length
		// positions along this side, measured from (x1,z1)
		type gap struct{ a, b float64 }
		var gaps []gap
		for _, op := range openings {
			if op.Side != sd.id {
				continue
			}
			// C is an absolute coordinate along the axis of the side
			var t float64
			if sd.id == 'N' || sd.id == 'S' {
				t = (op.C - sd.x1) / ux
			} else {
				t = (op.C - sd.z1) / uz
			}
			gaps = append(gaps, gap{t - op.W/2, t + op.W/2})
			px, pz := sd.x1+ux*t, sd.z1+uz*t
			sh := Shape{Floor: 1, Kind: op.Kind, H: op.H, Label: op.Label}
			if sd.id == 'N' || sd.id == 'S' {
				sh.X, sh.Z, sh.W, sh.D = px-op.W/2, pz-0.15, op.W, 0.3
			} else {
				sh.X, sh.Z, sh.W, sh.D = px-0.15, pz-op.W/2, 0.3, op.W
			}
			out = append(out, sh)
		}
		sort.Slice(gaps, func(i, j int) bool { return gaps[i].a < gaps[j].a })
		from := 0.0
		for _, g := range append(gaps, gap{length, length}) {
			if g.a-from > 0.01 {
				out = append(out, Shape{Floor: 1, Kind: "wall", Points: [][2]float64{
					{round1(sd.x1 + ux*from), round1(sd.z1 + uz*from)}, {round1(sd.x1 + ux*g.a), round1(sd.z1 + uz*g.a)}}})
			}
			from = g.b
		}
	}
	return out
}

// machine names along a line; the 3D view picks a model by name (mixer, oven, tunnel, packer ...)
var lineMachines = map[string][]string{
	"confectionery": {"Mikser", "Shakllantirish", "Pech", "Sovutish tunneli", "Qadoqlash mashinasi"},
	"chocolate":     {"Temperlash mashinasi", "Quyish mashinasi", "Sovutish tunneli", "Qadoqlash mashinasi"},
	"packaging":     {"Tarozi", "Qadoqlash mashinasi", "Etiketka", "Qutilash"},
}

func buildShapes() []Shape {
	var s []Shape
	type seg struct{ x1, z1, x2, z2 float64 }
	seen := map[seg]bool{}
	for _, fl := range []int{1, 2} {
		// outer wall (floor 1 with dock gates, entrances and exits)
		if fl == 1 {
			s = append(s, outerWall(FactoryOpenings())...)
		} else {
			s = append(s, Shape{Floor: 2, Kind: "wall", Points: [][2]float64{{0, 80}, {FactoryW, 80}, {FactoryW, FactoryD}, {0, FactoryD}, {0, 80}}, H: 0})
		}
		for k := range seen {
			delete(seen, k)
		}
		for _, z := range factoryZones {
			if z.Floor != fl || z.Kind == "corridor" {
				continue
			}
			edges := []seg{{z.X, z.Z, z.X + z.W, z.Z}, {z.X + z.W, z.Z, z.X + z.W, z.Z + z.D}, {z.X, z.Z + z.D, z.X + z.W, z.Z + z.D}, {z.X, z.Z, z.X, z.Z + z.D}}
			for _, e := range edges {
				onOuter := (e.z1 == 0 && e.z2 == 0) || (e.x1 == FactoryW && e.x2 == FactoryW) || (e.z1 == FactoryD && e.z2 == FactoryD) || (e.x1 == 0 && e.x2 == 0)
				if onOuter || seen[e] {
					continue
				}
				seen[e] = true
				// leave a 4 m opening (doorway / gate) in the middle of each internal wall
				mx, mz := (e.x1+e.x2)/2, (e.z1+e.z2)/2
				if e.z1 == e.z2 {
					s = append(s, Shape{Floor: fl, Kind: "wall", Points: [][2]float64{{e.x1, e.z1}, {mx - 2, mz}}},
						Shape{Floor: fl, Kind: "wall", Points: [][2]float64{{mx + 2, mz}, {e.x2, e.z2}}},
						Shape{Floor: fl, Kind: "door", X: mx - 2, Z: mz - 0.15, W: 4, D: 0.3, H: 3.5})
				} else {
					s = append(s, Shape{Floor: fl, Kind: "wall", Points: [][2]float64{{e.x1, e.z1}, {mx, mz - 2}}},
						Shape{Floor: fl, Kind: "wall", Points: [][2]float64{{mx, mz + 2}, {e.x2, e.z2}}},
						Shape{Floor: fl, Kind: "door", X: mx - 0.15, Z: mz - 2, W: 0.3, D: 4, H: 3.5})
				}
			}
		}
	}
	// columns of the production hall (floor 1), 12 x 10 m grid
	for x := 12.0; x < FactoryW; x += 12 {
		for z := 10.0; z < 80; z += 10 {
			s = append(s, Shape{Floor: 1, Kind: "column", X: x - 0.3, Z: z - 0.3, W: 0.6, D: 0.6})
		}
	}
	// production lines: conveyor + machines along it
	lines := []struct {
		x, z, w float64
		label   string
		kind    string
	}{
		{64, 10, 72, "Karamel liniyasi", "confectionery"}, {64, 26, 72, "Pechene liniyasi", "confectionery"},
		{64, 50, 72, "Vafli liniyasi", "confectionery"}, {64, 66, 72, "Marmelad liniyasi", "confectionery"},
		{144, 14, 52, "Shokolad temperlash liniyasi", "chocolate"}, {144, 34, 52, "Konfet quyish liniyasi", "chocolate"},
		{144, 58, 52, "Qadoqlash liniyasi №1", "packaging"}, {144, 70, 52, "Qadoqlash liniyasi №2", "packaging"},
	}
	for _, l := range lines {
		s = append(s, Shape{Floor: 1, Kind: "conveyor", X: l.x, Z: l.z, W: l.w, D: 1.4, H: 1.0, Label: l.label})
		names := lineMachines[l.kind]
		k := 0
		for m := 0.0; m < l.w-6; m += 14 {
			name := names[k%len(names)]
			k++
			w, d, h := 5.0, 1.8, 2.6
			switch name {
			case "Sovutish tunneli":
				w, h = 9, 1.8
			case "Mikser":
				w, d, h = 3, 2.4, 3.2
			case "Pech":
				w, d, h = 9, 2.4, 2.4
			case "Tarozi", "Etiketka":
				w, d, h = 2.4, 1.6, 2
			}
			s = append(s, Shape{Floor: 1, Kind: "machine", X: l.x + m + 2, Z: l.z - 0.4 - d, W: w, D: d, H: h, Label: name})
		}
	}
	// warehouse racks; the first 8 m next to the receiving docks stay free as unloading area
	for _, w := range []struct{ x, z, w, d float64 }{{12, 4, 44, 42}, {204, 4, 28, 72}} {
		for z := w.z; z < w.z+w.d-2; z += 5 {
			s = append(s, Shape{Floor: 1, Kind: "rack", X: w.x, Z: z, W: w.w, D: 1.2, H: 6})
		}
	}
	// stairs from the main corridor to the admin floor (same footprint on both floors)
	s = append(s, Shape{Floor: 1, Kind: "stairs", X: 184, Z: 80.5, W: 14, D: 3, H: 9, Label: "Zinapoya (2-qavat)"},
		Shape{Floor: 2, Kind: "stairs", X: 184, Z: 80.5, W: 14, D: 3, H: 0, Label: "Zinapoya (1-qavat)"})
	return s
}
