# ADR-039: The validation record is a printed document that people sign, not an action in the system

**Status:** Proposed 2026-12-24.

## Context
- The system must be validated before it is used for casework: requirements, tests run, results, signed (FR-LAB-07, ISO/IEC 17025 clause 7.11, gap S-14).
- The documents name no signer and no way of signing. The design listed a table for it, and the screen list named a screen, neither of them described.
- The record is about a version of the software. It is made before that version is used, also before the first installation has any officer.

## Decision
- **A document outside the ledger.** `make validation-record` writes one page, which is printed and signed on paper: by who ran the tests, who checked, and the Lab Manager who approves the system for casework.
- **No action, table or screen is built.** The record is not a case record, and no requirement asks for a block.
- **Made from a real run.** `tools/validation_record.py` runs the tests and writes down the commit. It refuses results of another commit and result files that changed afterwards, and reads no result file that `run.json` does not list. A test that failed, was skipped or was not run is never shown as passed.
- **The acceptance run and the load test are part of the run** (added 2026-12-26). They are not in `make test`, so the tool starts each on its own, after the other Go tests and never beside them. Their results count as those of every other test, and their lines are kept with the record.
- **What no test shows** is written by hand in `tools/validation_by_hand.json`, with the date and where it is written down. A requirement with an open part is not shown as passed.
- **The result files are kept with the record.** It prints the SHA-256 of each, and of `run.json`, which lists them. The tool cannot tell whether `run.json` was changed.

| Way | Why chosen or not |
|---|---|
| Printed page, signed by hand | **Chosen.** It meets "record exists and is signed", needs no new code in the system, and can be signed before the first installation |
| The same page, signed with a DSC outside the system | Possible without any change, if the laboratory prefers it |
| A signed action in the ledger | Not asked for. It would need a new action, rules of the Auditor, a screen, and an installed system before the approval to use it |

## Consequences
- The system cannot tell whether the record was signed. The laboratory keeps the paper.
- A new release needs a new record.
- The hashes of the result files show that they are the ones that were signed for. They do not stop the person who runs the tool from forging results; the signatures of people answer for that.
