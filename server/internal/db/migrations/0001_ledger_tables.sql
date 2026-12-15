-- Master copy of the ledger (SDS §2.2). Add-only: rights and triggers in a later migration.
-- No default values and no now(): every value comes from the block (SDS §2.1).

CREATE TABLE ledger_blocks (
    n         bigint PRIMARY KEY CHECK (n >= 1),       -- 1, 2, 3… with no gap
    case_ref  text NULL,                               -- NULL for user and certificate blocks
    case_seq  int  NULL CHECK (case_seq >= 1),         -- 1, 2, 3… inside the case
    action_id text NOT NULL UNIQUE,                    -- the one-time ID
    alg       text NOT NULL CHECK (alg = 'SHA-256'),
    code      bytea NOT NULL CHECK (octet_length(code) = 32), -- SHA-256(envelope)
    envelope  bytea NOT NULL,                          -- the whole block, exact bytes
    UNIQUE (case_ref, case_seq),
    CHECK ((case_ref IS NULL) = (case_seq IS NULL))
);

CREATE TABLE receipts (                                -- the Auditor's signed receipt
    n           bigint PRIMARY KEY REFERENCES ledger_blocks (n),
    alg         text NOT NULL CHECK (alg = 'SHA-256'),
    code        bytea NOT NULL CHECK (octet_length(code) = 32),
    received_at timestamptz NOT NULL,
    sig         bytea NOT NULL
);

CREATE TABLE revocation_lists (
    sha256    bytea PRIMARY KEY CHECK (octet_length(sha256) = 32),
    alg       text NOT NULL CHECK (alg = 'SHA-256'),
    issuer    text NOT NULL,
    issued_on timestamptz NOT NULL,
    body      bytea NOT NULL
);
