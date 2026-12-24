# M10: review record

F10.1 (acting officers), F10.2 (reopening and amended reports), F10.3 (figures), F10.4 (the tool that makes the validation record).

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 6138383, 2026-12-24)
"Run" means shown with a small test. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `courtpkg/export.go`, `users/acting.go`, `users/partial.go` | A genuine court package can fail in `cms-verify`: when an appointment was ended early and the same officer was appointed for another one, the package lacks the records of the early end. | Run | open |
| C2 | Should fix | `workflow/history.go` | Naming another analyst for re-sealing also moves the right to sign the amended report, to someone who never examined the item. The dashboards say the opposite. | Run | open |
| C3 | Should fix | `tools/validation_record.py`, `validation_by_hand.json` | The validation record can say "Passed" for the dashboards without the test of the pages that the SRS asks for. | Run | open |
| C4 | Minor | `api/timeline.go` | After an amended release of a closed or re-sealed case, the download is not listed as still to do. | Run and read | open |
| C5 | Minor | `api/acting.go` | An appointment that waits for confirmation is not listed. | Read | open |
| C6 | Minor | `workflow/figures.go` | One damaged record stops the figures, which is right, but the page does not say why. | Run | open |
| C7 | Minor | `tools/validation_record.py` | `run.json` itself is not protected by the check for changed results. | Read | open |
| C8 | Minor | A test name, user guide, gap register | Four texts are wrong or out of date. | Read | open |
| C9 | Minor | `workflow/reopen.go`, `api/acting.go` | Two places do work that is not needed. | Read | open |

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
