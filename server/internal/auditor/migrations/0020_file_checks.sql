-- The results of the nightly check of the stored files (FR-AUD-07, SDS §2.5, §5.4). Add-only. A row without a
-- fingerprint is about the folder of the files as a whole.

CREATE TABLE file_checks (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time   timestamptz NOT NULL,
    sha256 bytea NULL CHECK (octet_length(sha256) = 32),
    alg    text NOT NULL CHECK (alg = 'SHA-256'),
    result text NOT NULL CHECK (result IN ('ok', 'changed', 'missing', 'unreadable'))
);
CREATE INDEX file_checks_sha256 ON file_checks (sha256, id);

REVOKE ALL ON file_checks FROM PUBLIC;
CREATE TRIGGER file_checks_add_only BEFORE UPDATE OR DELETE ON file_checks FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER file_checks_no_truncate BEFORE TRUNCATE ON file_checks FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON file_checks TO cms_auditor;

ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock', 'file'));
