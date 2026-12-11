# ADR-007: Administrators see no case content, and identity changes need two people

**Status:** Accepted, 2026-12-11. Extends [ADR-005](ADR-005-access-gateway.md).

## Context
- The Super Admin could view cases. Administrators have no need to read case facts, and the law protects the identity of some victims.
- The Super Admin alone controlled which DSC certificate belongs to which officer. By registering their own certificate against an officer's account, they could sign as that officer. Every other protection depends on this link.

## Decision
- **No case content** for Super Admin or Database Admin: no view, title, item or custody history. They see users, server health and backup status.
- **Two-person rule.** A change to a user, role or certificate is proposed by the Super Admin and confirmed by the Lab Manager, each with DSC. The Auditor confirms changes to the Lab Manager's own account. Both steps are ledger blocks.
- **First accounts** (Super Admin, Lab Manager, Auditor) are registered together at installation and are the first blocks of the ledger.
- **Secrets.** A device's lock PIN or pattern is encrypted with a key held outside the database and its backups, and never enters the ledger, where it could not be removed.

## Consequences
- One administrator alone cannot become an officer.
- The Super Admin and Database Admin need DSC tokens.
- Someone who controls the server itself could still read its disks. Encrypted backups and the gateway limit this; the remarks in the technical specification state it.
