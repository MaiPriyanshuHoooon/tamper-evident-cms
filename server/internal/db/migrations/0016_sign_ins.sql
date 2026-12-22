-- The permanent record of every sign-in (SDS §2.4, FR-AUTH-04). A session action
-- carries its number in the block (ADR-014), so a row is never changed or removed
-- and a number is never used again. Add-only twice, like the master copy.
-- No defaults (SDS §2.1).

CREATE TABLE sign_ins (
    no      bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id text        NOT NULL REFERENCES users (user_id),
    at      timestamptz NOT NULL,
    ip      text        NOT NULL
);

REVOKE ALL ON sign_ins FROM PUBLIC;
CREATE TRIGGER sign_ins_add_only BEFORE UPDATE OR DELETE ON sign_ins FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER sign_ins_no_truncate BEFORE TRUNCATE ON sign_ins FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON sign_ins TO cms_app;
GRANT SELECT ON sign_ins TO cms_auditor_ro, cms_backup;

-- A session made before this has no record, so it ends: the officer signs in again.
DELETE FROM sessions;
ALTER TABLE sessions ADD COLUMN sign_in bigint NOT NULL UNIQUE REFERENCES sign_ins (no);
