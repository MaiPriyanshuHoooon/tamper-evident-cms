-- The account that makes the backup must not read the sign-ins on the Auditor's pages (D-58). pg_dump locks every
-- table whose definition it dumps, and the lock needs the right to read, so the right of 0070 stays and the rows are
-- hidden instead: with row security on, an account that no policy names reads none. The server's own account keeps
-- them all. The owner is not held by row security.

ALTER TABLE public.page_sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY page_sessions_of_the_server ON public.page_sessions TO cms_auditor USING (true) WITH CHECK (true);
