# ADR-054: The end date of a DSC is read from the newest block its officer signed

**Status:** Proposed 2026-12-26.

## Context
Officers are reminded 30 days before their DSC certificate ends (F5.16). The server stores only the fingerprint of each registered certificate. Reminders are computed on each read and store nothing.

## Decision
The certificate is taken from the newest ledger block that the officer signed first. It counts only if its fingerprint is the registered one. An index (`ledger_blocks_signer`, migration 0390) finds that block.

## Consequences
- No new data is stored, and no table or right changes.
- A certificate under which nothing has been signed yet is not known, so no reminder is given for it. This holds for a new user, and after a renewal until the first signature.
- If that is not enough, the end date of the certificate presented at sign-in can be kept. That needs a new column.
