# Phase 3 · Retention

How long evidence files are kept, and how they are erased safely. The ledger record and the fingerprints always stay, so the record still proves what was held.

**Build steps:** B7 · **SRS phase:** P3

**Ready when:** Erasure with one signature is refused, and the ledger still proves what was held.

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

## Modules

| Status | Module | Build step | Features | Exit test |
|---|---|---|---|---|
| 🟡 | [M11 Retention](M11-retention.md) | B7 Retention | 2 | Erasure with one signature is refused; the ledger record and fingerprints stay. |

At the end of each module: code-reviewer, then security-auditor, fixes, and the record in `docs/08-reviews/` and `REVIEW.md` → *Module reviews*.
