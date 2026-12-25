# Phase 2 · Court and pilot

Makes the record usable in court and puts the system into real use. A court package can be checked on any computer with the offline verifier. Backups, the access gateway and the pilot with real cases come here.

**Build steps:** B5–B6 · **SRS phase:** P2

**Ready when:** A court package is verified on a separate computer. Backup and restore are tested. The pilot is running.

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

## Modules

| Status | Module | Build step | Features | Exit test |
|---|---|---|---|---|
| ✅ | [M8 Court package](M8-court-package.md) | B5 Court package | 7 | The package verifies on a clean PC; a package with one block removed fails. |
| ⬜ | [M9 Operations](M9-operations.md) | B6 Pilot | 6 | Restore drill passes; 50 users get pages in under 2 seconds. |
| ⬜ | [M10 Pilot readiness](M10-pilot-readiness.md) | B6 Pilot | 5 | Pilot running. |

At the end of each module: code-reviewer, then security-auditor, fixes, and the record in `docs/08-reviews/` and `REVIEW.md` → *Module reviews*.
