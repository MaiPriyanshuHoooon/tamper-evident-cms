# M1 · Ledger

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B1 Ledger and sign-in

## What it is
The heart of the system: every action becomes a block, each block carries the SHA-256 code of the block before it, and a Merkle tree over the block codes lets one changed block be found quickly. The ledger is the master copy; the case tables are rebuilt from it.

## Where
- **Code:** `server/internal/ledger/`, `server/internal/merkle/`
- **Read first:** SDS §3 (ledger), §4 (Merkle), §2.2–2.3; `learn/03`, `learn/04`, `learn/10`
- **Exit test:** RFC 6962 test vectors pass; 50 simultaneous signers all saved; drop and rebuild gives identical tables; changing any field changes the code.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F1.1 | Canonical JSON and the block envelope: all fields, DSC signature and certificate, or the sign-in record number for a session action | FR-LED-01 | Every field of SDS §3.2 is in the block; same input gives the same bytes | `feat(ledger): canonical JSON, signed content and block envelope` |
| ✅ | F1.2 | Block code = SHA-256 over the whole block and the previous code; algorithm name stored; times in UTC | FR-LED-02, NFR-INT-01, NFR-INT-02 | Changing any field changes the code; block 1 uses 32 zero bytes | `feat(ledger): block code is SHA-256 of the envelope, block row from envelope` |
| ✅ | F1.3 | Append under an advisory lock, one-time signing ID, case block numbers 1, 2, 3… | FR-LED-06 | 50 simultaneous signers are all saved, none refused, no gaps | `feat(ledger): append blocks under one advisory lock with one-time IDs` |
| ✅ | F1.4 | Merkle tree over block codes (RFC 6962 leaf and node hashing) | FR-MRK-01 | RFC 6962 test vectors pass | `feat(merkle): RFC 6962 Merkle tree root over block codes` |
| ✅ | F1.5 | Inclusion and consistency proofs | FR-MRK-02 | Proofs verify; a changed block makes them fail | `feat(merkle): inclusion and consistency proofs with RFC 9162 verification` |
| ✅ | F1.6 | Master copy: one `project(blocks) → rows` function rebuilds the case tables | FR-LED-04 | Drop and rebuild gives identical tables | `feat(users): two-person user changes as ledger blocks; users table rebuilt from blocks` |
| ✅ | F1.7 | Correction only as a new block naming the earlier block and the reason | FR-LED-05 | Old block unchanged; correction refused where SDS §3.5 refuses it | `feat(workflow): corrections as signed blocks that name the earlier block and the reason` |

## Module review
- Code review (F1.1–F1.5): CHANGES REQUIRED → 1 blocking finding fixed (2026-12-15)
- Security audit (F1.1–F1.5): FAIL → 1 blocking finding fixed → PASS (2026-12-15)
- Record: [`docs/08-reviews/M1-ledger.md`](../../docs/08-reviews/M1-ledger.md). F1.6 and F1.7 were reviewed and audited with M4: PASS (D-6).

## Notes
- From the M1 security audit (finding 1): signed content is read only by `readContent`, with exact keys. `project` (F1.6) and every later reader of `data` must also read with exact keys (a map), never Go struct tags, which fold case.
- F1.6 is built for the users table (`users.Project`, `users.Rebuild`, `ledger.AppendChecked`, ADR-018). Each case table adds its projection rules in the M3/M4 feature that creates it, with its own drop-and-rebuild test; FR-LED-04 stays *planned* in the technical specification until the case tables exist.
- **F1.6 and F1.7 wait for the first actions (D-6).** `project` needs real actions and working-copy tables; the first are the user blocks (`user.proposed`, `user.confirmed`, M2 F2.8) and the case blocks (M3). F1.6 is built with M2 F2.8 (users table) and extended in M3; F1.7 after M3/M4 give the correctable fields and states. M1's review covered F1.1–F1.5; F1.6 and F1.7 are reviewed with the module they land in.
- From the M0 code review (finding 6): advisory-lock functions revoked from PUBLIC and granted to `cms_app` alone — done in Bootstrap (`TestBootstrap_LockAndLargeObjectFunctionsNotPublic`).
- F1.3 builds SDS §3.3 commit steps 2, 3, 5 and the insert of step 6. Still to come with later features: signature checks before the lock (M2), the re-checks under the lock and writing the projected rows (F1.6, M4), deleting the pending action (M4), sending to the Auditor (M6).
