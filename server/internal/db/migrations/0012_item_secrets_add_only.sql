-- Item secrets add-only by trigger (N5): like files and case_files, even the table owner
-- cannot change or remove a row. The grants of 0011 already withhold UPDATE and DELETE from cms_app.

CREATE TRIGGER item_secrets_add_only BEFORE UPDATE OR DELETE ON item_secrets FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER item_secrets_no_truncate BEFORE TRUNCATE ON item_secrets FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
