-- A list of cancelled certificates that is brought in by two persons (FR-SIG-03) waits here, with the
-- certificate of its authority, until the second signature saves the block and stores the list. It leaves with
-- its prepared action. Not evidence. No defaults (SDS §2.1).

CREATE TABLE pending_lists (
    action_id text  PRIMARY KEY REFERENCES pending_actions (id) ON DELETE CASCADE,
    list      bytea NOT NULL, -- DER
    issuer    bytea NOT NULL  -- DER certificates, the signer of the list first
);

REVOKE ALL ON pending_lists FROM PUBLIC;
GRANT SELECT, INSERT ON pending_lists TO cms_app;
GRANT SELECT ON pending_lists TO cms_backup;
