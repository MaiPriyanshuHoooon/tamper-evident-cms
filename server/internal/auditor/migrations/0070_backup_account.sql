-- The account that makes the backup of the Auditor's database reads every table and numbering, and changes nothing
-- (FR-ADM-05). The role is made by auditor.Bootstrap. A migration runs as cms_owner, so the default rights below
-- reach the tables that later migrations add.

GRANT USAGE ON SCHEMA expected, rebuilt TO cms_auditor_backup;
GRANT SELECT ON ALL TABLES IN SCHEMA public, expected, rebuilt TO cms_auditor_backup;
GRANT SELECT ON ALL SEQUENCES IN SCHEMA public, expected, rebuilt TO cms_auditor_backup;
ALTER DEFAULT PRIVILEGES GRANT SELECT ON TABLES TO cms_auditor_backup;
ALTER DEFAULT PRIVILEGES GRANT SELECT ON SEQUENCES TO cms_auditor_backup;
