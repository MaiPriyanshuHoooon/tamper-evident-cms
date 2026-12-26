-- The change of the Auditor server's signing key (F6.21, ADR-049): its text is prepared and signed like those of a
-- hold and of a maintenance window.
ALTER TABLE prepared DROP CONSTRAINT prepared_action_check;
ALTER TABLE prepared ADD CONSTRAINT prepared_action_check CHECK (action IN
    ('hold.placed', 'hold.ended', 'incident.restored', 'hold.released', 'maintenance.opened', 'maintenance.closed',
     'clock.compared', 'auditor.key_changed'));
