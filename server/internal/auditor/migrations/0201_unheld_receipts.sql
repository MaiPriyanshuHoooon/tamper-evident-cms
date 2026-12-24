-- The highest record that the last comparison found receipted by this server and not held by it (FR-AUD-13): the
-- newest row. Kept so that a restart does not forget it. Add-only.

CREATE TABLE unheld_receipts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    n  bigint NOT NULL
);

REVOKE ALL ON unheld_receipts FROM PUBLIC;
CREATE TRIGGER unheld_receipts_add_only BEFORE UPDATE OR DELETE ON unheld_receipts
    FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER unheld_receipts_no_truncate BEFORE TRUNCATE ON unheld_receipts
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON unheld_receipts TO cms_auditor;
