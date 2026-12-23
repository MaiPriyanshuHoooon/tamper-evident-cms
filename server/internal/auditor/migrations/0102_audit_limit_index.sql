-- The entries that say a limit of the audit log was reached: the one before is looked up to raise one alert for a
-- flood (M7 security audit, B5).
CREATE INDEX audit_log_limit ON audit_log (received) WHERE action = 'audit.limit';
