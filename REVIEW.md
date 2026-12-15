# REVIEW.md — what to review, check and debug

Claude builds this project on its own while Priyanshu is away. Every feature, decision and problem is logged here. Priyanshu reads this file to review, learn and debug.

- **Agents:** update this file with every commit (CLAUDE.md §3). Add new entries at the top of each section.
- **Priyanshu:** start with *Where we are*, then work down the *Review queue*. Tick `[x]` when you have reviewed an entry. Overall progress, phase by phase: [`phases/README.md`](phases/README.md).

---

## Where we are (resume point)
> Agents: keep this current before every commit. A new or compacted session must be able to continue from this section alone.

- **Phase / module:** B0 / M0 Foundation — in progress
- **Last feature done:** F0.3 `make test`
- **Next feature:** F0.4 in [`phases/P1-mvp/M0-foundation.md`](phases/P1-mvp/M0-foundation.md) — add-only grants on ledger tables, nobody signs in as the table owner
- **Blocked on:** nothing
- **Environment:** Docker client is installed but no Docker daemon runs here; PostgreSQL 16 is installed locally (`/usr/lib/postgresql/16/bin`) and is used for tests.
- **Last updated:** 2026-12-15

---

## Review queue
<!-- One entry per feature, newest first. Template:

### [ ] <module> · <feature> — `<one-line commit message>`
- **Built:** one or two lines. SRS IDs: …
- **Read first:** the 1–3 files that hold the core logic (path:line)
- **Try it:** one command or screen
- **Tests:** command + result (e.g. `make test` → 42 passed, 0 failed)
- **Check this:** the one or two things most likely to be wrong
- **Not done / uncertain:** …
-->

### [ ] M0 · F0.3 — `feat(build): make test runs Go and web tests against the test database`
- **Built:** root `Makefile`: `make test` = `go vet` + `go test ./...` against the test database, then `vitest run`. `make build`, `make test-db-stop`. One web smoke test renders `<App/>` with `react-dom/server` (no DOM library needed) and checks it never says "tamper-proof".
- **Read first:** `Makefile`, `web/src/App.test.tsx`
- **Try it:** `make test`
- **Tests:** `make test` → Go ok (7 tests), web 1 passed; exit 0. Broke the web test on purpose → exit 2; broke the database start (bad `PG_BIN`) → exit 2.
- **Check this:** the database URL is taken with `url=$(…) &&` in the recipe, so a failed database start stops the run (an `export X=$(…)` would hide it).
- **Not done / uncertain:** —

### [ ] M0 · F0.2 — `feat(db): test PostgreSQL script, migrations runner, ledger tables`
- **Built:** `tools/test-db.sh start|stop` starts a throwaway PostgreSQL 16 (Docker if a daemon answers, else a local `initdb` cluster on a Unix socket, no TCP port) and prints its URL. `db.Migrate` applies `NNNN_name.sql` files in order, one transaction each, records each file's SHA-256 in `schema_migrations`, and refuses to run if an applied file was changed or removed. First migration: `ledger_blocks`, `receipts`, `revocation_lists` (SDS §2.2). `dbtest.New` gives each test its own empty database and fails (never skips) when `CMS_TEST_DB_URL` is unset.
- **Read first:** `server/internal/db/migrate.go`, `server/internal/db/migrations/0001_ledger_tables.sql`, `server/internal/db/dbtest/dbtest.go`
- **Try it:** `export CMS_TEST_DB_URL=$(tools/test-db.sh start); cd server && go test ./internal/db/...`
- **Tests:** `go test -count=1 ./internal/db/...` → ok (7 tests)
- **Check this:** column types in `0001` (hash `code` as 32-byte `bytea`; `action_id` made `NOT NULL`) — the ledger module (M1) may need to change them with a new migration. The Docker branch of `test-db.sh` was **not run** here (no Docker daemon).
- **Not done / uncertain:** pgx v5.13 needs Go 1.25; Go's `GOTOOLCHAIN=auto` fetched go1.25.0 here (installed Go is 1.24.7). The build machine needs Go ≥ 1.25.

### [ ] M0 · F0.1 — `feat(foundation): Go module, server and auditor commands, Vite React app`
- **Built:** Go module in `server/` with `cmd/cms-server` and `cmd/cms-auditor` (each prints "no features built yet" and exits 1); Vite + React + TypeScript app in `web/`. No `internal/` packages yet: each is created by the feature that needs it (CLAUDE.md §5, no scaffolding). `cmd/cms-verify` is P2.
- **Read first:** `server/go.mod`, `web/package.json`, `web/src/App.tsx`
- **Try it:** `cd server && go build ./...` · `cd web && npm ci && npm run build`
- **Tests:** `go build ./... && go vet ./...` → ok; `npm run build` → built 15 modules, 0 errors
- **Check this:** new web dependencies, pinned exactly — see D-1 / ADR-015.
- **Not done / uncertain:** TypeScript 7 is the current release; `tsc -b` was replaced by `tsc -p .` (single project).

---

## Decisions to confirm
<!-- Template: ### [ ] D-<n> · <topic> — <date>
- **Question:** …  **Chosen:** …  **Why:** …  **Undo cost:** low / medium / high -->

### [ ] D-1 · New dependencies: PostgreSQL driver and web toolchain — 2026-12-15
- **Question:** Go has no PostgreSQL driver in its standard library; the web app needs a test runner. Which dependencies?  **Chosen:** `pgx/v5` (through `database/sql` only), Vite + React plugin + TypeScript + type packages, `vitest`; all pinned exactly ([ADR-015](docs/02-architecture/adr/ADR-015-build-and-test-dependencies.md), status Proposed).  **Why:** writing the wire protocol and SCRAM ourselves is security code we must not write; Vitest reuses Vite's build.  **Undo cost:** low (driver hidden behind `database/sql`).

### [ ] D-2 · Who writes the M0 set-up code — 2026-12-15
- **Question:** CLAUDE.md §2 gives production code to the executor agent.  **Chosen:** for M0 (project set-up, no business logic) the orchestrator wrote the files directly, still test first; business features from M1 on go through test-writer → executor.  **Why:** set-up files are small and mechanical; briefing two agents costs more than the change.  **Undo cost:** low.

---

## Module reviews
<!-- Template: ### <module> — code review: PASS/FAIL, security audit: PASS/FAIL
- Findings fixed (commit): …   Findings left open: …   Full record: docs/08-reviews/<file> -->

_None yet._

---

## Debug notes
<!-- Template: ### <date> · <symptom>
- **Failed:** …  **Tried:** …  **Likely cause:** …  **Status:** open / fixed in <commit> -->

_None yet._

---

## Guide: how to review code an AI wrote

⭐ **Your job is no longer typing code. It is knowing what the code does, proving it works, and catching where it is quietly wrong.**

### 1. Review one feature (15–30 minutes)
1. **Read the entry above**, not the code. What was it meant to do? Which SRS IDs?
2. **See the shape of the change:** `git show --stat <hash>`. Many files for a small feature is a warning sign.
3. **Read the tests first.** Tests are the claim. Ask: do they check what the SRS says, or only what the code happens to do? Would they fail if the logic were wrong?
4. **Read the "Read first" files.** For each function, say aloud in one sentence what it does. If you cannot, that is the thing to dig into.
5. **Run it yourself:** the *Try it* command, then `make test`. Never trust a green result you did not see.
6. **Break it on purpose:** change one line in the core logic (for example, a hash input) and run the tests. If they still pass, the tests are weak. Undo with `git checkout .`.

### 2. What AI code gets wrong most often
| Smell | How to spot it |
|---|---|
| Test that cannot fail | It checks that a function returns *something*, not the right thing |
| Swallowed errors | `_ = err`, empty `catch`, `|| true`, a log line with no return |
| Hard-coded answers | A value in the code that equals a value in the test |
| Extra code nobody asked for | Interfaces with one implementation, config for fixed values, "for later" helpers |
| Edited tests | `git log -p -- '*_test.go'` shows a test loosened after it failed |
| Wrong layer | The same check copied into three handlers instead of one shared function |
| Integrity rule broken | Any `UPDATE` or `DELETE` touching ledger or audit tables (`git grep -nE "UPDATE|DELETE" -- server/`) |

### 3. How to debug
1. **Reproduce:** one command that shows the failure every time.
2. **Read the error fully.** The first line is the symptom; the file and line further down is usually the cause.
3. **Narrow it down:** `git bisect` finds the commit that broke it; `go test -run TestName ./pkg/...` runs a single test.
4. **Form one guess, test it, then fix the root cause** — the shared function all callers use, not each caller.
5. **End with a regression test** that fails before the fix and passes after.
6. Ask Claude: *"Explain why this fails, show me the line, don't fix it yet."* Understand first, then let it fix.

### 4. How to understand the code base
- Start at the entry points (`main.go` files), then follow one request end to end: screen → API → ledger block → Auditor.
- Keep the architecture open beside the code: `docs/02-architecture/architecture.md` and `docs/reference/CMS-Pipeline-Architecture-v2.pdf`.
- `learn/` has one short file per concept. Read the one for the module you are reviewing.
- Useful prompts: *"Draw a Mermaid diagram of how <feature> flows through the code."* · *"What would break if I deleted <function>?"* · *"Which test covers <SRS ID>?"*

### 5. Maintaining it
- Leave decisions in *Decisions to confirm* unticked until you agree; if you disagree, ask Claude to change it and log why in an ADR.
- Every `limit:` comment is a known ceiling: `git grep -n "limit:"` lists them all.
- When a module review shows the same mistake twice, add a rule to `CLAUDE.md` §4 or §5 so agents stop making it.
