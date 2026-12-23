# M4 Workflow: review record
Date: 2026-12-22 · Commits: f59cfe2..87970a1 (`git log --grep='(workflow)'`) · SRS IDs: FR-WF-01 to FR-WF-14, FR-WF-17, FR-WF-18, and the parts of FR-AUTH-03, FR-ITEM-06 and FR-LED-04 this module carries
Scope: F4.1–F4.13. Decisions D-16 to D-28.

## Code review (code-reviewer, Opus 5.6): FAIL
`go vet ./...` and `go test ./...` were run once on a copy of commit 771fbcc: all Go packages passed. The web tests were not run (no web change in this module). "Confirmed by running" means a throwaway test against the test database showed it. The throwaway tests were deleted; no production code or test in the repository was changed. The `code-review` and `ponytail-review` skills were not run as tools; the review was done by reading and by the probe tests.

### Blocking
Paths are under `server/internal/`.

| # | file:line | Finding | Confirmed by running | Fixed in |
|---|---|---|---|---|
| B1 | `workflow/state.go:122` | **An item not yet assigned is stuck for ever once another item is received.** `items.assigned` is allowed only while the case is "accepted". The first `items.received` moves the case to "in examination". Scenario: M-1 is assigned and received, M-2 is still registered. Assigning M-2 is refused as out of order, and no other action can move M-2 either. The case can never reach technical review. FR-WF-04 allows items to be assigned separately, and SDS 10.2 draws "Accepted → InExamination: first item received". **Fix:** set `cases: preRelease` on `items.assigned`. `deriveExam` already gives the right state. Add a fixture "in examination, one received, one registered" to `next_test.go`, and an Apply test that takes such a case to technical review. | Yes. After M-1 was reported, only a comment, a correction or a change of IO was possible. With the one-line fix, all existing state and Apply tests still pass. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| B2 | `workflow/accept.go:178-238`, `workflow/state.go:117-120,148`, `workflow/priority.go:128-157` | **Six actions are saved with no check of their data or of who may act, and Rebuild does not check them at all.** `checkContent` has no case for `case.resubmitted`, `item.reassigned`, `record.corrected`, `secret.revealed`, `report.downloaded` and `comment.added`, and ends in `return nil`. Each such block is permanent. Scenarios: (1) a Super Admin adds a comment, and a Super Admin or the Auditor signs a correction: CLAUDE.md §6 says admin roles never create case records; (2) an analyst who is not the item's analyst signs `secret.revealed` for it (FR-AUTH-03, SDS 10.3); (3) an IO of another case records a report download. In Rebuild, `hasContentCheck` skips role, active user, certificate and signature for these actions, although two of them change the state. **Fix:** make `checkContent` refuse by default, and make Rebuild check every action, with the kind from the rules table (then delete `hasContentCheck`). Until each is built, refuse `record.corrected` (F1.7), `secret.revealed` (secret reveal ticket) and `report.downloaded` (F6.15) with a "not available yet" error. Give `comment.added` the roles IO, Lab Manager, Team Lead and Analyst, exact data `{"text": ...}`, and a check that an IO or analyst belongs to the case. B3 and B4 cover the other two. The replay in `StateOf` must stay as it is. | Yes. All the blocks named here were saved. Rebuild accepted a `case.resubmitted` block by the Super Admin, signed with another person's key over other bytes. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| B3 | `workflow/state.go:112`, `workflow/priority.go:26` | **A rejected case cannot be corrected, and any IO can resubmit it.** SDS 3.5 and 10.3 say the IO corrects "anything" by signing the case and all its items again. Now `case.resubmitted` accepts any data (an empty object too) from any active IO, changes nothing in the case, and leaves `cases.status` as `rejected`. Scenario: the Lab Manager rejects for a wrong seal number; the IO resubmits; the ledger says "submitted", the queue still shows "rejected", and the wrong seal number is still the registered one that every later check compares with. **Fix:** the data has the form of `case.registered` and passes the same checks (`cases` parser, stored files, photographs); only the IO of the case may sign (`checkIO`); the case number stays the same. The latest accepted block of the two gives the items in `Next`, `registeredItems` and `cases.Project`. Apply and Rebuild replace the case, file and item rows. If this is not built now, refuse the action (B2) and log it as an open feature; F4.2 is then not complete. | Yes: another IO resubmitted with `{}`; state "submitted", row "rejected". | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| B4 | `workflow/state.go:124`, `workflow/receipt.go:336-337` | **Change of analyst is not built (open item b).** FR-WF-04 asks for it, `assign_test.go` puts it in F4.13, and F4.13 did not build it, but the F4.4 row is marked ✅. The action is accepted all the same. Scenario: an analyst with no part in the case signs `item.reassigned` alone for a verified item. The item goes back to "assigned" and its receipt and imaging must be done again. No new analyst is recorded, the first analyst stays the assigned one, and the row still says "verified". If the assigned analyst leaves, nobody can continue the item before release. **Fix:** data `{"items", "analyst", "reasons"}` (the shape of `item.reseal_assigned`). Signers in order: Team Lead (actor), new analyst, first analyst; the first analyst's signature may be missing only when the block says he is absent, with the reason. `signersOf` and `checkSignerCount` then depend on the data. The role is Team Lead only. All items of one block must have the same first analyst. Read the block in `assignedAnalysts`; write analyst, status and last block in `writeDecision`. FR-WF-04 says "signed by both", SDS 10.3 says "Team Lead, and both analysts": the signer list above follows the SDS; record it as a decision. Before receipt, the SDS diagram lets the Team Lead change the analyst: his signature alone is enough there. | Yes: accepted from an uninvolved analyst; state "assigned", row "verified"; Rebuild gives the same wrong row. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| B5 | `workflow/state.go:142-145,172-180` | **Items "Not examined" have no recorded end (open item d, D-27).** (1) A released case whose items are all "Not examined" has no action left that closes it. (2) A case with one kept file and one device "Not examined" closes while the ledger says nothing about where the device is. FR-WF-14 closes a case only when every item is returned, or the Lab Manager has signed the reason for keeping it; it makes no exception. SDS 10.1 shows "Not examined" as an end state, so SRS and SDS disagree; the SRS is the requirement. Closing the case at release would fix (1) and make (2) worse. **Fix:** allow `items.resealed` and `item.kept` from "Not examined", and remove "Not examined" from both lists in `deriveRelease`. A device is then re-sealed and returned, or kept with a reason; an uploaded file is kept. Correct SDS 10.1, D-16, D-27 and the user guide (line 43). | Yes, both. The fix was tried on a copy: nine tests that expect the present behaviour fail and must follow the recorded decision (`next`, `reseal`, `return` tests that use a "Not examined" item). | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |

### Non-blocking
| # | file:line | Finding | Confirmed by running | Fixed in |
|---|---|---|---|---|
| N1 | `workflow/report.go:35-37`, `workflow/accept.go:52-57` | **A database error is reported as "invalid data" (open item c).** With the database refusing the read of `files`, a correct report gives `ErrInvalid`. The analyst is told that a good report is wrong, and the fault is hidden. The block is still refused, so no wrong record is made. `checkReleased` does the same with an unreadable earlier block. **Fix at the shared place:** `invalid()` marks only errors that wrap `cases.ErrInvalid`. The two copies of the test in `accept.go:232` and `reseal.go:68` can then go. Add a test with a database error. | Yes. The fix was tried on a copy; no existing test failed because of it. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| N2 | `workflow/state.go:118`, `workflow/iochange.go:75` | **The rules row of `case.io_changed` lists the IO, who may not sign first (open item a).** No wrong block gets in: the content check refuses with `ErrRole`. But `CheckRole` says yes, and the Auditor (M6) or a screen (M5) that uses the table would be wrong. **Fix:** set `roles` to the Lab Manager only and delete the check at `iochange.go:75-77`. The row in `roles_test.go:52` must change with it. SDS 10.3 supports this: the block is by the Lab Manager and the new IO, and the actor is the first signer. | Yes (refused). On a copy, only that test row fails. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| N3 | `workflow/report.go:86-95` | **Report and log may be the same file (open item e).** FR-WF-06 asks for the report "with the tool's own log attached". One file named twice passes, and the block is permanent. **Fix:** refuse an entry whose two fingerprints are equal (`ErrInvalid`), with a test. The media type needs no check here: it is only what the uploader claimed (M3 S10), so a check would prove nothing; the upload endpoint (M5) fixes it. The same report file for two items is fine. | Yes (accepted). | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| N4 | `ledger/append.go:27`, `workflow/project.go:79-82` | **Hold blocks can be written through the plain `ledger.Append` (open item f).** Checking the release by its shape is acceptable for M4, because no program writes hold blocks yet; it stays blocking for M6, as D-25 says. But `hold.` and `incident.` are missing from `checkedPrefixes`. **Fix now:** add both. **Fix in M6:** `hold.released` must be signed by an active Auditor and an active Lab Manager with valid signatures, name the incident record, and be checked in Apply and in Rebuild. | Yes: a release signed by an analyst and an IO was saved by `Append` and lifted the hold. With the two prefixes added on a copy, all ledger and hold tests pass. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| N5 | `workflow/receipt.go:91-107`, `workflow/state.go:130` | An analyst can sign an `image` mismatch for a device never received or imaged. The step order says receipt first, then imaging. **Fix:** give `checkStep` the present state: `image` needs "received"; `seal` and `fingerprint` need "assigned". | Yes. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| N6 | `workflow/reseal.go:51-66` | Two items re-sealed in one block, or in two blocks, may carry the same new seal number, or the registered number of another item of the case. The check at return then cannot tell the two items apart. **Fix:** refuse a new number that is already a registered or new number in the case. | Yes, for two items in one block. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |
| N7 | `docs/07-product/user-guide.md:42`, `docs/00-project/glossary.md`, `learn/24-workflow-state-from-the-ledger.md` | The user guide says only the officer who registered the case can sign the return; after a change of IO it is the new IO. The glossary has no entry for "Not examined", "Kept", "Change of IO" or "Mismatch (item)". The learning file says there is no status column; there is one (`cases.status`, `items.status`), it only decides nothing. | Read only. | `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings` |

### Over-engineering: what to delete
- `workflow/receipt.go:68`: the fields `imaged` and `verified` of `entry` are never used; an image entry is stored in `registered` and `computed`.
- `workflow/priority.go:120-123`: the separate `cur.Held` branch. `Next`, two lines below, refuses a held case first and gives the same error.
- `workflow/priority.go:148-158`: `hasContentCheck`, once every action is checked (B2). The lists of actions in the comments at lines 24 and 78 are already out of date; delete them rather than update them.
- No new dependency and no interface with one implementation was added by this module.

### Test integrity
No test was weakened to pass. The changed tests follow recorded decisions: F4.2 fills in real acceptance data, F4.4, F4.5 and F4.7 replace short data once the data is checked, F4.8 records one corrected expectation, and F4.12 changes the "all kept" result for FR-WF-14 (D-27). Database, ledger and signatures are real in the tests; nothing under test is mocked, and no production code looks for test input. The gaps are missing tests, not false ones: the Apply tests send `case.resubmitted`, `item.reassigned`, `secret.revealed` and `record.corrected` only to be refused as session blocks, on a held case or on a closed case, never with wrong data or by the wrong officer; only comments by the right kind of user are tested; and no fixture has an unassigned item in a case under examination. These gaps let B1 to B4 through.

### Checked and found sound
- State, content and signature checks run under the ledger lock in the block's transaction. Two actions that race cannot both pass, and a refused action leaves no block and no row.
- One click for several cases is all or nothing.
- Self-review (FR-WF-11) is read from the blocks, so a change of role does not get round it.
- The release needs every item once, with the latest signed report.
- Analyst, IO, registered seal and fingerprint come from the ledger, not from the working rows.
- For the actions that have a content check, Rebuild repeats every check of Apply, with roles and certificates as at the block.
- A hold is checked before every other rule of the state machine. A malformed release leaves the hold in place.
- No migration was needed. No SQL is built from input, and nothing is logged.
- D-26 (an uploaded file is kept by a signed reason, not automatically at release) leaves a better record than the SDS; the SDS text should follow if the user agrees.

**Verdict: CHANGES REQUIRED (FAIL).** B1 to B5 are open.

## Security audit (security-auditor, Opus 5.6): FAIL
Scope: F4.1–F4.13. The attacks ran as throwaway tests in a scratch copy. `workflow.Apply` has no HTTP caller yet, so these are what M5 would have exposed, not live endpoints. The `security-review` skill was not run; the audit was made by hand against the auditor checklist.

**Main cause of S1–S4:** six actions were open in the rules table, but nothing checked their content (`case.resubmitted`, `item.reassigned`, `record.corrected`, `secret.revealed`, `comment.added`, `report.downloaded`).

### Blocking (all confirmed by running)
| # | file:line | Finding | Fix |
|---|---|---|---|
| S1 | `workflow/state.go:119,222` | An empty role list means "any role": a Super Admin and an Auditor saved signed corrections, a Super Admin a comment. Breaks CLAUDE.md §6 | An empty role list refuses; comments open to the four case roles only |
| S2 | `workflow/state.go:124` | An analyst with no item in the case sent another analyst's verified item back to "assigned"; row and ledger then disagree (= B4) | Refuse until built, then build it (F4.15) |
| S3 | `workflow/state.go:112,117,148` | Another IO resubmitted a case; an IO of no case saved a download; an analyst revealed another's item (= B2, B3) | Current-IO check for the download; refuse the other two until built (F4.14, F4.16) |
| S4 | `workflow/priority.go:128` | Rebuild accepted forged blocks with signature `AAAA` for the unchecked actions | Rebuild checks kind, signers, role, active user and signature of every case block |
| S5 | `workflow/review.go:26`, `workflow/apply.go` | An unsent approval signed for report version 1 was accepted later for version 2, never seen by the Team Lead. The signed time is compared with nothing (1999 was accepted) | The approval names each item's report; a signed time earlier than the case's last block, or over 11 minutes from saving, is refused |

### Non-blocking
| # | file:line | Finding | Fix |
|---|---|---|---|
| S6 | `workflow/apply.go:134` | A session action needs no real sign-in: any number above 0 passes. **Blocks the first M5 endpoint that saves a session action** | A permanent sign-in record number, taken from the server's own session and checked under the lock |
| S7 | `ledger/append.go:27` | Unchecked `Append` wrote hold blocks (= N4) | More refused prefixes |
| S8 | `workflow/state.go:122` | An item not assigned before the first receipt is stuck for ever (= B1) | Assign until release |
| S9 | `workflow/review.go:40` | After a role change, a person can decide on their own mismatch or their own case | Wider self-review rule |
| S10 | `workflow/reseal.go:59` | A space makes an old seal number "new"; one new seal for two items (= N6) | Strict seal characters; compare without letter case; unique in the case |
| S11 | `ledger/append.go` | A 20 MB comment was saved and slowed the ledger for everyone | Refuse content over 1 MB before the lock |
| S12 | `workflow/review.go` | A file changed on disk does not block the release. Planned as F6.8. **Blocks an M5 release or download without it** | Recalculate the fingerprints |
| S13 | `workflow/apply.go:119` | Working rows are trusted or overwritten, not compared with the ledger (read only). Planned for M6 | Compare the rows with the projection under the lock |

### Found sound
Joint signing of a change of IO; signatures on every checked action; replay and races; cases and marks read from the signed bytes; registered values read from the ledger; the hold through `Apply`; SQL parameters; no secrets in errors.

## Fixes, first round (2026-12-22)
Commit: `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings`.
- **Closed in code and tests, waiting for the re-audit:** B1 to B5, N1 to N7, S1, S4, S5, S7 to S11.
- **Built since, waiting for the re-audit:** S2 (F4.15) and the resubmission and PIN parts of S3 (F4.14, F4.16).
- **Corrections (F1.7) are built** (2026-12-22).
- **S6 built, waiting for the re-audit:** a session action must carry the number of a live sign-in of that officer.
- **Still open:** S12, before the first M5 endpoint that saves an action; S13, in M6.
- **Tests run:** `make test`, all Go packages and the web test passed.

## Second code review, with F1.6 and F1.7 (code-reviewer, 2026-12-22): one blocking finding, fixed
B1 to B5, N1 to N7 and S1 to S11 were checked again and are closed. S12 and S13 stay open as planned.

| # | Finding | State |
|---|---|---|
| R1 (blocking) | A person who is no longer an analyst could sign a change of analyst as the present analyst, also a Super Admin or an Auditor (`workflow/reassign.go`) | Fixed, with tests for live saving and rebuilding (D-41) |
| R2 | The IO could not download the report after the case closed | Fixed (D-41) |
| R3 | The rules table allowed corrections before acceptance and by more roles than the SDS; the check itself refused them | Fixed (D-41) |
| R4 | A damaged earlier block is reported as the officer's own wrong data | Open |
| R5 | `cases.Rebuild` gives uncorrected values; only tests call it | Open: delete it |
| R6 | The cost of an action grows with the square of the blocks of one case (400 corrections: 216 ms for one more, 41 s for a rebuild) | Open: read each block once, with F6.4 |
| R7 | A rebuild checks every user signature twice | Open, with F6.4 |
| R8 | Some refusal tests accept any error | Open: name the expected error |
| R9 | SDS row on uploaded files; "shipped" marks | SDS fixed; the marks are open |

Also open: smaller clean-ups named by the reviewer (`rule.varies`, duplicate readers, two long files). R4 to R9 come after F6.3–F6.5 are merged, because both change the same files. The second security audit follows.

## Second security audit, with F1.6 and F1.7 (security-auditor, 2026-12-22): FAIL, one blocking finding
S1 to S11 are closed, checked by attacks and by the committed tests. S12 (F6.8) and S13 stay open as planned; the download check must also run on each download after the case is closed.

| # | Finding | Decision |
|---|---|---|
| T1 (blocking) | The Auditor refuses an honest record that names a newer list of cancelled DSCs than it holds, and the whole feed then waits behind it (`auth/revocation.go`) | Such a record is stored and marked late; all other checks still run (D-43) |
| T2 | A signed time may lie 11 minutes in the future, so a signature can be held back for up to 22 minutes | More than 60 seconds in the future is refused |
| T3 | An invisible character counts as a reason; look-alike letters pass in device numbers | One visible letter or digit is needed; device numbers are plain letters and digits |
| T4 | After the Team Lead's approval a correction can still change what was approved; the screen and the second signer do not see the old value | Q10; the screens must show old and new value (F5.7) |
| T5 | The stored PIN shows its length | Filled up to a fixed length before encryption |
| T6 | SDS §3.1 says the record holds the fingerprint of the encrypted PIN; it does not | SDS corrected, limit stated |
| T7 | A PIN reveal reads the analyst again from the working row | With S13 |
| T8 | The server's database account can choose the number of a sign-in record | Right removed by a migration |
| T9 | A false receipt in the main database makes the feed skip a record | The receipt's signature is checked before it counts (F6.3, F6.9) |
| T10 | `318/2026` and `0318/2026` are two cases | Leading zeros and impossible years refused |
| T11 | A user change signed long ago is saved | The same time rule as for cases |
| T12 | Very many items in one case hold up everyone | A limit on the items of a case |

T1 to T3, T5, T8 and T10 to T12 are being fixed together with R4 to R8. M4 passes when T1 is fixed and checked again.

## Fixes, second round (2026-12-22)
- **Fixed, with tests:** T1, T2, T3, T5, T8, T10, T11, T12 and R4 to R8. T6: the SDS is corrected.
- **Speed (R6):** one more action on a case with 400 corrections went from about 600 ms to 85 ms; a rebuild of it from 70 s to 1.5 s, on a busy computer.
- **Open as planned:** S12 (F6.8), S13 and T7 (one ticket), T9 (F6.9), T4 (screens of F5.7, Q10), R9 ("shipped" marks).
- **Tests run:** all Go packages passed; the workflow package also with the race detector.

## Check of the fixes by the security auditor (2026-12-22): PASS
- **T1, T2, T3, T5, T8, T10, T11, T12 closed**, each tried by attack on a real database. R4 to R7: old and new code compared, no rule lost.
- **N1 (blocking for M6, not for M4):** the hourly full check looks only at signatures added since the last matching check (`auditor/fullcheck.go`). A list that reaches the Auditor later and cancels a DSC is not applied to blocks already checked. Someone who controls the main server and holds a cancelled DSC could use this. Fix: check all signatures again when the lists have changed, and refuse a certificate cancelled at or before the saving even if the list was issued later (SDS §3.6).
- **N2:** a late mark is written in the receipt, but no alert is stored (SDS §3.6 asks for one).
- **N3:** invisible characters inside a text still pass, and the free fields of an item accept look-alike letters.
- **For F6.11:** the rebuild accepts a stored hold block without looking at its time, role or signatures.
- **Not checked:** T4, T7, T9, S12, S13, R9; the web addresses and screens.
- **Fixed on 2026-12-23, tests passed:** N1, N2, N3, S13, T7. S12 and T9 were closed by F6.8 and F6.9. They are looked at again in the M6 review.
