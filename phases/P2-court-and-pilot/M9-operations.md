# M9 · Operations

**Phase:** [Phase 2 · Court and pilot](README.md) · **Build step:** B6 Pilot

## What it is
Running the system safely on real hardware: recorded admin access, tested backups and restore, and proof of speed under load.

## Where
- **Code:** `deploy/` (to be created), gateway configuration
- **Read first:** `docs/02-architecture/architecture.md` §9; ADR-005; `learn/07`, `learn/08`
- **Exit test:** Restore drill passes; 50 users get pages in under 2 seconds.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ⬜ | F9.1 | Access gateway: admin server and database access only through it, recordings copied to the Auditor | FR-GW-01 | Direct admin access is refused | — |
| ⬜ | F9.2 | Nightly encrypted backup and a tested restore drill | NFR-AVL-01 | Restore drill passes | — |
| ⬜ | F9.3 | Load test: 50 simultaneous users | NFR-PERF-01 | Pages under 2 s, including the check on open | — |
| ⬜ | F9.4 | Hardware installation guide (Option 1, two servers) | — | Followed on a clean machine | — |

## Module review
- Code review: not run
- Security audit: not run

## Notes
_None yet._
