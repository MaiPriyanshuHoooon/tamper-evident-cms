-- The alert for a case that the main server found wrong on opening or before a release (FR-AUD-05, SDS §5.1).
ALTER TABLE alerts DROP CONSTRAINT alerts_kind_check;
ALTER TABLE alerts ADD CONSTRAINT alerts_kind_check CHECK (kind IN ('mismatch', 'no_comparison', 'command', 'log', 'case_check'));
