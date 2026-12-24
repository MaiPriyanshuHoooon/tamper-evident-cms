# M11 Retention: review record

F11.1 (retention period) and F11.2 (erasure of files). SRS: FR-RET-02, FR-WF-11. Decisions: D-67, ADR-037.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 75dd715, 2026-12-24)
"Run" means shown with a small test on real databases with a real Auditor. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `workflow/erase.go` | "No other case names this file" is decided from the records of the main server only. When the main server lacks its newest records, for example after a restore from an older backup, files of a live case are deleted without an error. | Run: 3 files of a live case removed. | open |
| C2 | Should fix | `workflow/erase.go` | A hold placed after the check, while the command waits for the ledger lock, does not stop the removal. | Run | open |
| C3 | Should fix | `workflow/erase.go`, `erasure.go` | A main server clock that is ahead ends the retention period early. The late receipt raises an alert, but the files are gone. | Run and read | open |
| C4 | Should fix | `workflow/erase.go`, `cms-server/erase.go`, `web/src/erasure.tsx` | "Erased" is shown while files stay because another case names them. | Run | open |
| C5 | Should fix | `cms-server/erase.go`, `storage/erase.go` | A wrong second store is reported as finished. | Run | open |
| C6 | Should fix | `cms-server/erase_test.go` | The command itself is not tested: the mark, the second store, the lock with the nightly copy, the exit code. | Read | open |
| C7 | Should fix | `workflow/guard.go`, `prepare.go`, `api/refuse.go` | "Upload the file again" never reaches the officer, who has signed already. | Read | open |
| C8 | Should fix | `api/record.go`, `workflow/erase.go` | Opening an erased case reads every record of every case. | Run | open |
| C9 | Minor | `storage/copy.go` | The nightly copy says nothing about a lost file that was erased once and taken in again. The Auditor's check finds it. | Run | open |
| C10 | Minor | `workflow/erase.go` | When the connection with the ledger lock breaks, the removal goes on. | Read | open |
| C11 | Minor | `storage/erase.go` | Two locks for the same purpose. | Read | open |
| C12 | Minor | Gap register, `courtpkg/text.go`, `workflow/open.go` | Three texts are out of date. | Read | open |

### What is good and must stay
- The order comes first and the removal later. The second store goes before the first, so a stopped run can be finished.
- Only names made from fingerprints are removed. A record that cannot be read stops the whole run.
- The records are read again under the ledger lock, and a new record can only name a file that is there.
- A period only gets longer, and the day limit in Indian time is right. The two signatures are checked at saving, at rebuilding and by the Auditor.
- The Auditor excuses a missing file only by its own receipted orders.

### Not checked
The full test run, the built command from end to end, real write-once or network storage, and speed with a large ledger.
