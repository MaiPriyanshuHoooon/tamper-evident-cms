# Phases: the build checklist

This folder is the **working checklist** for the whole build. It follows the phases and build steps of `docs/reference/CMS-Pipeline-Architecture-v2.pdf` §14 and `docs/05-delivery/build-phases.md`. Every SRS requirement ID appears in the phase the SRS gives it (`tools/check_gaps.py` checks this).

## How to use it

- **Claude:** open only the module file you are working on. Build its features top to bottom. When a feature's tests have run and passed, set its status to ✅, put its one-line commit message in the Commit column, and add the entry to `REVIEW.md`. When every feature of a module is ✅, run the module review (CLAUDE.md §3) and tick the module in its phase `README.md`.
- **Priyanshu:** this page shows where the build is. The phase `README.md` shows each module; the module file shows each feature, with the commit to review.
- **Folder rule:** one folder per phase, one file per module. New work goes in the module it belongs to. Do not add files elsewhere for planning.

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

## Phases

| Status | Phase | Build steps | Modules | Ready when |
|---|---|---|---|---|
| 🟡 | [Phase 1 · MVP](P1-mvp/README.md) | B0–B4 | M0, M1, M2, M3, M4, M5, M6, M7 | A case goes through all 12 steps. A change made with full control of the server is normally found within 60 seconds, the case is held, and only two signatures release it. The full acceptance scenario in `docs/05-delivery/mvp.md` §3 passes. |
| ⬜ | [Phase 2 · Court and pilot](P2-court-and-pilot/README.md) | B5–B6 | M8, M9, M10 | A court package is verified on a separate computer. Backup and restore are tested. The pilot is running. |
| ⬜ | [Phase 3 · Retention](P3-retention/README.md) | B7 | M11 | Erasure with one signature is refused, and the ledger still proves what was held. |
| ⬜ | [End phase · Final acceptance and handover](P-end/README.md) | — | E | Every item below is ticked, and Priyanshu has ticked every entry in `REVIEW.md`. |
