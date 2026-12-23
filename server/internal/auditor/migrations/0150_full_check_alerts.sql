-- A new kind of alert: no full check has finished for three hours (M7 security audit, A3).
ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock', 'file', 'held_block', 'refused', 'restored', 'report_mismatch', 'receipt_overdue', 'files_overdue',
    'no_full_check'));
