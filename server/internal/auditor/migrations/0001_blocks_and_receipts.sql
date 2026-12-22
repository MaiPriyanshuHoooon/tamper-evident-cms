-- The Auditor's own database (SDS §2.5). Add-only: no UPDATE, DELETE or TRUNCATE.
-- No default values: every value is written by cms-auditor.

CREATE TABLE blocks (
    n           bigint PRIMARY KEY CHECK (n >= 1),
    case_ref    text NULL,
    case_seq    int  NULL CHECK (case_seq >= 1),
    alg         text NOT NULL CHECK (alg = 'SHA-256'),
    code        bytea NOT NULL CHECK (octet_length(code) = 32), -- SHA-256(envelope), worked out here
    envelope    bytea NOT NULL,                                 -- the whole block, exact bytes
    received_at timestamptz NOT NULL,
    UNIQUE (case_ref, case_seq),
    CHECK ((case_ref IS NULL) = (case_seq IS NULL))
);

CREATE TABLE receipts (
    n           bigint PRIMARY KEY REFERENCES blocks (n),
    alg         text NOT NULL CHECK (alg = 'SHA-256'),
    code        bytea NOT NULL CHECK (octet_length(code) = 32),
    received_at timestamptz NOT NULL,
    late        boolean NOT NULL,                               -- signed, so a resent block gets the same receipt
    sig         bytea NOT NULL
);

CREATE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'table % is add-only: % refused', TG_TABLE_NAME, TG_OP
        USING ERRCODE = 'insufficient_privilege';
END $$;
REVOKE ALL ON FUNCTION refuse_change() FROM PUBLIC;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['blocks', 'receipts', 'schema_migrations'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
    END LOOP;
END $$;

GRANT SELECT, INSERT ON blocks, receipts TO cms_auditor;
GRANT SELECT ON schema_migrations TO cms_auditor;
