# M11 Retention: review record

F11.1 (retention period) and F11.2 (erasure of files). SRS: FR-RET-02, FR-WF-11. Decisions: D-67, ADR-037.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 75dd715, 2026-12-24)
"Run" means shown with a small test on real databases with a real Auditor. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `workflow/erase.go` | "No other case names this file" is decided from the records of the main server only. When the main server lacks its newest records, for example after a restore from an older backup, files of a live case are deleted without an error. | Run: 3 files of a live case removed. | `fix(cases): the erasure removes nothing unless the main ledger holds the Auditor's newest block, asked again under the ledger lock (FR-RET-02)` |
| C2 | Should fix | `workflow/erase.go` | A hold placed after the check, while the command waits for the ledger lock, does not stop the removal. | Run | `fix(cases): a hold placed while the erasure waits for the ledger lock stops the removal (FR-RET-02, FR-WF-10)` |
| C3 | Should fix | `workflow/erase.go`, `erasure.go` | A main server clock that is ahead ends the retention period early. The late receipt raises an alert, but the files are gone. | Run and read | `fix(cases): an erasure after the period waits for the Auditor's receipt to be dated after the last day kept (FR-RET-02)` |
| C4 | Should fix | `workflow/erase.go`, `cms-server/erase.go`, `web/src/erasure.tsx` | "Erased" is shown while files stay because another case names them. | Run | `fix(cases): an erased case counts its own files that are still stored, read from its own blocks, and the command says which files stay and which case was refused (FR-RET-02)` |
| C5 | Should fix | `cms-server/erase.go`, `storage/erase.go` | A wrong second store is reported as finished. | Run | `fix(cases): the erasure removes nothing when a file it is to remove is not in the second store (FR-RET-02, NFR-AVL-02)` |
| C6 | Should fix | `cms-server/erase_test.go` | The command itself is not tested: the mark, the second store, the lock with the nightly copy, the exit code. | Read | `test(cases): the built erase command: the mark, the second store, the lock with the nightly copy and the exit code (FR-RET-02)`, `fix(cases): the erasure removes nothing when a file it is to remove is not in the second store (FR-RET-02, NFR-AVL-02)` |
| C7 | Should fix | `workflow/guard.go`, `prepare.go`, `api/refuse.go` | "Upload the file again" never reaches the officer, who has signed already. | Read | `fix(cases): an action that names a file which is no longer stored is refused at prepare, in words that reach the officer (FR-RET-02)` |
| C8 | Should fix | `api/record.go`, `workflow/erase.go` | Opening an erased case reads every record of every case. | Run | `fix(cases): an erased case counts its own files that are still stored, read from its own blocks, and the command says which files stay and which case was refused (FR-RET-02)` |
| C9 | Minor | `storage/copy.go` | The nightly copy says nothing about a lost file that was erased once and taken in again. The Auditor's check finds it. | Run | `fix(cases): the nightly file copy says how many files it left out because they were erased (FR-RET-02, NFR-AVL-02)` |
| C10 | Minor | `workflow/erase.go` | When the connection with the ledger lock breaks, the removal goes on. | Read | `fix(cases): the erasure stops when the connection that holds the ledger lock no longer answers (FR-RET-02)` |
| C11 | Minor | `storage/erase.go` | Two locks for the same purpose. | Read | `fix(cases): say why the erasure keeps its database lock beside the lock of the mark file (FR-RET-02)` |
| C12 | Minor | Gap register, `courtpkg/text.go`, `workflow/open.go` | Three texts are out of date. | Read | `fix(cases): three texts about erasure that were out of date (FR-RET-02)` |

### What is good and must stay
- The order comes first and the removal later. The second store goes before the first, so a stopped run can be finished.
- Only names made from fingerprints are removed. A record that cannot be read stops the whole run.
- The records are read again under the ledger lock, and a new record can only name a file that is there.
- A period only gets longer, and the day limit in Indian time is right. The two signatures are checked at saving, at rebuilding and by the Auditor.
- The Auditor excuses a missing file only by its own receipted orders.

### Not checked
The full test run, the built command from end to end, real write-once or network storage, and speed with a large ledger.

### After the fixes (2026-12-24)
- C3: an order after the period that the Auditor received too early (the clock of the main server was ahead) never counts. The case is then "erased" and takes no second order, so its files stay for good (D-70).
- A run that removes something reads the whole ledger while no record can be saved. The guide says to run it outside working hours.

## Security audit (security-auditor, Opus 5.6): BLOCKED (read at 8e06491, 2026-12-24) → fixed
All findings were fixed on 2026-12-25. No way was found to make `cms-server erase` remove a file of a live case or act on a forged order. The open problem is on the watching side.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| S1 | **Blocking** | `auditor/filecheck.go` | An order that came too early never counts for the command, but the Auditor still takes it as the reason why files are missing. Whoever can write to the stores can then remove the files by hand before the period ends, and no alert names them. One administrator of the main server can set its clock ahead himself. | Run | `fix(audit): the Auditor excuses a missing file only by an order that cms-server erase would act on (M11 audit S1)` |
| S2 | Should fix | `workflow/erase.go` | A hold placed while the command reads the ledger, after it asked the Auditor, does not stop the removal. | Run | `fix(cases): a hold placed while the erasure reads the ledger or removes files stops the removal (M11 audit S2)` |
| S3 | Should fix | `auditor/filecheck.go` | Files of an erased case removed by hand while the case is on hold raise no alert. | Run | `fix(audit): an erased file that goes missing while its case is on hold is reported (M11 audit S3)` |
| S4 | Should fix | `workflow/erase.go` | A run that is stopped after the last file, before its entry is written, leaves no entry in the audit log. | Run | `fix(cases): the erasure stores an audit entry before the first removal and removes nothing without it (M11 audit S4)` |
| S5 | Should fix | `workflow/guard.go`, `erasure.go` | With the main clock ahead, an order that can never count is saved, and the case counts as erased for good. | Read | `fix(cases): an erasure after the period is signed and saved only when the Auditor's clock is past the last day kept (M11 audit S5)` |
| S6 | Minor | `workflow/erase.go`, `erasure.tsx` | With the disk not mounted the page says that no file is left. | Run | `fix(cases): the page of an erased case does not count files in a folder that is not the store (M11 audit S6)` |
| S7 | Minor | Migration 0160 | The database account of the web server may write the list of erased files, and nobody compares that list. | Read | `fix(audit): the comparison reports a row of the erased files that no erasure order explains (M11 audit S7)`, `fix(audit): only the full check looks for unexplained rows of the erased files, so the 30-second comparison reads no block for them (M11 audit S7)` |

**Smallest fixes, as proposed**
- S1: the Auditor uses the rule of the command: the day of its receipt, in India, must be after the last day kept. One shared function for the command, `put-back` and the Auditor.
- S2: ask the Auditor again just before the first removal.
- S3: a file that was read as good after the hold began, and is then missing, is a fault.
- S4: an entry "started" before the first removal; no removal if it cannot be stored.
- S5: at prepare and at saving, compare the last day kept with the time in the Auditor's signed answer.
- S6: an error when the store has no mark. S7: the Auditor reports a row that none of its orders explains.

**What holds:** one signature, a wrong second signer, a replayed or changed order, a forged row and an old answer of the Auditor are all refused; a file goes only when every case that names it has an order that counts; fingerprints, records and receipts stay; the certificate and `cms-verify` say that erasure was ordered.

**Not checked:** real write-once or network storage, speed with a large ledger, the page in a real browser.

### After the fixes of the audit (2026-12-25)
- S1: the command, `put-back`, the nightly file check and "Verify a case" now go by one function (`workflow.OrderCounts`). The diff was read by the orchestrator; no second audit was made. The whole-system audit (E.3) looks at it again.
- S2: the Auditor is asked before each file. If it does not answer, the run stops.
- S3, a rest: a file removed by hand after a hold began and before the first nightly reading is not told from an erased one.
- S7: an unexplained row is reported within the hour, not within seconds. A row for a file that no case names holds the whole ledger; only the database owner can take it out.
