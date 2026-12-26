# M6 · Auditor and protection

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B4 Auditor and protection

## What it is
The independent check. A separate server with its own credentials keeps every whole block, gives signed receipts, compares every 30 seconds, raises a live alert from the database's command log, holds a case on a mismatch, and releases it only with two signatures.

## Where
- **Code:** `server/cmd/cms-auditor/`, `server/internal/auditor/`, `server/internal/dblog/`, `server/internal/feed/`
- **Read first:** SDS §3.6 (receipts), §5 (checks), §6 (live alert), §7 (hold and release), §2.5; ADR-003, ADR-009, ADR-013; `learn/05`, `learn/11`, `learn/17`
- **Exit test:** MVP scenario steps 7–11.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F6.1 | Separate `cms-auditor` with its own credentials; whole-block feed and signed receipts; TLS with both sides verified | FR-AUD-01, NFR-SEC-02 | Auditor shares no credential with the main server | `feat(auditor): Auditor server keeps every block and answers with a signed receipt` |
| ✅ | F6.2 | Auditor checks signer, action, state and time before storing a block | FR-AUD-11 | A back-dated or not-allowed block is refused | `feat(auditor): the Auditor checks signer, action, state and time of each block by itself` |
| ✅ | F6.3 | Comparison every 30 seconds; no comparison for 60 seconds is an alert | FR-AUD-10 | A changed row is found within 30 seconds | `feat(auditor): the main database is compared every 30 seconds` |
| ✅ | F6.4 | Hourly full check: chain, root, signatures, case tables, Auditor copy; signed checkpoint | FR-AUD-02, NFR-PERF-02 | 100,000 blocks checked in under 5 minutes | `feat(auditor): an hourly full check with a signed checkpoint` |
| ✅ | F6.5 | Pinpoint changed blocks by top-down Merkle comparison, and the changed records | FR-AUD-03 | The exact block and record are named | `feat(auditor): the changed block and record are named` |
| ✅ | F6.6 | Live alert from the database's command log within 60 seconds | FR-ALR-02 | Any non-service command raises an alert | `feat(auditor): a command run by hand on the main database raises an alert` |
| ✅ | F6.7 | Check on demand, and at once after a live alert | FR-AUD-04 | Alert triggers a check | `feat(auditor): a full check runs on demand and at once after an alert` |
| ✅ | F6.8 | Check a case on every open; recalculate file fingerprints before release or download | FR-AUD-05 | A changed file blocks the release | `feat(auditor): a case is checked on opening and its files before a release` |
| ✅ | F6.9 | No release or export until every block has a receipt; alert after 5 minutes | FR-AUD-06 | MVP scenario step 11 passes | `feat(feed): no release until the Auditor has every record; an alert after 5 minutes` |
| ✅ | F6.10 | Nightly file check, every file at least once in 30 days | FR-AUD-07 | Rotation covers every file | `feat(auditor): every evidence file is read again within 30 days` |
| ✅ | F6.11 | Hold on mismatch with alerts; the hold is kept on the Auditor | FR-ALR-01, FR-ALR-03 | MVP scenario step 8 passes | `feat(auditor): hold the cases of a bad evidence file and put what changed in the signed release` |
| ✅ | F6.12 | Incident record and release by two signatures (Auditor and Lab Manager) | FR-ALR-04 | MVP scenario steps 9–10 pass | `feat(api): the Lab Manager sees holds and alerts and signs the release` |
| ✅ | F6.13 | Auditor is the clock for all servers; alert on more than 60 seconds' difference | FR-AUD-08 | A drifted clock raises an alert | `feat(auditor): a clock that is off by more than 60 seconds raises an alert` |
| ✅ | F6.14 | Auditor's own sign-in and screens, working when the main server is down | FR-AUD-09, FR-DASH-03 | Matches `checks.png`, `ledger.png`, `alert.png`, `incident.png`, `audit-log.png` | `feat(web): the Auditor's pages as a second build of the web` |
| ✅ | F6.15 | Step 10: IO downloads the report only through the signing program, checked directly with the Auditor | FR-AUD-12 | A changed report is refused at download | `feat(signer): the IO's report only through the signing program, checked with the Auditor server (F6.15)` |
| ✅ | F6.16 | Whole-ledger hold after the Auditor's own check fails or it is restored | FR-AUD-13 | Released only with two signatures | `feat(auditor): the whole ledger is held after the Auditor's own check fails or it is restored` |
| ✅ | F6.17 | Maintenance window: opened and closed by the Auditor and the Lab Manager; the comparison pauses only inside it and a full check follows | FR-AUD-10 | No alert for an announced update; a change that is not of the update is still found after the window | `feat(auditor): a maintenance window signed by the Auditor and the Lab Manager pauses only the comparison (F6.17)` |
| ✅ | F6.18 | Monthly comparison of the Auditor's clock with Indian Standard Time, recorded; a reminder when it is missing | FR-AUD-08 | The month's comparison is on record; a missing one is shown | `feat(auditor): the Auditor records and signs the monthly comparison of the clock (F6.18)` |
| ✅ | F6.19 | Verify a case: the Auditor starts the full check of one case and sees each result | — | A changed record or file of the case is named on the page | `feat(auditor): the Auditor checks one case on demand and sees each result (F6.19)` |
| ✅ | F6.20 | Audit reports: a printable report of a period: checks, alerts, holds, incidents, clock and maintenance | — | The figures agree with the stored entries; a gap is stated | `feat(auditor): the Auditor gets a printable report of a chosen period (F6.20)` |
| ✅ | F6.21 | Change of the Auditor server's key (I9, Q25, D-80) | — | Old receipts, checkpoints and court packages still pass; a key that was not brought in by two persons is refused | `feat(auditor): change the Auditor server's key by a ledger block of two persons (F6.21, FR-AUD-01, ADR-049)` |

## Module review
- Code review: four blocking findings, fixed (`docs/08-reviews/M6-auditor.md`)
- F6.19 to F6.21 were added later and were reviewed and audited together: blocking findings, fixed (`docs/08-reviews/added-features.md`)
- Security audit: three blocking findings, fixed; PASS for F6.1 to F6.16. F6.17 and F6.18: three blocking findings, fixed (`docs/08-reviews/M6-auditor.md`)

## Notes
- From the M4 audit: S12 (recalculate the fingerprints of the released reports, and of an uploaded file at receipt) belongs to F6.8. S13 (compare the working rows with the ledger before each save, SDS §3.3 step 4) comes at the latest with F6.3.
- From M4 F4.10 (blocking for M6): the workflow accepts `hold.released` by its shape only (two signatures by two different signers; `workflow/project.go` `holdStep`). The Auditor route that writes hold blocks must check the incident record and that the two signers are the Auditor and the Lab Manager with valid signatures, and must be the only way these blocks are written. Whole-ledger holds (no case) are not built yet.
- From the M1 security audit (finding 2): `ledger.Append` takes `saved_at` from the caller before the lock, so under load a block may carry a `saved_at` a moment earlier than the receipt of the block before it. If the §3.6 step 6 check raises false "late" alerts, change `Append` to read an injected clock after the lock.
- From the M0 security audit (finding 1): the emergency account can, by design, act as the table owner and switch off the add-only triggers. The live alert on its use (SDS §6) is the control; it must exist before any real use, with a test that signing in as `cms_emergency` raises an alert.
- F6.1: `feed.Sender` has no caller until the main server runs (F5.5), so FR-AUD-01 and NFR-SEC-02 stay *planned* in the technical specification. F6.2 must also limit the size of the whole block in `ledger`, below the Auditor's 2 MiB, and send the main server's clock with each block.
- F6.2: the Auditor needs its own root certificates and revocation lists. No command loads new lists yet, on either server; plan it with F5.5 (D-34).
- **F6.2, 2026-12-22:** checks 1 to 6 are built; check 7 (hold) is F6.11. No server has a command to load revocation lists yet (F5.5); until then the Auditor would mark every signed block late.
- **F6.3–F6.5, speed, 2026-12-22:** a full check of 100,000 blocks took 1 minute 14 seconds on 4 shared cores (limit: 5 minutes); a comparison took about 3 seconds.
- **Not found by these checks:** a value changed and changed back between two comparisons. The command log finds it (F6.6).
- **M4 S13** changes how the main server saves, so it needs its own ticket after F1.7.
- **F6.6** (D-40) needs a way for `cms-server dblog` to read log files that belong to the `postgres` account; the installation guide must give the steps. The nightly backup account must be able to finish its work without an alert.
- **Lists of cancelled DSCs on the Auditor:** `cms-auditor` must read them from a folder as `cms-server` does (`cmd/cms-server/lists.go`). Built with F6.6.
- **N1, blocking for M6, 2026-12-22:** the full check (F6.4) must check all signatures again when a new revocation list arrives. **N2:** a late receipt also stores an alert. Both are in `docs/08-reviews/M4-workflow.md` (D-48).
- **F6.6, 2026-12-22:** tried by hand on a separate test database: every change made by hand raised an alert within 2 seconds; a log that is stopped raised one after about 1 minute (62 seconds measured, then the limit was tightened; to be measured again).
- **Left open by F6.6 (D-50):** a person with the password of the application account who renames the tool is not seen by the command rule. Next ticket: a change of case data without a ledger record in the same transaction is an alert.
- **F6.8 and F6.9, 2026-12-22:** close finding S12 and T9 of the M4 audit. Opening a case takes 0.1 to 0.2 seconds with 100 records and 0.2 to 0.5 with 400. A release reads every file again: about 2.7 seconds for 2 GB.
- **To look at in the module review:** sending 300 records to the Auditor took 29 seconds, about 0.1 second each, while the main database could not be reached; the cause is not known. A false receipt that someone writes by hand cannot be replaced, so that case stays closed until the restore work (F6.12).
- **Left for the export (F8):** the same checks before a court package.
- **N1, N2, N3, S13 and T7 are fixed, 2026-12-23.** For the module review: a change of a user (`users.Save`) does not compare the row it replaces; names of officers may hold invisible characters.
- **F6.7 and the rule of D-50, 2026-12-23:** a change of data without a ledger record raises an alert in about 1 second, and in up to 52 seconds if the change is kept open. A stopped log raises one after 59.1 to 59.7 seconds, very close to the limit of 60. The button for a check on demand comes with F6.14.
- **For the module review (F6.7):** a prepared statement with a crafted name may get past the check of a command's first word; `user_secrets` is not watched; a person with the application account can write a false block together with a change, which only the Auditor's refusal of that block shows. A test of `internal/dblog` failed once on a loaded machine; the cause is not known, about 15 later runs passed.
- **F6.10 and F6.13, 2026-12-23.** For the module review: the file check reads at most 50 MiB a second, about 1 TiB in a night of six hours; the clock difference is what the main server reports; not tried with real read-only storage. The monthly comparison with Indian Standard Time is not built (Q14).
- **F6.11, F6.12 and F6.16, 2026-12-23:** the servers' part is built. **Open for F6.11:** the alert on the screens of the Lab Manager and the Auditor (F6.14); a changed evidence file found by the nightly check (F6.10) raises an alert but places no hold (FR-ALR-01). **Open for F6.12:** the pages for the incident record and the two signatures (F6.14).
- **For the module review (holds):** how long the question to the Auditor before every action takes; a full check that was already running when the hold began counts as the check after the restore; after a refused block the main server sends nothing more, and saving the queued blocks again is not built; hold blocks that come back after a restore of the Auditor have no test.
- **F6.15, 2026-12-23:** tried with software tokens on Linux only. **For the module review:** the Auditor server now has a second address that officers' computers can reach; a report passes through the browser's memory on its way to the signing program; the signing program cannot yet ask the Auditor for single receipts (see M2, F2.5).
- **F6.14, F6.11 and F6.12 finished, 2026-12-23.** Tried with the built programs, a browser and software tokens: a changed row and a changed file each held the case, both officers signed, and the hold ended. **For the module review:** the page of a report mismatch was not seen in a browser; there is no screen for the first password (F5.6), so an Auditor's account cannot yet be set up without a script.
- **After a restore of the Auditor, 2026-12-23:** the main server sends the lost records again, each with the receipt it had (ADR-034). A restore that nobody reported is noticed and holds the ledger. Tried with the built programs, before the second part was added. Entries of the audit log sent after the backup stay lost (REVIEW.md D-63).
- **F6.17 and F6.18 were added on 2026-12-24:** the validation record (F10.4) showed that these parts of FR-AUD-10 and FR-AUD-08 were not built, although F6.3 and F6.13 were ticked.
