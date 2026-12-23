# Hiding rows from an account that may read the table

A database can give an account the right to read a table and still show it no rows. PostgreSQL calls this **row-level security**.

- The table is set to use it.
- A **policy** names which account sees which rows.
- An account that no policy names sees no row.
- The owner of the table and a superuser are not held by it.

Why it is used here: the backup program must lock every table it describes, and locking needs the right to read. The table of open sign-ins must not leave the server. Row security lets the backup lock the table and copy none of it.

In the code: `server/internal/auditor/migrations/0071_backup_no_sessions.sql`.
