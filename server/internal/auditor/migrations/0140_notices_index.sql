-- The pages of the Auditor list the notices of FR-ALR-02, the newest first, a page at a time.

CREATE INDEX db_log_notice_ids ON db_log (id) WHERE notice;
