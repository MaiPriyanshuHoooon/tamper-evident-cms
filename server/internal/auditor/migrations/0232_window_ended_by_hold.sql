-- A window whose planned start comes while a hold stands ends there, for that reason (ADR-041).
ALTER TABLE window_ends DROP CONSTRAINT window_ends_ended_by_check;
ALTER TABLE window_ends ADD CONSTRAINT window_ends_ended_by_check
    CHECK (ended_by IN ('signature', 'time', 'clock', 'hold'));
