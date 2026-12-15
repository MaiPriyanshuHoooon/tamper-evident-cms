-- Working copy: users (SDS §2.3, FR-AUTH-02).
-- Rows are written only from user blocks by `project` (F1.6, F2.8); nothing here
-- is not in a block. No defaults (SDS §2.1).

CREATE TABLE users (
    user_id     text    PRIMARY KEY,
    name        text    NOT NULL,
    role        text    NOT NULL CHECK (role IN ('io', 'lab_manager', 'team_lead', 'analyst', 'auditor', 'super_admin')),
    cert_sha256 bytea   NOT NULL CHECK (octet_length(cert_sha256) = 32),
    cert_alg    text    NOT NULL CHECK (cert_alg = 'SHA-256'),
    active      boolean NOT NULL,
    last_block  bigint  NOT NULL REFERENCES ledger_blocks (n)
);

REVOKE ALL ON users FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON users TO cms_app;
GRANT SELECT ON users TO cms_auditor_ro, cms_backup;
