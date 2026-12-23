# ADR-033: A list of cancelled certificates is imported by the Super Admin and a Lab Manager
**Status:** Proposed 2026-12-23

## Context
- A new list must be accepted on removable media as a recorded two-person step (FR-SIG-03). The requirement does not say who.
- The list decides who may sign. So the list judges the people who bring it.
- When the list held has run out, nobody can sign with a DSC of that authority.

## Decision
- **Who:** the Super Admin brings the list and signs; a Lab Manager confirms. They are the same two persons who change users. The Super Admin gets no access to case data.
- **One block of no case**, signed by both, holding the fingerprint, issuer, number and dates of the list. The list is stored in the same transaction.
- **The signers are judged with the new list in addition to the lists held.** A list that cancels a signer refuses that signer.
- **The list is accepted** only with a good signature of a trusted authority, right dates and a number and date newer than the list held.
- **The folder stays** for installation and for the case that nobody can sign in. It is not recorded in the ledger. The documents say so.
- **The Auditor** records the block and still reads its lists from its own folder. It does not trust a list because the main server has it.

## Consequences
- A site needs both officers present, and both must be good by the lists held. If the held list of **their own** authority has run out and the new list is of another authority, only the folder can help.
- The list must be carried to the Auditor server separately. A recorded step on the Auditor server is left open.
- A list put into the folder leaves no record in the ledger. The server log names the file.
- A delta list (only the changes since a full list) is refused by the import, by the folder and by `cms-verify`. Taken as the newest list, it would make cancelled certificates good again.
- The warning groups lists by the name of the authority.
