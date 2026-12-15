-- Working copy: sign-in secrets and the audit queue (SDS §2.5, FR-AUTH-04, FR-LOG-01).
-- user_secrets holds an Argon2id hash and the TOTP secret encrypted with AES-256-GCM
-- (nonce || ciphertext || tag). Never deleted. No defaults (SDS §2.1).
-- audit_queue holds canonical JSON audit events until they are written to the ledger.
-- cms_app deletes a row once its event is in a block. Nothing updates a queued event.

CREATE TABLE user_secrets (
    user_id        text   PRIMARY KEY REFERENCES users (user_id),
    password_hash  text   NOT NULL,
    totp_enc       bytea  NOT NULL,
    totp_last_step bigint NOT NULL
);

REVOKE ALL ON user_secrets FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON user_secrets TO cms_app;
GRANT SELECT ON user_secrets TO cms_backup;

CREATE TABLE audit_queue (
    id    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event bytea  NOT NULL
);

REVOKE ALL ON audit_queue FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON audit_queue TO cms_app;
GRANT SELECT ON audit_queue TO cms_auditor_ro, cms_backup;
