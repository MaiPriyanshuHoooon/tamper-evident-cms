# ADR-006: The ledger is the master copy, protected in four layers

**Status:** Accepted, 2026-12-11. Amends [ADR-002](ADR-002-merkle-trees.md) (no stored tree nodes) and [ADR-003](ADR-003-separate-auditor.md) (whole blocks; more than an hourly check; no SMS).

## Context
A review of the first design found that the hourly check read only the ledger. Three changes would have gone unseen:
- A row changed directly in a case table, such as an item's seal number.
- A DSC signature replaced, because the signature was not part of the block code.
- A block missing from a court package.

A change could also sit for 59 minutes before being noticed.

## Decision
- **Master copy.** A block holds every recorded field, the DSC signature and the signer's certificate, and the block code covers all of them. Case tables are a working copy built from the blocks. One function turns blocks into rows; it is used when saving, when checking and when rebuilding.
- **Four layers:**

| Layer | What happens | When |
|---|---|---|
| 1. Block | No person's database account can read or change case tables. The account that owns the tables cannot sign in | Always |
| 2. Live alert | The database's own command log streams to the Auditor. Anything not from a service account raises an alert and starts a full check | Within 60 seconds |
| 3. Check on use | A case is checked against its blocks when opened; files too before release or download | Every time |
| 4. Full check | Chain, signatures, Merkle root, case tables and the Auditor's copy | Every hour; stored files nightly |

- **Whole blocks.** The Auditor receives each whole block and answers with a signed receipt. Nothing is released or exported without receipts for every block of the case.
- **Case numbering.** Each case's blocks are numbered 1, 2, 3…, and the Auditor signs the count.
- **Signing.** The officer signs a one-time ID, not the block number. The number is given at saving, under a PostgreSQL advisory lock. `SELECT … FOR UPDATE` is not used, because it needs the UPDATE right that we remove.
- **Tree nodes are recalculated,** not stored. An add-only table cannot hold the tree's changing right edge, and 100,000 hashes take well under a second.

## Consequences
- A change made through the database account is refused. A change made by someone who controls the whole server cannot be refused by any software; it is detected within 60 seconds and cannot leave the laboratory.
- The database log uses PostgreSQL's built-in logging. No new dependency.
- The Auditor can restore the original, because it holds whole blocks.
