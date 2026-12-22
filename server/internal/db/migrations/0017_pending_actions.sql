-- Prepared actions that are not signed yet (SDS §2.4, §3.3): the exact bytes to sign, for one user, for a short
-- time. A row is deleted when its block is saved, and when its user prepares again after it has expired.
-- Not evidence. No defaults (SDS §2.1).

CREATE TABLE pending_actions (
    id         text        PRIMARY KEY,                -- the one-time ID inside the content
    user_id    text        NOT NULL REFERENCES users (user_id),
    content    bytea       NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX pending_actions_user ON pending_actions (user_id);

REVOKE ALL ON pending_actions FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON pending_actions TO cms_app;
GRANT SELECT ON pending_actions TO cms_backup;
