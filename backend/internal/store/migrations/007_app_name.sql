-- 007: the system's own display name (default "Infra3D"), shown in the UI, PDF reports,
-- notifications and the MFA app. NULL = default.
ALTER TABLE branding ADD COLUMN app_name TEXT
    CHECK (app_name IS NULL OR char_length(app_name) BETWEEN 1 AND 40);
