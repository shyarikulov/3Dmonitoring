-- 005: Uptime Kuma integration (read-only, via its Prometheus /metrics endpoint).
-- Additive: Zabbix integrations are unchanged.
ALTER TABLE integrations DROP CONSTRAINT IF EXISTS integrations_kind_check;
ALTER TABLE integrations ADD CONSTRAINT integrations_kind_check CHECK (kind IN ('zabbix','uptime_kuma'));

-- One row per Uptime Kuma monitor. mkey = stable identity built from the metric labels.
CREATE TABLE kuma_monitors (
    id             BIGSERIAL PRIMARY KEY,
    integration_id BIGINT NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    mkey           TEXT NOT NULL,
    name           TEXT NOT NULL,
    type           TEXT NOT NULL,
    target         TEXT,
    -- Uptime Kuma states: 0 down, 1 up, 2 pending, 3 maintenance
    status         SMALLINT NOT NULL CHECK (status BETWEEN 0 AND 3),
    response_ms    DOUBLE PRECISION,
    cert_days      INT,
    cert_valid     BOOLEAN,
    device_id      BIGINT REFERENCES devices(id) ON DELETE SET NULL,
    first_seen     TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_change    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- the monitor disappeared from Kuma (deleted or paused there); kept for history
    gone           BOOLEAN NOT NULL DEFAULT false,
    UNIQUE (integration_id, mkey)
);

-- History for uptime % and response-time charts: one sample per monitor per sync.
CREATE TABLE kuma_samples (
    time        TIMESTAMPTZ NOT NULL,
    monitor_id  BIGINT NOT NULL,
    status      SMALLINT NOT NULL,
    response_ms DOUBLE PRECISION
);
SELECT create_hypertable('kuma_samples', 'time', chunk_time_interval => INTERVAL '1 day');
CREATE INDEX kuma_samples_monitor_idx ON kuma_samples (monitor_id, time DESC);
SELECT add_retention_policy('kuma_samples', INTERVAL '30 days');
