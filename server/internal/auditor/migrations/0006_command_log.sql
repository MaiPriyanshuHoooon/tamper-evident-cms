-- The command log of the main database (SDS §2.5, §6; FR-ALR-02).

-- Every log record that has an account, without error message, detail or context,
-- and with the values taken out of the command. Add-only.
CREATE TABLE db_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received_at timestamptz NOT NULL,        -- the Auditor's clock
    time        timestamptz NOT NULL,        -- as written in the log
    account     text NOT NULL,
    address     text NOT NULL,
    session     text NOT NULL,
    line        bigint NOT NULL,             -- number of the record in its session
    program     text NOT NULL,
    result      text NOT NULL,               -- SQLSTATE
    command     text NOT NULL,
    notice      boolean NOT NULL,            -- a Super Admin's ordinary use
    UNIQUE (session, line, time)             -- a record sent again is stored once
);
CREATE INDEX db_log_notices ON db_log (time, id) WHERE notice;

REVOKE ALL ON db_log FROM PUBLIC;
CREATE TRIGGER db_log_add_only BEFORE UPDATE OR DELETE ON db_log FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER db_log_no_truncate BEFORE TRUNCATE ON db_log FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON db_log TO cms_auditor;

ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log'));
ALTER TABLE alerts ADD COLUMN reason text NULL;       -- kind log: what is wrong
ALTER TABLE alerts ADD COLUMN session text NULL;      -- kind command: the database session
ALTER TABLE alerts ADD COLUMN from_line bigint NULL;  -- kind command: its first line that is not expected
CREATE UNIQUE INDEX alerts_session ON alerts (session) WHERE kind = 'command';
