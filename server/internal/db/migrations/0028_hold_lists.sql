-- The Auditor's signed lists of holds, as the main server last received them (SDS §7). While the Auditor cannot
-- be reached the newest one that the Auditor signed decides which cases stay refused (FR-ALR-03). Add-only.
-- No defaults (SDS §2.1).
CREATE TABLE hold_lists (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time timestamptz NOT NULL,      -- the time the Auditor signed
    body bytea       NOT NULL,      -- the signed text
    sig  bytea       NOT NULL
);

REVOKE ALL ON hold_lists FROM PUBLIC;
CREATE TRIGGER hold_lists_add_only BEFORE UPDATE OR DELETE ON hold_lists FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER hold_lists_no_truncate BEFORE TRUNCATE ON hold_lists FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON hold_lists TO cms_app;
GRANT SELECT ON hold_lists TO cms_auditor_ro, cms_backup;
-- The nightly copy reads where every numbering stands (see 0022).
GRANT SELECT ON SEQUENCE hold_lists_id_seq TO cms_backup;
