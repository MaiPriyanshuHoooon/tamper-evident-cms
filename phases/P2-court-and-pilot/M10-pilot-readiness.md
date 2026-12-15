# M10 · Pilot readiness

**Phase:** [Phase 2 · Court and pilot](README.md) · **Build step:** B6 Pilot

## What it is
The last pieces needed before real cases: acting officers during leave, amended reports, turnaround figures, and the laboratory's own validation record of this system.

## Where
- **Code:** `server/internal/workflow/`, `server/internal/auth/`, `web/src/`
- **Read first:** SRS rows of each ID; ISO/IEC 17025 clause 7.11
- **Exit test:** Pilot running.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ⬜ | F10.1 | Acting officer for fixed dates, confirmed by two people | FR-AUTH-06 | Ends by itself; actions show “acting for” | — |
| ⬜ | F10.2 | Reopen a released case for an amended report; the old one stays | FR-WF-16 | New version states what changed | — |
| ⬜ | F10.3 | Lab Manager figures: turnaround, time per step, rejections by unit | FR-DASH-04 | Figures match the blocks | — |
| ⬜ | F10.4 | Signed validation record of this system | FR-LAB-07 | Lists requirements, tests run and results | — |
| ⬜ | F10.5 | Pilot with real cases (the organisation runs it) | — | Pilot running; logged in `REVIEW.md` | — |

## Module review
- Code review: not run
- Security audit: not run

## Notes
_None yet._
