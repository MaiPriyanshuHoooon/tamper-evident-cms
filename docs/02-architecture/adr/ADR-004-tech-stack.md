# ADR-004: Go + PostgreSQL + React/TypeScript

**Status:** Accepted, 2026-12-09

## Decision
| Part | Choice | Why |
|---|---|---|
| Server, Auditor, offline verifier | **Go** | The standard library covers SHA-256, X.509 and PKCS handling, HTTP and SQL. Each part builds as one static binary for Linux and Windows, so the verifier runs on a court PC. |
| Database | **PostgreSQL** | Transactions, row-level permissions to enforce add-only tables, mature backup tools. |
| Web UI | **React + TypeScript** (built with Vite) | Matches the approved mockups. Served by the Go server. Runs on the internal network only. |

## Consequences
- **One backend language:** the Auditor and the verifier reuse the ledger and Merkle packages.
- **Dependencies:** every dependency beyond these needs a new ADR and the user's approval.
- **Open for B1:** how the browser reaches the officer's DSC USB token, through a local signing helper (PKCS#11). Decided by its own ADR.
