# Blockchain Integrated Case Management System · Technical Specifications
<!-- subtitle: Digital evidence and chain of custody -->

<!--
How to maintain this file:
- Same format as ForenSight's Technical Specifications. Build the PDF with `python3 tools/build_tech_spec.py`; it writes technical-specification.pdf next to this file.
- One numbered clause = one row in the PDF. "## n. Parameter" = the Parameter cell.
- The comment at the end of each clause holds the SRS IDs and the status: planned | shipped. Comments never reach the PDF.
- When a feature ships, set its clause to shipped in the same commit. Until every clause is shipped, the PDF is the target specification.
-->

## 1. General Functionalities and Implementation
1. Case management platform for a digital forensic facility, recording the full handling of digital evidence from the registration of a case to the release of the final report, with the chain of custody of every item. <!-- vision | planned -->
2. Web application used from the browser on the organisation's internal network; no software installation on user computers other than the DSC token driver and signing helper. <!-- FR-AUTH-01 | planned -->
3. Runs entirely on the organisation's own servers with no outside network connection at run time; no cloud service and no public or third-party blockchain. <!-- NFR-OPS-01 | planned -->
4. Seven roles with separate rights: Investigating Officer, Lab Manager, Team Lead, Analyst, Auditor, Super Admin and Database Admin; access denied by default. <!-- FR-AUTH-02, FR-AUTH-03 | planned -->
5. Sign-in with user ID, password, one-time password and Digital Signature Certificate (DSC) check; every sign-in, including failed attempts, recorded. <!-- FR-AUTH-01, FR-AUTH-04 | planned -->

## 2. Case and Evidence Intake
1. Case registration with case reference, date, unit, Investigating Officer, nature of offence, examination required in order of importance and requested priority with reason. <!-- FR-CASE-01 | planned -->
2. Case documents (request letter, seizure list, seal impression and others) uploaded with a SHA-256 fingerprint calculated on receipt. <!-- FR-CASE-02 | planned -->
3. Evidence items recorded separately from the case, in eight types: mobile phone or tablet, computer or laptop, storage media, CCTV recorder, drone, SIM card, digital files, online account data. <!-- FR-ITEM-01 | planned -->
4. For every item: exhibit mark, seal number, date and place of seizure, seizing officer and photographs; type-specific details such as IMEI, ICCID, make and model, and lock PIN or pattern note. <!-- FR-ITEM-02 | planned -->
5. Uploaded files fingerprinted with SHA-256 while being received, without loading the whole file into memory, and kept in write-once storage that refuses any change or replacement. <!-- FR-ITEM-03, NFR-PERF-03 | planned -->
6. Case submitted only with the Investigating Officer's DSC signature. <!-- FR-CASE-03 | planned -->

## 3. Workflow and Chain of Custody
1. Ten-step laboratory workflow: registration, evidence items, acceptance check, priority, analyst assignment, receipt and verification, examination and report, technical review, final review, release to the Investigating Officer. <!-- FR-WF-01 | planned -->
2. Steps taken only in order and only by the role responsible; out-of-order or unauthorised actions refused and recorded. <!-- FR-WF-01, FR-AUTH-03 | planned -->
3. Acceptance check by the Lab Manager with acceptance or rejection with a recorded reason; priority set as Critical, Urgent or Routine. <!-- FR-WF-02, FR-WF-03 | planned -->
4. Analyst assignment by the Team Lead with each analyst's open cases shown. <!-- FR-WF-04 | planned -->
5. Receipt by the analyst with seal condition and image fingerprints recorded; a fingerprint mismatch stops the step. <!-- FR-WF-05 | planned -->
6. Technical review and final review, each able to return the case with a recorded reason. <!-- FR-WF-07 | planned -->
7. Every step signed with the acting officer's DSC and recorded in the same transaction as its ledger entry. <!-- FR-WF-09 | planned -->
8. Custody timeline per case showing each step, the officer, the signature status, where the record is saved and its ledger block. <!-- FR-DASH-02 | planned -->

## 4. Blockchain Ledger and Integrity
1. Blockchain ledger with one block per recorded action, holding the time, case, action, officer, DSC signature, file fingerprints and the code of the previous block. <!-- FR-LED-01 | planned -->
2. Block code calculated as SHA-256 of the block content and the previous block's code; a change to any block breaks the link to every later block. <!-- FR-LED-02 | planned -->
3. Ledger stored add-only; changes and deletions refused by the application and by database permissions. <!-- FR-LED-03 | planned -->
4. Merkle tree over all ledger blocks to RFC 6962; a changed block located without reading the whole ledger. <!-- FR-MRK-01, FR-AUD-03 | planned -->
5. Inclusion proofs for single blocks and consistency proofs showing that the ledger has only been added to. <!-- FR-MRK-02 | planned -->
6. Separate Auditor server holding its own copy of every block code, receiving each one as it is created. <!-- FR-AUD-01 | planned -->
7. Ledger check every hour on the Auditor server: chain, Merkle root and consistency recalculated and compared; a signed checkpoint stored when they match. <!-- FR-AUD-02 | planned -->
8. On a mismatch: the changed block identified, an alert sent to the Lab Manager and the Auditor, and the affected case placed on hold until cleared. <!-- FR-AUD-03, FR-ALR-01, FR-WF-10 | planned -->

## 5. Oversight, Audit and Administration
1. Audit log of every action and attempt with user, role, IP address, time and result, stored on the Auditor server and read-only. <!-- FR-LOG-01 | planned -->
2. Super Admin and Database Admin have no rights to create, change, approve, sign or delete case records; attempts refused and recorded. <!-- FR-ADM-01 | planned -->
3. Administrators cannot open or delete their own activity log. <!-- FR-ADM-02 | planned -->
4. Administrator access to servers and the database only through an access gateway that records every session and command and copies the record to the Auditor server. <!-- FR-GW-01 | planned -->
5. Auditor screens: integrity checks, blockchain ledger, alerts and audit log, with signed export. <!-- FR-DASH-03 | planned -->

## 6. Presentation, Reporting and Court Package
1. Dashboard for each role: cases and status for the Investigating Officer, priorities, alerts and workload for the Lab Manager, assignment for the Team Lead, own queue for the Analyst. <!-- FR-DASH-01 | planned -->
2. Status shown as plain text with an icon; refused, mismatch and on-hold states marked in red. <!-- NFR-USE-01 | planned -->
3. Times stored in UTC and shown in Indian Standard Time. <!-- NFR-INT-02 | planned -->
4. Court package per case: final report, custody timeline, ledger blocks of the case, case Merkle root, inclusion proofs, signed Auditor checkpoint, file fingerprints and a pre-filled certificate under Section 63 of the Bharatiya Sakshya Adhiniyam, 2023. <!-- FR-CRT-01 | planned -->
5. Offline verifier program that checks a court package on any computer without access to the system and reports pass, or fail with the exact item. <!-- FR-VER-01 | planned -->

## 7. Security
1. Passwords stored with a memory-hard hash; repeated failed sign-ins limited per account and address. <!-- NFR-SEC-01 | planned -->
2. All network traffic between users, servers and the Auditor encrypted with TLS. <!-- NFR-SEC-02 | planned -->
3. SHA-256 for every fingerprint, with the algorithm name stored beside each value. <!-- NFR-INT-01 | planned -->
4. No passwords, one-time passwords or DSC PINs written to logs, messages or addresses. <!-- NFR-SEC-01 | planned -->

## 8. Deployment and Administration
1. Runs on two servers at minimum (application server and separate Auditor server) with write-once storage and backup; a live standby server and a backup site can be added without software change. <!-- reference: hardware PDF | planned -->
2. No graphics processor required. <!-- hardware PDF | planned -->
3. Nightly backup with a weekly off-site copy and a tested restore procedure. <!-- NFR-AVL-01 | planned -->

## Remarks and Limitations
- **Scope:** Not a forensic analysis or imaging tool. Images are made by the laboratory's own tools; the system records their fingerprints and the custody of the items.
- **Integrity:** The ledger is tamper-evident, not tamper-proof. A change is detected at the next hourly check, not prevented by the ledger itself.
- **Independence:** The Auditor server is inside the organisation. Collusion between the Auditor's administrator and a system administrator is outside what the hourly check can detect.
- **Evidence before entry:** The system proves that a record is unchanged since entry. It does not prove that evidence was genuine before it was entered.
- **Storage:** Full forensic images are not stored in the default configuration; only their fingerprints are.
- **Signing:** Each officer needs a Class 3 DSC token. The system cannot sign on an officer's behalf.
