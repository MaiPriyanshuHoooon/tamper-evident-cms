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
| ✅ | F10.1 | Acting officer for fixed dates, confirmed by two people | FR-AUTH-06 | Ends by itself; actions show “acting for” | `feat(auth): an acting officer for fixed dates, appointed by two persons and judged in every block (FR-AUTH-06)` |
| ✅ | F10.2 | Reopen a released case for an amended report; the old one stays | FR-WF-16 | New version states what changed | `feat(reopen): the Lab Manager reopens a released case for an amended report that states what changed, and every released version stays` |
| ✅ | F10.3 | Lab Manager figures: turnaround, time per step, rejections by unit | FR-DASH-04 | Figures match the blocks | `feat(figures): the Lab Manager sees turnaround, time at each step and rejections by unit for a month, counted from the blocks` |
| 🟡 | F10.4 | Signed validation record of this system | FR-LAB-07 | Lists requirements, tests run and results | `feat(tools): make the validation record from the requirements, a real test run and a hand-kept list of checks (FR-LAB-07)` (the tool) |
| ⬜ | F10.5 | Pilot with real cases (the organisation runs it) | — | Pilot running; logged in `REVIEW.md` | — |
| ✅ | F10.6 | Reopened case: the Team Lead names another analyst when the first has left, and the lock code can be shown again (Q26, D-77) | — | The new analyst signs the amended report in his or her own name | `feat(workflow): another analyst can amend a reopened case and see its lock code again (F10.6)` |
| ✅ | F10.7 | An acting officer can start the same day, and the Lab Manager can correct an acceptance that an acting officer signed (Q28) | — | Both work with two persons for the appointment as before; no rights before the confirmation | `feat(acting): an absence may start the same day, and the rights begin when the second person confirms`, `feat(acting): the Lab Manager corrects an acceptance that an acting officer signed, after the dates` |
| ✅ | F10.8 | One set-up program for the officers' Windows computers; the signing program starts by itself (I2, D-80) | — | Built here; to be tried on a Windows computer | `feat(signer): one set-up program for the officers' Windows computers (F10.8, ADR-053)` |
| ✅ | F10.9 | Demo mode: one command starts everything on one computer with made-up officers and cases (I3, D-80) | — | Every page says that it is a demo; it cannot be started on a real installation | `feat(demo): start the whole system on one computer with made-up officers and cases (F10.9)` |
| ✅ | F10.10 | A button in the demo that fills the open page with made-up details and files | — | One case goes from registration to return with it; an installation has nothing of it | `feat(demo): the button "Fill with demo details" fills the page that is open and attaches made-up files` |

## Module review
- Code review: 2026-12-24, all 9 findings fixed ([record](../../docs/08-reviews/M10-lab-processes.md))
- Security audit: passed 2026-12-24, no blocking finding; its 8 smaller ones fixed

## Notes
- **F10.2 and F10.3, 2026-12-23:** tried with the built programs, software tokens and a browser: release, reopening, amended report, new release, and a court package with both versions that `cms-verify` passed. With the first report taken out it failed.
- **For the module review:** two reopenings at the same moment were not run, only reasoned; one damaged record makes the whole Figures page refuse; after a second release of a closed case the custody history does not list step 10; the month field of the figures stands above the heading.
- **F10.1, 2026-12-23:** tried with the built programs, software tokens and a browser. The part "in force" used an appointment written by a small helper program, because the pages allow tomorrow at the earliest. The Auditor server was not part of that run.
- **F10.1, for the module review:** `GET /api/acting` does not check signatures, so a forged appointment would be listed there, though it gives no right; an appointment that waits for its confirmation is not listed for the Super Admin.
- **F10.4, 2026-12-24:** `make validation-record` makes the record from a run of every test. The record is made once, at the end, and signed by hand. Before that run, bring `tools/validation_by_hand.json` up to date (erasure of files, load test, reviews).
