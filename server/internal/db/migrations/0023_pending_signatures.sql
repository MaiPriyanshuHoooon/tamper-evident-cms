-- Actions with several signers (SDS §3.3). The prepared action names who signs it, in order, with the role each
-- had then. A signature that is not the last one is kept here until the last one saves the block. Rows are only
-- added; they leave with their prepared action, when its block is saved, when it is refused or withdrawn, or when
-- it has expired. Not evidence. No defaults (SDS §2.1).

ALTER TABLE pending_actions ADD COLUMN signers jsonb; -- [{"user_id","role"}]; NULL for one signer

CREATE TABLE pending_signatures (
    action_id text        NOT NULL REFERENCES pending_actions (id) ON DELETE CASCADE,
    position  int         NOT NULL,           -- the place of the signer in signers, from 0
    signature jsonb       NOT NULL,           -- the signature as the block holds it
    signed_at timestamptz NOT NULL,
    PRIMARY KEY (action_id, position)
);

REVOKE ALL ON pending_signatures FROM PUBLIC;
GRANT SELECT, INSERT ON pending_signatures TO cms_app;
GRANT SELECT ON pending_signatures TO cms_backup;
