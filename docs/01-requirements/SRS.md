# Software Requirements Specification (SRS)

Layout follows IEEE/ISO/IEC 29148. Every requirement has an **ID**, a **priority** and a **check** (how it is proved). Tests are named after IDs (see `../06-process/tdd.md`).
- **MVP:** must be in the MVP ([../05-delivery/mvp.md](../05-delivery/mvp.md)).
- **R1:** first full release.
- **Later:** after release.

## 1. Introduction
- **Purpose:** state what the Blockchain Integrated Case Management System shall do.
- **Scope:** see [../00-project/vision-and-scope.md](../00-project/vision-and-scope.md).
- **Terms:** see [../00-project/glossary.md](../00-project/glossary.md).
- **References:**
  - `../reference/CMS-Pipeline-Architecture.pdf`
  - `../reference/CMS-Hardware-Requirement.pdf`
  - IT Act 2000 (DSC)
  - Bharatiya Sakshya Adhiniyam 2023, s.63
  - RFC 6962 (Merkle trees)

## 2. Overall description
- **Product perspective:** a self-contained web application on the organisation's own servers, plus a separate Auditor server and an offline verifier program.
- **Users:** the 7 roles in the vision document. About 120 users, about 50 at the same time.
- **Constraints:**
  - No outside network.
  - No external blockchain.
  - DSC (Class 3) for officers.
  - Standard library first ([../../CLAUDE.md](../../CLAUDE.md)).
- **Assumptions:**
  - Officers have DSC USB tokens.
  - Forensic images are made by the lab's own tools.
  - Storage option A is the default.

## 3. Functional requirements

### 3.1 Sign-in and roles (AUTH)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-AUTH-01 | Require user ID + password + one-time password (OTP) + DSC certificate check at sign-in | MVP | Test: each factor missing → refused |
| FR-AUTH-02 | Assign each user exactly one role from: IO, Lab Manager, Team Lead, Analyst, Auditor, Super Admin, Database Admin | MVP | Test |
| FR-AUTH-03 | Deny by default: each endpoint lists the roles allowed | MVP | Test every endpoint with every role |
| FR-AUTH-04 | Record every sign-in, including failures, in the audit log | MVP | Test |
| FR-AUTH-05 | End idle sessions after a set time | R1 | Test |

### 3.2 Case and evidence intake (CASE, ITEM)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-CASE-01 | Let an IO register a case: reference, date, unit, IO, nature of offence, examination required, priority requested with reason | MVP | Test |
| FR-CASE-02 | Accept case documents (request letter, seizure list, seal impression, others) and fingerprint each with SHA-256 on upload | MVP | Test with known vectors |
| FR-ITEM-01 | Let an IO add evidence items of 8 types: mobile phone/tablet, computer/laptop, storage media, CCTV recorder, drone, SIM card, digital files, online account data | MVP | Test |
| FR-ITEM-02 | Record per item: mark, seal number, seized on/place, seized by, photographs, plus type fields (IMEI, ICCID, make/model, lock PIN/pattern note) | MVP | Test |
| FR-ITEM-03 | Fingerprint each uploaded file (streamed SHA-256) and store it in write-once storage, named by its fingerprint | MVP | Test incl. 10 GB file without full load |
| FR-CASE-03 | Require the IO's DSC signature to submit the case; submission creates a ledger block | MVP | Test |

### 3.3 Lab workflow (WF)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-WF-01 | Enforce the 10-step order in `../02-architecture/architecture.md` §1; out-of-order actions are refused | MVP | State-machine test, all transitions |
| FR-WF-02 | Lab Manager acceptance check (seals, documents) with accept or reject-with-reason | MVP | Test |
| FR-WF-03 | Lab Manager sets priority: Critical, Urgent or Routine | MVP | Test |
| FR-WF-04 | Team Lead assigns an analyst; the screen shows each analyst's open cases | MVP | Test |
| FR-WF-05 | Analyst confirms receipt and seal condition, and records image fingerprints; a fingerprint mismatch blocks the step | MVP | Test |
| FR-WF-06 | Analyst uploads the report and signs it with DSC | MVP | Test |
| FR-WF-07 | Team Lead technical review and Lab Manager final review: approve or return with reason | MVP | Test |
| FR-WF-08 | Release the report and court package to the IO | MVP | Test |
| FR-WF-09 | Every workflow action needs the actor's DSC signature and creates exactly one ledger block in the same database transaction | MVP | Test: failure rolls back both |
| FR-WF-10 | A case on hold refuses every workflow action until the Auditor clears it | MVP | Test |

### 3.4 Blockchain ledger and Merkle trees (LED, MRK)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-LED-01 | Store one block per recorded action with: number, time (UTC), case, action, actor, role, canonical content, file fingerprints, DSC signature, previous code, code | MVP | Test |
| FR-LED-02 | Compute block code = SHA-256(canonical content ‖ previous code); block 1 uses 32 zero bytes as previous code | MVP | Fixed vectors |
| FR-LED-03 | Make ledger tables add-only in code **and** in database permissions | MVP | Test: UPDATE/DELETE as app user fails |
| FR-MRK-01 | Maintain a ledger Merkle tree over block codes using RFC 6962 leaf/node hashing | MVP | RFC 6962 test vectors |
| FR-MRK-02 | Produce inclusion proofs (block in tree) and consistency proofs (old tree in new tree) | MVP | Test vectors + property tests |
| FR-MRK-03 | Build a case Merkle tree over each case's block codes | R1 | Test |

### 3.5 Auditor (AUD, ALR)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-AUD-01 | Run the Auditor service on a separate server; push each new block code to it as it is created | MVP | Integration test |
| FR-AUD-02 | Every hour: recalculate the chain and the Merkle root, compare with the Auditor's copy, and sign and store a checkpoint | MVP | Test with tampered DB |
| FR-AUD-03 | On a mismatch, pinpoint the changed block(s) by top-down Merkle comparison | MVP | Test: change one block among 10,000 → found |
| FR-ALR-01 | On a mismatch, alert the Lab Manager and Auditor (in app; SMS in R1) and put the affected case on hold | MVP | Test |
| FR-AUD-04 | Allow the Auditor to run a check on demand | R1 | Test |

### 3.6 Audit log, admin limits, gateway (LOG, ADM, GW)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-LOG-01 | Record every action and attempt (user, role, IP, time, action, result) in an add-only audit log stored on the Auditor server | MVP | Test |
| FR-ADM-01 | Give Super Admin and Database Admin no create, edit, approve, sign or delete rights over case records; refused attempts are logged | MVP | Test |
| FR-ADM-02 | Refuse admins access to their own activity log | MVP | Test |
| FR-GW-01 | Allow admin server/database access only through the recorded gateway, with recordings copied to the Auditor | R1 | Deployment test |

### 3.7 Views (DASH)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-DASH-01 | Show each role its dashboard as in `../04-ui/ui-spec.md` | MVP | UI test |
| FR-DASH-02 | Show a case's custody timeline: each step, officer, signature status, where saved, ledger block | MVP | UI test |
| FR-DASH-03 | Auditor screens: integrity checks, blockchain ledger, alerts, audit log | MVP | UI test |

### 3.8 Court package and verifier (CRT, VER)
| ID | The system shall | Pri | Check |
|---|---|---|---|
| FR-CRT-01 | Export a court package: report, custody timeline, case blocks, case Merkle root, inclusion proofs, signed checkpoint, file fingerprints, pre-filled Section 63 certificate | R1 | Test |
| FR-VER-01 | Provide an offline verifier program that checks a court package without network access to the system | R1 | Test on clean machine |

## 4. Non-functional requirements
| ID | Requirement | Pri | Check |
|---|---|---|---|
| NFR-SEC-01 | No secrets in logs, URLs or errors; passwords hashed with a memory-hard function | MVP | Review + test |
| NFR-SEC-02 | All traffic on the internal network uses TLS | MVP | Deployment test |
| NFR-INT-01 | SHA-256 for all hashes; the algorithm name is stored with each hash | MVP | Test |
| NFR-INT-02 | Times stored in UTC, shown in IST | MVP | Test |
| NFR-PERF-01 | Pages respond in under 2 s for 50 simultaneous users on Option 1 hardware | R1 | Load test |
| NFR-PERF-02 | Hourly check of 100,000 blocks completes in under 5 minutes | MVP | Benchmark |
| NFR-PERF-03 | File hashing is streamed; memory use does not grow with file size | MVP | Test |
| NFR-AVL-01 | Nightly backup and a tested restore procedure | R1 | Restore drill |
| NFR-OPS-01 | No outside network connections at run time | MVP | Network test |
| NFR-USE-01 | UI text in plain official English; status shown as text + icon, with red only for refused/mismatch/on hold | MVP | UI review |

## 5. Acceptance (MVP)
The MVP passes when the scenario in [../05-delivery/mvp.md](../05-delivery/mvp.md) §3 runs end to end and every MVP requirement above has a passing test.
