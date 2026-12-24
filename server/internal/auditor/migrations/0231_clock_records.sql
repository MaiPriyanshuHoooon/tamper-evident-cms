-- The monthly comparison of the server clock with Indian Standard Time (FR-AUD-10, ADR-008, ADR-041). Add-only.
-- A record counts once the Auditor has signed its text "clock.compared" (prepared, prepared_signatures).
CREATE TABLE clock_records (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    month         text NOT NULL,                -- "2026-12": the month the comparison counts for
    source        text NOT NULL,                -- where the time was read, in the Auditor's words
    read_at       timestamptz NOT NULL,         -- the time read there
    server_time   timestamptz NOT NULL,         -- the time of the Auditor server at that moment
    difference_ms bigint NOT NULL,              -- server_time minus read_at
    written_by    text NOT NULL,
    time          timestamptz NOT NULL
);

ALTER TABLE prepared ADD COLUMN clock_record bigint REFERENCES clock_records (id);
ALTER TABLE prepared DROP CONSTRAINT prepared_action_check;
ALTER TABLE prepared ADD CONSTRAINT prepared_action_check CHECK (action IN
    ('hold.placed', 'incident.restored', 'hold.released', 'maintenance.opened', 'maintenance.closed', 'clock.compared'));

REVOKE ALL ON clock_records FROM PUBLIC;
CREATE TRIGGER clock_records_add_only BEFORE UPDATE OR DELETE ON clock_records FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER clock_records_no_truncate BEFORE TRUNCATE ON clock_records FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON clock_records TO cms_auditor;
