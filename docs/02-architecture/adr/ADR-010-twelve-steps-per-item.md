# ADR-010: Twelve steps, with the examination tracked per item

**Status:** Accepted, 2026-12-11.

## Context
- The workflow ended when the report was released, while the item was still in the laboratory. The chain of custody had an open end.
- A whole case went to one analyst, although its phone, recorder and drone may need different specialists.
- Nothing stopped a person from reviewing their own report.

## Decision
- **Per item:** assignment, receipt, examination and report (steps 5–7) are recorded for each item. The technical review starts when every item is reported.
- **Return:** step 11, the laboratory re-seals the item; step 12, the IO signs for it. The case then closes.
- **Reviews:** the reviewer is never the author, and the two reviews are done by different people.
- **Signing effort:** one signature covers everything shown on one screen, such as a case with all its items. There is no signing of a batch of unseen actions, because an officer must be able to say in court what they signed.

## Consequences
- The state machine in the SDS is kept per item for steps 5–7 and per case otherwise.
- **Left out on instruction:** evidence store-room (Malkhana) integration, a custodian role, shelf tracking and barcodes.
