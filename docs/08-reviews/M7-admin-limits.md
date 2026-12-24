# M7 Admin limits: review record
Date: 2026-12-23 · Commits: `git log --grep='auditlog\|backup\|(storage)\|(db)'` up to ab1574f · SRS IDs: FR-LOG-01, FR-ADM-01 to FR-ADM-06, NFR-AVL-02, and NFR-AVL-01 (F9.2), which was built with it
Scope: F7.1 to F7.7 and F9.2, read at commit ab1574f. Decisions D-55, D-58, D-59.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED, then fixed
| # | Severity | Where | Finding | Fixed in |
|---|---|---|---|---|
| B1 | **Blocking** | `auditor/auditlog.go`, `checkAuditLog` | A full check wrote a head of the audit log from what it read at its start. Entries that arrived meanwhile then looked changed: a false alert, and a hold on the whole ledger that nobody could release. | `fix(auditor): a full check writes no head of the audit log…` |
| S1 | Should fix | `auditor/filecheck.go`, `keepFileResult` | Keeping one file's result read every earlier result. | `fix(auditor): keeping a file's result uses the index…` |
| S2 | Should fix | `auditor/filecheck.go` | A faulty file of the first store was not read again every night, so a file put back was confirmed late. | `fix(auditor): a faulty file of the storage is read again every night too…` |
| S3 | Should fix | `api/audit.go` | Anyone on the network could fill the audit log with requests without a session. | `fix(api): limit the audit entries of requests without a session…`, `fix(auditor): limit the audit entries of calls without a good certificate…` (D-59) |
| S4 | Should fix | Installation guide | Finished features were still marked as not available. | `docs(install): remove the not-available marks…` |
| M1 | Minor | `auditlog/auditlog.go` | A long list of cases was cut in the middle of a case number. | `fix(auditlog): a long list of cases is cut…` |
| M2 | Minor | `backup/drill.go` | A restore drill of an empty ledger passed. | `fix(backup): a restore drill of a ledger without a record fails…` |
| M3 | Minor | `storage/pace.go` | A background read made up lost time at full speed. | `fix(storage): a background read that fell behind…` |
| M4, M5 | Minor | `api/audit.go`, `feed/events.go` | Two limits had no `limit:` comment. | `docs(audit): name the limits…` |

### Found while fixing, same pattern as B1
- A full check that read the main server before a change was made could be stored as the newest good check. A release of a hold was then possible while the difference was still there. Fixed in `fix(auditor): a full check overtaken by a finding is not written down as made…`.
- One silence of the comparisons could hide the next. Fixed in `fix(auditor): the alert of a missing comparison names the comparison…`.

Each fix has a test that failed before. No existing test was changed.

### Left open
- After the limit of sign-in attempts, each further attempt still writes an entry, without a bound. Account set-up refusals too. Given to the security audit.
- A wrong head stored by the old code would stay. No real installation has run it.

## Security audit (security-auditor, Opus 5.6): BLOCKED (read at b534a9f); all findings fixed but one part of B1, PASS after the fixes (2026-12-24)
No way was found for an admin role to read or change a case, or to change the ledger's history unnoticed. Every change to a backup file made without the public key was refused. All three blocking findings are in the audit log. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| A1 | **Blocking** | `api/api.go` (`signedIn`), `api/audit.go` | A caller who closes the connection early is recorded without a name, and such entries are outside the limit of D-59. | Run: 94 of 100 refused requests of a Super Admin had no name. | `fix(audit): a caller who hangs up keeps the name in the audit log, and requests of nobody…` |
| A2 | **Blocking** | `cms-server/config.go`, `api/audit.go` | The number of database connections has no limit. During a flood an entry can be lost while the request is still answered. | Run: 117 refusals answered, 110 entries. | `fix(db): the servers and each Super Admin hold a limited number of connections, no save…` |
| A3 | **Blocking** | `api/signin.go`, `api/setup.go`, `auditor/watch.go` | Attempts after the sign-in limit each write an entry for ever. The log can grow until a full check never ends within its 30 minutes, and nobody is told. | Rates run; the 30 minutes are an estimate (about 180 million entries). | `fix(audit): attempts refused before anything is checked are limited in the audit log, and…` |
| B1 | Should fix | Installation guide §13, `backup/drill.go` | A forged backup file can run programs when it is restored. The file does not show who made it. | Run | `fix(backup): a backup job says the SHA-256 of its file, and the drill refuses an account…` |
| B2 | Should fix | `auditor/auditlog.go`, `fullcheck.go`, `backup/drill.go` | The Auditor's audit log can be emptied through a false backup, and the full check then finds nothing. | Run | `fix(auditor): the signed checkpoint states the audit log, so a log emptied with its heads…` |
| B3 | Should fix | `auditor/officers.go` | The use of a withdrawn DSC can be hidden behind the limit for strangers. | Run | `fix(auditor): a registered certificate that is refused is limited by user, so strangers…` |
| B4 | Should fix | `auditor/judge.go` | Reading by hand with the backup account raises no alert when the program gives another name. The text of the command is kept. | Run | `fix(auditor): a command of the backup account that reads a table in another form than…` |
| B5 | Should fix | `auditlog/limit.go`, `auditor/auditlog.go` | Reaching the limit raises no alert. | Read | `fix(auditor): a limit of the audit log that is reached raises one alert for a flood` |
| C1 | Minor | `backup/job.go` | A private backup key that everybody can read is accepted. | Run | `fix(backup): a private backup key that others can use is refused` |
| C2 | Minor | `db/bootstrap.go` | An admin's database account with extra rights passes. | Run | `fix(db): bootstrap refuses a Super Admin database account with a role attribute or a right…` |
| C3 | Minor | `cms-server/filecopy.go` | Putting files back asks for a database password that it does not need. | Read | `fix(storage): putting a lost file back asks for no database password` |
| C4 | Minor | ADR-022 | It does not say that the application account can queue a false entry. | Run | `docs(audit): ADR-022 says that the application account can queue a false entry` |
| C5 | Minor | `api/audit.go` | The `limit:` comment names signed actions only; drafts and uploads can lose an entry too. | Read | `docs(audit): the limit of the audit log comment names every change, not signed actions only` |

**Not checked:** systemd units on a real system, two real computers, real write-once storage, the emergency restore. A2 and the rates of A3 were tried inside one process, not over a network.

### After the fixes
The orchestrator read the changed code, and all tests passed. No existing test was changed. The auditor did not run a second time.
- **A2, more of the same found and fixed:** four other places waited for a second database connection while they held one, so a full pool could stop them for ever. Limits: 40 connections for each server, 10 for the Auditor to the main database, 5 for each Super Admin's account.
- **B1, open part:** the restore drill refuses an account that was given the right to run programs, but not a superuser, because the tests of the drill sign in as one. The guide says to use an account of its own. A changed backup is also seen by its SHA-256, which each backup prints.
- **B4, limits:** a `COPY <table> TO STDOUT` typed by hand and `pg_dump` started by hand on Server 1 look like the nightly backup and raise no alert. The commands are still kept.
- **A3, limit:** the alert for a missing full check needs the Auditor's program to run for three hours without a stop.
- **Found when this work met M11:** the nightly file copy reads the new list of erased files, which would have raised an alert every night. Fixed with a test.

## Tests
All Go packages passed after the fixes (2026-12-23). No web file changed.

## User module review
Open.
