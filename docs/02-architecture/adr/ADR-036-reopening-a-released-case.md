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
- **Who signs the report,** first or amended: the analyst of the latest assignment or change of analyst of the item. An officer named only for re-sealing never examined it, so a reopening ends that naming. The check of the server, the pages, a rebuild and the Auditor read it in one place (`assignedAnalysts`).
- **No exception for older records:** the rule was made before the system was used for any case, so no saved record follows an older one. `cms-verify` does not judge who the analyst was.
- **The new report file** is in no `report.signed` block of the case before the reopening, as report or log, of any item. A report signed before the reopening is refused as the log too. A tool log may still be named again as the log.
- **While reopened:** no correction. The IO keeps the last released report.
- **Another analyst and the lock code** (changed by D-77): the Team Lead can change the analyst of a reopened item, who works from the stored image and receives nothing. The present analyst can have the lock code shown again.
- **The court package** holds every released report of every release, with its version. A report signed and not released is not in it.
- **The certificate** of a reopened case says when it was reopened (block, date, items), whether the amended report is released, and marks each listed version `current` or `replaced`. The text of other cases is unchanged.
- **The check program** finds a missing earlier version from the case's own blocks.

## Consequences
- An amended report cannot be taken back. A wrong reopening ends only with a new report and release.
- The rules of the review after a correction (F4.19) and of who does not review a case (F4.20, also an analyst named in a reopened case) refuse records that were accepted before. Ledgers from versions before 1.0 are not supported, and from the first real ledger on, a new stricter rule needs a mark in the record or a starting point.
- After the amended release, the item's analyst re-seals a device that is not yet re-sealed. If that analyst is absent again, the Team Lead names another officer again.
- If the analyst of a reopened item can no longer sign, the Team Lead names another, with the reason (D-77).
- The system does not record what an amended examination worked from. For a returned item, the laboratory decides and says so in the report.
