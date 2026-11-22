-- 004: organisation branding — logo shown in the sidebar and on the login page.
-- Single row (id = 1). The image lives in the DB so backups include it and the
-- read-only containers need no writable volume for it.
CREATE TABLE branding (
    id          INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    org_name    TEXT CHECK (org_name IS NULL OR length(org_name) <= 80),
    logo        BYTEA CHECK (logo IS NULL OR octet_length(logo) <= 1048576),
    logo_type   TEXT CHECK (logo_type IS NULL OR logo_type IN ('image/png','image/jpeg','image/webp')),
    effect      TEXT NOT NULL DEFAULT 'shine' CHECK (effect IN ('shine','glow','none')),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO branding (id) VALUES (1);
