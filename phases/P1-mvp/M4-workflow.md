# M4 · Workflow (steps 3–12)

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B3 Workflow

## What it is
The 12-step state machine, kept per item for steps 5–7 and 11–12. Every action is exactly one block in the same transaction. Custody and decision actions carry a DSC signature; the report download and comments are session actions (ADR-014).

## Where
- **Code:** `server/internal/workflow/`
- **Read first:** SDS §10 (state machine); `docs/02-architecture/architecture.md` §1; ADR-010, ADR-014
- **Exit test:** MVP scenario steps 2, 3 and 12.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F4.1 | 12-step state machine; out-of-order actions refused; one block per action in the same transaction | FR-WF-01, FR-WF-09 | Every out-of-order action is refused; no action without a block | `feat(workflow): 12-step state machine worked out from the ledger, one block per action` |
| ✅ | F4.2 | Lab Manager acceptance check (seals, documents, condition), handed over / received by, accept or reject with reason | FR-WF-02 | Reject needs a reason; both outcomes are blocks | `feat(workflow): Lab Manager acceptance check with arrival condition, reject with reason; roles per action` |
| ✅ | F4.3 | Priority Critical / Urgent / Routine, with the IO's request kept beside it | FR-WF-03 | Both priorities shown | `feat(workflow): approved priority and arrival condition written from the acceptance block; workflow rebuild` |
| ✅ | F4.4 | Assign an analyst to each item; one click may cover items of several cases, one block per case | FR-WF-04 | Items of one case go to different analysts | `feat(workflow): assign an analyst to each item; one click covers several cases, one block per case, all or nothing` |
| ✅ | F4.5 | Receipt, seal and fingerprint check in one signature; device image fingerprints in a second block | FR-WF-05 | Mismatch is refused and flagged | `feat(workflow): receipt with seal and fingerprint check, imaging fingerprints, signed mismatch record` |
| ✅ | F4.6 | Lab Manager signs an item “Not examined” after a fingerprint mismatch | FR-WF-17 | Counts as finished for the technical review | `feat(workflow): Lab Manager signs items "Not examined" after a mismatch, with a reason each` |
| ✅ | F4.7 | Report per item naming the tool and version, with the tool's log, DSC-signed | FR-WF-06 | Report without tool/version is refused | `feat(workflow): signed report per item naming tool and version, with the tool's log` |
| ✅ | F4.8 | Technical review only when every item is reported; no self-review; technical and final review with returns | FR-WF-07, FR-WF-11, FR-WF-12 | MVP scenario step 3 passes | `feat(workflow): technical and final review with returns; no one reviews their own work` |
| ✅ | F4.9 | Release of all item reports to the IO as one case report | FR-WF-08 | One release block | `feat(workflow): one signed release of the latest report of every item to the IO` |
| ✅ | F4.10 | A case on hold refuses every workflow action | FR-WF-10 | Every action on a held case is refused | `feat(workflow): a held case refuses every workflow action until a two-signature release` |
| ✅ | F4.11 | Step 11: re-seal each item with new seal number, impression, condition and photograph | FR-WF-13 | Re-seal is a signed block | `feat(workflow): re-seal each item with a new seal, impression and condition; Lab Manager may keep an item with a reason` |
| ✅ | F4.12 | Step 12: IO signs for each returned item; case closes | FR-WF-14 | MVP scenario step 12 passes | `feat(workflow): IO signs for each returned item against its new seal; case closes when every item is back or kept` |
| ✅ | F4.13 | Change of IO; re-sealing given to another analyst when the first is absent | FR-WF-18 | Both changes are signed blocks | `feat(workflow): Lab Manager and new IO jointly sign a change of IO; Team Lead names another analyst for re-sealing` |
| ✅ | F4.14 | A rejected case is corrected and submitted again by its IO, with the full registration data; the latest version counts | FR-WF-02, SDS §3.5 | Another IO is refused; rows and receipts use the new version | `feat(workflow): resubmit a rejected case, change the analyst, show a lock PIN only through a signed block` |
| ✅ | F4.15 | Change of analyst: Team Lead alone before receipt; after it, both analysts sign too, or the reason for the absence is given | FR-WF-04 | The new analyst is in charge in ledger and rows; an analyst alone is refused | `feat(workflow): resubmit a rejected case, change the analyst, show a lock PIN only through a signed block` |
| ✅ | F4.16 | Lock PIN shown only through a signed `secret.revealed` block, by the item's analyst | SDS §9 (requirement listed at M3 F3.9) | No block, no PIN; another analyst is refused | `feat(workflow): resubmit a rejected case, change the analyst, show a lock PIN only through a signed block` |
| ✅ | F4.17 | Uploaded files count as kept with the release of the case (Q4, D-76) | — | A case with only uploaded files closes with the release | `feat(workflow): uploaded files are kept with the release of the case, under the Lab Manager's release signature (F4.17, D-76)` |
| ✅ | F4.18 | FIR number, dates, sections, court and police station can be corrected with the second signature of the Lab Manager (Q8, D-76) | — | One signature is refused; the old and the new value are shown | `feat(workflow): the legal details of a case are corrected with the Lab Manager's second signature (F4.18, D-76)` |
| ✅ | F4.19 | A correction of a device's identity or of the exam required after the technical review sends the case back to the Team Lead (Q10, D-77) | — | No release before the new review; a corrected note changes nothing | `feat(workflow): a correction of a device's identity or of the examination asked sends the case back to the Team Lead (F4.19, D-77)` |
| ✅ | F4.20 | Whoever was the analyst of an item before may not approve its report (Q11, D-77) | — | Refused by the main server and the Auditor | `feat(workflow): whoever was the analyst of an item does not review its case (F4.20)` |
| ✅ | F4.21 | The analyst records a broken seal with the right number, with a photograph and a note; the Lab Manager decides (Q17, D-77) | — | No imaging before the decision; both records are signed | `feat(workflow): a broken seal at receipt waits for the Lab Manager (F4.21)` |
| ✅ | F4.22 | Printed receipt with a QR code when an item is handed in and when it is returned (I4, D-80) | — | The page shows the item, its fingerprint and the signers; the code leads to the check of the receipt | `feat(custody): printed receipt with a QR code for items handed in and returned (F4.22)` |

## Module review
- Code review: PASS on 2026-12-22, after 5 blocking findings (B1–B5) and one more in the second review were fixed. Record: [`docs/08-reviews/M4-workflow.md`](../../docs/08-reviews/M4-workflow.md)
- Security audit: PASS on 2026-12-22, after S1–S5 and T1 were fixed. Open, not blocking M4: S12 (F6.8), S13 and T7 (own ticket), T9 (F6.9), N3 (own ticket).

## Notes
- F4.1: transitions the SDS leaves open are D-16. Roles per action start with F4.2.
- F4.2: acceptance fields are D-17. The arrival condition is written to `items.condition_arrived` by F4.3.
- F4.3: `workflow.Rebuild` is the full rebuild from now on (registrations + workflow decisions); D-18.
- F4.4: block shape and the all-or-nothing click are D-19.
- F4.5: block fields and the "refused and flagged" reading are D-20.
- F4.6: D-21.
- F4.7: D-22.
- F4.8: D-23.
- F4.9: D-24.
- F4.10: D-25; the release check by role and signature is M6.
- F4.11: D-26 (uploaded files at release differ from the SDS).
- F4.12: D-27.
- F4.13: D-28.
- F4.14–F4.16 were added on 2026-12-22: the reviews showed that these actions were open in the state machine but never built. They were refused until built. D-29, D-33, D-36.
