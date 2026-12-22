-- The Auditor's own certificate revocation lists (SDS §3.6 check 4). Add-only.
-- The service account only reads them: it cannot add a list of its own choosing.

CREATE TABLE revocation_lists (
    sha256    bytea PRIMARY KEY CHECK (octet_length(sha256) = 32),
    alg       text NOT NULL CHECK (alg = 'SHA-256'),
    issuer    text NOT NULL,
    issued_on timestamptz NOT NULL,
    body      bytea NOT NULL
);

REVOKE ALL ON revocation_lists FROM PUBLIC;
CREATE TRIGGER revocation_lists_add_only BEFORE UPDATE OR DELETE ON revocation_lists
    FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER revocation_lists_no_truncate BEFORE TRUNCATE ON revocation_lists
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT ON revocation_lists TO cms_auditor;
