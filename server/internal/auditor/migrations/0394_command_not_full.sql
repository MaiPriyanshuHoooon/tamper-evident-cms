-- A command whose record does not show all that it does (E.3 E1): cut, longer than is kept, not read with
-- certainty, or making code that runs later.
ALTER TABLE db_log ADD COLUMN not_full boolean NOT NULL DEFAULT false;
