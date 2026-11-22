-- Phone-call notifications through the factory PBX (Grandstream UCM etc.) as a SIP extension.
ALTER TABLE notify_channels DROP CONSTRAINT IF EXISTS notify_channels_kind_check;
ALTER TABLE notify_channels ADD CONSTRAINT notify_channels_kind_check CHECK (kind IN ('telegram','email','webhook','voice'));

-- recorded voice prompt: 8 kHz mono s16le, at most 60 s (960 000 bytes)
ALTER TABLE notify_channels ADD COLUMN voice_audio BYTEA
    CHECK (voice_audio IS NULL OR octet_length(voice_audio) <= 960000);
