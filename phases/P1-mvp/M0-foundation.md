# M0 · Foundation

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B0 Setup

## What it is
Sets up the project so every later feature has a place to live and a test to run. The database itself refuses any change to a ledger block, and a test proves the system makes no outside network connection.

## Where
- **Code:** `server/` (Go module, `cmd/`, `internal/db/`), `web/` (Vite + React + TypeScript), `Makefile`
- **Read first:** SDS §1 (code layout), §2.1, §2.7 (database accounts)
- **Exit test:** `make test` runs; an `UPDATE` on a ledger table fails; no outside connection is made.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F0.1 | Repository layout as in SDS §1: Go module, `cmd/cms-server`, `cmd/cms-auditor`, Vite React app | — | `go build ./...` and `npm run build` succeed | `feat(foundation): Go module, server and auditor commands, Vite React app` |
| ✅ | F0.2 | PostgreSQL for tests (Docker, or a local install where Docker is missing) and a migrations runner | — | Tests create a clean database and apply migrations | `feat(db): test PostgreSQL script, migrations runner, ledger tables` |
| ✅ | F0.3 | `make test`: one command runs Go and web tests | — | `make test` runs an empty suite and exits 0 | `feat(build): make test runs Go and web tests against the test database` |
| ✅ | F0.4 | Add-only grants on ledger tables; no person can sign in as the table owner | FR-LED-03 | `UPDATE`/`DELETE` on a ledger table fails for every account | `feat(db): database accounts, add-only rights and triggers on ledger tables` |
| ✅ | F0.5 | Test that no outside network connection is made at run time | NFR-OPS-01 | Test fails if any program dials a non-internal address | `test(netcheck): trace every program and fail on any outside connection` |

## Module review
- Code review: CHANGES REQUIRED → 2 blocking findings fixed (2026-12-15)
- Security audit: PASS, non-blocking findings fixed (2026-12-15)
- Record: [`docs/08-reviews/M0-foundation.md`](../../docs/08-reviews/M0-foundation.md)

## Notes
_None yet._
