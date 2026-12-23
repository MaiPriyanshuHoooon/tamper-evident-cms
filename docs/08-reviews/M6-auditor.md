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
| S9 | Should fix | `web/src/auditor/screens.tsx` | The incident record demands an account and a session also when there was none. | Read | open: the two fields are still demanded |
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
- **Open on the main server:** a list issued before a record was saved, but loaded later, still stops the opening of that case. `cms-verify` also fails such a package (REVIEW.md Q30).

## Security audit
Not run. It follows.
