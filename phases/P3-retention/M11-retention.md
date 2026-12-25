# M11 · Retention

**Phase:** [Phase 3 · Retention](README.md) · **Build step:** B7 Retention

## What it is
A retention period for each case, and erasure of files only after that period or on a court order, with two signatures.

## Where
- **Code:** `server/internal/cases/`, `server/internal/storage/`
- **Read first:** SDS §2.6 (later tables); NIST SP 800-88
- **Exit test:** Erasure with one signature is refused; the ledger record and fingerprints stay.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F11.1 | Retention period kept for each case | FR-RET-02 | Period shown and in the block | `feat(cases): the Lab Manager signs the retention period of a case, which is never shortened (FR-RET-02)` |
| ✅ | F11.2 | Erasure of files only after the period or on a court order, with two signatures (NIST SP 800-88) | FR-RET-02 | One signature is refused; ledger and fingerprints stay | `feat(cases): files of a case are erased only on an order with two signatures, and only when every case that names them is erased (FR-RET-02)` |

## Module review
- Code review: 2026-12-24, all 12 findings fixed ([record](../../docs/08-reviews/M11-retention.md))
- Security audit: 2026-12-24, one blocking finding; all 7 findings fixed on 2026-12-25

## Notes
- Decisions: D-67, ADR-037. Questions: Q34, Q35.
- For the audit: the order of the checks and the removal under the ledger lock; what the Auditor excuses; the mark file and the lock with the nightly copy.
