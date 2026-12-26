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

## Security audit (security-auditor): BLOCKED (read at 9d89b1c, 2026-12-26) → fixed
It covers the correctness of F6.21 and F5.19 too, which were built after the code review.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| S1 | **Blocking** | `auditor/auditor.go` | With a stolen Auditor key that still counts and control of the main server, a change of key that no officer signed was stored: a record sent with an old receipt was not judged again. | Run | `fix(auditor): judge a record sent with this server's receipt before storing it, so a stolen key brings in nothing (ADR-049)` |
| S2 | **Blocking** | `backup/drill.go`, `auditor/auditlog.go` | The restore drill followed a change for a "stolen" key inside the backup without checking the officers, so a rewritten ledger with a foreign key passed. | Run | `fix(backup): the restore drill follows no change for a lost or stolen key, it is given the new key (ADR-049)` |
| S3 | Should fix | `auditor/incident.go` | A signed change of key that no longer stands was still taken on arrival. | Run | `fix(auditor): refuse a change of key that no longer stands, and a planned one while a record waits for its receipt (ADR-049)` |
| S4 | Should fix | `auditor/keychange.go`, guide 9a | After a planned change during a hold, held records could never get a receipt once the old key was destroyed. | Run | `fix(auditor): refuse a change of key that no longer stands, and a planned one while a record waits for its receipt (ADR-049)`, `fix(workflow): save a planned change of key only when every earlier record has its receipt, so a hold cannot stop the ledger (ADR-049)` |
| S5 | Should fix | `auditor/userwatch.go` | No alert when a new certificate is followed by a factor that its holder renewed alone. | Read | `fix(auditor): alert on a new password or authenticator set within 7 days of a new certificate (FR-ADM-04)` |
| S6 | Minor | `web/src/help.tsx` | Help told the analyst not to record a broken seal. | Read | `fix(web): Help tells the analyst to record a broken seal and wait, not to leave the item unreceived (D-77)` |

### Found in order
- Search, counts, reminders and the pages of the admin roles tell nothing of a case that the officer may not open.
- Uploads in parts: no path from a name, no use of another officer's upload; the stored file is the one whose fingerprint was stated.
- A stolen password with a stolen session is not enough to renew a factor.
- The demo listens on its own computer only and is not in the release. No secret was found in the repository.
- The Hindi: no reversed meaning was found; nothing that is signed is shown translated.

### Limits that stay
- After a restore of the Auditor server, a list of cancelled DSCs that is dated before a record but was loaded after it can refuse that record when it is sent again.
- If a change for a lost key is saved and the old key is brought back within the same seconds, the ledger stops there.
- A holder of a stolen Auditor key can still make a hold. It lifts nothing.

### Not checked
Windows, systemd, a real token, a real list of cancelled DSCs, and locks under load.
