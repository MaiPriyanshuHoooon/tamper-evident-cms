# Gap register

Every point raised about the first pipeline (now replaced by `../reference/CMS-Pipeline-Architecture-v2.pdf`), and what the design does about it.
- **G** = raised in the external review of 2026-12-09. **S** = found by our own review of 2026-12-11.
- **Decision:** *Fixed* (design changed) · *Fixed differently* (problem solved another way, with the reason) · *Planned* (designed now, built in a later phase) · *Dropped* (judged not needed in a forensic laboratory's custody system, with the reason; ADR-014) · *Left out* (outside the scope, with the reason).
- **Phase:** P1 = MVP, P2 = court and pilot, P3 = retention. See [SRS.md](SRS.md).
- Every point was judged on its own merits for a system used inside a forensic laboratory, not accepted because it was raised.
- `tools/check_gaps.py` checks this table against the SRS.

## Security and integrity
| ID | Point raised | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| G-01 | A direct database change is only found by the hourly check | Fixed | Administrators' database accounts cannot read or change case tables, and no person can sign in as the owner of the tables. No software can refuse someone who controls the whole server, so that case is detected instead (G-02) | FR-LED-03, FR-ADM-03 | P1 |
| G-02 | No live alert on database commands | Fixed | The database's own command log streams to the Auditor; any command not from a service account raises an alert within 60 seconds and starts a full check | FR-ALR-02, FR-AUD-04 | P1 |
| G-03 | No check when a case or court package is opened or exported | Fixed | A case is checked against the ledger every time it is opened; files too before release or download | FR-AUD-05 | P1 |
| G-04 | Screen 14 of the first version showed impossible hash values | Fixed | Screen corrected. After a restore, the value returns to exactly the Auditor's copy | FR-AUD-02, FR-ALR-04 | P1 |
| G-05 | No procedure to clear an incident and release a hold | Fixed | Restore from the Auditor's copy, incident record, two signatures (Auditor and Lab Manager). Every incident is printed in the court package | FR-ALR-03, FR-ALR-04, FR-ALR-05 | P1 |
| G-06 | SMS contradicts "no outside network" | Fixed | No SMS. One-time codes come from an authenticator device; alerts appear in the application | FR-AUTH-01, FR-ALR-01 | P1 |
| G-07 | DSC certificates expire before trials end | Fixed | Certificate and revocation list are kept with each signature from the first day; signatures are checked as at the time the Auditor received them. New revocation lists arrive from P2 (G-41) | FR-SIG-01, FR-SIG-02 | P1 |
| G-08 | "Blockchain" could be over-claimed in court | Planned | Court documents say "hash-chained, add-only ledger with an independent auditor". The product was renamed "Tamper-Evident Case Management System" on 2026-12-15 | FR-CRT-04 | P2 |
| G-09 | Super Admin can see case contents | Fixed | Administrator accounts see no case content. A person with full control of a server can still read data; this is stated as a limit | FR-ADM-01 | P1 |
| G-10 | Privilege changes need two people | Fixed | Super Admin proposes, Lab Manager confirms; both signed | FR-ADM-04 | P1 |
| G-11 | Device PIN or pattern kept in plain text | Fixed | Encrypted; only the assigned analyst can reveal it; every reveal signed and recorded; 3 × 3 pattern grid | FR-ITEM-05 | P1 |

## Law
| ID | Point raised | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| G-12 | BSA Schedule device details missing at intake | Fixed | Colour, serial number, UIN, UID, MAC and Cloud ID added to each item | FR-ITEM-04 | P1 |
| G-13 | Section 63 certificate needs Part A and Part B | Planned | Both parts pre-filled in the court package. Intake asks for the source's Part A when files are uploaded | FR-CRT-02, FR-CRT-03 | P2 |
| G-14 | Older cases need a Section 65B certificate | Planned | The case records whether the matter was pending before 1 July 2024, and the right certificate is produced | FR-CASE-04, FR-CRT-02 | P2 |
| G-15 | FIR, police station, sections and court not structured | Fixed | Separate fields for each | FR-CASE-04 | P1 |
| G-16 | No legal deadlines (60/90 days) driving priority | Fixed differently | The IO enters the legal due date and reason, and queues sort by it. It is not calculated, because special laws set different periods and a wrong date would mislead | FR-CASE-05 | P1 |

## Laboratory operations
| ID | Point raised | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| G-17 | Evidence custodian, vault location and barcodes | Left out | Malkhana integration is excluded on instruction. This covers the custodian role, barcodes, vault location and check-out inside the laboratory. Person-to-person handovers are still signed and recorded, with who handed over | FR-WF-02, FR-WF-14 | — |
| G-18 | Condition and power state of the device not recorded | Fixed | Recorded at seizure and at arrival, with photographs | FR-ITEM-06 | P1 |
| G-19 | Workflow stops at report release | Fixed | Step 11: re-seal. Step 12: IO signs for the returned item | FR-WF-13, FR-WF-14 | P1 |
| G-20 | No retention, disposal or secure erasure | Planned | Retention period for each case; erasure on two signatures. The software deletes the files; the order names how the media are to be handled after NIST SP 800-88, and who does it | FR-RET-02 | P3 |
| G-21 | No acting officer when one is on leave | Planned | Named acting officer for fixed dates; every action shows "acting for" | FR-AUTH-06 | P2 |
| G-22 | A whole case goes to one analyst | Fixed | Each item is assigned separately; review starts when all items are reported | FR-WF-04, FR-WF-12 | P1 |
| G-23 | Workload counted by open cases only | Dropped | The Team Lead knows the staff; the assignment screen shows each analyst's open items. Weights for size and difficulty would be guesswork | FR-WF-04 | — |
| G-24 | Multi-terabyte files cannot be uploaded in a browser | Dropped | Full device images stay on the laboratory's own storage; only their fingerprints enter the system, so no very large uploads are needed | FR-WF-05 | — |
| G-25 | Second hash (SHA-1/MD5) for cross-checking tools | Dropped | The forensic tool's own log, which shows those values, is attached to the report. SHA-256 alone is used for integrity, because MD5 and SHA-1 can be forged | FR-WF-06, NFR-INT-01 | — |
| G-26 | No interim report for urgent cases | Dropped | Priority already handles urgent cases. It can be added later if the laboratory asks | FR-WF-03 | — |

## Laboratory quality
| ID | Point raised | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| G-27 | No tool, version or calibration register | Dropped | Kept by the laboratory's own quality system; software has no calibration. Every report already names the tool and version | FR-WF-06 | — |
| G-28 | No analyst competency record | Dropped | The system runs inside a forensic laboratory whose analysts are already trained and authorised. Their records belong to the laboratory's own staff and quality files | FR-WF-04 | — |
| G-29 | No bench notes | Dropped | Analysts keep notes in their forensic tools and attach them to the report | FR-WF-06 | — |
| G-30 | Reviews not separated; self-review possible | Fixed | Self-review refused, and every return reason kept as a block | FR-WF-11, FR-WF-07 | P1 |
| G-31 | No non-conforming work and corrective action | Dropped | Belongs to the laboratory's quality manual, not to the custody record. Integrity incidents are already recorded | FR-ALR-04 | — |
| G-32 | No amended reports | Planned | Reopen for a new version; the old report stays | FR-WF-16 | P2 |
| G-33 | Court summonses not tracked | Dropped | Not part of custody; the court diary is kept elsewhere | FR-WF-08 | — |

## Use and integration
| ID | Point raised | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| G-34 | DSC for every small action causes friction | Fixed differently | The DSC is used only at custody and decision moments; only two actions, the report download and comments, are session actions. The token PIN is typed once per sitting, then each signature is one click after the content is shown. Receipt and verification are one signature for an uploaded file. One click may assign items of several cases on one screen, with one signed block for each case. Signing unseen actions in a batch is still refused | FR-WF-09, FR-SIG-05, FR-AUTH-05, FR-CASE-03 | P1 |
| G-35 | No hot and cold storage tiers | Dropped | A hardware purchase decision, covered in the hardware document, not a software feature | NFR-AVL-02 | — |
| G-36 | No link to ICJS, CCTNS or e-Sakshya | Left out | No outside network, and approval would be needed. The FIR details are stored in separate fields, so the data is ready if a link is approved later | FR-CASE-04 | — |
| G-37 | No turnaround or rejection figures | Planned | Turnaround time, time at each step, rejections by unit | FR-DASH-04 | P2 |
| G-38 | Requested and approved priority not distinguished | Fixed | Both are kept and shown | FR-WF-03 | P1 |

## Smaller points in the review
| ID | Point raised | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| G-39 | CISO as a third signature to release a hold | Dropped | Two independent people (Auditor and Lab Manager) are enough. The system has no CISO role; the incident record can be printed for the CISO | FR-ALR-04 | — |
| G-40 | Outside timestamps and long-term signature formats (RFC 3161, PAdES, CAdES) | Dropped | Outside timestamps and long-term formats need a network link out. The certificate and revocation list are kept with each signature, and the time rests on the Auditor server's clock | FR-SIG-01, FR-SIG-02 | — |
| G-41 | How revocation lists enter a closed network | Planned | On removable media, as a recorded two-person step | FR-SIG-03 | P2 |
| G-42 | Corrections should name the incident | Fixed | The hold, restore and release blocks name the incident number. Records are put back exactly as they were | FR-ALR-04 | P1 |
| G-43 | Network isolation and shielded bag not recorded | Fixed | Flight mode and shielded bag recorded at seizure and at arrival | FR-ITEM-06 | P1 |
| G-44 | Arrival photographs not mandatory | Fixed | Required at seizure and at arrival | FR-ITEM-06 | P1 |
| G-45 | Seal impression at re-sealing | Fixed | New seal number and impression both recorded | FR-WF-13 | P1 |
| G-46 | Court-ordered erasure | Planned | Files of a closed case deleted by a command of the server after the retention period or on a court order, with two signatures; the ledger record and fingerprints stay | FR-RET-02 | P3 |
| G-47 | One consolidated report for a case with several analysts | Fixed | The reports of all items are released together as one case report | FR-WF-08 | P1 |
| G-48 | Training and proficiency-test dates; reviewer's competence | Dropped | Same reason as G-28: the laboratory's own records | FR-WF-07 | — |
| G-49 | Full trail of review comments | Fixed | Every return reason and review comment is a ledger block. Separate review checklists are not built | FR-WF-07 | P1 |

## Found by our own review
| ID | Gap found | Decision | What the design does now | Requirements | Phase |
|---|---|---|---|---|---|
| S-01 | An administrator could register their own DSC against an officer's account and sign as that officer | Fixed | Two-person rule for every user, role and certificate change | FR-ADM-04 | P1 |
| S-02 | The hourly check did not look at case tables, so a changed row would not have been found | Fixed | The ledger is the master copy; every check compares the case tables with it | FR-LED-04, FR-AUD-02 | P1 |
| S-03 | The signature was not part of the block code, and was never checked again | Fixed | Block code covers signature and certificate; signatures are re-checked hourly | FR-LED-02, FR-AUD-02 | P1 |
| S-04 | The Auditor kept only codes, so it could not restore a record | Fixed | The Auditor keeps whole blocks | FR-AUD-01 | P1 |
| S-05 | "On hold" could be switched off in the database | Fixed | The hold lives on the Auditor server | FR-ALR-03 | P1 |
| S-06 | Blocks were unprotected while the Auditor was unreachable | Fixed | Nothing is released or exported without the Auditor's receipt | FR-AUD-06 | P1 |
| S-07 | Saving a block needed a database right that the design removes | Fixed | A PostgreSQL advisory lock is used instead | FR-LED-03, FR-LED-06 | P1 |
| S-08 | Officers signing at the same time would be refused | Fixed | Officers sign a one-time ID; the block number is given at saving | FR-LED-06 | P1 |
| S-09 | A court package could leave out a block unnoticed | Planned | Each case's blocks are numbered and the Auditor signs the count | FR-CRT-05 | P2 |
| S-10 | Stored files were never checked again | Fixed | Fingerprints recalculated before export and in nightly turns | FR-AUD-05, FR-AUD-07 | P1 |
| S-11 | No trusted clock without an outside network | Fixed | The Auditor server is the clock; differences raise an alert | FR-AUD-08 | P1 |
| S-12 | The Auditor's screens ran on the server being audited | Fixed | They run on the Auditor server | FR-AUD-09 | P1 |
| S-13 | A sealed device had no earlier fingerprint to compare | Fixed | The fingerprint at imaging is compared with the fingerprint at verification | FR-WF-05 | P1 |
| S-14 | ISO/IEC 17025 expects this system itself to be validated before use | Planned | Signed validation record before the pilot | FR-LAB-07 | P2 |
| S-15 | A person with full control of the server could work under the application's own database account, unseen by the command log | Fixed | The Auditor compares every case record and block code with its own copy every 30 seconds | FR-AUD-10 | P1 |
| S-16 | A change that belongs to no single case (a user record, the newest block) had no hold | Fixed | The whole ledger is held until released by two people | FR-ALR-03 | P1 |
| S-17 | Disconnecting the Auditor let work continue on a case on hold | Fixed | The main server keeps the last signed list of holds and goes on refusing those cases | FR-ALR-03 | P1 |
| S-18 | One case's mismatch stopped the hourly signed checkpoint for every case | Fixed | The Auditor signs a checkpoint of its own copy every hour | FR-AUD-02 | P1 |
| S-19 | A tampered server could show one thing and have the officer sign another | Fixed | The officer's own computer shows what is about to be signed; nothing unseen is signed | FR-SIG-04, FR-SIG-05 | P1 |
| S-20 | A certificate might be found, later, to have been withdrawn before it signed | Planned | An alert names every block signed with it | FR-SIG-03 | P2 |
| S-21 | The person who looks after the Auditor server was not defined | Fixed | One named person from outside the laboratory's IT staff, with no account in the system; disk and backups encrypted | FR-ADM-05 | P1 |
| S-22 | No rule for changing the analyst after receipt, or for keeping an item | Fixed | Both analysts sign the change; the Lab Manager signs the reason for keeping an item | FR-WF-04, FR-WF-14 | P1 |
| S-23 | A correction entry could go around the reviews and the two-person rule | Fixed | Only descriptive fields can be corrected | FR-LED-05 | P1 |
| S-24 | The server worked out the file fingerprint that the officer signs | Fixed differently | The page works it out on the officer's computer, and the server again on receipt; they must agree. The page itself comes from the server, so a changed page could give the fingerprint of another file. Accepted by Priyanshu on 2026-12-30 (ADR-063) | FR-SIG-04 | P1 |
| S-25 | The Auditor did not check whether the signer may take that action | Fixed | It checks role, case, state and the two-person rule before giving a receipt | FR-AUD-11 | P1 |
| S-26 | No one was named for the main server or the storage | Fixed | One named person each; master password sealed in two halves; storage refuses deletion until the retention period ends | FR-ADM-06 | P1 |
| S-27 | The Database Admin could lock tables and stall the checks | Fixed | There is no separate Database Admin now; the Super Admin's database account may only view health figures; no comparison for 60 seconds is an alert | FR-ADM-03, FR-AUD-10 | P1 |
| S-28 | A hold could not be recorded in a case that had been changed | Fixed | The Auditor's entry is the hold; its block is added after the restore | FR-ALR-03 | P1 |
| S-29 | A changed or lost evidence file could not be restored | Fixed | Files are copied nightly to a second write-once store | NFR-AVL-02 | P1 |
| S-30 | The Auditor's copy was trusted without a check | Fixed | The Auditor checks its own copy before any hold or restore | FR-AUD-11 | P1 |
| S-31 | A block not yet at the Auditor could be removed unseen | Fixed | Shown as "Signed, awaiting Auditor" until the receipt; the officer's signing program checks each receipt and warns when one is missing after 5 minutes | FR-AUD-06 | P1 |
| S-32 | A block could be back-dated | Fixed | Signatures are judged by the time the Auditor received the block | FR-AUD-11 | P1 |
| S-33 | A false court package could bring its own verifier | Planned | The trusted key and the verifier's fingerprint are on paper signed at installation | FR-VER-01 | P2 |
| S-34 | A fingerprint mismatch left no record | Fixed | It is a signed block | FR-WF-05 | P1 |
| S-35 | A software update would look like an attack | Fixed | A maintenance window opened and closed by two people | FR-AUD-10 | P1 |
| S-36 | Any IO could open any case | Fixed | An IO sees their own cases; an analyst sees their assigned items | FR-AUTH-03 | P1 |
| S-37 | An alert at night reached nobody | Dropped | Was: a room staffed day and night. The hold is automatic and nothing on hold can be released until two people sign, so the alert is shown at the Lab Manager's and the Auditor's next sign-in | FR-ALR-01, FR-ALR-03 | — |
| S-38 | The Super Admin and Lab Manager together could become an officer | Fixed | The officer and the Auditor are told of every change; stated as a limit | FR-ADM-04 | P1 |
| S-39 | Identity fields such as the IMEI could be corrected after release with no review | Fixed | After acceptance only free text by the signer; identity fields also need the Lab Manager; nothing after release | FR-LED-05 | P1 |
| S-40 | The release check runs on the server that may be under attack | Fixed | The IO downloads the report only through the signing program, which checks it directly against the release block held by the Auditor; a difference alerts the Auditor | FR-AUD-12 | P1 |
| S-41 | An item with a fingerprint mismatch could never be finished, so the case stuck | Fixed | The Lab Manager signs it "Not examined" with the reason | FR-WF-17 | P1 |
| S-42 | A transferred IO or an absent analyst stranded a case | Fixed | Change of IO signed by the Lab Manager and the new IO; re-sealing can be given to another analyst. An amended report still needs the analyst of the item: if that person cannot sign, the reopened case waits | FR-WF-18 | P1 |
| S-43 | One refused block stopped every block after it | Fixed | Whole ledger held; honest blocks saved again from their signed content after the incident | FR-LED-06 | P1 |
| S-44 | An Auditor restored from backup trusted the main server's list of blocks | Fixed | Whole ledger held until two people sign the count against a checkpoint kept on removable media | FR-AUD-13 | P1 |
| S-45 | The Auditor server's administrator alone could delete its log or move the clock | Fixed | Its log is chained to the main server; moving the clock or lifting a hold alone is stated as a limit | FR-AUD-13 | P1 |
| S-46 | The time signed by the officer was never compared with the saving time | Fixed | It may lie at most 11 minutes before the saving time and 60 seconds after it | FR-AUD-11 | P1 |
| S-47 | Device images were said to be checked nightly, but they are not on the write-once store | Fixed | Stated plainly: their fingerprint is in the ledger and they are checked when used | FR-AUD-07 | P1 |
