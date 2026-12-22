-- The Auditor's regular checks (SDS §2.5, §5.3; FR-AUD-02, FR-AUD-10).
--
-- alerts, checks and checkpoints are the record: add-only, like blocks and receipts.

CREATE TABLE alerts (
    alert_no    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time        timestamptz NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('mismatch', 'no_comparison')),
    detail      text NOT NULL,            -- JSON: the differences
    after_check bigint NOT NULL           -- the last check stored when the alert was raised
);

CREATE TABLE checks (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    time         timestamptz NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('quick', 'full')),
    blocks       bigint NOT NULL CHECK (blocks >= 0),
    alg          text NOT NULL CHECK (alg = 'SHA-256'),
    root_main    bytea NULL CHECK (octet_length(root_main) = 32),    -- none when the main server was not read
    root_auditor bytea NULL CHECK (octet_length(root_auditor) = 32),
    result       text NOT NULL CHECK (result IN ('match', 'mismatch')),
    alert_no     bigint NULL REFERENCES alerts (alert_no)
);

CREATE TABLE checkpoints (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    size bigint NOT NULL CHECK (size >= 0),
    alg  text NOT NULL CHECK (alg = 'SHA-256'),
    root bytea NOT NULL CHECK (octet_length(root) = 32),
    time timestamptz NOT NULL,
    sig  bytea NOT NULL
);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['alerts', 'checks', 'checkpoints'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO cms_auditor', t);
    END LOOP;
END $$;

-- Working places for the expected rows: what the working tables of the main database should hold, written from
-- the Auditor's own blocks. They are not a record of anything and may be rewritten; every hourly check builds
-- them again from the blocks. "expected" is kept between the 30-second comparisons; the hourly check builds in
-- "rebuilt", so that the comparisons go on meanwhile. The columns are those of the main database's migrations,
-- without its links and checks: a change to a working table there needs the same change here.
CREATE SCHEMA expected;
CREATE SCHEMA rebuilt;

DO $$
DECLARE s text;
BEGIN
    FOREACH s IN ARRAY ARRAY['expected', 'rebuilt'] LOOP
        EXECUTE format('CREATE TABLE %I.cases (
            case_ref text PRIMARY KEY, registered_on date, unit text, io text, offence text, exam_required text,
            fir_no text, fir_date date, gd_no text, gd_date date, order_no text, order_date date,
            police_station text, sections text[], court text, pending_before_2024_07_01 boolean, due_date date,
            due_reason text, priority_requested text, priority_reason text, priority_approved text, status text,
            last_block bigint)', s);
        EXECUTE format('CREATE TABLE %I.case_files (
            case_ref text, mark text, sha256 bytea, alg text, kind text, name text,
            PRIMARY KEY (case_ref, sha256))', s);
        EXECUTE format('CREATE TABLE %I.items (
            case_ref text, mark text, type text, make text, model text, colour text, serial_no text, imei text,
            uin text, uid text, mac text, cloud_id text, type_fields jsonb, seal_no text, seized_on timestamptz,
            seized_place text, seized_by text, condition_seized jsonb, condition_arrived jsonb,
            condition_resealed jsonb, lock_held boolean, status text, analyst text, new_seal_no text,
            kept_reason text, last_block bigint,
            PRIMARY KEY (case_ref, mark))', s);
        EXECUTE format('CREATE TABLE %I.users (
            user_id text PRIMARY KEY, name text, role text, cert_sha256 bytea, cert_alg text, active boolean,
            last_block bigint)', s);
        EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', s);
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO cms_auditor', s);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA %I TO cms_auditor', s);
    END LOOP;
END $$;

-- The last block whose rows "expected" holds. One row.
CREATE TABLE expected.built (n bigint NOT NULL);
INSERT INTO expected.built (n) VALUES (0);
REVOKE ALL ON expected.built FROM PUBLIC;
GRANT SELECT, UPDATE ON expected.built TO cms_auditor;
