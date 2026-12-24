# M6 Auditor and protection: review record
Date: 2026-12-23 · Commits: `git log --grep='auditor\|feed\|dblog'` up to d1a9da6 · SRS IDs: FR-AUD-01 to FR-AUD-13, FR-ALR-01 to FR-ALR-05, FR-DASH-03
Scope: F6.1 to F6.16, read at commit d1a9da6. Decisions D-34, D-40, D-48, D-50, D-54, D-56, D-60, D-62. The audit log, the speed of the file check and overtaken full checks were reviewed with M7.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED
No cheating was found in the tests. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `auditor/screens.go`, `web/src/auditor/screens.tsx` | An incident with two cases looks finished after the first release. The second case stays on hold and its sign button is gone. | Run | `fix(auditor): an incident page shows only the signatures of the hold it is about, so a…` |
| B2 | **Blocking** | `auditor/filecheck.go` | When the storage disk is not mounted, its folder is empty. Every file due for a check counts as missing and its case is held. | Run | `fix(auditor): a store that holds none of the named files and no mark of the store counts as…` |
| B3 | **Blocking** | `auditor/fullcheck.go`, `incident.go` | A DSC withdrawn with an earlier date gives a hold that can never end. For a Lab Manager's DSC it holds the whole ledger. | Run | `fix(auditor): a signature that only a later list of cancelled DSCs makes doubtful is…` |
| B4 | **Blocking** | `workflow/holdblocks.go` | One hold record that fails its check stops all the records after it. A release signed by an Auditor officer who is then deactivated does this. | Run | `fix(holds): one refused hold block does not stop the others, and a release of a…` |
| S1 | Should fix | SDS, D-54, Q15 | A refused record does hold the whole ledger within 30 seconds. Three texts say it does not. | Run | `docs(auditor): a refused record holds the whole ledger once the comparison finds it, with a…` |
| S2 | Should fix | `auditor/commandlog.go` | The notices of FR-ALR-02 are shown nowhere. | Read | `fix(auditor): the notices are listed on the pages and every alert can be opened, a page at…` |
| S3 | Should fix | `feed/receipts.go` | The 5-minute alert of FR-AUD-06 is only an entry in the audit log. | Read | `fix(auditor): a record that waited too long for its receipt is an alert of the Auditor, one…` |
| S4 | Should fix | `auditor/fullcheck.go`, installation guide | The newest checkpoint cannot be copied to removable media, so a restored Auditor cannot be compared with it. | Read | `fix(auditor): the newest checkpoint can be written to removable media and compared after a…` |
| S5 | Should fix | `auditor/receiptcheck.go` | If nobody runs `cms-auditor restored` after a restore, nothing notices it. | Run | `fix(auditor): a receipt of its own for a block it lacks holds the whole ledger…` |
| S6 | Should fix | `auditor/watch.go`, `screens.go`, `alerts_http.go` | Alerts older than the newest 200 cannot be opened. | Run | `fix(auditor): the notices are listed on the pages and every alert can be opened, a page at…` |
| S7 | Should fix | `auditor/auditor.go`, `accounts.go` | Each record received reads all user records again. The time grows with their number. | Run | `fix(auditor): receiving a record does not read every user record again` |
| S8 | Should fix | `auditor/screens.go`, `web/src/auditor/screens.tsx` | "Last check: Match" of the quick check can hide a failed full check. | Read | `fix(auditor): last full check and last comparison shown apart, clock difference shown,…` |
| S9 | Should fix | `web/src/auditor/screens.tsx` | The incident record demands an account and a session also when there was none. | Read | `fix(auditor): an incident record is saved and signed without an account or a session when there was none` |
| M1 | Minor | `web/src/ui.tsx` | The bell says "Alerts: 0" when the number is not known. | Read | `fix(web): the bell does not say 0 alerts when the number is not known` |
| M2 | Minor | `auditor/incident.go`, `applyHoldBlock` | A comparison at the same moment can leave a case released for about 30 seconds. | Read | `fix(auditor): a release waits for a comparison that is finishing` |
| M3 | Minor | `auditor/incident.go`, `Restored` | A hold of one case could stand in the way of the hold of the whole ledger. | Read | `fix(auditor): a restore holds the whole ledger although one case is already held` |
| M4 | Minor | SDS, phase file | Finished parts are called not built; package names are out of date. | Read | `docs(auditor): how the findings of the M6 review are answered` |
| M5 | Minor | Installation guide | The growth of two tables of the Auditor is not named. | Read | `docs(auditor): how the findings of the M6 review are answered` |

Found apart from this review: after a restore of the Auditor from an older backup, the main server did not send the missing records again. Fixed in `fix(feed): a restored Auditor is sent the blocks it lost, each with the receipt it had` (ADR-034). **For the security audit:** a record that comes with its own old receipt is not judged a second time; a release prepared before the missing records have arrived names a smaller count; entries of the audit log that were sent after the backup stay lost.

### Notes judged
- Accepted as documented limits: crafted names of prepared statements, `user_secrets` not watched, the speed of the file check, the clock difference as the main server reports it.
- Still open: a written procedure for work after a refused record; the maintenance window (FR-AUD-10); the monthly comparison with IST (Q14); single receipts in the signing program (F2.5); one unexplained failure of a `dblog` test.

### Not checked
- No browser, no real DSC token, no real read-only storage, no run with 100,000 records.

### Notes of the fixes
- Time to receive 900 comments of one case: from 187 seconds to 4 seconds.
- **For the security audit:** whoever takes away every evidence file and the mark file of the store causes an alert but no hold; a store that already held files before this version has no mark. While an alert about a later list stands, every check tells of a mismatch.
- **On the main server** a list loaded after a record was saved no longer stops the opening of that case (`fix(workflow): a list of cancelled DSCs loaded after a record was saved no longer stops opening the case, rebuild or export`). `cms-verify` still fails such a package (REVIEW.md Q30).

## Security audit (security-auditor, Opus 5.6): BLOCKED (read at 993c20f); all eleven findings fixed, PASS after the fixes (2026-12-24)
"Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| A1 | **Blocking** | `users/project.go`, `auditor/compare.go` | A user name or ID may hold a character that the database cannot store. One such record, signed by two people and put in by one who controls the main database, makes every later check fail for good: a changed record is then not found, and no hold can end. | Run | `fix(auditor): a record that cannot be stored is refused when new and otherwise alerted and…` |
| A2 | **Blocking** | `users/project.go`, `auditor/overdue.go` | The proposal of such a user, by the Super Admin alone, can stop the audit log on its way to the Auditor. | Run | `fix(auditor): no record or alert with text jsonb cannot read stops the audit log or a…` |
| A3 | **Blocking** | `auditor/watch.go`, `filecheck.go` | A very large file that no record names keeps the nightly file check busy for a day or for years. No other check starts and nothing warns. | Run; the length is calculated | `fix(auditor): named files are read first, a file check has a time limit, and 48 hours…` |
| A4 | Should fix | `auditor/compare.go`, `holds.go` | One false row that cannot be read stops the comparison while it is there. It gives the alert "no comparison", not a hold. | Run | `fix(auditor): a row, value or column of the main database that cannot be read is alerted…` |
| A5 | Should fix | `auditor/holds.go`, `feed/ask.go` | False cases that are added and removed again leave so many or so large holds that all work stops and the program cannot end them. | Run | `fix(auditor): an unknown case or more than 50 at once holds the whole ledger once, and the…` |
| A6 | Should fix | `api/limits.go`, `signer/api.go` | The sign-in challenge does not name its server, so a signature asked for by one server can be used at the other. | Read | `fix(auth): the sign-in challenge names its purpose and server, and the signing program…` |
| A7 | Minor | `auditor/incident.go` | Long false case numbers can make a release too large to sign. | Read | `fix(auditor): long case numbers are cut, a false far record number is alerted and ignored,…` |
| A8 | Minor | `auditor/overdue.go` | One false entry with a very high number silences later alerts about missing receipts. | Read | `fix(auditor): long case numbers are cut, a false far record number is alerted and ignored,…` |
| A9 | Minor | `auditor/incident.go` | The number of records still missing after a restore is kept in memory only. | Read | `fix(auditor): long case numbers are cut, a false far record number is alerted and ignored,…` |
| A10 | Minor | `auditor/accounts.go`, `api/signin.go` | The session cookie can be set by another site under the same parent name. | Read | `fix(auth): both session cookies are bound to their host with the __Host- prefix (M6 A10)` |
| A11 | Minor | `auditor/officers.go` | An officer has no limit on asking for the releases of a case. | Read | `fix(auditor): an officer is answered a limited number of times an hour about releases (M6 A11)` |

### Fixes of the code review
All that were tried hold. M1, M4 and M5 were not looked at again.

### What resisted
- 1,456 changed values in the records of users and of a whole case: only the names and IDs of users were weak (A1). Hold records that the Auditor did not make, changed records with an old receipt, and a release without its checks were refused. No shared password or key between the servers was found.

### Risks to accept
- Whoever controls the main server can cut the Auditor off. The Auditor then says "no comparison"; it cannot say what was changed meanwhile.
- A changed evidence file may be found only after up to 30 days, or when it is downloaded.
- Comments and download notes rest on the word of the main server, not on a signature.
- The Auditor and the Lab Manager together can end a hold.

### Not checked
- A browser, a real token, two computers, real network storage.

### After the fixes
The orchestrator read the changed code, and all tests passed. The auditor did not run a second time.
- **A1:** the rule for names and IDs holds for new records. A record of before that cannot be worked out is alerted and holds the ledger once; everything else is still compared.
- **A1, open:** the ledger still accepts a confirmation that holds only the number of the proposal, as D-46 allows. The signing program refuses to sign one.
- **A3:** a check of the files ends after 12 hours and the next goes on. A disk that never answers can stop each check at the same file; the alert after 48 hours still comes.
- **A6:** both servers and every signing program must be updated together.
- **Tests changed:** three hold the new text of the challenge (`api/signin_test.go`, `signer/harness_test.go`, `signer/access_test.go`), and one holds the new name of the cookie (`api/court_test.go`). What they check is the same.

## Review and audit of F6.17 and F6.18 (security-auditor, Opus 5.6): BLOCKED (read at 5958d13, 2026-12-24)
The two features came after the audit of the module. "Run" means shown with a small test. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| W1 | **Blocking** | `commandlog.go` | After a probe of the command log was missed inside a window, later missing probes raise no alert until the program is started again. | Run | `fix(auditor): a probe missed inside a maintenance window does not silence later ones (F6.17 W1)` |
| W2 | **Blocking** | `fullcheck.go`, `window.go` | A full check that read the main server before the window can close the window as "matched". The next comparison still finds the change. | Run | `fix(auditor): a full check that read before a maintenance window does not close it (F6.17 W2)` |
| W3 | **Blocking** | `incident.go`, `workflow/holdblocks.go` | A window prepared by one Auditor and signed by another is in force but never becomes a block, and it stops all later window and clock blocks. | Run | `fix(auditor): the first signature of a prepared text is that of the officer who prepared it (F6.17 W3)`, `fix(workflow): a signed text that cannot be saved stops only its own window or hold (F6.17 W3)`, `fix(auditor): a signed text that never becomes a ledger block is alerted (F6.17 W3)` |
| W4 | Should fix | `window.go` | A clock put back while nothing arrives makes the window longer and is never noticed. Needs administrator rights on the Auditor server. | Run | `fix(auditor): a clock put back while nothing arrives still ends the maintenance window (F6.17 W4)` |
| W5 | Should fix | `watch.go` | No new alert of a missing comparison after a window when one was raised before it. | Run | `fix(auditor): a silence after a maintenance window is alerted again (F6.17 W5)` |
| W6 | Should fix | `window.go` | An agreed window starts even when a hold was placed after the signing. | Run | `fix(auditor): an agreed window does not start while a hold stands (F6.17 W6)` |
| W7 | Should fix | `commandlog.go`, `maintenance.tsx` | The commands of the emergency account are not shown with the window, as ADR-041 says. | Read | `fix(auditor): the window's record shows the emergency account's commands (F6.17 W7)` |
| W8 | Minor | `window.go` | Emergency commands of the last 60 seconds before the start raise no alert. | Read | `fix(auditor): emergency commands written before a window starts are alerted (F6.17 W8)` |
| W9 | Minor | `clockrecord.go` | Two clock records can count for one month, or one for the wrong month. | Run and read | `fix(auditor): an old clock text, or a second record for a month before, is not signed (F6.18 W9)` |
| W10 | Minor | `clockrecord.go` | A missing month is not alerted when the Auditor program was off for over a month. | Read | `fix(auditor): every month without a clock comparison is named in one alert (F6.18 W10)` |
| W11 | Minor | `workflow/open.go` | Opening a case inside a window is refused or allowed depending on whether the Auditor answers. | Run and read | `fix(workflow): opening a case in a maintenance window is allowed with and without the Auditor (F6.17 W11)` |
| W12 | Minor | `clockrecord.go`, migration 0231 | Wrong requirement number in a comment. | Read | `docs(auditor): the monthly clock comparison is FR-AUD-08 (F6.18 W12)` |

**What holds:** one signature or a wrong role opens nothing; an ended window does not open again; a change that is still there at the end is found and held; no other account's commands are excused; the main server saves no case action inside a window.

**Not checked:** a real update or restore on real servers, a real command log with changed settings, the pages in a browser.

**After the fixes (2026-12-24):** all twelve are fixed. Limits that stay:
- W4: a clock put back while the Auditor program is stopped is noticed only if a later time was stored.
- W9: the present month can be compared as often as wanted; a month before is made up for once.
- W12: the comment in migration 0231 keeps the wrong number, because applied migrations are compared by their SHA-256.
