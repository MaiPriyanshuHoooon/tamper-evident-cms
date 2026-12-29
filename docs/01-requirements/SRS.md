# Software Requirements Specification (SRS)

Layout follows IEEE/ISO/IEC 29148. Every requirement has an **ID**, a **phase** and a **check** (how it is proved). Tests are named after IDs (see `../06-process/tdd.md`).

| Phase | Name | Build phases |
|---|---|---|
| **P1** | MVP ([../05-delivery/mvp.md](../05-delivery/mvp.md)) | B0–B4 |
| **P2** | Court and pilot | B5–B6 |
| **P3** | Retention | B7 |

Why each requirement was added after the first review, and why some points were dropped, is in [gap-register.md](gap-register.md). The lighter signing rule is in ADR-014.

## 1. Introduction
- **Purpose:** state what the Tamper-Evident Case Management System shall do.
- **Scope:** see [../00-project/vision-and-scope.md](../00-project/vision-and-scope.md).
- **Terms:** see [../00-project/glossary.md](../00-project/glossary.md).
- **References:**
  - `../reference/CMS-Pipeline-Architecture-v2.pdf` and `../reference/CMS-Gaps-Covered.pdf`
  - IT Act 2000 (DSC; s.79A Examiner of Electronic Evidence)
  - Bharatiya Sakshya Adhiniyam 2023 (BSA), s.63 and its Schedule, and s.170(2); Indian Evidence Act 1872, s.65B
  - ISO/IEC 17025:2017 clause 7.11 (validation of the system itself)
  - RFC 6962 (Merkle trees), RFC 6238 (one-time codes)

## 2. Overall description
- **Product perspective:** a self-contained web application on the organisation's own servers, plus a separate Auditor server and an offline verifier program.
- **Users:** the 6 roles in the vision document. About 120 users, about 50 at the same time.
- **Constraints:**
  - No outside network.
  - No external blockchain.
  - DSC (Class 3) for officers.
  - Standard library first ([../../CLAUDE.md](../../CLAUDE.md)).
- **Assumptions:**
  - Officers and administrators have DSC USB tokens.
  - Forensic images are made by the lab's own tools.
  - Storage option A is the default.
- **Out of scope:** evidence store-room (Malkhana) integration, store-room custodian role, shelf tracking and barcodes; live links to outside police systems.

## 3. Functional requirements

### 3.1 Sign-in and roles (AUTH)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-AUTH-01 | Require user ID + password + one-time code from an authenticator device + DSC certificate check at sign-in. No SMS and no outside service | P1 | Test: each factor missing → refused |
| FR-AUTH-02 | Assign each user exactly one role from: IO, Lab Manager, Team Lead, Analyst, Auditor, Super Admin | P1 | Test |
| FR-AUTH-03 | Deny by default: each endpoint lists the roles allowed. An IO sees only their own cases, and an analyst only their assigned items | P1 | Test every endpoint with every role |
| FR-AUTH-04 | Record every sign-in, including failures, in the audit log | P1 | Test |
| FR-AUTH-05 | Lock the officer's DSC token after 30 minutes idle, keeping the officer signed in; the next signature asks for the PIN again in the signing program. End both the sign-in and the sitting on sign-out or when the token is removed | P1 | Test: idle → token locked, still signed in, PIN asked at next signature; sign-out and token removal each end the sign-in |
| FR-AUTH-06 | Let a Lab Manager or Team Lead hand duties to a named acting officer for fixed dates, confirmed as in FR-ADM-04. It ends by itself, every action shows "acting for", and FR-WF-11 still applies | P2 | Test: before, during and after the dates |

### 3.2 Case and evidence intake (CASE, ITEM)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-CASE-01 | Let an IO register a case: reference, date, unit, IO, nature of offence, examination required, priority requested with reason | P1 | Test |
| FR-CASE-02 | Accept case documents (request letter, seizure list, seal impression, others) and fingerprint each with SHA-256 on upload | P1 | Test with known vectors |
| FR-CASE-03 | Require the IO's DSC signature to submit. One signature covers the case and every item shown on the review screen, and creates one ledger block | P1 | Test |
| FR-CASE-04 | Record the legal details in separate fields: FIR, General Diary or court-order number and date (at least one); police station; sections of law; forwarding court; and whether the matter was already pending before 1 July 2024 | P1 | Test |
| FR-CASE-05 | Record the legal due date entered by the IO and its reason (for example, accused in custody), show it on every queue, and sort by it within each priority. The system does not calculate this date | P1 | Test |
| FR-ITEM-01 | Let an IO add evidence items of 8 types: mobile phone/tablet, computer/laptop, storage media, CCTV recorder, drone, SIM card, digital files, online account data | P1 | Test |
| FR-ITEM-02 | Record per item: mark, seal number, seized on/place, seized by, photographs, plus type fields | P1 | Test |
| FR-ITEM-03 | Fingerprint each uploaded file (streamed SHA-256) and store it in write-once storage, named by its fingerprint | P1 | Test incl. 10 GB file without full load |
| FR-ITEM-04 | Record the device details that the BSA s.63 certificate asks for: make, model, colour, serial number, and IMEI / UIN / UID / MAC / Cloud ID as applicable | P1 | Test: every certificate field has a source |
| FR-ITEM-05 | Keep a device's lock PIN, password or pattern encrypted, outside the ledger and the logs. Only the analyst assigned to that item can reveal it; each reveal is DSC-signed and becomes a ledger block; everyone else sees "Held, hidden". Patterns are entered on a 3 × 3 grid with a keyboard alternative | P1 | Test: no other role, log, block or export contains it |
| FR-ITEM-06 | Record the item's condition at seizure and at arrival: power on/off, network isolation (flight mode, shielded bag), battery level, visible damage, SIM and memory card present. Photographs are required both times | P1 | Test |

### 3.3 Lab workflow (WF)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-WF-01 | Enforce the 12-step order in `../02-architecture/architecture.md` §1; out-of-order actions are refused | P1 | State-machine test, all transitions |
| FR-WF-02 | Lab Manager acceptance check (seals, documents, condition), recording who handed the items over and who received them, with accept or reject-with-reason | P1 | Test |
| FR-WF-03 | Lab Manager sets priority: Critical, Urgent or Routine. The priority the IO asked for is kept and shown beside it | P1 | Test |
| FR-WF-04 | Team Lead assigns an analyst to **each item**; items of one case may go to different analysts; the screen shows each analyst's open items. One click on "Sign" may assign items of several cases listed on one screen; each case gets its own signed block. After receipt, a change of analyst is signed by both, or by the Team Lead with a reason if the first is absent | P1 | Test |
| FR-WF-05 | Analyst confirms receipt and seal condition, and for an uploaded file the fingerprint, with one signature. For a device, a second signed block records the fingerprint taken when the image was made and again when it was verified; for an uploaded file, compares it with the fingerprint from intake. A mismatch stops the step and is recorded as a signed block. A seal with the right number that is broken is recorded in the receipt with a note and at least one photograph; no further step is taken on the item until the Lab Manager, with a signature and a reason, lets the work go on or sends the item back as after a wrong seal. It is not the person who recorded it who decides. Who handed the item over is recorded | P1 | Test |
| FR-WF-06 | Analyst uploads the report for each assigned item, naming the tool and version used, with the tool's own log attached, and signs it with DSC | P1 | Test |
| FR-WF-07 | Team Lead technical review and Lab Manager final review: approve or return with reason; every reason is kept | P1 | Test |
| FR-WF-08 | Release the reports of all items to the IO as one case report (the court package is added in P2, FR-CRT-01) | P1 | Test |
| FR-WF-09 | Every recorded action creates exactly one ledger block in the same database transaction. Custody and decision actions need the actor's DSC signature: submit, case rejection, acceptance with priority, assignment, receipt, imaging fingerprints, fingerprint mismatch, decision on a broken seal, lock-PIN reveal, report, both reviews (approve or return), release, re-seal and its reassignment, return, reason for keeping, change of analyst or IO, "Not examined", every correction, case reopening, hold placed, restored and released, incident record, user, role and certificate changes, maintenance window, revocation-list import, erasure (full list: SDS §10.3). Only actions that change no record, custody or decision are **session actions**: the report download at step 10, and comments. They are recorded with the user, role and the number of the sign-in record, and marked as such | P1 | Test: a DSC action sent as a session block → refused by the server and the Auditor |
| FR-WF-10 | A case on hold refuses every workflow action until it is released under FR-ALR-04 | P1 | Test |
| FR-WF-11 | Refuse a review by the person who wrote the report, and refuse the final review to the person who did the technical review. Refuse both reviews to whoever was ever the analyst of an item of the case (assigned and received it, or assigned it in a reopened case, where no receipt follows), also after a change of analyst | P1 | Test |
| FR-WF-12 | Start the technical review only when every item of the case has a signed report | P1 | Test |
| FR-WF-13 | Step 11: the analyst re-seals each item and records the new seal number and impression, condition and photograph | P1 | Test |
| FR-WF-14 | Step 12: the IO signs for each returned item. The case closes when every item is returned, or the Lab Manager has signed the reason for keeping it. Uploaded files are not returned. Who handed the item over is recorded | P1 | Test |
| FR-WF-17 | After a fingerprint mismatch, let the Lab Manager sign an item as "Not examined" with the reason; it counts as finished for FR-WF-12 | P1 | Test |
| FR-WF-18 | Let the Lab Manager and a new IO sign a change of IO for a case, and let the Team Lead give re-sealing to another analyst when the first is absent | P1 | Test |
| FR-WF-16 | Allow the Lab Manager to reopen a released case for an amended report. The old report stays, and the new version states what changed. A returned device is not received again. The Team Lead can name another analyst for a reopened item (FR-WF-04), who works from the stored image and signs in his or her own name. The lock secret can be shown again to the present analyst of a reopened item (FR-ITEM-05). The IO downloads only the latest released report; the court package holds every version | P2 | Test |

### 3.4 Hash-chained ledger and Merkle trees (LED, MRK)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-LED-01 | Store one block per recorded action with: block number, the case's own running number, time (UTC), case, action, actor, role, all recorded fields, file fingerprints, DSC signature and signer's certificate (or, for a session action, the non-secret number of the sign-in record), previous code, code | P1 | Test |
| FR-LED-02 | Compute block code = SHA-256 of the whole block, including the signature and certificate when present, and the previous code; block 1 uses 32 zero bytes as previous code | P1 | Fixed vectors; changing any field changes the code |
| FR-LED-03 | Make ledger tables add-only in code **and** in database permissions. No person can sign in as the owner of the tables | P1 | Test: UPDATE/DELETE fails as the app and as the Super Admin's database account |
| FR-LED-04 | Treat the ledger as the master copy: blocks hold every recorded field (except FR-ITEM-05 secrets), and the case tables can be rebuilt from them | P1 | Test: drop and rebuild gives identical tables |
| FR-LED-05 | Correct a mistake only by a new block that names the earlier block and gives the reason. After acceptance only free-text fields, and identity fields with the Lab Manager's second signature; the legal details of the case (FIR, General Diary and court-order number and date, sections of law, forwarding court, police station) are identity fields, never the case reference, unit, IO or registration day, and the corrected case passes the rules of the case form (D-76); old and new value are shown; nothing after release. After the technical review, a correction of a device's identity or of the examination asked sends the case back to the Team Lead, and no release is possible before a new technical review (D-77) (SDS §3.5). Never a user, role, certificate, fingerprint, accepted seal number, decision or assignment | P1 | Test |
| FR-LED-06 | Let several officers sign at the same time without refusing any of them: each signs a one-time ID, and block numbers are given at saving | P1 | Test: 50 at once |
| FR-MRK-01 | Maintain a ledger Merkle tree over block codes using RFC 6962 leaf/node hashing | P1 | RFC 6962 test vectors |
| FR-MRK-02 | Produce inclusion proofs (block in tree) and consistency proofs (old tree in new tree) | P1 | Test vectors + property tests |
| FR-MRK-03 | Build a case Merkle tree over each case's block codes | P2 | Test |

### 3.5 Signatures over time (SIG)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-SIG-01 | Keep with every signature the signer's full certificate chain and the newest revocation list held at that moment | P1 | Test |
| FR-SIG-02 | Check a signature **as at the time the Auditor received it**, using its receipt as the record of that time, so that it can be checked after the certificate has expired | P1 | Test with an expired certificate |
| FR-SIG-05 | Ask for the DSC PIN once per sitting, at sign-in, in the signing program only; never in the web page. After that, each DSC signature is one click on "Sign" after the content has been shown. Never sign anything the officer was not shown | P1 | Test: no PIN prompt after sign-in; locked token → PIN asked again |
| FR-SIG-03 | Accept new revocation lists on removable media as a recorded two-person step, warn when the newest is more than 7 days old, and alert if a list shows that a certificate was already withdrawn when it signed | P2 | Test |
| FR-SIG-04 | The signing program on the officer's computer shows what is about to be signed, says that it has not read the files whose fingerprints are in it (they are chosen in the browser, ADR-063), checks each Auditor receipt and warns when one is missing after 5 minutes, and at step 10 checks the report received (FR-AUD-12). It reaches the Auditor directly, read-only, with the officer's DSC certificate, and gets only receipts for the officer's own blocks and releases of the officer's own cases | P1 | Test: server sends other content → refused or visible to the officer; a file whose fingerprint on the server differs is not attached |

### 3.6 Auditor and alerts (AUD, ALR)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-AUD-01 | Run the Auditor service on a separate server. Send each **whole block** to it as it is created; the Auditor answers with a signed receipt | P1 | Integration test |
| FR-AUD-02 | Every hour: recalculate the chain and the Merkle root, check every new signature, compare the case tables with the ledger, compare all with the Auditor's copy, and sign and store a checkpoint of the Auditor's own copy | P1 | Test with a tampered table, block and signature |
| FR-AUD-03 | On a mismatch, pinpoint the changed block(s) by top-down Merkle comparison, and the changed record(s) | P1 | Test: change one among 10,000 → found |
| FR-AUD-04 | Run a check on demand, and at once after any FR-ALR-02 alert | P1 | Test |
| FR-AUD-05 | Check a case against its blocks every time it is opened; before a report or court package is released or downloaded, also recalculate the fingerprints of its files. On failure, refuse and alert | P1 | Test |
| FR-AUD-06 | Refuse release and export until every block of the case has the Auditor's receipt; alert when a block waits more than 5 minutes. Until the receipt, show "Signed, awaiting Auditor" | P1 | Test: Auditor unreachable |
| FR-AUD-07 | Recalculate the fingerprints of stored files every night, covering every file at least once in 30 days | P1 | Test: change one stored file → found |
| FR-AUD-08 | Use the Auditor server as the clock for all servers, alert when a server differs by more than 60 seconds, and record a monthly comparison with Indian Standard Time | P1 | Test |
| FR-AUD-09 | Give the Auditor sign-in, screens and alerts on the Auditor server itself, working when the main server is down | P1 | Test |
| FR-AUD-10 | Every 30 seconds, compare the case tables and recalculated block codes on the main server with the Auditor's copy; a difference, or no comparison for 60 seconds, is an alert and starts a full check. Pause only in a maintenance window opened and closed by the Auditor and the Lab Manager | P1 | Test: change a row as the application's own account → found within 60 s |
| FR-AUD-11 | Before storing a block, the Auditor checks that its signer may take that action on that case in that state, and that it is not back-dated. It refuses a block marked "session" for an action that needs the DSC; for a session action it checks the role, case, state and that its saving time lies between the receipt of the block before it and its own receipt, so blocks queued during an outage are accepted. Before a hold or restore, it checks its own copy. After a restore from backup, it first fetches what it missed | P1 | Test: one person signs both steps → refused; back-dated block → alert |
| FR-ALR-01 | On a mismatch, put the affected case on hold at once, and alert the Lab Manager and the Auditor in the app and on the Auditor server's screens; an alert raised out of hours is shown at their next sign-in | P1 | Test |
| FR-ALR-02 | Send the database's own command log to the Auditor as it is written. Within 60 seconds, alert on any sign-in or command not made by a service account, or if the log stops. A Super Admin's database sign-in and health queries are shown as notices | P1 | Test: manual UPDATE; stop the log |
| FR-ALR-03 | Keep the hold on the Auditor server. The main server asks it before every step, and the Auditor refuses a receipt for any block of a case on hold. If the difference belongs to no single case, the whole ledger is held. If the Auditor cannot be reached, cases already on hold stay refused | P1 | Test: flip the main database by hand → still on hold |
| FR-ALR-04 | Release a hold only after an incident record (what changed, cause, how it was restored from the Auditor's copy, or that it could not be) is signed by **both** the Auditor and the Lab Manager. **Exception (D-74):** a hold that the Auditor placed only because records are missing at the end of the main ledger, as after a restore from a backup, ends by itself once every block of the Auditor's copy is back with its first receipt and a full check made since matches; no other difference may have been found while it stood. The end is a ledger record signed by the Auditor server and is not a release. The incident stays open until both have signed | P1 | Test: one signature → refused. Restore, put-back and match → work goes on; one changed record → still held |
| FR-ALR-05 | Print every incident of a case in its court package | P2 | Test |

### 3.7 Audit log, admin limits, gateway (LOG, ADM, GW)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-LOG-01 | Record every action and attempt (user, role, IP, time, action, result) in an add-only audit log stored on the Auditor server | P1 | Test |
| FR-AUD-12 | At step 10, the IO downloads the report only through the signing program. It fetches the release block and the item report blocks it names directly from the Auditor, checks their signatures and receipts with the installed Auditor key, and compares each report received with the fingerprint named in the release block. A difference is shown to the IO and sent to the Auditor as an alert. The download is a session action that records the fingerprints | P1 | Test: report changed on the server → alert |
| FR-AUD-13 | If the Auditor's own check fails, or after it is restored from backup, hold the whole ledger until the Lab Manager and the Auditor sign the block count against the checkpoint copied daily to removable media. Chain the Auditor's audit log and alerts and send the head hourly to the main server | P1 | Test |
| FR-ADM-01 | Give the Super Admin no right to **read**, create, edit, approve, sign or delete case records; refused attempts are logged | P1 | Test |
| FR-ADM-02 | Refuse admins access to their own activity log | P1 | Test |
| FR-ADM-03 | Give the Super Admin's database account rights to view health figures only, with no read or write on case tables. Backups run under a service account and are encrypted | P1 | Test: SELECT and UPDATE refused |
| FR-ADM-04 | Make any change to a user, role or certificate in two signed steps: the Super Admin proposes and the Lab Manager confirms (the Auditor confirms changes to the Lab Manager's account). The officer and the Auditor are told. Both become ledger blocks | P1 | Test: one person alone → refused |
| FR-ADM-05 | Give the Auditor server one named administrator from outside the laboratory's IT staff, with no account in the system. Encrypt its disk and backups. Replacing the Auditor needs the Super Admin, the Lab Manager and this administrator | P1 | Inspection |
| FR-ADM-06 | Name one person for the main server, who also carries out database upgrades and restores inside a maintenance window and runs the restore drill, and one for the evidence storage. Seal the main server's master password in two halves. Use a storage mode in which no one can delete a file before its retention period ends. In P1 nothing is erased | P1 | Inspection |
| FR-GW-01 | Allow admin server/database access only through the recorded gateway, with recordings copied to the Auditor | P2 | Deployment test |

### 3.8 Views (DASH)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-DASH-01 | Show each role its dashboard as in `../04-ui/ui-spec.md` | P1 | UI test |
| FR-DASH-02 | Show a case's custody timeline: each step, officer, signature status, where saved, ledger block | P1 | UI test |
| FR-DASH-03 | Auditor screens: integrity checks, hash-chained ledger, alerts, incidents, audit log | P1 | UI test |
| FR-DASH-04 | Show the Lab Manager turnaround time, time spent at each step, and rejections by unit with reasons | P2 | Test |

### 3.9 Court package and verifier (CRT, VER)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-CRT-01 | Export a court package: report, custody timeline, case blocks, case Merkle root, inclusion proofs, signed checkpoint, file fingerprints, incidents and certificates | P2 | Test |
| FR-CRT-02 | Pre-fill the certificate under the law that applies: BSA s.63(4), Part A and Part B with every Schedule field; or Indian Evidence Act s.65B for a matter already pending before 1 July 2024. The law that applies is the recorded answer in FR-CASE-04, confirmed by the Lab Manager; it is never worked out from the FIR date. Pre-fill a Part A for the system's own records, for the Lab Manager to sign | P2 | Test: no field empty; approved wording |
| FR-CRT-03 | Ask for the source's signed Part A when an IO uploads files (such as bank CCTV clips), and show at acceptance when it is missing | P1 | Test |
| FR-CRT-04 | Describe the record in court documents as a "hash-chained, add-only ledger with an independent auditor", and claim nothing more | P2 | Review |
| FR-CRT-05 | Number every case's blocks 1, 2, 3… and include the Auditor's signed count, so a missing block is visible | P2 | Test: remove one block → verifier fails |
| FR-VER-01 | Provide an offline verifier program that checks a court package without network access to the system. The Auditor's key and the verifier's own fingerprint come from paper signed at installation, never from the package | P2 | Test on clean machine |

### 3.10 System validation (LAB)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-LAB-07 | Keep a validation record of this system before it is used for casework: requirements, tests run, results (clause 7.11) | P2 | Record exists and is signed |

### 3.11 Storage over time (RET)
| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-RET-02 | Keep a retention period for each case. Erase its files only after that period or on a court order, with two signatures, following NIST SP 800-88. The ledger record and fingerprints stay | P3 | Test |

## 4. Non-functional requirements
| ID | Requirement | Phase | Check |
|---|---|---|---|
| NFR-SEC-01 | No secrets in logs, URLs or errors; passwords hashed with a memory-hard function | P1 | Review + test |
| NFR-SEC-02 | All traffic on the internal network uses TLS | P1 | Deployment test |
| NFR-INT-01 | SHA-256 for all integrity checks; the algorithm name is stored with each hash | P1 | Test |
| NFR-INT-02 | Times stored in UTC, shown in IST | P1 | Test |
| NFR-PERF-01 | Pages respond in under 2 s for 50 simultaneous users on Option 1 hardware, including the check on opening a case | P2 | Load test |
| NFR-PERF-02 | Hourly check of 100,000 blocks completes in under 5 minutes | P1 | Benchmark |
| NFR-PERF-03 | File hashing is streamed; memory use does not grow with file size | P1 | Test |
| NFR-AVL-01 | Nightly encrypted backup and a tested restore procedure | P2 | Restore drill |
| NFR-AVL-02 | Copy evidence files every night to a second write-once store | P1 | Test: remove one file → restored |
| NFR-OPS-01 | No outside network connections at run time | P1 | Network test |
| NFR-USE-01 | UI text in plain official English; status shown as text + icon, with red only for refused/mismatch/on hold | P1 | UI review |

## 5. Acceptance (MVP)
The MVP passes when the scenario in [../05-delivery/mvp.md](../05-delivery/mvp.md) §3 runs end to end and every P1 requirement above has a passing test.
