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
| ✅ | F8.3 | Court package export with every incident printed | FR-CRT-01, FR-ALR-05 | Package has all parts of FR-CRT-01 | `feat(courtpkg): export of the court package for a released case` |
| ✅ | F8.4 | Certificate pre-filled: BSA s.63 Parts A and B, or s.65B for older matters | FR-CRT-02 | Right law chosen from the case's “pending before” field | `feat(courtpkg): certificate of the court package, filled in from the signed records and compared by cms-verify` |
| ✅ | F8.5 | Court wording: “hash-chained, add-only ledger with an independent auditor”, nothing more | FR-CRT-04 | `tools/check_gaps.py` finds no over-claim | `feat(tools): check_gaps refuses a court text that claims more than a hash-chained, add-only ledger, run by make test` |
| ✅ | F8.6 | Revocation lists brought in on removable media as a two-person step | FR-SIG-03 | Warning when the newest list is over 7 days old | `feat(revocation): a new list of cancelled certificates is imported by two officers, and an old list is warned of` |
| ✅ | F8.7 | `cms-verify`: offline verifier, one program file | FR-VER-01 | Verifies on a clean PC with no network | `feat(verify): offline verifier cms-verify for court packages` |
| ✅ | F8.8 | The certificate takes the wording of the Schedule of the Act (section 63, Parts A and B) and of section 65B (D-79) | — | The words agree with two published copies of the Act; it still says that a law officer has to look at it | `feat(courtpkg): the certificate is in the words of the Schedule of the Act and of section 65B (F8.8)` |
| ✅ | F8.9 | Lists of cancelled DSCs of the kinds that the rules for Indian authorities allow are taken; a list for one kind of certificate is never used for the other (Q31, D-79) | — | A list for user certificates only is taken for officers and never for an authority | `feat(revocation): a list for user certificates or authority certificates only is taken and used for its own kind (F8.9)` |

## Module review
- Code review: three blocking findings, being fixed (`docs/08-reviews/M8-court-package.md`)
- Security audit: one blocking finding, fixed; PASS (`docs/08-reviews/M8-court-package.md`)

## Notes
- **F8.3 to F8.6 finished, 2026-12-23.** Tried with the built programs, software tokens and a browser. Not tried: a 65B case in the browser, printing on paper, a list past its next update, a list from an intermediate authority, a court package after an import.
- **F8.4:** the certificate stays a draft with marked blanks until Q21 is answered.
- **F8.6, for the module review:** the warning goes by the name of the authority, so a retired authority would be warned of for ever; the Super Admin who tries to sign second is told "no longer waiting"; a refused download opens as a plain text page.
- **F8.7:** tried on Linux without a network. The Windows program is built but was never run.
- **For the module review:** the verifier uses no database or network, but its file still contains such code that it never calls; it does not repeat the checks of the content of each step, and it ties an unsigned step (a comment) to no person; a very large single case (over 3,000 records) made the test set-up very slow, cause not found (look at it with F9.3).
