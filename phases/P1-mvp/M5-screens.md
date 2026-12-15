# M5 · Screens

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B3 Workflow

## What it is
Every dashboard and the custody timeline, built to the mockups. Status is plain text with an icon; red only for refused, mismatch, on hold and alerts.

## Where
- **Code:** `web/src/`
- **Read first:** `docs/04-ui/ui-spec.md` and `docs/04-ui/mockups/` (one PNG per screen)
- **Exit test:** UI review by the user (logged in `REVIEW.md` for later).

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ⬜ | F5.1 | Layout, tokens and status style from ui-spec §1–3; sign-in screens | NFR-USE-01 | Matches `login.png`, `login-dsc.png` | — |
| ⬜ | F5.2 | Role dashboards: IO, Lab Manager, Team Lead, Analyst, Super Admin | FR-DASH-01 | Each matches its mockup | — |
| ⬜ | F5.3 | Intake screens (case form, items, Part A, PIN grid) and signing screens | — | Match `intake-a/b.png`, `sp-*.png` | — |
| ⬜ | F5.4 | Custody timeline: each step, officer, signature status, ledger block | FR-DASH-02 | Matches `case-timeline.png` | — |

## Module review
- Code review: not run
- Security audit: not run

## Notes
_None yet._
