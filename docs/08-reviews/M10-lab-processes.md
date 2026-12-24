# M10: review record

F10.1 (acting officers), F10.2 (reopening and amended reports), F10.3 (figures), F10.4 (the tool that makes the validation record).

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 6138383, 2026-12-24)
"Run" means shown with a small test. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `courtpkg/export.go`, `users/acting.go`, `users/partial.go` | A genuine court package can fail in `cms-verify`: when an appointment was ended early and the same officer was appointed for another one, the package lacks the records of the early end. | Run | `fix(court): a package holds the early end of each appointment it holds (M10 review C1)` |
| C2 | Should fix | `workflow/history.go` | Naming another analyst for re-sealing also moves the right to sign the amended report, to someone who never examined the item. The dashboards say the opposite. | Run | `fix(workflow): a reopening takes an item back from the analyst named only to re-seal it (M10 review C2)` |
| C3 | Should fix | `tools/validation_record.py`, `validation_by_hand.json` | The validation record can say "Passed" for the dashboards without the test of the pages that the SRS asks for. | Run | `fix(validation): a check of pages or of a part without its test is not shown as passed (M10 review C3)` |
| C4 | Minor | `api/timeline.go` | After an amended release of a closed or re-sealed case, the download is not listed as still to do. | Run and read | `fix(timeline): the download of the latest release stays a step to do (M10 review C4)` |
| C5 | Minor | `api/acting.go` | An appointment that waits for confirmation is not listed. | Read | `fix(acting): a proposal that waits for confirmation is listed as waiting (M10 review C5)` |
| C6 | Minor | `workflow/figures.go` | One damaged record stops the figures, which is right, but the page does not say why. | Run | `fix(figures): the page says why there are no figures when a record is damaged (M10 review C6)` |
| C7 | Minor | `tools/validation_record.py` | `run.json` itself is not protected by the check for changed results. | Read | `fix(validation): the record prints the fingerprint of run.json and says what it does not protect (M10 review C7)` |
| C8 | Minor | A test name, user guide, gap register | Four texts are wrong or out of date. | Read | `docs(m10): correct a test name, the user guide and the gap register (M10 review C8)` |
| C9 | Minor | `workflow/reopen.go`, `api/acting.go` | Two places do work that is not needed. | Read | `refactor(acting): read no appointment or earlier report that cannot matter (M10 review C9)` |

### The notes left open before
- `GET /api/acting` does not check signatures: true, and acceptable. It is a list and gives no right.
- Two reopenings at the same time: correct. Of eight at once, one was saved.
- An analyst who cannot sign blocks a reopened case: true, and a decision for Priyanshu (Q26).
- The others are C4, C5 and C6.

### What is good and must stay
- The main server, the rebuild and the Auditor judge a record with the same code.
- The rights of an acting officer run from the confirmation to midnight of the last day, Indian time. An officer cannot approve the own work by acting.
- The first report stays, and every released version is in the court package.
- A test that failed, was skipped or was not run is never shown as passed.

### Not checked
Web tests, a real run of `make validation-record`, and speed on a large ledger.

### After the fixes (2026-12-24)
- C1: the other records of a signer (role change, new certificate, deactivation, replaced Lab Manager) were looked at by reading only. No other gap was found.
- C3: FR-ITEM-04 and FR-ITEM-05 are now open entries in `tools/validation_by_hand.json`.
- C4: a case closed after its first release without a download still shows nothing left, as an earlier test asks. A re-sealed case, or one closed after an amended release, lists the download.
- C8: the gap register keeps "Planned" for G-21, G-32 and G-37. By its legend the word means "designed now, built in a later phase".

## Security audit (security-auditor, Opus 5.6): PASS (read at e2a828f, 2026-12-24)
No blocking finding.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| S1 | Should fix | `workflow/report.go`, `reopen.go` | A file signed before the reopening passes as the new report: the report of another item, or the old tool log. Three persons sign it and its fingerprint shows the repetition. | Run | `fix(workflow): a report or log signed before the reopening is no new report file (M10 audit S1)` |
| S2 | Should fix | `workflow/review.go` | An analyst who signed a difference on an item can approve the technical review of that case as acting Team Lead. | Run | `fix(workflow): whoever signed a difference on an item does no technical review of that case (M10 audit S2)` |
| S3 | Should fix | `courtpkg/certificate.go` | The certificate alone does not say that the case is reopened, or which version of a report is the current one. | Run | `fix(court): the certificate says that a case was reopened and which report version is current (M10 audit S3)` |
| S4 | Should fix | `tools/validation_record.py` | A result file of the web tests that the run did not make is believed. | Run | `fix(validation): a web report that the run did not list is not read (M10 audit S4)` |
| S5 | Minor | `tools/validation_record.py` | Two tests of one name can hide a skipped one. No such pair exists today. | Run | `fix(validation): the worst result of tests with one name counts (M10 audit S5)` |
| S6 | Minor | `users/acting.go`, ADR-035 | Someone who can add rows to the ledger table and has two valid DSCs can forge an appointment by first forging two users. The Auditor should refuse the rows. The text says that forged rows give no rights. | Read | `fix(acting): an appointment gives rights only when every user block behind it is signed (M10 audit S6)` |
| S7 | Minor | `api/figures.go`, `workflow/acting.go` | Slow requests: the figures of 1,000 cases took 8.9 s on a very busy machine, and appointments are looked up several times in one request. | Run and read | `perf(api): the figures are worked out for one request at a time, and one request reads an appointment once (M10 audit S7)` |
| S8 | Minor | `api/timeline.go`, `api/api.go` | The audit log does not name the role acted in when a case is opened, and does not record the use of the figures. | Read | `fix(audit): the entry of an opened case names the role acted in, and the figures are logged (M10 audit S8)` |

**What holds:** two persons are always needed for an appointment, and neither can be the one who gains; rights cannot be backdated; administrators cannot act for anyone; an author cannot approve the own report by acting; every released version stays in the court package; the validation record refuses changed results.

**Not checked:** the web pages, a real run of `make validation-record`, speed on a quiet machine.

### After the fixes of the audit (2026-12-24)
- S1: a report or log signed before the reopening is refused as the new report file, and an earlier report is refused in any place. **An unchanged tool log may be named again as the log** (D-72).
- S7: one month with 1,000 cases still takes seconds to count (2.95 s on a busy machine, without reading the database). Only one request is counted at a time now.
- Not tried: whether the Auditor reports forged rows for users.
