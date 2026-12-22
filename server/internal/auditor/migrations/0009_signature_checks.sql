-- How far the signatures of the Auditor's copy have been checked, and against how many stored lists of cancelled
-- DSCs (SDS §5.3 step 4). The lists are add-only, so a new list changes their number: every signature is then
-- checked again. Add-only.
CREATE TABLE signature_checks (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blocks bigint NOT NULL CHECK (blocks >= 0), -- blocks 1 to this number hold
    lists  bigint NOT NULL CHECK (lists >= 0)   -- revocation lists stored when the check began
);

REVOKE ALL ON signature_checks FROM PUBLIC;
CREATE TRIGGER signature_checks_add_only BEFORE UPDATE OR DELETE ON signature_checks FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER signature_checks_no_truncate BEFORE TRUNCATE ON signature_checks FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON signature_checks TO cms_auditor;
