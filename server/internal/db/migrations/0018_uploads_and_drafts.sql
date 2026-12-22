-- Who uploaded which file, and case drafts (SDS §2.4, D-35). No defaults (SDS §2.1).

-- A file belongs to those who uploaded it until a block of a case names it (FR-AUTH-03). The files table is
-- add-only and holds one row for each content, so the uploaders are kept beside it. Add-only too.
CREATE TABLE file_uploads (
    sha256      bytea       NOT NULL REFERENCES files (sha256),
    user_id     text        NOT NULL REFERENCES users (user_id),
    uploaded_at timestamptz NOT NULL,
    PRIMARY KEY (sha256, user_id)
);

REVOKE ALL ON file_uploads FROM PUBLIC;
CREATE TRIGGER file_uploads_add_only BEFORE UPDATE OR DELETE ON file_uploads FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER file_uploads_no_truncate BEFORE TRUNCATE ON file_uploads FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
GRANT SELECT, INSERT ON file_uploads TO cms_app;
GRANT SELECT ON file_uploads TO cms_backup;

-- A registration that is not signed yet. It is not evidence. body is the form as the page sends it; locks holds,
-- by item mark, the device lock secrets, encrypted. Deleted when the case is registered.
CREATE TABLE drafts (
    id         text        PRIMARY KEY,
    io         text        NOT NULL REFERENCES users (user_id),
    case_ref   text        NOT NULL,
    body       bytea       NOT NULL,
    locks      jsonb       NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX drafts_io_case ON drafts (io, case_ref);

REVOKE ALL ON drafts FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON drafts TO cms_app;
GRANT SELECT ON drafts TO cms_backup;

-- The secret of a registration is stored in the transaction of its block, before the block's row is written.
ALTER TABLE item_secrets ALTER CONSTRAINT item_secrets_registration_fkey DEFERRABLE INITIALLY DEFERRED;
