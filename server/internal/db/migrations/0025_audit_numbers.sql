-- A number for every audit event, without gaps (FR-LOG-01). The Auditor server raises an alert for a number
-- that never arrives, so an event taken out of the queue is noticed.
--
-- The identity column cannot do this: a rolled back transaction uses up its value. The number comes from one
-- row that is locked until the transaction of the event ends, so events are also seen in the order of their
-- numbers. The trigger sets the number as the owner of the tables: cms_app can neither choose it nor change the
-- counter.

CREATE TABLE audit_numbering (
    one  boolean PRIMARY KEY DEFAULT true CHECK (one),
    last bigint  NOT NULL
);
REVOKE ALL ON audit_numbering FROM PUBLIC;
GRANT SELECT ON audit_numbering TO cms_auditor_ro, cms_backup;

ALTER TABLE audit_queue ADD COLUMN no bigint;
UPDATE audit_queue q SET no = n.no FROM (SELECT id, row_number() OVER (ORDER BY id) AS no FROM audit_queue) n WHERE n.id = q.id;
INSERT INTO audit_numbering (last) SELECT count(*) FROM audit_queue;
ALTER TABLE audit_queue ALTER COLUMN no SET NOT NULL, ADD UNIQUE (no);

CREATE FUNCTION number_audit_event() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    UPDATE public.audit_numbering SET last = last + 1 RETURNING last INTO NEW.no;
    RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION number_audit_event() FROM PUBLIC;
CREATE TRIGGER audit_queue_number BEFORE INSERT ON audit_queue FOR EACH ROW EXECUTE FUNCTION number_audit_event();
