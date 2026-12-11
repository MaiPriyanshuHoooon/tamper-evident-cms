# Build phases

Each phase is one or more **modules**, and each module is a list of **features** (tickets).
- **After every feature:** tests green, then stop for the user's review ([../06-process/workflow.md](../06-process/workflow.md)).
- **After every module:** code review, security audit, then the user's module review.
- **Before every phase:** the user gives the go-ahead.

Requirement phases (P) are set in [../01-requirements/SRS.md](../01-requirements/SRS.md). Build phases (B) are the order of work.

| Requirement phase | Name | Build phases |
|---|---|---|
| **P1** | MVP | B0–B4 |
| **P2** | Court and pilot | B5–B6 |
| **P3** | Laboratory quality (ISO/IEC 17025) | B7 |
| **P4** | Scale | B8 |

Each requirement ID is listed in one row only. Its phase here is its phase in the SRS.

| Phase | Module | Features (tickets) | Exit test | SRS |
|---|---|---|---|---|
| **B0** Setup (P1) | M0 Foundation | Repository layout, Go module, Vite app, PostgreSQL in Docker for tests, migrations, CI script (`make test`), add-only grants, no person can sign in as the table owner, test that no outside connection is made | `make test` runs an empty suite; UPDATE on a ledger table fails; no outside connection | FR-LED-03, NFR-OPS-01 |
| **B1** Core (P1) | M1 Ledger | Canonical JSON, block envelope (all fields, DSC signature, certificate), block code over the whole block, block append under an advisory lock, one-time signing ID, case block numbering, Merkle tree (RFC 6962), inclusion and consistency proofs, master copy with one function that rebuilds case tables from blocks, correction block, SHA-256 with algorithm name, UTC times | RFC 6962 vectors pass; 50 simultaneous signers all saved; drop and rebuild gives identical tables; changing any field changes the code | FR-LED-01, FR-LED-02, FR-LED-04, FR-LED-05, FR-LED-06, FR-MRK-01, FR-MRK-02, NFR-INT-01, NFR-INT-02 |
| | M2 Identity | Users and roles, password (memory-hard hash) + authenticator code + DSC certificate check, DSC signing helper that shows what is signed (ADR first), certificate chain and revocation list kept with each signature, deny-by-default role check, sign-in audit, two-person change of users, roles and certificates, no secrets in logs | Every endpoint × every role test; one person alone changing a certificate is refused | FR-AUTH-01, FR-AUTH-02, FR-AUTH-03, FR-AUTH-04, FR-SIG-01, FR-SIG-04, FR-ADM-04, NFR-SEC-01, FR-SIG-02 |
| **B2** Intake (P1) | M3 Intake | Streamed hashing + write-once store, case form with legal fields, legal due date and reason, documents, Part A prompt for uploaded files, 8 item types, Schedule device fields, condition at seizure and arrival, encrypted lock PIN with signed reveal, submit with one DSC signature → block | MVP scenario step 1 | FR-CASE-01, FR-CASE-02, FR-CASE-03, FR-CASE-04, FR-CASE-05, FR-ITEM-01, FR-ITEM-02, FR-ITEM-03, FR-ITEM-04, FR-ITEM-05, FR-ITEM-06, FR-CRT-03, NFR-PERF-03 |
| **B3** Workflow (P1) | M4 Workflow | State machine kept per item for steps 5–7, acceptance, priority, assign each item, receive/verify with imaging and verification fingerprints, report, no self-review, technical review only when every item is reported, reviews with returns, release, hold refuses every action, re-seal, return and close | MVP scenario steps 2, 3 and 12 | FR-WF-01, FR-WF-02, FR-WF-03, FR-WF-04, FR-WF-05, FR-WF-06, FR-WF-07, FR-WF-08, FR-WF-09, FR-WF-10, FR-WF-11, FR-WF-12, FR-WF-13, FR-WF-14, FR-WF-17, FR-WF-18 |
| | M5 Screens | All dashboards and the custody timeline, per `../04-ui/ui-spec.md`; status as text + icon | UI review by the user | FR-DASH-01, FR-DASH-02, NFR-USE-01 |
| **B4** Oversight (P1) | M6 Auditor | Separate `cms-auditor` with its own credentials, whole-block feed and signed receipts, comparison every 30 seconds, hourly check (chain, signatures, case tables, root), pinpointing, live alert from the database command log, immediate check, check on open and before export, nightly file check, hold kept on the Auditor, incident record and two-signature release, no release without receipts, clock for all servers, own sign-in and screens, TLS between servers | MVP scenario steps 7–11 | FR-AUD-01, FR-AUD-02, FR-AUD-03, FR-AUD-04, FR-AUD-05, FR-AUD-06, FR-AUD-07, FR-AUD-08, FR-AUD-09, FR-AUD-10, FR-AUD-11, FR-ALR-01, FR-ALR-02, FR-ALR-03, FR-ALR-04, FR-DASH-03, NFR-PERF-02, NFR-SEC-02, FR-AUD-12, FR-AUD-13 |
| | M7 Admin limits | Audit log on the Auditor, no case content for administrators, refused attempts logged, own-log refusal, Database Admin account that may only view health figures, encrypted backups under a service account | MVP scenario steps 4–6 | FR-LOG-01, FR-ADM-01, FR-ADM-02, FR-ADM-03, FR-ADM-05, FR-ADM-06, NFR-AVL-02 |
| **— MVP complete: full MVP scenario run with the user —** | | | | |
| **B5** Court (P2) | M8 Court package | Case Merkle tree, case block count signed by the Auditor, package export with incidents, Section 63 (and Section 65B) certificate with Part A and Part B, wording of the record, signature check as at signing time, revocation lists by removable media, `cms-verify` | Package verifies on a clean PC; a package with one block removed fails | FR-MRK-03, FR-CRT-01, FR-CRT-02, FR-CRT-04, FR-CRT-05, FR-VER-01, FR-SIG-03, FR-ALR-05 |
| **B6** Pilot (P2) | M9 Operations | Access gateway, session timeout, backups + restore drill, load test, hardware install guide | Restore drill passes; 50 users under 2 s | FR-GW-01, FR-AUTH-05, NFR-PERF-01, NFR-AVL-01 |
| | M10 Pilot readiness | Acting officer, interim report, turnaround and rejection figures, signed validation record, pilot | Pilot running | FR-AUTH-06, FR-WF-15, FR-DASH-04, FR-LAB-07 |
| **B7** Laboratory quality, ISO/IEC 17025 (P3) | M11 Tools and people | Register of tools with calibration dates, analyst authorisations, workload by items, data size, difficulty and due date | Expired tool cannot be picked; assignment without authorisation refused | FR-LAB-01, FR-LAB-02, FR-DASH-05 |
| | M12 Work records | Bench notes, separate review checklists, non-conforming work, court summonses, tool hash values as labelled text, amended reports | Bench note cannot be edited; amended report keeps the old one | FR-LAB-03, FR-LAB-04, FR-LAB-05, FR-LAB-06, FR-ITEM-08, FR-WF-16 |
| **B8** Scale (P4) | M13 Scale | Resumable upload, offline fingerprint list, closed cases to lower-cost write-once storage, retention period and two-signature erasure | Upload cut mid-way resumes; erasure refused with one signature | FR-ITEM-07, FR-RET-01, FR-RET-02 |

## Order inside a module
1. `grill-me`: settle open questions with the user.
2. `to-spec` → `to-tickets`: one ticket per feature, each with SRS IDs.
3. For each ticket: test-writer → executor → **stop for user review** → commit.
4. code-reviewer → security-auditor → record in `../08-reviews/` → **stop for the user's module review**.
