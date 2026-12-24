-- The maintenance window (FR-AUD-10, FR-ADM-06; SDS 7.5, ADR-041). All add-only.

-- One proposal of a window. It is a window only when both have signed its text "maintenance.opened".
CREATE TABLE windows (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    what          text NOT NULL,
    workers       text NOT NULL,
    versions      text NOT NULL,
    planned_from  timestamptz NOT NULL,
    planned_until timestamptz NOT NULL,
    prepared_by   text NOT NULL,
    time          timestamptz NOT NULL
);

-- The end of the pause of one window. time is where the pause ended; recorded is when this server noticed it,
-- and after_check the last check stored by then: a later full check that matches closes the window.
CREATE TABLE window_ends (
    window_id   bigint PRIMARY KEY REFERENCES windows (id),
    time        timestamptz NOT NULL,
    recorded    timestamptz NOT NULL,
    ended_by    text NOT NULL CHECK (ended_by IN ('signature', 'time', 'clock')),
    after_check bigint NOT NULL
);

-- What would have been an alert and was part of the announced work: the database log stopped.
CREATE TABLE window_entries (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    window_id bigint NOT NULL REFERENCES windows (id),
    time      timestamptz NOT NULL,
    what      text NOT NULL
);

-- The texts of a window are prepared and signed like those of a hold (0021). Such a text is of no alert.
ALTER TABLE prepared ALTER COLUMN alert_no DROP NOT NULL;
ALTER TABLE prepared ADD COLUMN window_id bigint REFERENCES windows (id);
ALTER TABLE prepared DROP CONSTRAINT prepared_action_check;
ALTER TABLE prepared ADD CONSTRAINT prepared_action_check CHECK (action IN
    ('hold.placed', 'incident.restored', 'hold.released', 'maintenance.opened', 'maintenance.closed'));

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['windows', 'window_ends', 'window_entries'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO cms_auditor', t);
    END LOOP;
END $$;
