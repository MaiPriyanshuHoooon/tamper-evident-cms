# M6 Auditor and protection: review record
Date: 2026-12-23 · Commits: `git log --grep='auditor\|feed\|dblog'` up to d1a9da6 · SRS IDs: FR-AUD-01 to FR-AUD-13, FR-ALR-01 to FR-ALR-05, FR-DASH-03
Scope: F6.1 to F6.16, read at commit d1a9da6. Decisions D-34, D-40, D-48, D-50, D-54, D-56, D-60, D-62. The audit log, the speed of the file check and overtaken full checks were reviewed with M7.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED
No cheating was found in the tests. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `auditor/screens.go`, `web/src/auditor/screens.tsx` | An incident with two cases looks finished after the first release. The second case stays on hold and its sign button is gone. | Run | open |
| B2 | **Blocking** | `auditor/filecheck.go` | When the storage disk is not mounted, its folder is empty. Every file due for a check counts as missing and its case is held. | Run | open |
| B3 | **Blocking** | `auditor/fullcheck.go`, `incident.go` | A DSC withdrawn with an earlier date gives a hold that can never end. For a Lab Manager's DSC it holds the whole ledger. | Run | open (D-62) |
| B4 | **Blocking** | `workflow/holdblocks.go` | One hold record that fails its check stops all the records after it. A release signed by an Auditor officer who is then deactivated does this. | Run | open |
| S1 | Should fix | SDS, D-54, Q15 | A refused record does hold the whole ledger within 30 seconds. Three texts say it does not. | Run | open (D-62) |
| S2 | Should fix | `auditor/commandlog.go` | The notices of FR-ALR-02 are shown nowhere. | Read | open |
| S3 | Should fix | `feed/receipts.go` | The 5-minute alert of FR-AUD-06 is only an entry in the audit log. | Read | open |
| S4 | Should fix | `auditor/fullcheck.go`, installation guide | The newest checkpoint cannot be copied to removable media, so a restored Auditor cannot be compared with it. | Read | open |
| S5 | Should fix | `auditor/receiptcheck.go` | If nobody runs `cms-auditor restored` after a restore, nothing notices it. | Run | `fix(auditor): a receipt of its own for a block it lacks holds the whole ledger…` |
| S6 | Should fix | `auditor/watch.go`, `screens.go`, `alerts_http.go` | Alerts older than the newest 200 cannot be opened. | Run | open |
| S7 | Should fix | `auditor/auditor.go`, `accounts.go` | Each record received reads all user records again. The time grows with their number. | Run | open |
| S8 | Should fix | `auditor/screens.go`, `web/src/auditor/screens.tsx` | "Last check: Match" of the quick check can hide a failed full check. | Read | open |
| S9 | Should fix | `web/src/auditor/screens.tsx` | The incident record demands an account and a session also when there was none. | Read | open |
| M1 | Minor | `web/src/ui.tsx` | The bell says "Alerts: 0" when the number is not known. | Read | open |
| M2 | Minor | `auditor/incident.go`, `applyHoldBlock` | A comparison at the same moment can leave a case released for about 30 seconds. | Read | open |
| M3 | Minor | `auditor/incident.go`, `Restored` | A hold of one case could stand in the way of the hold of the whole ledger. | Read | open |
| M4 | Minor | SDS, phase file | Finished parts are called not built; package names are out of date. | Read | open |
| M5 | Minor | Installation guide | The growth of two tables of the Auditor is not named. | Read | open |

Found apart from this review: after a restore of the Auditor from an older backup, the main server did not send the missing records again. Fixed in `fix(feed): a restored Auditor is sent the blocks it lost, each with the receipt it had` (ADR-034). **For the security audit:** a record that comes with its own old receipt is not judged a second time; a release prepared before the missing records have arrived names a smaller count; entries of the audit log that were sent after the backup stay lost.

### Notes judged
- Accepted as documented limits: crafted names of prepared statements, `user_secrets` not watched, the speed of the file check, the clock difference as the main server reports it.
- Still open: a written procedure for work after a refused record; the maintenance window (FR-AUD-10); the monthly comparison with IST (Q14); single receipts in the signing program (F2.5); one unexplained failure of a `dblog` test.

### Not checked
- No browser, no real DSC token, no real read-only storage, no run with 100,000 records.

## Security audit
Not run. It follows the fixes.
