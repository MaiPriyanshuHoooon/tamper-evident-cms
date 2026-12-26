# ADR-052: The release says which uploaded files it keeps
**Status:** Proposed 2026-12-25

## Context
- Uploaded files are not returned. They count as kept with the release of the case (D-76).
- A release signed earlier kept none; the Lab Manager kept each by hand. Those blocks must project as they did (SDS §3.4).

## Decision
- The entry of each uploaded file in `report.released` says `"kept": true`. It is part of what the Lab Manager signs.
- The item becomes Kept from such an entry only. `kept` on a device, or on another action, is refused by the main server, the Auditor and a rebuild.
- The server refuses, before anybody signs (`workflow.Check`), a release that leaves an uploaded file without it.

## Consequences
- Old ledgers give the same rows, and no migration is needed.
- A rebuild and the Auditor accept a release without the mark, since they cannot tell it from an old one. Its files then wait to be kept by hand: the mistake costs a signature and loses nothing.

## Not chosen
- **Keeping on every release, with no mark.** It changes what old blocks mean, and the rows of released cases would no longer match.
