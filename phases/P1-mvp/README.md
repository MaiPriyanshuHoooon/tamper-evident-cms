# Phase 1 · MVP

The smallest version that does the whole job safely. A case goes through all 12 steps, every custody step and decision is DSC-signed, every action is a ledger block, and the Auditor server detects any change made outside the application. No real cases yet: those start with the pilot in Phase 2.

**Build steps:** B0–B4 · **SRS phase:** P1

**Ready when:** A case goes through all 12 steps. A change made with full control of the server is normally found within 60 seconds, the case is held, and only two signatures release it. The full acceptance scenario in `docs/05-delivery/mvp.md` §3 passes.

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

## Modules

| Status | Module | Build step | Features | Exit test |
|---|---|---|---|---|
| ✅ | [M0 Foundation](M0-foundation.md) | B0 Setup | 5 | `make test` runs; an `UPDATE` on a ledger table fails; no outside connection is made. |
| ✅ | [M1 Ledger](M1-ledger.md) | B1 Ledger and sign-in | 7 | RFC 6962 test vectors pass; 50 simultaneous signers all saved; drop and rebuild gives identical tables; changing any field changes the code. |
| 🟡 | [M2 Identity and signing](M2-identity.md) | B1 Ledger and sign-in | 10 | Every endpoint × every role is tested; one person alone changing a certificate is refused. |
| ✅ | [M3 Intake (steps 1–2)](M3-intake.md) | B2 Intake | 10 | MVP scenario step 1 (`docs/05-delivery/mvp.md` §3). |
| ✅ | [M4 Workflow (steps 3–12)](M4-workflow.md) | B3 Workflow | 16 | MVP scenario steps 2, 3 and 12. |
| 🟡 | [M5 Screens](M5-screens.md) | B3 Workflow | 14 | UI review by the user (logged in `REVIEW.md` for later). |
| 🟡 | [M6 Auditor and protection](M6-auditor.md) | B4 Auditor and protection | 20 | MVP scenario steps 7–11. |
| ✅ | [M7 Admin limits](M7-admin-limits.md) | B4 Auditor and protection | 7 | MVP scenario steps 4–6. |

At the end of each module: code-reviewer, then security-auditor, fixes, and the record in `docs/08-reviews/` and `REVIEW.md` → *Module reviews*.
