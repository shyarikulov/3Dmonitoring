-- 002: factory digital twin — floor geometry, camera coverage, physical links,
-- correlation, notifications, Zabbix integration.

-- ---------- Zonalar: ishlab chiqarish turlari ----------
ALTER TABLE rooms DROP CONSTRAINT IF EXISTS rooms_kind_check;
ALTER TABLE rooms ADD CONSTRAINT rooms_kind_check CHECK (kind IN (
    'office','server','technical','corridor','other',
    'production','warehouse','cold_storage','packaging','loading','lab','canteen'));

-- ---------- Reja geometriyasi ----------
CREATE TABLE floor_shapes (
    id       BIGSERIAL PRIMARY KEY,
    floor_id BIGINT NOT NULL REFERENCES floors(id) ON DELETE CASCADE,
    kind     TEXT NOT NULL CHECK (kind IN ('wall','column','machine','conveyor','rack','door','label')),
    points   JSONB,                       -- wall: [[x,z],[x,z],...]
    x DOUBLE PRECISION NOT NULL DEFAULT 0,
    z DOUBLE PRECISION NOT NULL DEFAULT 0,
    w DOUBLE PRECISION NOT NULL DEFAULT 1,
    d DOUBLE PRECISION NOT NULL DEFAULT 1,
    h DOUBLE PRECISION NOT NULL DEFAULT 1,
    rotation  DOUBLE PRECISION NOT NULL DEFAULT 0,  -- degrees
    thickness DOUBLE PRECISION NOT NULL DEFAULT 0.25,
    label TEXT,
    color TEXT CHECK (color IS NULL OR color ~ '^#[0-9a-fA-F]{6}$')
);
CREATE INDEX floor_shapes_floor_idx ON floor_shapes (floor_id);

ALTER TABLE floors
    ADD COLUMN plan_image   TEXT,
    ADD COLUMN plan_x       DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN plan_z       DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN plan_w       DOUBLE PRECISION,
    ADD COLUMN plan_d       DOUBLE PRECISION,
    ADD COLUMN plan_opacity DOUBLE PRECISION NOT NULL DEFAULT 0.6 CHECK (plan_opacity BETWEEN 0 AND 1);

-- ---------- Qurilma: kamera sektori, manba ----------
ALTER TABLE devices
    ADD COLUMN mount_h        DOUBLE PRECISION CHECK (mount_h IS NULL OR mount_h BETWEEN 0 AND 60),
    ADD COLUMN heading_deg    DOUBLE PRECISION CHECK (heading_deg IS NULL OR heading_deg BETWEEN 0 AND 360),
    ADD COLUMN fov_deg        DOUBLE PRECISION CHECK (fov_deg IS NULL OR fov_deg BETWEEN 1 AND 360),
    ADD COLUMN range_m        DOUBLE PRECISION CHECK (range_m IS NULL OR range_m BETWEEN 0.5 AND 500),
    ADD COLUMN tilt_deg       DOUBLE PRECISION CHECK (tilt_deg IS NULL OR tilt_deg BETWEEN -90 AND 90),
    ADD COLUMN monitor_source TEXT NOT NULL DEFAULT 'native' CHECK (monitor_source IN ('native','zabbix','both')),
    ADD COLUMN zabbix_hostid  TEXT,
    ADD COLUMN mac_source     TEXT CHECK (mac_source IS NULL OR mac_source IN ('manual','arp','zabbix','discovery'));
CREATE INDEX devices_zabbix_idx ON devices (zabbix_hostid) WHERE zabbix_hostid IS NOT NULL;
UPDATE devices SET mac_source='manual' WHERE mac IS NOT NULL;

-- ---------- Fizik ulanishlar ----------
-- a_device (downstream: camera, PC, access switch) is plugged into b_device:b_port (upstream switch).
-- For switch-to-switch uplinks a_port is the downstream switch's uplink port.
CREATE TABLE links (
    id           BIGSERIAL PRIMARY KEY,
    a_device_id  BIGINT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    a_port       INT,
    a_port_name  TEXT,
    b_device_id  BIGINT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    b_port       INT,
    b_port_name  TEXT,
    medium       TEXT NOT NULL DEFAULT 'ethernet' CHECK (medium IN ('ethernet','fiber','wifi')),
    source       TEXT NOT NULL CHECK (source IN ('manual','lldp','fdb')),
    confidence   TEXT NOT NULL DEFAULT 'high' CHECK (confidence IN ('high','medium','low')),
    is_simulated BOOLEAN NOT NULL DEFAULT false,
    first_seen   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen    TIMESTAMPTZ NOT NULL DEFAULT now(),
    notes        TEXT,
    CHECK (a_device_id <> b_device_id)
);
-- one upstream attachment per device and source (manual overrides discovered)
CREATE UNIQUE INDEX links_a_source_idx ON links (a_device_id, source);
CREATE INDEX links_b_idx ON links (b_device_id, b_port);

-- the attachment actually used everywhere: manual beats LLDP beats FDB
CREATE VIEW effective_links AS
SELECT DISTINCT ON (a_device_id) *
FROM links
ORDER BY a_device_id, CASE source WHEN 'manual' THEN 0 WHEN 'lldp' THEN 1 ELSE 2 END, last_seen DESC;

CREATE TABLE topology_runs (
    id          BIGSERIAL PRIMARY KEY,
    status      TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','done','failed')),
    requested_by TEXT,
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    switches    INT NOT NULL DEFAULT 0,
    switches_ok INT NOT NULL DEFAULT 0,
    links_lldp  INT NOT NULL DEFAULT 0,
    links_fdb   INT NOT NULL DEFAULT 0,
    macs_learned INT NOT NULL DEFAULT 0,
    moved       INT NOT NULL DEFAULT 0,
    error       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------- Alert korrelyatsiyasi va xabar holati ----------
ALTER TABLE alerts
    ADD COLUMN parent_alert_id      BIGINT REFERENCES alerts(id) ON DELETE SET NULL,
    ADD COLUMN notified_at          TIMESTAMPTZ,
    ADD COLUMN last_reminder_at     TIMESTAMPTZ,
    ADD COLUMN resolved_notified_at TIMESTAMPTZ;
CREATE INDEX alerts_parent_idx ON alerts (parent_alert_id) WHERE parent_alert_id IS NOT NULL;
CREATE INDEX alerts_notify_idx ON alerts (first_at) WHERE notified_at IS NULL AND status <> 'resolved';
-- existing alerts are history: never notify them retroactively
UPDATE alerts SET notified_at = now(), resolved_notified_at = CASE WHEN status='resolved' THEN now() END;

-- ---------- Bildirishnomalar ----------
CREATE TABLE notify_channels (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    kind       TEXT NOT NULL CHECK (kind IN ('telegram','email','webhook')),
    config_enc BYTEA NOT NULL,
    enabled    BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE notify_rules (
    id                BIGSERIAL PRIMARY KEY,
    name              TEXT NOT NULL,
    channel_id        BIGINT NOT NULL REFERENCES notify_channels(id) ON DELETE CASCADE,
    min_severity      TEXT NOT NULL DEFAULT 'high' CHECK (min_severity IN ('critical','high','medium','low','info')),
    device_types      TEXT[] NOT NULL DEFAULT '{}',   -- empty = all
    building_id       BIGINT REFERENCES buildings(id) ON DELETE CASCADE,
    floor_id          BIGINT REFERENCES floors(id) ON DELETE CASCADE,
    notify_resolved   BOOLEAN NOT NULL DEFAULT true,
    repeat_min        INT NOT NULL DEFAULT 0 CHECK (repeat_min = 0 OR repeat_min BETWEEN 5 AND 1440),
    include_simulated BOOLEAN NOT NULL DEFAULT false,
    enabled           BOOLEAN NOT NULL DEFAULT true,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE notify_log (
    id         BIGSERIAL PRIMARY KEY,
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    channel_id BIGINT REFERENCES notify_channels(id) ON DELETE SET NULL,
    rule_id    BIGINT REFERENCES notify_rules(id) ON DELETE SET NULL,
    alert_ids  BIGINT[] NOT NULL DEFAULT '{}',
    kind       TEXT NOT NULL CHECK (kind IN ('opened','resolved','reminder','digest','test')),
    status     TEXT NOT NULL CHECK (status IN ('sent','failed')),
    error      TEXT,
    message    TEXT NOT NULL
);
CREATE INDEX notify_log_at_idx ON notify_log (at DESC);

CREATE TABLE notify_settings (
    id        INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    hold_sec  INT NOT NULL DEFAULT 60 CHECK (hold_sec BETWEEN 0 AND 900),
    public_url TEXT
);
INSERT INTO notify_settings (id) VALUES (1);

-- ---------- Integratsiyalar (Zabbix) ----------
CREATE TABLE integrations (
    id           BIGSERIAL PRIMARY KEY,
    kind         TEXT NOT NULL CHECK (kind IN ('zabbix')),
    name         TEXT NOT NULL UNIQUE,
    url          TEXT NOT NULL,
    secret_enc   BYTEA NOT NULL,
    verify_tls   BOOLEAN NOT NULL DEFAULT true,
    interval_sec INT NOT NULL DEFAULT 60 CHECK (interval_sec BETWEEN 30 AND 3600),
    enabled      BOOLEAN NOT NULL DEFAULT true,
    is_simulated BOOLEAN NOT NULL DEFAULT false,
    version      TEXT,
    last_sync_at TIMESTAMPTZ,
    last_ok_at   TIMESTAMPTZ,
    last_error   TEXT,
    hosts_total  INT NOT NULL DEFAULT 0,
    hosts_matched INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE zabbix_hosts (
    integration_id BIGINT NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    hostid         TEXT NOT NULL,
    host           TEXT NOT NULL,
    name           TEXT,
    ip             INET,
    mac            MACADDR,
    available      INT,
    icmp_value     DOUBLE PRECISION,
    icmp_clock     TIMESTAMPTZ,
    problems       INT NOT NULL DEFAULT 0,
    max_priority   INT,
    status         TEXT,
    device_id      BIGINT REFERENCES devices(id) ON DELETE SET NULL,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (integration_id, hostid)
);
CREATE INDEX zabbix_hosts_device_idx ON zabbix_hosts (device_id);
