# Features added after the module reviews: review record

One code review and one security audit of all of them together: F2.10, F4.17 to F4.22, F5.10 to F5.20, F6.19 to F6.21, F8.8, F8.9, F9.6, F9.7, F10.6 to F10.9. Decisions D-68 to D-82, ADR-044 to ADR-055.

## Code review (code-reviewer, two parts): CHANGES REQUIRED (read at bbb49ba, 2026-12-26)
F6.21 (change of the Auditor's key) and F5.19 (screens in Hindi) were not built yet at this commit. They are reviewed with the security audit.
"Run" means shown with a small test. "Read" means read in the code.

### Part A: evidence
| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| A1 | **Blocking** | `workflow/review.go` | In a reopened case an analyst who was replaced before the report could review the case: such an analyst signs no receipt, and only receipts were looked at. | Run | `fix(workflow): whoever was named analyst of a reopened item does not review the case` |
| A2 | **Blocking** | `auditor/filecheck.go` | After a hold that ended by itself, a lawful erasure was reported as missing files, and the cases were held again. | Run | `fix(auditor): a hold that ended by itself does not make a lawful erasure a loss of files` |
| A3 | Minor | `auditor/verify.go` | A check of one case is shown as finished before its entry is stored. Likely cause of the F6.19 test that failed once. | Read | `fix(auditor): a check of one case is shown as finished only after its entry is stored` |
| A4 | Minor | F4.19, F4.20, F4.21 | Stricter rules carry no mark, so a ledger from an older version can be refused. No real ledger exists yet. | Read | `docs(adr): ledgers from versions before 1.0 are not supported after the stricter rules` |
| A5 | Minor | `courtpkg/certificate.go` | A second broken seal of the same item replaces the first one in the certificate. The ledger keeps both. | Read | `fix(courtpkg): the certificate keeps every broken seal of an item with its decision` |

- A1: `cms-verify` does not judge who may review, neither before nor after the fix. The main server and the Auditor do. The text of FR-WF-11 in the SRS now names this case.

### Part B: access, screens and tools
| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `demo/serve.go` | The demo names no folder for uploads in parts, so it uses that of the real system. | Read | `fix(demo): the demo's large files wait in its own folder, not in that of an installation` |
| B2 | **Blocking** | `api/handover.go` | A printed receipt says "Corrected afterwards" of a correction made before the hand-over. | Run | `fix(receipt): call only corrections made after the hand-over corrected afterwards` |
| B3 | Minor | `api/reminders.go` | A reminder can name a review that the officer may not do. | Run | `fix(reminders): no reminder of a review that the officer may not take` |
| B4 | Minor | `api/reminders.go` | Finished cases with a past due date are read each time. | Read | `fix(reminders): finished cases are not read for their past due dates` |
| B5 | Minor | `partial/partial.go` | An upload begins again when the new case was saved as a draft in between. | Run | `fix(files): saving a new case as a draft does not begin its upload again` |
| B6 | Minor | `partial/partial.go` | One officer can take the room of all large uploads for a day. | Run | `fix(files): an upload with nothing sent ends after an hour and Stop drops the half-sent file`, `fix(files): one officer may state at most 40 GiB of unfinished uploads` |
| B7 | Minor | `cms-setup/station.go` | A half-written note of what was installed stops both install and remove. | Run | `fix(signer): the set-up writes its record whole or not at all` |
| B8 | Minor | `cms-setup/station.go` | Remove says "Nothing is installed" when only the folder is gone. | Read | `fix(signer): remove says what may be left when the program folder is gone` |
| B9 | Minor | `api/accounts.go` | The page reads more blocks than it needs at each opening. | Read | `fix(auth): who am I reads no block older than the sign-in before` |
| B10 | Known point | `api/reminders.go` | The end date of a DSC is known only of officers who have signed. It is now kept at sign-in (D-82). | — | `fix(reminders): the end date of a DSC is kept at sign-in, not read from the ledger (D-82)` |

### Found in order
- Old backups: no way was found to remove the only good one or to run on a wrong folder.
- The demo: no way was found to the database or the evidence of a real installation.
- Uploads in parts: no lost or wrong bytes were found.
- Search, lists and receipts follow the rule of opening a case.

### Not checked
Windows, systemd, a real token, a real revocation list, the wording of the certificate against the Gazette (done by the orchestrator, F8.8), and order of locks under load.
