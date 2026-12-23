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

## Security audit (security-auditor, Opus 5.6): BLOCKED (read at b534a9f)
No way was found for an admin role to read or change a case, or to change the ledger's history unnoticed. Every change to a backup file made without the public key was refused. All three blocking findings are in the audit log. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| A1 | **Blocking** | `api/api.go` (`signedIn`), `api/audit.go` | A caller who closes the connection early is recorded without a name, and such entries are outside the limit of D-59. | Run: 94 of 100 refused requests of a Super Admin had no name. | open |
| A2 | **Blocking** | `cms-server/config.go`, `api/audit.go` | The number of database connections has no limit. During a flood an entry can be lost while the request is still answered. | Run: 117 refusals answered, 110 entries. | open |
| A3 | **Blocking** | `api/signin.go`, `api/setup.go`, `auditor/watch.go` | Attempts after the sign-in limit each write an entry for ever. The log can grow until a full check never ends within its 30 minutes, and nobody is told. | Rates run; the 30 minutes are an estimate (about 180 million entries). | open |
| B1 | Should fix | Installation guide §13, `backup/drill.go` | A forged backup file can run programs when it is restored. The file does not show who made it. | Run | open |
| B2 | Should fix | `auditor/auditlog.go`, `fullcheck.go`, `backup/drill.go` | The Auditor's audit log can be emptied through a false backup, and the full check then finds nothing. | Run | open |
| B3 | Should fix | `auditor/officers.go` | The use of a withdrawn DSC can be hidden behind the limit for strangers. | Run | open |
| B4 | Should fix | `auditor/judge.go` | Reading by hand with the backup account raises no alert when the program gives another name. The text of the command is kept. | Run | open |
| B5 | Should fix | `auditlog/limit.go`, `auditor/auditlog.go` | Reaching the limit raises no alert. | Read | open |
| C1 | Minor | `backup/job.go` | A private backup key that everybody can read is accepted. | Run | open |
| C2 | Minor | `db/bootstrap.go` | An admin's database account with extra rights passes. | Run | open |
| C3 | Minor | `cms-server/filecopy.go` | Putting files back asks for a database password that it does not need. | Read | open |
| C4 | Minor | ADR-022 | It does not say that the application account can queue a false entry. | Run | open |
| C5 | Minor | `api/audit.go` | The `limit:` comment names signed actions only; drafts and uploads can lose an entry too. | Read | open |

**Not checked:** systemd units on a real system, two real computers, real write-once storage, the emergency restore. A2 and the rates of A3 were tried inside one process, not over a network.

## Tests
All Go packages passed after the fixes (2026-12-23). No web file changed.

## User module review
Open.
