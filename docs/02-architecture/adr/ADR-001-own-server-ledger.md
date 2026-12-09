# ADR-001: Own-server hash-chained ledger

**Status:** Accepted, 2026-12-09

## Context
The system needs a record that shows any later change. One organisation runs it on its own servers, with no outside network. Multi-node blockchains add value only when several independent organisations each run nodes.

## Decision
- **Ledger:** an add-only table in PostgreSQL. Each block code = SHA-256(canonical content + previous block code).
- **Independence:** comes from the Auditor server ([ADR-003](ADR-003-separate-auditor.md)) and DSC signatures, not from multiple nodes.
- **Not used:** no consensus, no tokens, no external or public chain.

## Consequences
- Simple to run: no extra servers for the ledger.
- Tamper-evident, not tamper-proof.
- Remaining risk: if the Auditor and an admin collude, the check can be defeated. Upgrade path: send hourly checkpoints to an outside timestamp authority (RFC 3161) or a witness. This is not in scope now.
