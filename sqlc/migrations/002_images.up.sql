-- TwoSkoopz Image (DataVolume) inventory schema.

CREATE TABLE IF NOT EXISTS images (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         TEXT NOT NULL,
    namespace    TEXT NOT NULL DEFAULT 'default',
    image_url    TEXT NOT NULL DEFAULT '',
    storage_size TEXT NOT NULL DEFAULT '10Gi',
    phase        TEXT NOT NULL DEFAULT '',
    progress     TEXT NOT NULL DEFAULT '',
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE(name, namespace)
);

CREATE INDEX IF NOT EXISTS idx_images_namespace ON images(namespace);
CREATE INDEX IF NOT EXISTS idx_images_phase     ON images(phase);
