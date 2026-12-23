# M8 · Court package

**Phase:** [Phase 2 · Court and pilot](README.md) · **Build step:** B5 Court package

## What it is
Everything a court or the defence needs to check one case without trusting the laboratory's servers: the report, custody timeline, case blocks with proofs, incidents and the Section 63 (or 65B) certificate.

## Where
- **Code:** `server/internal/courtpkg/`, `server/cmd/cms-verify/`
- **Read first:** SDS §4 (case tree), §11; gap register (court rows)
- **Exit test:** The package verifies on a clean PC; a package with one block removed fails.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F8.1 | Case Merkle tree over each case's block codes | FR-MRK-03 | Case root verifies | `feat(courtpkg): case Merkle tree and audit paths that reuse subtree hashes` |
| ✅ | F8.2 | Case block count signed by the Auditor, so a missing block is visible | FR-CRT-05 | Removing one block fails the check | `feat(auditor): signed statement of a case with its checkpoint and audit paths` |
| 🟡 | F8.3 | Court package export with every incident printed | FR-CRT-01, FR-ALR-05 | Package has all parts of FR-CRT-01 | `feat(courtpkg): export of the court package for a released case` |
| ⬜ | F8.4 | Certificate pre-filled: BSA s.63 Parts A and B, or s.65B for older matters | FR-CRT-02 | Right law chosen from the case's “pending before” field | — |
| ⬜ | F8.5 | Court wording: “hash-chained, add-only ledger with an independent auditor”, nothing more | FR-CRT-04 | `tools/check_gaps.py` finds no over-claim | — |
| ⬜ | F8.6 | Revocation lists brought in on removable media as a two-person step | FR-SIG-03 | Warning when the newest list is over 7 days old | — |
| ✅ | F8.7 | `cms-verify`: offline verifier, one program file | FR-VER-01 | Verifies on a clean PC with no network | `feat(verify): offline verifier cms-verify for court packages` |

## Module review
- Code review: not run
- Security audit: not run

## Notes
- **F8.3, 2026-12-23:** the server makes the package. **Still open:** the web address and the button; a full check asked for at once when a new record is in no checkpoint yet.
- **F8.7:** tried on Linux without a network. The Windows program is built but was never run.
- **For the module review:** the verifier uses no database or network, but its file still contains such code that it never calls; it does not repeat the checks of the content of each step, and it ties an unsigned step (a comment) to no person; a very large single case (over 3,000 records) made the test set-up very slow, cause not found (look at it with F9.3).
