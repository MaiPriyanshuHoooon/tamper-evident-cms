-- A record that waited more than 5 minutes for its receipt (FR-AUD-06) is an alert of its own kind.
ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock', 'file', 'held_block', 'refused', 'restored', 'report_mismatch', 'receipt_overdue'));
