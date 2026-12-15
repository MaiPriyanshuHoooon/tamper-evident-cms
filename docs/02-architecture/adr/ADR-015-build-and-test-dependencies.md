# ADR-015: Build and test dependencies

**Status:** Proposed, 2026-12-15. Chosen by the build agent under CLAUDE.md §3.5; waits for the project owner's approval (`REVIEW.md` → *Decisions to confirm*, D-1).

## Context
- ADR-004 chose Go, PostgreSQL and React + TypeScript built with Vite. Every other dependency needs an ADR (CLAUDE.md §5).
- Go's standard library has `database/sql` but no PostgreSQL driver. Writing the PostgreSQL wire protocol, SCRAM sign-in and TLS ourselves is security code we must not write.
- The web app needs a test runner for `make test` and the component tests in `docs/06-process/tdd.md`.

## Decision
| Part | Dependency | Why |
|---|---|---|
| Go → PostgreSQL | `github.com/jackc/pgx/v5`, used only through its `database/sql` driver (`pgx/v5/stdlib`) | The most used, actively kept pure-Go driver. Supports SCRAM-SHA-256 and TLS client certificates (needed for `cms_auditor_ro`, SDS §2.7). Code stays on `database/sql`, so the driver can be swapped. |
| Web build | `react`, `react-dom`, `vite`, `@vitejs/plugin-react`, `typescript`, `@types/react`, `@types/react-dom` | Named in ADR-004; the plugin and type packages are the standard way to build React with Vite. |
| Web tests | `vitest` | Runs on Vite's own configuration, so tests see the same build as the app. No second bundler. |

- Versions are pinned exactly (`package.json` without `^`, `go.sum`), and the lock files are committed, so a build gives the same result each time.
- None of these makes a network connection at run time. They are fetched only when building.

## Consequences
- If the owner rejects a choice, only `server/internal/db` (driver) or `web/` (test runner) changes.
- Component-test helpers (for example a DOM library for Vitest) will need their own entry here when the first screen is built.
