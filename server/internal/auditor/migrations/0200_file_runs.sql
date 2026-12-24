-- The runs of the nightly check of the stored files (FR-AUD-07): when one started, finished, or was cut off at a
-- file by its time limit. Add-only. And the alert when none has finished for 48 hours.

CREATE TABLE file_runs (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time   timestamptz NOT NULL,
    state  text NOT NULL CHECK (state IN ('started', 'finished', 'cut')),
    sha256 bytea NULL CHECK (octet_length(sha256) = 32)
);

REVOKE ALL ON file_runs FROM PUBLIC;
CREATE TRIGGER file_runs_add_only BEFORE UPDATE OR DELETE ON file_runs FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER file_runs_no_truncate BEFORE TRUNCATE ON file_runs FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON file_runs TO cms_auditor;

ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock', 'file', 'held_block', 'refused', 'restored', 'report_mismatch', 'receipt_overdue', 'files_overdue',
    'no_full_check'));  -- of migration 0150, so that this later list does not take it away
