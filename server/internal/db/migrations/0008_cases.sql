-- Working copy: cases (SDS §2.3, FR-CASE-01, FR-CASE-04, FR-CASE-05, FR-WF-03).
-- Rows are written only from case blocks by `project`; nothing here is not in a
-- block. No defaults (SDS §2.1). Updated in place: the working copy is rebuilt from blocks.

CREATE TABLE cases (
    case_ref                  text    PRIMARY KEY,
    registered_on             date    NOT NULL,
    unit                      text    NOT NULL,
    io                        text    NOT NULL,
    offence                   text    NOT NULL,
    exam_required             text    NOT NULL,
    fir_no                    text,
    fir_date                  date,
    gd_no                     text,
    gd_date                   date,
    order_no                  text,
    order_date                date,
    police_station            text    NOT NULL,
    sections                  text[]  NOT NULL,
    court                     text    NOT NULL,
    pending_before_2024_07_01 boolean NOT NULL,
    due_date                  date,
    due_reason                text,
    priority_requested        text    NOT NULL CHECK (priority_requested IN ('critical', 'urgent', 'routine')),
    priority_reason           text    NOT NULL,
    priority_approved         text    CHECK (priority_approved IN ('critical', 'urgent', 'routine')),
    status                    text    NOT NULL,
    last_block                bigint  NOT NULL REFERENCES ledger_blocks (n) DEFERRABLE INITIALLY DEFERRED,
    -- each legal number comes with its date, or neither
    CONSTRAINT cases_fir_pair   CHECK ((fir_no IS NULL) = (fir_date IS NULL)),
    CONSTRAINT cases_gd_pair    CHECK ((gd_no IS NULL) = (gd_date IS NULL)),
    CONSTRAINT cases_order_pair CHECK ((order_no IS NULL) = (order_date IS NULL)),
    -- at least one of FIR, GD or order (FR-CASE-04)
    CONSTRAINT cases_one_legal_number CHECK (fir_no IS NOT NULL OR gd_no IS NOT NULL OR order_no IS NOT NULL),
    -- a due date comes with its reason, or neither (FR-CASE-05)
    CONSTRAINT cases_due_pair CHECK ((due_date IS NULL) = (due_reason IS NULL))
);

REVOKE ALL ON cases FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON cases TO cms_app;
GRANT SELECT ON cases TO cms_auditor_ro, cms_backup;
