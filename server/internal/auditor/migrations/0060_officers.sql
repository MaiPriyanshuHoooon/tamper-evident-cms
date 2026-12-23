-- The address for the officers' signing programs (F6.15, FR-AUD-12, FR-LOG-01).

-- Its calls are recorded in the same audit log. Such an entry has no number of the main server.
ALTER TABLE audit_log ALTER COLUMN main_no DROP NOT NULL;

-- A report that reached an IO and differed from the one released is an alert of its own kind.
ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock', 'file', 'held_block', 'refused', 'restored', 'report_mismatch'));
