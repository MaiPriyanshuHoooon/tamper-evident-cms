-- Working copy: sessions (SDS §2.7, FR-AUTH-03).
-- Only the SHA-256 of the session token is stored, never the token. No defaults (SDS §2.1).
-- cms_app may delete here: a session ends when the user signs out (SDS §2.7).

CREATE TABLE sessions (
    id_hash   bytea       PRIMARY KEY CHECK (octet_length(id_hash) = 32),
    user_id   text        NOT NULL REFERENCES users (user_id),
    created   timestamptz NOT NULL,
    last_seen timestamptz NOT NULL,
    ip        text        NOT NULL,
    csrf      text        NOT NULL
);

REVOKE ALL ON sessions FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON sessions TO cms_app;
