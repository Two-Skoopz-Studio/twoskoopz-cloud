-- Rollback: 001_initial_schema.

DROP INDEX IF EXISTS idx_vms_status;
DROP INDEX IF EXISTS idx_vms_namespace;
DROP TABLE IF EXISTS vms;
