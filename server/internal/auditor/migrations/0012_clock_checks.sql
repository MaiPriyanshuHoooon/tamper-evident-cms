-- The differences between the servers' clocks and the Auditor's (FR-AUD-08, SDS §2.5). Add-only.

CREATE TABLE clock_checks (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time          timestamptz NOT NULL,
    server        text NOT NULL,
    difference_ms bigint NOT NULL -- that server's clock minus the Auditor's
);

REVOKE ALL ON clock_checks FROM PUBLIC;
CREATE TRIGGER clock_checks_add_only BEFORE UPDATE OR DELETE ON clock_checks FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER clock_checks_no_truncate BEFORE TRUNCATE ON clock_checks FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON clock_checks TO cms_auditor;

ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock'));
