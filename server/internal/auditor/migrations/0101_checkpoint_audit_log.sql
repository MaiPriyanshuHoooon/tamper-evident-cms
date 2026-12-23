-- The signed checkpoint states the audit log too: how many entries, and the code of the newest (M7 security audit,
-- B2). Empty in the checkpoints signed before, and in one signed while the log was empty.
ALTER TABLE checkpoints ADD COLUMN audit_entries bigint, ADD COLUMN audit_code bytea;
ALTER TABLE checkpoints ADD CONSTRAINT checkpoints_audit_check CHECK ((audit_entries IS NULL) = (audit_code IS NULL));
