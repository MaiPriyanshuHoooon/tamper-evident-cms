-- Working copy: evidence items of a case (SDS §2.3, FR-ITEM-01, FR-ITEM-02, FR-ITEM-04 to FR-ITEM-06).
-- Rows are written only from case blocks by `project`; nothing here is not in a
-- block. No defaults (SDS §2.1). Updated in place: the working copy is rebuilt from blocks.
-- There is no column for a lock PIN, password or pattern; only whether one is held (FR-ITEM-05).

CREATE TABLE items (
    case_ref           text        NOT NULL REFERENCES cases (case_ref) DEFERRABLE INITIALLY DEFERRED,
    mark               text        NOT NULL,
    type               text        NOT NULL CHECK (type IN ('mobile', 'computer', 'storage_media', 'cctv', 'drone',
                                                            'sim', 'digital_files', 'online_account')),
    make               text,
    model              text,
    colour             text,
    serial_no          text,
    imei               text,
    uin                text,
    uid                text,
    mac                text,
    cloud_id           text,
    type_fields        jsonb       NOT NULL,
    seal_no            text        NOT NULL,
    seized_on          timestamptz NOT NULL,
    seized_place       text        NOT NULL,
    seized_by          text        NOT NULL,
    condition_seized   jsonb       NOT NULL,
    condition_arrived  jsonb,
    condition_resealed jsonb,
    lock_held          boolean     NOT NULL,
    status             text        NOT NULL,
    analyst            text,
    new_seal_no        text,
    kept_reason        text,
    last_block         bigint      NOT NULL REFERENCES ledger_blocks (n) DEFERRABLE INITIALLY DEFERRED,
    PRIMARY KEY (case_ref, mark)
);

-- a mark is unique within a case whatever its letter case
CREATE UNIQUE INDEX items_mark_ci ON items (case_ref, lower(mark));

REVOKE ALL ON items FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON items TO cms_app;
GRANT SELECT ON items TO cms_auditor_ro, cms_backup;
