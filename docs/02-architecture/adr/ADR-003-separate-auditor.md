# ADR-003: Separate Auditor server with hourly checks

**Status:** Accepted, 2026-12-09

## Context
Someone with full access to the main server could rewrite the ledger and recompute every hash. Detection therefore needs a copy that this person cannot reach.

## Decision
- **Separate machine:** the Auditor is a physically separate server with its own administrator. Super Admin and DB Admin accounts cannot sign in to it.
- **Its own copy:** the main server pushes each new block code to the Auditor. The Auditor stores it add-only, together with its own Merkle tree and the hourly signed checkpoints.
- **Hourly check:** every hour the Auditor recalculates the chain and the Merkle root from the main database (read-only access) and compares them with its own copy.
- **On mismatch:**
  - Alert the Lab Manager and the Auditor (in the app and by SMS).
  - Put the affected case on hold.
  - Pinpoint the changed block.
- **Logs:** the Auditor also stores the audit log and the gateway session recordings.

## Consequences
- The minimum hardware is two servers.
- Hourly was chosen over real time to keep the load low. Each block is still copied to the Auditor immediately, so a check can also run on demand.
