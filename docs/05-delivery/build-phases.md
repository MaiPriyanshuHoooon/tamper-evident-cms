# Build phases

Each phase is one or more **modules**, and each module is a list of **features** (tickets).
- **After every feature:** tests green, then stop for the user's review ([../06-process/workflow.md](../06-process/workflow.md)).
- **After every module:** code review, security audit, then the user's module review.
- **Before every phase:** the user gives the go-ahead.

| Phase | Module | Features (tickets) | Exit test | SRS |
|---|---|---|---|---|
| **B0** Setup | M0 Foundation | Repository layout, Go module, Vite app, PostgreSQL in Docker for tests, migrations, CI script (`make test`), add-only grants | `make test` runs an empty suite; UPDATE on a ledger table fails | FR-LED-03 |
| **B1** Core | M1 Ledger | Canonical JSON, block append + hash chain, Merkle tree (RFC 6962), inclusion + consistency proofs | RFC 6962 vectors pass; tampering is detected in tests | FR-LED, FR-MRK-01/02 |
| | M2 Identity | Users and roles, password + OTP, DSC certificate check, DSC signing helper ADR, deny-by-default role check, sign-in audit | Every endpoint × every role test | FR-AUTH |
| **B2** Intake | M3 Intake | Streamed hashing + write-once store, case form, documents, 8 item types, submit with DSC → block | MVP scenario step 1 | FR-CASE, FR-ITEM |
| **B3** Workflow | M4 Workflow | State machine, acceptance, priority, assign, receive/verify, report, reviews with returns, release, on-hold block | MVP scenario steps 2–3 | FR-WF |
| | M5 Screens | All dashboards and the custody timeline, per `../04-ui/ui-spec.md` | UI review by the user | FR-DASH |
| **B4** Oversight | M6 Auditor | Separate `cms-auditor`, feed, hourly check, signed checkpoints, pinpointing, alerts, case hold, Auditor screens | MVP scenario step 6 | FR-AUD, FR-ALR |
| | M7 Admin limits | Audit log on the Auditor, admin view-only, refused attempts, own-log refusal | MVP scenario steps 4–5 | FR-LOG, FR-ADM |
| **— MVP complete: full MVP scenario run with the user —** | | | | |
| **B5** Court | M8 Court package | Case Merkle tree, package export, Section 63 certificate, `cms-verify` | Package verifies on a clean PC | FR-MRK-03, FR-CRT, FR-VER |
| **B6** Deploy | M9 Operations | Access gateway, TLS, backups + restore drill, load test, hardware install guide, pilot | Pilot running | FR-GW, NFR-* |

## Order inside a module
1. `grill-me`: settle open questions with the user.
2. `to-spec` → `to-tickets`: one ticket per feature, each with SRS IDs.
3. For each ticket: test-writer → executor → **stop for user review** → commit.
4. code-reviewer → security-auditor → record in `../08-reviews/` → **stop for the user's module review**.
