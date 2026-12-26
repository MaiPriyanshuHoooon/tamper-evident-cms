-- The Auditor's signed statements of the newest heads of its audit log and of its alerts, one an hour
-- (FR-AUD-13): the statement as signed, the signature, and when this server took it, by its clock. Add-only.

CREATE TABLE auditor_heads (
    received_at timestamptz PRIMARY KEY,
    statement   bytea NOT NULL,
    sig         bytea NOT NULL
);

REVOKE ALL ON auditor_heads FROM PUBLIC;
CREATE TRIGGER auditor_heads_add_only BEFORE UPDATE OR DELETE ON auditor_heads FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER auditor_heads_no_truncate BEFORE TRUNCATE ON auditor_heads FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON auditor_heads TO cms_app;
GRANT SELECT ON auditor_heads TO cms_backup;
