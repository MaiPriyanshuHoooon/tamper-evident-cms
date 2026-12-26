# E · Final acceptance

**Phase:** [End phase · Final acceptance and handover](README.md) · **Build step:** —

## What it is
Checks the finished system as a whole, not feature by feature.

## Where
- **Code:** Whole repository
- **Read first:** `docs/05-delivery/mvp.md` §3, `docs/07-product/technical-specification.md`
- **Exit test:** All rows ticked.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | E.1 | Every SRS requirement has a passing test (traceability table in `docs/08-reviews/`) | — | No requirement without a test (6 can only be proven by an inspection on the installed system; the table names them) | `docs(review): the acceptance run, the load test and the 10 GB file are measured and recorded` |
| ✅ | E.2 | Full MVP acceptance scenario re-run end to end | — | All 13 steps pass | `docs(review): the acceptance run, the load test and the 10 GB file are measured and recorded` |
| ✅ | E.3 | Whole-system code review and security audit | — | No open blocking finding | `docs(review): record the code review and the security audit of the whole system` |
| ✅ | E.4 | Documents true: technical specification all shipped, user guide, glossary, `learn/` | — | `tools/check_gaps.py` passes | `docs(spec): the technical specification states what is built and measured` |
| ✅ | E.5 | Reference PDFs rebuilt with the new name (needs the user's approval first) | — | Logged in *Decisions to confirm* | `docs(reference): the PDFs and the screen pictures carry the name of the system` |
| ⬜ | E.6 | Install from the guide on a clean machine; tag `v1.0` | — | Tag pushed | — |
| ⬜ | E.7 | Priyanshu's final review of `REVIEW.md` | — | Every entry ticked | — |

## Module review
- Code review (E.3, the whole system): 2026-12-26, PASS with no blocking finding ([record](../../docs/08-reviews/E-whole-system.md))
- Security audit (E.3, the whole system): 2026-12-26, two blocking findings, fixed; the fixes were not audited a second time ([record](../../docs/08-reviews/E-whole-system.md))

## Notes
_None yet._
