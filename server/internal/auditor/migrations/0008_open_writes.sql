-- What the command log has shown of transactions that are still open (SDS §2.5, §6; FR-ALR-02): a change of
-- case or user data is expected only with a ledger record in the same transaction, and the records of one
-- transaction may arrive in several requests. A restart of the Auditor must not forget it.
--
-- A working place, not a record: rows are rewritten and removed. The records themselves are in db_log.
CREATE TABLE open_writes (
    session    text PRIMARY KEY,   -- the database session of the main server
    state      text NOT NULL,      -- JSON (internal/auditor/writes.go)
    write_time timestamptz NULL    -- the Auditor's clock at a change that still has no ledger record
);

REVOKE ALL ON open_writes FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON open_writes TO cms_auditor;
