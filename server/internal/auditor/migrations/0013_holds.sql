-- Holds kept on the Auditor server, and the blocks that wait because of one (SDS §3.6 check 7, §7;
-- FR-ALR-01, FR-ALR-03, FR-ALR-04). All add-only. No defaults: cms-auditor writes every value.

ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN
    ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
     'audit_log', 'clock', 'file', 'held_block', 'refused', 'restored'));

-- One incident has the number of the alert of the check that found it, and holds every case in which that check
-- found a difference: one row for each. case_ref '' is the whole ledger.
CREATE TABLE holds (
    alert_no    bigint NOT NULL REFERENCES alerts (alert_no),
    case_ref    text NOT NULL,
    since       timestamptz NOT NULL,
    after_check bigint NOT NULL,          -- the last check stored before the hold
    PRIMARY KEY (alert_no, case_ref)
);

-- A hold ends when the Auditor receives its release block.
CREATE TABLE releases (
    alert_no bigint NOT NULL,
    case_ref text NOT NULL,
    block    bigint NOT NULL REFERENCES blocks (n),
    time     timestamptz NOT NULL,
    PRIMARY KEY (alert_no, case_ref),
    FOREIGN KEY (alert_no, case_ref) REFERENCES holds (alert_no, case_ref)
);

-- A block stored without a receipt because its case or the ledger was on hold. late is what check 6 found
-- when it arrived; the receipt given after the release says it.
CREATE TABLE held_blocks (
    n    bigint PRIMARY KEY REFERENCES blocks (n),
    late boolean NOT NULL
);

-- What the Auditor wrote about an incident. The newest record of an alert is the one that counts.
CREATE TABLE incident_records (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    alert_no    bigint NOT NULL REFERENCES alerts (alert_no),
    written_by  text NOT NULL,
    account     text NOT NULL,
    session     text NOT NULL,
    cause       text NOT NULL,
    restoration text NOT NULL,
    time        timestamptz NOT NULL
);

-- The content of a hold block, made here: what is signed, and the only content of such a block that is received.
-- record is the incident record it was made from (none for hold.placed).
CREATE TABLE prepared (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    alert_no  bigint NOT NULL,
    case_ref  text NOT NULL,
    action    text NOT NULL CHECK (action IN ('hold.placed', 'incident.restored', 'hold.released')),
    action_id text NOT NULL UNIQUE,
    content   bytea NOT NULL UNIQUE,
    record    bigint REFERENCES incident_records (id),
    time      timestamptz NOT NULL,
    FOREIGN KEY (alert_no, case_ref) REFERENCES holds (alert_no, case_ref)
);

CREATE TABLE prepared_signatures (
    prepared  bigint NOT NULL REFERENCES prepared (id),
    position  int NOT NULL CHECK (position IN (1, 2)),
    signature text NOT NULL,            -- as the envelope carries it, JSON
    time      timestamptz NOT NULL,
    PRIMARY KEY (prepared, position)
);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['holds', 'releases', 'held_blocks', 'incident_records', 'prepared', 'prepared_signatures'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO cms_auditor', t);
    END LOOP;
END $$;
