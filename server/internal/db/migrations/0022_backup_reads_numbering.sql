-- The nightly backup (installation guide §13): pg_dump also reads the numbering
-- of each identity column, and stops with "permission denied" without this.
-- A refused command of the backup account is a live alert (FR-ALR-02).
--
-- A later migration that adds an identity column grants its numbering too.
-- The table sessions gets no right: no account but cms_app reads it. The backup
-- command leaves it out.
GRANT SELECT ON ALL SEQUENCES IN SCHEMA public TO cms_backup;
