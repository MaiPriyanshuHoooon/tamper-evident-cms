-- Add-only, twice (SDS §2.7, FR-LED-03): nobody is granted UPDATE, DELETE or
-- TRUNCATE on the master copy, and a trigger refuses them even for the owner.

CREATE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'table % is add-only: % refused', TG_TABLE_NAME, TG_OP
        USING ERRCODE = 'insufficient_privilege';
END $$;
REVOKE ALL ON FUNCTION refuse_change() FROM PUBLIC;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['ledger_blocks', 'receipts', 'revocation_lists', 'schema_migrations'] LOOP
        EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION refuse_change()', t || '_add_only', t);
        EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION refuse_change()', t || '_no_truncate', t);
        EXECUTE format('GRANT SELECT ON %I TO cms_auditor_ro, cms_backup', t);
    END LOOP;
END $$;

GRANT SELECT, INSERT ON ledger_blocks, receipts, revocation_lists TO cms_app;
GRANT SELECT ON schema_migrations TO cms_app;
