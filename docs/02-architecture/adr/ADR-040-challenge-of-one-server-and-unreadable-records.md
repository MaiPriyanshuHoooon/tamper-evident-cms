# ADR-040: A sign-in names its server, and what cannot be read holds the ledger
**Status:** Proposed 2026-12-24

## Context
- The security audit of the Auditor server (M6, findings A1 to A11) found that a single bad value could end a comparison, stop the audit log or a file check, and that a signature asked for by one server could be used at the other.

## Decision
- **The challenge** is `cms-sign-in:v2:<purpose>:<server address>:<random>`. The signing program signs it only for a page of that address. The address is the one that the program already checks for every call, so nothing new is configured.
- **Texts of a user** follow the rule of the texts of a case, for new records only. Stored records stay readable.
- **What cannot be read or written** is a difference: alerted, and the whole ledger held. It never ends the run. A stored record of the Auditor's own copy that cannot be worked out holds once, because nothing can restore it.
- **A hold names only a case that the Auditor knows.** Anything else, or more than 50 cases at once, holds the whole ledger.

## Consequences
- Signing programs, main server and Auditor server are updated together. An older program is refused with a message.
- A change of the structure of a ledger table by an administrator holds the whole ledger until it is put back.
- One bad value can stop all work. This is chosen over a finding that no one sees.
