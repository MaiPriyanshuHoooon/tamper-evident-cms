-- Item secrets (FR-ITEM-05): a lock PIN, password or pattern held for an item, stored only as
-- AES-256-GCM ciphertext. The key lives in a file outside the database. Add-only: no UPDATE or
-- DELETE for the app. The Auditor copy holds no secrets, so cms_auditor_ro has no rights here.

CREATE TABLE item_secrets (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    case_ref   text  NOT NULL,
    mark       text  NOT NULL,
    key_id     text  NOT NULL,
    nonce      bytea NOT NULL CHECK (octet_length(nonce) = 12),
    ciphertext bytea NOT NULL,
    UNIQUE (case_ref, mark),
    FOREIGN KEY (case_ref, mark) REFERENCES items (case_ref, mark) DEFERRABLE INITIALLY DEFERRED
);

REVOKE ALL ON item_secrets FROM PUBLIC;
GRANT SELECT, INSERT ON item_secrets TO cms_app;
GRANT SELECT ON item_secrets TO cms_backup;
