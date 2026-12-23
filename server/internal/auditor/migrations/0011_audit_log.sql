-- The audit log of the main server, kept here (FR-LOG-01, FR-ADM-02, SDS §2.5). Add-only, like blocks.
--
-- main_no is the number the main server gave the event. "again" marks a number that had been used before. code
-- is the SHA-256 of the code of the entry before (32 zero bytes before the first) and of this entry, so a
-- changed, removed or added row is found. audit_heads keeps how many entries there were and the last code, after
-- every batch and every full check, so that removed newest entries are found too.

CREATE TABLE audit_log (
    event_no bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received timestamptz NOT NULL,
    main_no  bigint NOT NULL CHECK (main_no > 0),
    again    boolean NOT NULL,
    time     timestamptz NOT NULL,
    user_id  text NOT NULL,
    role     text NOT NULL,
    ip       text NOT NULL,
    action   text NOT NULL,
    target   text NOT NULL,
    result   text NOT NULL,
    alg      text NOT NULL CHECK (alg = 'SHA-256'),
    code     bytea NOT NULL CHECK (octet_length(code) = 32)
);
CREATE INDEX audit_log_main_no ON audit_log (main_no);

CREATE TABLE audit_heads (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time    timestamptz NOT NULL,
    entries bigint NOT NULL CHECK (entries >= 0),
    alg     text NOT NULL CHECK (alg = 'SHA-256'),
    code    bytea NOT NULL CHECK (octet_length(code) = 32)
);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['audit_log', 'audit_heads'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO cms_auditor', t);
    END LOOP;
END $$;

ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log'));
