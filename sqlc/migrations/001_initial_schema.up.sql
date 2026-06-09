-- TwoSkoopz initial VM inventory schema.
-- Applied by the migration runner on startup.

CREATE TABLE IF NOT EXISTS vms (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    namespace   TEXT NOT NULL DEFAULT 'default',
    cpu_cores   INTEGER NOT NULL,
    memory_mib  BIGINT NOT NULL,
    ip_address  TEXT NOT NULL DEFAULT '',
    image_url   TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'VM_STATE_PENDING',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE(name, namespace)
);

CREATE INDEX IF NOT EXISTS idx_vms_namespace ON vms(namespace);
CREATE INDEX IF NOT EXISTS idx_vms_status   ON vms(status);
