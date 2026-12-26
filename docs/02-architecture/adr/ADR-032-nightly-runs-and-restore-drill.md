# ADR-032: Nightly runs are systemd timers; the restore drill checks a copy without the system's accounts
**Status:** Proposed 2026-12-23

## Context
- Backups must run every night and a restore must be tested (NFR-AVL-01). The Auditor server's backups are encrypted too (FR-ADM-05).
- One named person runs the drill (FR-ADM-06). The copy it makes is not used for work.
- The open sign-ins must not be in a backup.

## Decision
- **Timers:** the runs are systemd units shipped with the release. No scheduler of our own. The site's folders come in drop-ins.
- **One code for both servers:** package `backup` makes backups and does the drill. Each program gives its account, file prefix and what to leave out.
- **The drill restores with `--no-owner --no-privileges`.** The spare computer then needs one account that owns an empty database, and no `bootstrap`. The alternative was to make all accounts first and restore the rights too; that is more steps and tests nothing that the checks look at.
- **The drill never writes to a database that holds a table.** It reads and accepts the whole backup before it restores anything.
- **The Auditor's sessions:** the table is in the backup without rows (`--exclude-table-data`), so that a restored server has it. Server 1 leaves the whole table `sessions` out, as before, because `cms_backup` may not read it.

## Consequences
- The drill does not test the owners and rights of a restored database. A real restore runs `bootstrap` or `install`, which set them.
- A failed nightly run is seen only on the server (`systemctl --failed`). Nobody is told in the application.
- Comparing with the running Auditor needs the main server's certificate and key on the spare computer. It is optional.
- `cms_auditor_backup` can read every table of the Auditor's database, also the hashed or encrypted sign-in secrets of its pages.

## Added 2026-12-25: old backups are removed by the job (D-79, Q16)
- **Decision:** after a backup that was made, the job removes its own old ones: all of 90 days and one of each month for a year are kept, and never fewer than the 90 newest files. No separate timer, no configuration.
- **Why in the job:** only there is it known that a new good backup exists. A clean-up unit of its own could remove files while no backup is made.
- **A failed removal does not fail the run:** the backup was made. A failed unit would tell the Super Admin that there is no backup, and on a store that writes once it would fail every night. The price: only the job's log tells it.
- **Consequences:** removal does not wait for a restore drill. The audit log does not record it, because the backup accounts can only read.

## Added 2026-12-26: no SQL file is run at a restore
- **Before:** the installation guide had a file `sessions.sql` made and kept with the backups, and run as the PostgreSQL superuser at a restore. Whoever could write to that folder could put any command into it.
- **Decision:** `cms-server bootstrap` makes the table of the open sign-ins, when it is missing, from the migrations built into the program. A test compares it with the table of a new installation.

## Added 2026-12-26: a forged backup must not pass the drill
- **Context:** whoever has the public key and may write to the backup folder can make a file that opens and restores. Its SHA-256 stood only in the journal of the same server.
- **Decision:** the job writes name, size and SHA-256 into its record, and `cms-server` puts them into the audit log as `backup.made`, which the Auditor server holds. The drill takes the expected SHA-256 (`-sha256`) and says in the report when none was given. It also looks at the add-only triggers of the copy and, for the main server, compares the rows with the ledger of the copy by the code of the Auditor's comparison, which is in a package of its own (`internal/rowcheck`) without a key or Auditor code, so that the main server is not built with the Auditor's package (FR-AUD-01).
- **Limits:** the SHA-256 is as good as the server was when the backup was made. A restart of `cms-server` tells the newest backup again. The Auditor server's own backups are not put into an audit log: their SHA-256 is noted by the person for that server.

