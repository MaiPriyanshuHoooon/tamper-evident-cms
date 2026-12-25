-- A session of the Auditor's pages remembers the last change of its user, and ends with the next one (M2 audit S3).
-- 0 matches no record, so sessions open now end.
ALTER TABLE page_sessions ADD COLUMN user_block bigint NOT NULL DEFAULT 0;
ALTER TABLE page_sessions ALTER COLUMN user_block DROP DEFAULT;
