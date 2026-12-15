-- Working copy: documents of a case (SDS §2.3, FR-CASE-02).
-- Rows are written only from case blocks by `project`; nothing here is not in a
-- block. No defaults (SDS §2.1). Add-only like files (0007).

CREATE TABLE case_files (
    case_ref text  NOT NULL REFERENCES cases (case_ref) DEFERRABLE INITIALLY DEFERRED,
    mark     text,                                     -- the evidence item it belongs to, if any
    sha256   bytea NOT NULL CHECK (octet_length(sha256) = 32) REFERENCES files (sha256),
    alg      text  NOT NULL CHECK (alg = 'SHA-256'),
    kind     text  NOT NULL CHECK (kind IN ('request_letter', 'seizure_list', 'seal_impression', 'source_part_a', 'other')),
    name     text  NOT NULL,
    PRIMARY KEY (case_ref, sha256)
);

REVOKE ALL ON case_files FROM PUBLIC;
CREATE TRIGGER case_files_add_only BEFORE UPDATE OR DELETE ON case_files FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER case_files_no_truncate BEFORE TRUNCATE ON case_files FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON case_files TO cms_app;
GRANT SELECT ON case_files TO cms_auditor_ro, cms_backup;
