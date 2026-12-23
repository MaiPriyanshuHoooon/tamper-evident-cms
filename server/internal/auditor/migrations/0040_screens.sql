-- The Auditor's own screens (FR-AUD-09, F6.14): the passwords and sessions of the people who sign in on this
-- server, and the entries of its own requests in the audit log. Nothing here is shared with the main server
-- (CLAUDE.md §6).

-- Who may sign in is read from the Auditor's own blocks. Only what the ledger does not hold is kept here. The
-- authenticator secret is sealed with the key file of this server. No default: cms-auditor writes every value.
CREATE TABLE credentials (
    user_id        text PRIMARY KEY,
    password_hash  text NOT NULL,
    totp_enc       bytea NOT NULL,
    totp_last_step bigint NOT NULL
);

CREATE TABLE page_sessions (
    id_hash   bytea PRIMARY KEY CHECK (octet_length(id_hash) = 32), -- SHA-256 of the token in the cookie
    user_id   text NOT NULL,
    created   timestamptz NOT NULL,
    last_seen timestamptz NOT NULL,
    csrf      text NOT NULL
);

REVOKE ALL ON credentials, page_sessions FROM PUBLIC;
-- These two are not records: a password is never replaced, but the used code and the last use of a session are
-- kept up to date, and a session ends.
GRANT SELECT, INSERT, UPDATE ON credentials TO cms_auditor;
GRANT SELECT, INSERT, UPDATE, DELETE ON page_sessions TO cms_auditor;

-- An entry of this server's own requests has no number of the main server.
ALTER TABLE audit_log ALTER COLUMN main_no DROP NOT NULL;
