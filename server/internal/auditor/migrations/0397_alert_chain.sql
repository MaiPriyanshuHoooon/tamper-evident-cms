-- The alerts are chained the way the audit log is (FR-AUD-13): one row here for each alert, whose code covers the
-- code of the row before and every stored value of the alert. Add-only. The alerts of before are chained here; a
-- later one is chained by the trigger below, whatever writes it.

CREATE TABLE alert_chain (
    no       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    alert_no bigint NOT NULL UNIQUE REFERENCES alerts (alert_no),
    alg      text NOT NULL CHECK (alg = 'SHA-256'),
    code     bytea NOT NULL CHECK (octet_length(code) = 32)
);

REVOKE ALL ON alert_chain FROM PUBLIC;
CREATE TRIGGER alert_chain_add_only BEFORE UPDATE OR DELETE ON alert_chain FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER alert_chain_no_truncate BEFORE TRUNCATE ON alert_chain FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON alert_chain TO cms_auditor;

DO $$
DECLARE a alerts; prev bytea := '';
BEGIN
    FOR a IN SELECT * FROM alerts ORDER BY alert_no LOOP
        prev := sha256(prev || convert_to(json_build_array(a.alert_no, extract(epoch FROM a.time), a.kind, a.detail,
            a.after_check, a.reason, a.session, a.from_line)::text, 'UTF8'));
        INSERT INTO alert_chain (alert_no, alg, code) VALUES (a.alert_no, 'SHA-256', prev);
    END LOOP;
END $$;

-- The lock is lockAlerts of this program: one alert is chained at a time. The trigger is deferred to the commit, so
-- that the lock is the last one taken and is held for a moment only.
CREATE FUNCTION chain_alert() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE prev bytea;
BEGIN
    PERFORM pg_catalog.pg_advisory_xact_lock(8);
    SELECT code INTO prev FROM public.alert_chain ORDER BY no DESC LIMIT 1;
    INSERT INTO public.alert_chain (alert_no, alg, code) VALUES (NEW.alert_no, 'SHA-256',
        pg_catalog.sha256(coalesce(prev, ''::bytea) || pg_catalog.convert_to(pg_catalog.json_build_array(NEW.alert_no,
            extract(epoch FROM NEW.time), NEW.kind, NEW.detail, NEW.after_check, NEW.reason, NEW.session,
            NEW.from_line)::text, 'UTF8')));
    RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER alerts_chain AFTER INSERT ON alerts DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION chain_alert();
