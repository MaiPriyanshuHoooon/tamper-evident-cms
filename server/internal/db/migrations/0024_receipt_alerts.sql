-- The blocks for which "no receipt after 5 minutes" was raised, so that it is raised once (FR-AUD-06). The alert
-- itself is an audit event. Add-only. No defaults (SDS §2.1).
CREATE TABLE receipt_alerts (
    n          bigint      PRIMARY KEY,
    alerted_at timestamptz NOT NULL
);

REVOKE ALL ON receipt_alerts FROM PUBLIC;
CREATE TRIGGER receipt_alerts_add_only BEFORE UPDATE OR DELETE ON receipt_alerts FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER receipt_alerts_no_truncate BEFORE TRUNCATE ON receipt_alerts FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON receipt_alerts TO cms_app;
GRANT SELECT ON receipt_alerts TO cms_auditor_ro, cms_backup;
