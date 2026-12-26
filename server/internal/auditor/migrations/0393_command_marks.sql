-- What a maintenance window says of each command (FR-AUD-10): whether it is a migration of this release, byte for
-- byte; the tables and accounts it names; and whether it holds a DO block, which cannot be read. Worked out when the
-- line arrives, from the whole command, of which only the shape is kept.
ALTER TABLE db_log ADD COLUMN migration boolean NOT NULL DEFAULT false,
    ADD COLUMN touches text NOT NULL DEFAULT '',
    ADD COLUMN unreadable boolean NOT NULL DEFAULT false;
