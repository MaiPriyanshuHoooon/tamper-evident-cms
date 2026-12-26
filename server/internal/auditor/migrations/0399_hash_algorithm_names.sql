-- Every stored hash has the name of its algorithm beside it (NFR-INT-01): the file at which a run of the file
-- check was cut off, and the hash of a page session's token. The default is a constant, so that the rows of
-- before have it too: the add-only table is not updated, and no program needs to name it.

ALTER TABLE file_runs ADD COLUMN alg text NOT NULL DEFAULT 'SHA-256' CHECK (alg = 'SHA-256');
ALTER TABLE page_sessions ADD COLUMN alg text NOT NULL DEFAULT 'SHA-256' CHECK (alg = 'SHA-256');
