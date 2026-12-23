# ADR-036: A released case is reopened by one signed block, and nothing earlier changes
**Status:** Proposed 2026-12-23

## Context
- A released case may need an amended report (FR-WF-16). The old report must stay, and the new one must say what changed.
- The ledger is add-only. The items may already be re-sealed, returned or kept.

## Decision
- **One action, `case.reopened`,** signed by the Lab Manager: the items and the reason. Only from released or closed, and not on hold.
- **Only the named items** are examined, reported, reviewed and released again. The others keep their state.
- **The release block** of the new round lists every item, so one block always says which reports are current.
- **The custody state** of a named item (re-sealed, returned, kept) is given back at the new release. It is worked out from the earlier blocks, so the server, the rebuild and the Auditor agree.
- **While reopened:** no correction, no change of analyst, no lock code. The IO keeps the last released report.
- **The court package** holds every released report of every release, with its version. A report signed and not released is not in it.
- **The check program** finds a missing earlier version from the case's own blocks.

## Consequences
- An amended report cannot be taken back. A wrong reopening ends only with a new report and release.
- If the analyst of a reopened item can no longer sign, the case cannot go on: a change of analyst is refused. This is left open.
- The system does not record what an amended examination worked from. For a returned item, the laboratory decides and says so in the report.
