-- TwoSkoopz VM inventory queries.
-- Each query is annotated with a name and cardinality so SQLC can generate the
-- correct Go function signature.
--
--   :exec  →  func (q *Queries) Name(ctx, params) error
--   :one   →  func (q *Queries) Name(ctx, params) (Row, error)
--   :many  →  func (q *Queries) Name(ctx, params) ([]Row, error)

-- ---------------------------------------------------------------------------
-- Write operations
-- ---------------------------------------------------------------------------

-- name: InsertVM :exec
INSERT INTO vms (name, namespace, cpu_cores, memory_mib, ip_address, image_url, status)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: UpdateVM :exec
UPDATE vms
SET cpu_cores = $3,
    memory_mib = $4,
    image_url = $5,
    updated_at = now()
WHERE name = $1 AND namespace = $2;

-- name: UpdateVMStatus :exec
UPDATE vms
SET status     = $3,
    ip_address = $4,
    updated_at = now()
WHERE name = $1 AND namespace = $2;

-- name: DeleteVM :exec
DELETE FROM vms
WHERE name = $1 AND namespace = $2;

-- ---------------------------------------------------------------------------
-- Read operations
-- ---------------------------------------------------------------------------

-- name: GetVM :one
SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at
FROM vms
WHERE name = $1 AND namespace = $2;

-- name: GetVMByID :one
SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at
FROM vms
WHERE id = $1;

-- name: ListVMs :many
SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at
FROM vms
ORDER BY namespace, name;

-- name: ListVMsByNamespace :many
SELECT id, name, namespace, cpu_cores, memory_mib, ip_address, image_url, status, created_at, updated_at
FROM vms
WHERE namespace = $1
ORDER BY name;

-- ---------------------------------------------------------------------------
-- Image write operations
-- ---------------------------------------------------------------------------

-- name: InsertImage :exec
INSERT INTO images (name, namespace, image_url, storage_size, phase, progress, size_bytes)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: UpsertImage :exec
INSERT INTO images (name, namespace, image_url, storage_size, phase, progress, size_bytes)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (name, namespace) DO UPDATE SET
    image_url   = $3,
    storage_size = $4,
    phase       = $5,
    progress    = $6,
    size_bytes  = $7,
    updated_at  = now();

-- name: UpdateImageStatus :exec
UPDATE images
SET phase       = $3,
    progress    = $4,
    size_bytes  = $5,
    updated_at  = now()
WHERE name = $1 AND namespace = $2;

-- name: DeleteImage :exec
DELETE FROM images
WHERE name = $1 AND namespace = $2;

-- ---------------------------------------------------------------------------
-- Image read operations
-- ---------------------------------------------------------------------------

-- name: GetImage :one
SELECT id, name, namespace, image_url, storage_size, phase, progress, size_bytes, created_at, updated_at
FROM images
WHERE name = $1 AND namespace = $2;

-- name: ListImages :many
SELECT id, name, namespace, image_url, storage_size, phase, progress, size_bytes, created_at, updated_at
FROM images
ORDER BY namespace, name;

-- name: ListImagesByNamespace :many
SELECT id, name, namespace, image_url, storage_size, phase, progress, size_bytes, created_at, updated_at
FROM images
WHERE namespace = $1
ORDER BY name;

-- name: ListReadyImages :many
SELECT id, name, namespace, image_url, storage_size, phase, progress, size_bytes, created_at, updated_at
FROM images
WHERE phase = 'Succeeded'
ORDER BY namespace, name;
