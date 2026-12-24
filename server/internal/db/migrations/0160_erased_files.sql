-- The files that the erasure job has set out to remove (FR-RET-02). A row is added before the file is removed, so
-- that the nightly copy does not report a removed file as lost. Add-only. It excuses nothing at the Auditor, which
-- goes by its own copy of the erasure orders.
CREATE TABLE erased_files (
    sha256     bytea NOT NULL CHECK (octet_length(sha256) = 32),
    alg        text NOT NULL CHECK (alg = 'SHA-256'),
    removed_at timestamptz NOT NULL,
    PRIMARY KEY (sha256)
);

REVOKE ALL ON erased_files FROM PUBLIC;
CREATE TRIGGER erased_files_add_only BEFORE UPDATE OR DELETE ON erased_files FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER erased_files_no_truncate BEFORE TRUNCATE ON erased_files FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();

GRANT SELECT, INSERT ON erased_files TO cms_app;
GRANT SELECT ON erased_files TO cms_auditor_ro, cms_backup;
