CREATE EXTENSION IF NOT EXISTS timescaledb;

-- ---------- Foydalanuvchilar va audit ----------
CREATE TABLE users (
    id              BIGSERIAL PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    role            TEXT NOT NULL CHECK (role IN ('admin','operator','viewer')),
    totp_secret_enc TEXT,
    totp_enabled    BOOLEAN NOT NULL DEFAULT false,
    must_change_password BOOLEAN NOT NULL DEFAULT false,
    disabled        BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at   TIMESTAMPTZ
);

CREATE TABLE audit_log (
    id        BIGSERIAL PRIMARY KEY,
    at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id   BIGINT,
    username  TEXT,
    action    TEXT NOT NULL,
    target    TEXT,
    details   JSONB,
    ip        TEXT
);
CREATE INDEX audit_log_at_idx ON audit_log (at DESC);

-- ---------- Bino / qavat / xona ----------
CREATE TABLE buildings (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL,
    address    TEXT,
    width      DOUBLE PRECISION NOT NULL DEFAULT 60,
    depth      DOUBLE PRECISION NOT NULL DEFAULT 30,
    model_file TEXT,
    is_simulated BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE floors (
    id          BIGSERIAL PRIMARY KEY,
    building_id BIGINT NOT NULL REFERENCES buildings(id) ON DELETE CASCADE,
    level       INT NOT NULL,
    name        TEXT NOT NULL,
    height      DOUBLE PRECISION NOT NULL DEFAULT 3.5,
    UNIQUE (building_id, level)
);

CREATE TABLE rooms (
    id         BIGSERIAL PRIMARY KEY,
    floor_id   BIGINT NOT NULL REFERENCES floors(id) ON DELETE CASCADE,
    number     TEXT NOT NULL,
    name       TEXT,
    department TEXT,
    kind       TEXT NOT NULL DEFAULT 'office' CHECK (kind IN ('office','server','technical','corridor','other')),
    x DOUBLE PRECISION NOT NULL DEFAULT 0,
    z DOUBLE PRECISION NOT NULL DEFAULT 0,
    w DOUBLE PRECISION NOT NULL DEFAULT 6,
    d DOUBLE PRECISION NOT NULL DEFAULT 5
);
CREATE INDEX rooms_floor_idx ON rooms (floor_id);

-- ---------- Credential profillari (shifrlangan) ----------
CREATE TABLE credential_profiles (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    kind       TEXT NOT NULL CHECK (kind IN ('snmp_v2c','snmp_v3')),
    secret_enc BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------- Qurilmalar ----------
CREATE TABLE devices (
    id                 BIGSERIAL PRIMARY KEY,
    name               TEXT NOT NULL,
    type               TEXT NOT NULL,
    ip                 INET,
    mac                MACADDR,
    vendor             TEXT,
    model              TEXT,
    firmware           TEXT,
    serial             TEXT,
    building_id        BIGINT REFERENCES buildings(id) ON DELETE SET NULL,
    floor_id           BIGINT REFERENCES floors(id) ON DELETE SET NULL,
    room_id            BIGINT REFERENCES rooms(id) ON DELETE SET NULL,
    pos_x              DOUBLE PRECISION,
    pos_z              DOUBLE PRECISION,
    monitoring_enabled BOOLEAN NOT NULL DEFAULT true,
    monitor_icmp       BOOLEAN NOT NULL DEFAULT true,
    monitor_snmp       BOOLEAN NOT NULL DEFAULT false,
    snmp_port          INT NOT NULL DEFAULT 161,
    credential_id      BIGINT REFERENCES credential_profiles(id) ON DELETE SET NULL,
    tcp_ports          INT[] NOT NULL DEFAULT '{}',
    poll_interval_sec  INT NOT NULL DEFAULT 60 CHECK (poll_interval_sec BETWEEN 10 AND 3600),
    criticality        TEXT NOT NULL DEFAULT 'normal' CHECK (criticality IN ('low','normal','high','critical')),
    is_simulated       BOOLEAN NOT NULL DEFAULT false,
    approval           TEXT NOT NULL DEFAULT 'approved' CHECK (approval IN ('approved','pending','rejected')),
    status             TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('online','offline','degraded','unknown','unmonitored')),
    last_seen          TIMESTAMPTZ,
    last_rtt_ms        DOUBLE PRECISION,
    last_loss          DOUBLE PRECISION,
    sys_name           TEXT,
    sys_descr          TEXT,
    uptime_sec         BIGINT,
    cpu                DOUBLE PRECISION,
    mem                DOUBLE PRECISION,
    discovered_at      TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX devices_floor_idx  ON devices (floor_id);
CREATE INDEX devices_status_idx ON devices (status);
CREATE INDEX devices_type_idx   ON devices (type);
CREATE INDEX devices_ip_idx     ON devices (ip);
CREATE INDEX devices_mac_idx    ON devices (mac);
CREATE INDEX devices_approval_idx ON devices (approval);
CREATE INDEX devices_name_trgm_idx ON devices (lower(name));

CREATE TABLE interfaces (
    device_id    BIGINT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    if_index     INT NOT NULL,
    name         TEXT,
    admin_status TEXT,
    oper_status  TEXT,
    speed_mbps   BIGINT,
    in_errors    BIGINT,
    out_errors   BIGINT,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, if_index)
);

-- ---------- Network point (rozetka) ----------
CREATE TABLE network_points (
    id                  BIGSERIAL PRIMARY KEY,
    point_number        TEXT NOT NULL,
    building_id         BIGINT REFERENCES buildings(id) ON DELETE SET NULL,
    floor_id            BIGINT REFERENCES floors(id) ON DELETE SET NULL,
    room_id             BIGINT REFERENCES rooms(id) ON DELETE SET NULL,
    wall_position       TEXT,
    pos_x               DOUBLE PRECISION,
    pos_z               DOUBLE PRECISION,
    switch_device_id    BIGINT REFERENCES devices(id) ON DELETE SET NULL,
    switch_port_index   INT,
    patch_panel         TEXT,
    patch_panel_port    TEXT,
    vlan                INT CHECK (vlan BETWEEN 1 AND 4094),
    mac                 MACADDR,
    ip                  INET,
    connected_device_id BIGINT REFERENCES devices(id) ON DELETE SET NULL,
    duplex              TEXT,
    socket_occupied     BOOLEAN,
    cable_connected     BOOLEAN,
    reserved            BOOLEAN NOT NULL DEFAULT false,
    faulty              BOOLEAN NOT NULL DEFAULT false,
    is_simulated        BOOLEAN NOT NULL DEFAULT false,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX np_floor_idx ON network_points (floor_id);
CREATE INDEX np_switch_idx ON network_points (switch_device_id, switch_port_index);

-- Holat faqat dalillardan hisoblanadi: switch porti SNMP ma'lumoti + qo'lda belgilangan flaglar
CREATE VIEW network_points_v AS
SELECT np.*,
       sw.name          AS switch_name,
       host(sw.ip)      AS switch_ip,
       sw.status        AS switch_status,
       i.name           AS port_name,
       i.oper_status,
       i.admin_status,
       i.speed_mbps,
       i.updated_at     AS port_updated_at,
       cd.name          AS connected_device_name,
       f.level          AS floor_level,
       r.number         AS room_number,
       CASE
         WHEN np.reserved THEN 'reserved'
         WHEN np.faulty THEN 'faulty'
         WHEN np.switch_device_id IS NULL OR np.switch_port_index IS NULL THEN 'unknown'
         WHEN sw.status NOT IN ('online','degraded') THEN 'unknown'
         WHEN i.oper_status IS NULL THEN 'unknown'
         WHEN i.admin_status = 'down' THEN 'link_down'
         WHEN i.oper_status = 'up' THEN 'occupied'
         WHEN i.oper_status IN ('down','lowerLayerDown','notPresent') AND np.cable_connected THEN 'link_down'
         WHEN i.oper_status IN ('down','lowerLayerDown','notPresent') THEN 'free'
         ELSE 'unknown'
       END AS occupancy
FROM network_points np
LEFT JOIN devices sw   ON sw.id = np.switch_device_id
LEFT JOIN interfaces i ON i.device_id = np.switch_device_id AND i.if_index = np.switch_port_index
LEFT JOIN devices cd   ON cd.id = np.connected_device_id
LEFT JOIN floors f     ON f.id = np.floor_id
LEFT JOIN rooms r      ON r.id = np.room_id;

-- ---------- Alertlar ----------
CREATE TABLE alerts (
    id               BIGSERIAL PRIMARY KEY,
    dedup_key        TEXT NOT NULL,
    device_id        BIGINT REFERENCES devices(id) ON DELETE SET NULL,
    type             TEXT NOT NULL,
    severity         TEXT NOT NULL CHECK (severity IN ('critical','high','medium','low','info')),
    title            TEXT NOT NULL,
    description      TEXT,
    root_cause       TEXT,
    status           TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','acknowledged','resolved')),
    assigned_to      BIGINT REFERENCES users(id) ON DELETE SET NULL,
    resolution_notes TEXT,
    occurrences      INT NOT NULL DEFAULT 1,
    source           TEXT NOT NULL DEFAULT 'real' CHECK (source IN ('real','simulated')),
    first_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at      TIMESTAMPTZ
);
CREATE UNIQUE INDEX alerts_open_dedup_idx ON alerts (dedup_key) WHERE status <> 'resolved';
CREATE INDEX alerts_status_idx ON alerts (status, severity);
CREATE INDEX alerts_first_idx ON alerts (first_at DESC);
CREATE INDEX alerts_device_idx ON alerts (device_id);

CREATE TABLE alert_history (
    id       BIGSERIAL PRIMARY KEY,
    alert_id BIGINT NOT NULL REFERENCES alerts(id) ON DELETE CASCADE,
    at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id  BIGINT,
    username TEXT,
    action   TEXT NOT NULL,
    note     TEXT
);
CREATE INDEX alert_history_alert_idx ON alert_history (alert_id);

-- ---------- Discovery ----------
CREATE TABLE discovery_ranges (
    id            BIGSERIAL PRIMARY KEY,
    cidr          CIDR NOT NULL,
    description   TEXT,
    credential_id BIGINT REFERENCES credential_profiles(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE discovery_runs (
    id            BIGSERIAL PRIMARY KEY,
    range_id      BIGINT REFERENCES discovery_ranges(id) ON DELETE CASCADE,
    status        TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','done','failed')),
    requested_by  TEXT,
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ,
    hosts_scanned INT NOT NULL DEFAULT 0,
    hosts_alive   INT NOT NULL DEFAULT 0,
    new_devices   INT NOT NULL DEFAULT 0,
    error         TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------- Time-series ----------
CREATE TABLE metrics (
    time      TIMESTAMPTZ NOT NULL,
    device_id BIGINT NOT NULL,
    name      TEXT NOT NULL,
    value     DOUBLE PRECISION,
    source    TEXT NOT NULL DEFAULT 'real'
);
SELECT create_hypertable('metrics', 'time', chunk_time_interval => INTERVAL '1 day');
CREATE INDEX metrics_dev_name_time_idx ON metrics (device_id, name, time DESC);
ALTER TABLE metrics SET (timescaledb.compress, timescaledb.compress_segmentby = 'device_id, name');
SELECT add_compression_policy('metrics', INTERVAL '7 days');
SELECT add_retention_policy('metrics', INTERVAL '365 days');

CREATE TABLE events (
    time      TIMESTAMPTZ NOT NULL,
    device_id BIGINT,
    kind      TEXT NOT NULL,
    severity  INT,
    remote_ip TEXT,
    message   TEXT NOT NULL,
    source    TEXT NOT NULL DEFAULT 'real'
);
SELECT create_hypertable('events', 'time', chunk_time_interval => INTERVAL '1 day');
CREATE INDEX events_device_time_idx ON events (device_id, time DESC);
SELECT add_retention_policy('events', INTERVAL '90 days');
