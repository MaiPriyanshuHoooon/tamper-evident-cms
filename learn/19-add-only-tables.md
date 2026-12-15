# 19 Add-only tables and database accounts

**Analogy:** a bound register with numbered pages, kept in a locked cabinet. Clerks may read it and write new lines at the end. Nobody holds the key to remove pages. The one spare key is split between two officers, and opening the cabinet with it is itself recorded.

**Technical:**
- **Add-only, twice.** No database account is given the right to `UPDATE`, `DELETE` or `TRUNCATE` the ledger tables. As a second wall, a trigger on each table refuses those commands even for the table's owner and the database superuser.
- **The table owner cannot sign in.** In PostgreSQL the owner of a table can change its rights and switch off its triggers. So the owner is an account marked `NOLOGIN` (`cms_owner`): no person or program signs in as it.
- **Each program has its own account** with only the rights it needs: the server (`cms_app`) may read and add; the Auditor (`cms_auditor_ro`) and the backup job (`cms_backup`) may only read. Rights given to "everyone" (`PUBLIC`) are taken away.
- **The emergency account** (`cms_emergency`) may act as the owner, but only by asking for it explicitly (`SET ROLE cms_owner`). Its password is in two sealed halves, and using it raises a live alert.
- **Administrators' accounts** may not even connect to the system's database. They read health figures only.

**In our system:**
- Accounts are created by `db.Bootstrap` (`server/internal/db/bootstrap.go`) at installation. Rights and triggers: `server/internal/db/migrations/0002_add_only_rights.sql`.
- FR-LED-03 and SDS §2.7. The tests try every change as every account and expect each one to be refused.
- **Limit:** a person with the operating system's administrator rights on the database server can still change the data files directly. That is why the Auditor server keeps its own copy and checks it every hour (L 05, L 17).
