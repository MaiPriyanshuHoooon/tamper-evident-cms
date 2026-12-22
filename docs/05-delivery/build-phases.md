# Build phases

Each phase is one or more **modules**, and each module is a list of **features** (tickets). **The working checklist, feature by feature with ticks, is [`../../phases/`](../../phases/README.md).** This page is the summary; `tools/check_gaps.py` checks the two agree.
- **After every feature:** tests green, entry in `REVIEW.md`, commit and push (autonomous mode, CLAUDE.md §3; see [../06-process/workflow.md](../06-process/workflow.md)).
- **After every module:** code review, security audit, findings fixed and recorded in `REVIEW.md`. The user reviews later from `REVIEW.md`.
- **Before every phase:** the user gave a standing go-ahead for all phases on 2026-12-15 (autonomous mode).

Requirement phases (P) are set in [../01-requirements/SRS.md](../01-requirements/SRS.md). Build phases (B) are the order of work.

| Requirement phase | Name | Build phases |
|---|---|---|
| **P1** | MVP | B0–B4 |
| **P2** | Court and pilot | B5–B6 |
| **P3** | Retention | B7 |

Each requirement ID is listed in one row only. Its phase here is its phase in the SRS.

| Phase | Module | Features (tickets) | Exit test | SRS |
|---|---|---|---|---|
| **B0** Setup (P1) | M0 Foundation | Repository layout, Go module, Vite app, PostgreSQL in Docker for tests, migrations, test script (`make test`, run on our own machine), add-only grants, no person can sign in as the table owner, test that no outside connection is made | `make test` runs an empty suite; UPDATE on a ledger table fails; no outside connection | FR-LED-03, NFR-OPS-01 |
| **B1** Core (P1) | M1 Ledger | Canonical JSON, block envelope (all fields, DSC signature and certificate, or the sign-in record number for a session action), block code over the whole block, block append under an advisory lock, one-time signing ID, case block numbering, Merkle tree (RFC 6962), inclusion and consistency proofs, master copy with one function that rebuilds case tables from blocks, correction block, SHA-256 with algorithm name, UTC times | RFC 6962 vectors pass; 50 simultaneous signers all saved; drop and rebuild gives identical tables; changing any field changes the code | FR-LED-01, FR-LED-02, FR-LED-04, FR-LED-05, FR-LED-06, FR-MRK-01, FR-MRK-02, NFR-INT-01, NFR-INT-02 |
| | M2 Identity | Users and roles, password (memory-hard hash) + authenticator code + DSC certificate check, DSC signing helper that shows what is signed and asks for the PIN once per sitting in the signing program, then one click "Sign" (ADR first; its receipt check and step-10 check are tested against the Auditor in B4), token locks after 30 minutes idle with the officer still signed in (PIN again at the next signature); sign-out or token removal ends the sign-in, certificate chain and revocation list kept with each signature, deny-by-default role check, sign-in audit, two-person change of users, roles and certificates, no secrets in logs | Every endpoint × every role test; one person alone changing a certificate is refused | FR-AUTH-01, FR-AUTH-02, FR-AUTH-03, FR-AUTH-04, FR-AUTH-05, FR-SIG-01, FR-SIG-04, FR-SIG-05, FR-ADM-04, NFR-SEC-01, FR-SIG-02 |
| **B2** Intake (P1) | M3 Intake | Streamed hashing + write-once store, case form with legal fields, legal due date and reason, documents, Part A prompt for uploaded files, 8 item types, Schedule device fields, condition at seizure and arrival, encrypted lock PIN with signed reveal, submit with one DSC signature → block | MVP scenario step 1 | FR-CASE-01, FR-CASE-02, FR-CASE-03, FR-CASE-04, FR-CASE-05, FR-ITEM-01, FR-ITEM-02, FR-ITEM-03, FR-ITEM-04, FR-ITEM-05, FR-ITEM-06, FR-CRT-03, NFR-PERF-03 |
| **B3** Workflow (P1) | M4 Workflow | State machine kept per item for steps 5–7, acceptance, priority, assign each item (one click on "Sign" for items of several cases, one signed block per case), receipt, seal check and fingerprint check in one signature, imaging and verification fingerprints of a device in a second signed block, report, no self-review, technical review only when every item is reported, reviews with returns, release, hold refuses every action, re-seal, return and close | MVP scenario steps 2, 3 and 12 | FR-WF-01, FR-WF-02, FR-WF-03, FR-WF-04, FR-WF-05, FR-WF-06, FR-WF-07, FR-WF-08, FR-WF-09, FR-WF-10, FR-WF-11, FR-WF-12, FR-WF-13, FR-WF-14, FR-WF-17, FR-WF-18 |
| | M5 Screens | All dashboards and the custody timeline, per `../04-ui/ui-spec.md`; status as text + icon | UI review by the user | FR-DASH-01, FR-DASH-02, NFR-USE-01 |
| **B4** Oversight (P1) | M6 Auditor | Separate `cms-auditor` with its own credentials, whole-block feed and signed receipts, comparison every 30 seconds, hourly check (chain, signatures, case tables, root), pinpointing, live alert from the database command log, immediate check, check on open and before export, nightly file check, hold kept on the Auditor, incident record and two-signature release, no release without receipts, clock for all servers, own sign-in and screens, TLS between servers | MVP scenario steps 7–11 | FR-AUD-01, FR-AUD-02, FR-AUD-03, FR-AUD-04, FR-AUD-05, FR-AUD-06, FR-AUD-07, FR-AUD-08, FR-AUD-09, FR-AUD-10, FR-AUD-11, FR-ALR-01, FR-ALR-02, FR-ALR-03, FR-ALR-04, FR-DASH-03, NFR-PERF-02, NFR-SEC-02, FR-AUD-12, FR-AUD-13 |
| | M7 Admin limits | Audit log on the Auditor, no case content for administrators, refused attempts logged, own-log refusal, Super Admin database account that may only view health figures, encrypted backups under a service account | MVP scenario steps 4–6 | FR-LOG-01, FR-ADM-01, FR-ADM-02, FR-ADM-03, FR-ADM-05, FR-ADM-06, NFR-AVL-02 |
| **— MVP complete: full MVP scenario run with the user —** | | | | |
| **B5** Court (P2) | M8 Court package | Case Merkle tree, case block count signed by the Auditor, package export with incidents, Section 63 (and Section 65B) certificate with Part A and Part B, wording of the record, revocation lists by removable media, `cms-verify` | Package verifies on a clean PC; a package with one block removed fails | FR-MRK-03, FR-CRT-01, FR-CRT-02, FR-CRT-04, FR-CRT-05, FR-VER-01, FR-SIG-03, FR-ALR-05 |
| **B6** Pilot (P2) | M9 Operations | Access gateway, backups + restore drill, load test, hardware install guide | Restore drill passes; 50 users under 2 s | FR-GW-01, NFR-PERF-01, NFR-AVL-01 |
| | M10 Pilot readiness | Acting officer, amended report, turnaround and rejection figures, signed validation record, pilot | Pilot running | FR-AUTH-06, FR-WF-16, FR-DASH-04, FR-LAB-07 |
| **B7** Retention (P3) | M11 Retention | Retention period for each case, erasure of files only after that period or on a court order, with two signatures | Erasure refused with one signature; ledger record and fingerprints stay | FR-RET-02 |

## Order inside a module
1. `grill-me`: settle open questions with the user.
2. `to-spec` → `to-tickets`: one ticket per feature, each with SRS IDs.
3. For each ticket: test-writer → executor → tests run once at the end → `REVIEW.md` entry → commit and push.
4. code-reviewer → security-auditor → record in `../08-reviews/` and `REVIEW.md` → next module.
