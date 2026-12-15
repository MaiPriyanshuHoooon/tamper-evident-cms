# M0 Foundation: review record
Date: 2026-12-15 · Commits: 22d87e6..51d803e · SRS IDs: FR-LED-03, NFR-OPS-01

## Code review (code-reviewer, Opus): CHANGES REQUIRED → fixed
| # | Severity | file:line | Finding | Fixed in |
|---|---|---|---|---|
| 1 | Blocking | `server/internal/db/addonly_test.go` | DELETE/TRUNCATE on `ledger_blocks` passed even with its triggers removed: the refusal came from the `receipts` foreign key or the `receipts` trigger. Row count skipped when the count query failed. | `fix(db): add-only test must see each table's own trigger refuse the change` — now checks SQLSTATE 42501 and, for owner/superuser, the table's own trigger message; counts rows as superuser; mutation re-checked |
| 2 | Blocking | `server/internal/db/migrate.go`, `bootstrap.go` | `RESET ROLE` and `pg_advisory_unlock` errors were thrown away; a pooled session could keep acting as `cms_owner` | `fix(db): close owner and lock sessions instead of resetting them, never pool them` |
| 3 | Non-blocking | `server/internal/netcheck/netcheck.go` | If strace could not trace, `Trace` reported nothing outside and no error | `fix(netcheck): fail when strace saw no program start, trace sendmmsg, drop unused exit code` |
| 4 | Non-blocking | `netcheck.go` | `sendmmsg` not traced | same commit as 3 |
| 5 | Non-blocking | `netcheck.go` | `Result.ExitCode` unused | same commit as 3 |
| 6 | Non-blocking | `bootstrap.go` | Advisory-lock functions not yet revoked from PUBLIC (SDS §2.7); memberships granted by hand not undone | Lock rights moved to M1 F1.3 notes; comment narrowed with a `limit:` in `a87f25a` |
| 7 | Non-blocking | `migrate.go` | Two runners at once could race on `CREATE TABLE IF NOT EXISTS`; no test as `cms_emergency` | `fix(db): create schema_migrations at bootstrap, refuse repeated migration numbers` (+ tests) |
| 8 | Non-blocking | `addonly_test.go` | Admin stand-in role made in two places | Helper `adminAccount` (in fix 1). The role is left in the throwaway test cluster. |
| 9 | Non-blocking | `migrate.go` | Two files with the same number accepted | same commit as 7 |
| 10 | Advisory | — | ADR-015 still Proposed; tech-spec clauses for FR-LED-03/NFR-OPS-01 | D-1 in `REVIEW.md`; clauses stay *planned* until M1 (app code) and running programs exist |

## Security audit (security-auditor, Opus): PASS
The auditor tried, as every account: `CREATE SCHEMA`, a temporary table that shadows `ledger_blocks`, `CREATE FUNCTION`, `session_replication_role = replica`, `DISABLE TRIGGER`, `INSERT … ON CONFLICT DO UPDATE`, replacing or calling `refuse_change()`, `ALTER DEFAULT PRIVILEGES`, granting `cms_owner`. All were refused.

| # | Severity | file:line | Finding | Fixed in |
|---|---|---|---|---|
| 1 | Non-blocking (by design) | `bootstrap.go` | The emergency account, acting as owner, can disable the triggers and change rows. Controls (sealed halves, live alert, Auditor copy) are not built yet | Recorded in M6 notes: live alert on emergency use must exist before real use, with a test |
| 2 | Non-blocking | `bootstrap.go` | Memberships made by hand before installation survived Bootstrap | `fix(db): bootstrap refuses stray memberships, locks to cms_app only, no PUBLIC execute on new functions` |
| 3 | Non-blocking | `bootstrap.go` | Advisory-lock and large-object functions open to PUBLIC | same commit as 2 |
| 4 | Non-blocking | `0002_add_only_rights.sql` | Functions added later would be callable by PUBLIC | same commit as 2 (default privileges) |
| 5 | Non-blocking | `tools/test-db.sh` | Fixed `/tmp` folder (link attack), socket open to all local users | `fix(tools): private test database folder and socket, ignore key and env files`. Docker mode still trusts 127.0.0.1 (`limit:` comment) |
| 6 | Non-blocking | `netcheck_test.go` | Programs do nothing yet, so the network test passes trivially | Already a `limit:` comment; extend as programs gain run modes |
| 7 | Non-blocking | `.gitignore` | No guard for `.env`, key and certificate files | same commit as 5 |

Out of M0 scope (deployment): `pg_hba.conf` (no `postgres` sign-in; Auditor by TLS certificate), passwords with `\password`, logging settings (SDS §6), real Super Admin database accounts (M7).

## Tests
`make test` → Go `db` (18 tests) and `netcheck` (5 tests) ok; web 1 passed. Mutation checks: removing the `ledger_blocks` triggers, adding UPDATE to `cms_app`, adding an outside dial to `cms-server` — each made a test fail.

## User module review
Not yet: waiting for Priyanshu.
