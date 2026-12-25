-- A new certificate and a reset of sign-in of one account within 7 days are an alert of its own kind (M2 audit S2).
ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check', 'late',
    'audit_log', 'clock', 'file', 'held_block', 'refused', 'restored', 'report_mismatch', 'receipt_overdue', 'files_overdue',
    'no_full_check', 'auditor_changed', 'certificate_and_reset'));
