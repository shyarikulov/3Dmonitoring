// Package demo seeds and removes the clearly labeled simulated factory used for
// presentations and tests. Everything it creates is is_simulated / source='simulated'
// and is removed again by Remove.
package demo

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/netip"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"infra3d/internal/kuma"
	"infra3d/internal/monitor"
	"infra3d/internal/secret"
	"infra3d/internal/snmpsim"
)

// SeedLab creates a clearly labeled simulation lab: building, floors, devices pointing at the
// SNMP simulator, and network points mapped to simulated switch ports.
func SeedLab(ctx context.Context, db *pgxpool.Pool, box *secret.Box, simIP string, base, count, interval, points int, community string) error {
	if err := Remove(ctx, db); err != nil {
		return err
	}
	plain, _ := json.Marshal(monitor.SNMPCred{Version: "v2c", Community: community})
	enc, err := box.Seal(plain)
	if err != nil {
		return err
	}
	floors := (count + 599) / 600
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var credID, bid int64
		if err := tx.QueryRow(ctx, `INSERT INTO credential_profiles (name, kind, secret_enc) VALUES ('SIMULYATSIYA snmpsim', 'snmp_v2c', $1) RETURNING id`, enc).Scan(&credID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO buildings (name, address, width, depth, is_simulated) VALUES ('SIMULYATSIYA laboratoriyasi', 'Virtual — real bino emas', 60, 30, true) RETURNING id`).Scan(&bid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO floors (building_id, level, name) SELECT $1, g, g || '-qavat (sim)' FROM generate_series(1,$2) g`, bid, floors); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO rooms (floor_id, number, name, kind, x, z, w, d)
			SELECT f.id, f.level || '0' || k, 'Sim zona ' || k, CASE WHEN k=1 THEN 'server' ELSE 'office' END, (k-1)*15 + 0.5, 0.5, 14, 29
			FROM floors f CROSS JOIN generate_series(1,4) k WHERE f.building_id=$1`, bid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO devices (name, type, ip, snmp_port, monitor_icmp, monitor_snmp, credential_id, poll_interval_sec,
				is_simulated, building_id, floor_id, pos_x, pos_z, vendor, model, criticality, status)
			SELECT format('sim-sw-%s', lpad(g::text, 4, '0')), 'switch', $1::inet, $2 + g - 1, false, true, $3, $4, true, $5,
				(SELECT id FROM floors WHERE building_id=$5 AND level = ((g-1)/600)+1),
				1.0 + ((g-1) % 600 % 30) * 1.95, 1.0 + ((g-1) % 600 / 30) * 1.45, 'infra3d-sim', 'SIM-24', 'normal', 'unknown'
			FROM generate_series(1, $6) g`, simIP, base, credID, interval, bid, count); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE devices d SET room_id = r.id FROM rooms r
			WHERE d.is_simulated AND r.floor_id=d.floor_id AND d.pos_x BETWEEN r.x AND r.x + r.w AND d.pos_z BETWEEN r.z AND r.z + r.d`); err != nil {
			return err
		}
		// network points: each patched to port ((g-1)%24)+1 of switch ((g-1)/24)+1
		if _, err := tx.Exec(ctx, `
			INSERT INTO network_points (point_number, building_id, floor_id, room_id, pos_x, pos_z, switch_device_id, switch_port_index,
				patch_panel, patch_panel_port, vlan, cable_connected, is_simulated, notes)
			SELECT format('SIM-NP-%s', lpad(g::text, 4, '0')), sw.building_id, sw.floor_id, sw.room_id, sw.pos_x, sw.pos_z + 0.4,
				sw.id, ((g-1) % 24) + 1, 'PP-' || sw.name, (((g-1) % 24) + 1)::text, 10 + ((g-1) % 4) * 10, (g % 7) <> 0, true,
				'Simulyatsiya — real rozetka emas'
			FROM generate_series(1, $1) g
			JOIN devices sw ON sw.is_simulated AND sw.name = format('sim-sw-%s', lpad((((g-1)/24)+1)::text, 4, '0'))`, points); err != nil {
			return err
		}
		slog.Info("simulation lab seeded", "devices", count, "floors", floors, "points", points, "sim_ip", simIP)
		return nil
	})
}

// SeedFactory creates the simulated confectionery factory ("SIMULYATSIYA: qandolat zavodi"):
// zones, walls, production lines, ~1000 cameras with viewing sectors, PCs, printers, Wi-Fi APs
// and a core/distribution/access switch tree. Physical links are NOT seeded — topology
// discovery must find them from the simulator's LLDP/FDB tables.
func SeedFactory(ctx context.Context, db *pgxpool.Pool, box *secret.Box, simIP string, base, interval int, community string) error {
	if err := Remove(ctx, db); err != nil {
		return err
	}
	f := snmpsim.BuildFactory()
	plain, _ := json.Marshal(monitor.SNMPCred{Version: "v2c", Community: community})
	enc, err := box.Seal(plain)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var credID, bid int64
		if err := tx.QueryRow(ctx, `INSERT INTO credential_profiles (name, kind, secret_enc) VALUES ('SIMULYATSIYA snmpsim', 'snmp_v2c', $1) RETURNING id`, enc).Scan(&credID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO buildings (name, address, width, depth, is_simulated) VALUES ('SIMULYATSIYA: qandolat zavodi', 'Virtual — real bino emas', $1, $2, true) RETURNING id`,
			snmpsim.FactoryW, snmpsim.FactoryD).Scan(&bid); err != nil {
			return err
		}
		floorID := map[int]int64{}
		for _, fl := range []struct {
			level  int
			name   string
			height float64
		}{{1, "1-qavat: ishlab chiqarish (sim)", 9}, {2, "2-qavat: ma'muriy blok (sim)", 4}} {
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO floors (building_id, level, name, height) VALUES ($1,$2,$3,$4) RETURNING id`, bid, fl.level, fl.name, fl.height).Scan(&id); err != nil {
				return err
			}
			floorID[fl.level] = id
		}
		for _, z := range f.Zones {
			if _, err := tx.Exec(ctx, `INSERT INTO rooms (floor_id, number, name, kind, x, z, w, d) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				floorID[z.Floor], z.Number, z.Name, z.Kind, z.X, z.Z, z.W, z.D); err != nil {
				return err
			}
		}
		var shapeRows [][]any
		for _, s := range f.Shapes {
			var pts, label any
			if s.Points != nil {
				b, _ := json.Marshal(s.Points)
				pts = json.RawMessage(b)
			}
			if s.Label != "" {
				label = s.Label
			}
			shapeRows = append(shapeRows, []any{floorID[s.Floor], s.Kind, pts, s.X, s.Z, s.W, s.D, s.H, s.Rot, 0.3, label})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"floor_shapes"}, []string{"floor_id", "kind", "points", "x", "z", "w", "d", "h", "rotation", "thickness", "label"},
			pgx.CopyFromRows(shapeRows)); err != nil {
			return err
		}
		model := map[string]string{"switch": "SIM-SW", "ip_camera": "SIM-CAM-4MP", "desktop": "SIM-PC", "printer": "SIM-PRN", "access_point": "SIM-AP"}
		var devRows [][]any
		for _, d := range f.Devices {
			var mh, hd, fov, rng any
			if d.MountH > 0 {
				mh = d.MountH
			}
			if d.Type == "ip_camera" {
				hd, fov = d.Heading, d.FOV
			}
			if d.Range > 0 {
				rng = d.Range
			}
			devRows = append(devRows, []any{d.Name, d.Type, netip.MustParseAddr(simIP), int32(base + d.Index - 1), false, true, credID, int32(interval), true, bid,
				floorID[d.Floor], d.X, d.Z, "infra3d-sim", model[d.Type], d.Criticality, "unknown", mustMAC(d.MAC), "discovery", mh, hd, fov, rng})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"devices"}, []string{"name", "type", "ip", "snmp_port", "monitor_icmp", "monitor_snmp", "credential_id",
			"poll_interval_sec", "is_simulated", "building_id", "floor_id", "pos_x", "pos_z", "vendor", "model", "criticality", "status", "mac", "mac_source",
			"mount_h", "heading_deg", "fov_deg", "range_m"}, pgx.CopyFromRows(devRows)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE devices d SET room_id = r.id FROM rooms r
			WHERE d.is_simulated AND r.floor_id=d.floor_id AND d.pos_x BETWEEN r.x AND r.x + r.w AND d.pos_z BETWEEN r.z AND r.z + r.d`); err != nil {
			return err
		}
		// wall sockets of PCs and printers: patch records (switch:port) as documented by the cabling contractor
		if _, err := tx.Exec(ctx, `
			INSERT INTO network_points (point_number, building_id, floor_id, room_id, pos_x, pos_z, switch_device_id, switch_port_index,
				patch_panel, patch_panel_port, vlan, cable_connected, connected_device_id, is_simulated, notes)
			SELECT format('NP-%s', substr(d.name, 5)), d.building_id, d.floor_id, d.room_id, d.pos_x, d.pos_z + 0.6,
				sw.id, x.port, 'PP-' || sw.name, x.port::text, CASE WHEN d.type='printer' THEN 30 ELSE 20 END, true, d.id, true,
				'Simulyatsiya — real rozetka emas'
			FROM jsonb_to_recordset($1::jsonb) AS x(dev int, sw int, port int)
			JOIN devices d ON d.is_simulated AND d.snmp_port = $2 + x.dev - 1 AND d.ip = $3::inet
			JOIN devices sw ON sw.is_simulated AND sw.snmp_port = $2 + x.sw - 1 AND sw.ip = $3::inet`,
			patchJSON(f), base, simIP); err != nil {
			return err
		}
		slog.Info("factory simulation seeded", "devices", len(f.Devices), "zones", len(f.Zones), "shapes", len(f.Shapes), "sim_ip", simIP)
		return nil
	})
}

func mustMAC(s string) net.HardwareAddr {
	hw, err := net.ParseMAC(s)
	if err != nil {
		panic(err)
	}
	return hw
}

func patchJSON(f *snmpsim.Factory) string {
	type p struct {
		Dev  int `json:"dev"`
		Sw   int `json:"sw"`
		Port int `json:"port"`
	}
	var out []p
	for _, d := range f.Devices {
		if d.Type == "desktop" || d.Type == "printer" {
			out = append(out, p{d.Index, d.Parent, d.ParentPort})
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func Remove(ctx context.Context, db *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		stmts := []string{
			`DELETE FROM network_points WHERE is_simulated`,
			`DELETE FROM links WHERE is_simulated`,
			// samples have no FK (hypertable); drop the simulated monitors' history explicitly
			`DELETE FROM kuma_samples WHERE monitor_id IN (SELECT m.id FROM kuma_monitors m JOIN integrations i ON i.id=m.integration_id WHERE i.is_simulated)`,
			`DELETE FROM integrations WHERE is_simulated`,
			`DELETE FROM alerts WHERE source='simulated'`,
			`DELETE FROM devices WHERE is_simulated`,
			`DELETE FROM buildings WHERE is_simulated`,
			`DELETE FROM credential_profiles WHERE name='SIMULYATSIYA snmpsim'`,
			`DELETE FROM metrics WHERE source='simulated'`,
			`DELETE FROM events WHERE source='simulated'`,
		}
		for _, s := range stmts {
			if _, err := tx.Exec(ctx, s); err != nil {
				return err
			}
		}
		return nil
	})
}

// SeedKuma registers the simulated Uptime Kuma (served by the simulator on :3001).
func SeedKuma(ctx context.Context, db *pgxpool.Pool, box *secret.Box, host, community string) error {
	enc, err := box.Seal([]byte(kuma.SimKey(community)))
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO integrations (kind, name, url, secret_enc, verify_tls, interval_sec, enabled, is_simulated)
		VALUES ('uptime_kuma', 'SIMULYATSIYA: Uptime Kuma', $1, $2, false, 30, true, true)
		ON CONFLICT (name) DO UPDATE SET url=EXCLUDED.url, secret_enc=EXCLUDED.secret_enc`, "http://"+net.JoinHostPort(host, "3001"), enc)
	if err == nil {
		slog.Info("simulated uptime kuma registered", "url", "http://"+net.JoinHostPort(host, "3001"))
	}
	return err
}
