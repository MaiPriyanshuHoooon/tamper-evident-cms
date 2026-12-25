-- A hold placed because records are missing at the end of the main ledger ends by itself once they are back and a
-- full check matches; the two signatures follow (FR-ALR-04, D-74, ADR-045). All add-only.

-- What the Auditor saw of such a hold. It is placed with spoiled false: every difference found with it was a record
-- missing at the end, and blocks is the newest number that has to come back. A row with spoiled true means that
-- another difference was found while it stood: it then needs the two signatures.
CREATE TABLE hold_losses (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    alert_no bigint NOT NULL,
    case_ref text NOT NULL,
    blocks   bigint NOT NULL,
    spoiled  boolean NOT NULL,
    time     timestamptz NOT NULL,
    FOREIGN KEY (alert_no, case_ref) REFERENCES holds (alert_no, case_ref)
);

-- A hold that ended by itself, when its hold.ended block was received. It is released only by the two signatures.
CREATE TABLE hold_ends (
    alert_no bigint NOT NULL,
    case_ref text NOT NULL,
    block    bigint NOT NULL REFERENCES blocks (n),
    time     timestamptz NOT NULL,
    PRIMARY KEY (alert_no, case_ref),
    FOREIGN KEY (alert_no, case_ref) REFERENCES holds (alert_no, case_ref)
);

-- A full check that matched while such a hold stood, and the newest block up to which the main database held every
-- receipt that this server gave, exactly as given.
CREATE TABLE whole_checks (
    check_id bigint PRIMARY KEY REFERENCES checks (id),
    blocks   bigint NOT NULL
);

ALTER TABLE prepared DROP CONSTRAINT prepared_action_check;
ALTER TABLE prepared ADD CONSTRAINT prepared_action_check CHECK (action IN
    ('hold.placed', 'hold.ended', 'incident.restored', 'hold.released', 'maintenance.opened', 'maintenance.closed',
     'clock.compared'));

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['hold_losses', 'hold_ends', 'whole_checks'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO cms_auditor', t);
    END LOOP;
END $$;
