-- Whether the Auditor worked out the marks of a command when it received it (E.3 C3). No default: the lines that
-- were kept before have no value, and are shown as not recorded.
ALTER TABLE db_log ADD COLUMN judged boolean;
