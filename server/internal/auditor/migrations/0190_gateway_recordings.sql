-- The access gateway's recordings (SDS §2.5, FR-GW-01, ADR-038): the bytes of each file of each session, as they
-- arrived, with their fingerprint. Add-only: the gateway can send more, and change nothing.
CREATE TABLE gateway_parts (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received_at timestamptz NOT NULL,        -- the Auditor's clock
    session     text NOT NULL CHECK (session ~ '^[0-9]{1,13}-[0-9A-Z]{6}$'), -- time it began, and its number
    number      bigint NOT NULL,             -- the gateway's number of the session
    file        text NOT NULL CHECK (file IN ('', 'log', 'log.json', 'timing', 'ttyin', 'ttyout', 'stdin', 'stdout', 'stderr')),
    at          bigint NOT NULL CHECK (at >= 0), -- where the bytes belong in the file
    data        bytea NOT NULL,
    alg         text NOT NULL DEFAULT 'SHA-256',
    sha256      bytea NOT NULL,
    ended       boolean NOT NULL             -- the row that says the recorder closed the session; file is '' then
);
CREATE INDEX gateway_parts_file ON gateway_parts (session, file, at);
-- One row of each session, for the watch on missing and unfinished recordings.
CREATE INDEX gateway_parts_first ON gateway_parts (number) WHERE file = 'log' AND at = 0;
CREATE INDEX gateway_parts_ended ON gateway_parts (session) WHERE ended;

REVOKE ALL ON gateway_parts FROM PUBLIC;
CREATE TRIGGER gateway_parts_add_only BEFORE UPDATE OR DELETE ON gateway_parts FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER gateway_parts_no_truncate BEFORE TRUNCATE ON gateway_parts FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON gateway_parts TO cms_auditor;
