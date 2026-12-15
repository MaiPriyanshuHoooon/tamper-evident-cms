-- Evidence files (FR-ITEM-03): one row per stored file, named by its SHA-256.
-- Add-only like the ledger tables (0002): no rights for change, and triggers refuse it.

CREATE TABLE files (
    sha256     bytea PRIMARY KEY CHECK (octet_length(sha256) = 32),
    alg        text NOT NULL CHECK (alg = 'SHA-256'),
    size       bigint NOT NULL CHECK (size >= 0),
    media_type text NOT NULL,
    path       text NOT NULL,                          -- relative to the storage directory
    stored_at  timestamptz NOT NULL
);

REVOKE ALL ON files FROM PUBLIC;
CREATE TRIGGER files_add_only BEFORE UPDATE OR DELETE ON files FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER files_no_truncate BEFORE TRUNCATE ON files FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON files TO cms_app;
GRANT SELECT ON files TO cms_auditor_ro, cms_backup;
