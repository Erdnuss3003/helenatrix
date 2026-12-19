USE helenatrix;

ALTER TABLE audit_log
    DROP FOREIGN KEY fk_audit_tenant,
    DROP INDEX idx_audit_tenant_created,
    DROP COLUMN tenant_id;

DROP TABLE IF EXISTS tenant_users;
DROP TABLE IF EXISTS tenants;
