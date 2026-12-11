# ADR-009: Incidents, and who may release a hold

**Status:** Accepted, 2026-12-11.

## Context
The first design put a case on hold after a mismatch but did not say how the case comes back. The hold was a field in the main database, which a database change could switch off.

## Decision
1. **The hold lives on the Auditor server.** The main server asks before every step, and the Auditor refuses a receipt for any block of a case on hold.
2. **Restore.** The Lab Manager and the Auditor together open the sealed emergency account, and the original is put back from the Auditor's copy. The ledger root then returns to **exactly** the Auditor's value. The restore is an operating procedure, not a function of the application.
3. **Record.** The incident record states what changed, when, by which account, the cause, and how it was restored.
4. **Release.** Both the Auditor and the Lab Manager sign. The signatures are a new ledger block.
5. **Disclose.** Every incident of a case is printed in its court package.

An officer's **honest mistake** is different: it is corrected by a new signed block that names the earlier one (FR-LED-05). Nothing is restored and there is no hold.

## Consequences
- A mismatch can never turn into a match with a different root. If it does, it is a new incident.
- If the Auditor server cannot be reached, ordinary steps continue, but nothing can be released or exported.
