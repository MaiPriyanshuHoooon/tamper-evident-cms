-- A sign-in keeps the fingerprint and the end date of the DSC it was made with, for the reminder that a DSC ends
-- soon (D-82, ADR-054). No certificate is stored. cms_app may add them and, as the table is add-only, change nothing.
-- A sign-in of before has none. The index of the ledger's signers (0390), which the reminder read before, goes.

DROP INDEX ledger_blocks_signer;

ALTER TABLE sign_ins
    ADD COLUMN cert_sha256    bytea       CHECK (octet_length(cert_sha256) = 32),
    ADD COLUMN cert_not_after timestamptz;
GRANT INSERT (cert_sha256, cert_not_after) ON sign_ins TO cms_app;

-- The newest sign-in of one user with one certificate.
CREATE INDEX sign_ins_of_user ON sign_ins (user_id, cert_sha256, no);
