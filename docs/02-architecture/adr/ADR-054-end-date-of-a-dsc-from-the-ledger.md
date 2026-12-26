# ADR-054: The end date of a DSC is kept at sign-in

**Status:** Proposed 2026-12-26. Rewritten the same day (D-82): the first version read the date from the newest ledger block that the officer had signed.

## Context
Officers are reminded 30 days before their DSC certificate ends (F5.16). The server stores only the fingerprint of each registered certificate. Reminders are computed on each read and store nothing. An officer who had signed nothing was not reminded.

## Decision
- A sign-in with a DSC keeps two values in its row of `sign_ins`: the SHA-256 of the certificate and its end date (migration 0391). No certificate is stored.
- `cms_app` may insert these two columns. The table stays add-only.
- A reminder reads the newest sign-in of the user whose fingerprint is the registered one.
- The reading of ledger blocks for this, and the index of migration 0390, are removed.

## Consequences
- A certificate with which its officer has not signed in yet is not known, so no reminder is given for it. This holds for a new user, after a renewal until the next sign-in, and for every user after the update until he or she signs in.
- For Admin and Auditor accounts nothing is shown beyond names and dates.
