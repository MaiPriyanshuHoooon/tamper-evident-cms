# Tamper-Evident Case Management System · Technical Specifications
<!-- subtitle: Digital evidence and chain of custody -->

<!--
How to maintain this file:
- Tender format. Build the PDF with `python3 tools/build_tech_spec.py`; it writes technical-specification.pdf next to this file.
- One numbered clause = one row in the PDF. "## n. Parameter" = the Parameter cell.
- The comment at the end of each clause holds the SRS IDs and the status: planned | shipped. A clause for phase P2 or P3 names its phase in the comment, for example `<!-- FR-RET-02 | planned P3 -->`. Comments never reach the PDF.
- Every FR ID in the SRS must appear in some clause. `python3 tools/check_gaps.py` checks this.
- When a feature ships, set its clause to shipped in the same commit. Until every clause is shipped, the PDF is the target specification.
-->

## 1. General Functionalities and Implementation
1. Case management platform for a digital forensic facility, recording the full handling of digital evidence from the registration of a case to the return of the items, with the chain of custody of every item. <!-- vision | planned -->
2. Web application used from the browser on the organisation's internal network; no software installation on user computers other than the DSC token driver and signing helper. <!-- FR-AUTH-01 | planned -->
3. Runs entirely on the organisation's own servers with no outside network connection at run time; no cloud service, no public or third-party blockchain and no text-message service. <!-- NFR-OPS-01 | planned -->
4. Six roles with separate rights: Investigating Officer, Lab Manager, Team Lead, Analyst, Auditor and Super Admin; each user holds exactly one role; access denied by default, with each function listing the roles allowed. <!-- FR-AUTH-02, FR-AUTH-03 | planned -->
5. Sign-in with user ID, password, one-time code from an authenticator device and Digital Signature Certificate (DSC) check; no outside service used; every sign-in, including failed attempts, recorded. <!-- FR-AUTH-01, FR-AUTH-04 | shipped -->
6. After 30 minutes idle the officer's DSC token is locked, but the officer stays signed in; the next signature asks for the PIN again. Sign-out or removing the token ends both the sign-in and the signing sitting. <!-- FR-AUTH-05 | shipped -->
7. A Lab Manager or Team Lead can hand duties to a named acting officer for fixed dates. The change is confirmed in two steps (a proposal that waits is listed as waiting), ends by itself on the last date, and every action of the acting officer shows "acting for". The rules on self-review still apply. <!-- FR-AUTH-06 | shipped P2 -->

## 2. Case and Evidence Intake
1. Case registration with case reference, date, unit, Investigating Officer, nature of offence, examination required and requested priority with reason. <!-- FR-CASE-01 | planned -->
2. Case documents (request letter, seizure list, seal impression and others) uploaded with a SHA-256 fingerprint calculated on receipt. <!-- FR-CASE-02 | shipped -->
3. Legal details recorded in separate fields: FIR, General Diary or court-order number and date (at least one), police station, sections of law, forwarding court, and whether the matter was already pending before 1 July 2024. <!-- FR-CASE-04 | planned -->
4. Legal due date and its reason, entered by the Investigating Officer, shown on every queue and used to sort within each priority. The system does not calculate the date. <!-- FR-CASE-05 | planned -->
5. Evidence items recorded separately from the case, in eight types: mobile phone or tablet, computer or laptop, storage media, CCTV recorder, drone, SIM card, digital files, online account data. <!-- FR-ITEM-01 | planned -->
6. For every item: exhibit mark, seal number, date and place of seizure, seizing officer and photographs, with type-specific details. <!-- FR-ITEM-02 | planned -->
7. Device details needed for the certificate under Section 63 of the Bharatiya Sakshya Adhiniyam, 2023: make, model, colour, serial number, and IMEI, UIN, UID, MAC or Cloud ID as applicable. <!-- FR-ITEM-04 | planned -->
8. Condition of the item at seizure and at arrival: power on or off, network isolation, battery level, visible damage, SIM and memory card present, with photographs. <!-- FR-ITEM-06 | planned -->
9. A device's lock PIN, password or pattern kept encrypted, outside the ledger and the logs. Only the analyst assigned to the item can reveal it; each reveal is DSC-signed and recorded as a ledger block. Everyone else sees "Held, hidden". Patterns are entered on a 3 × 3 grid, with a keyboard alternative. <!-- FR-ITEM-05 | planned -->
10. Uploaded files fingerprinted with SHA-256 while being received, without loading the whole file into memory, and kept in write-once storage, named by fingerprint, that refuses any change or replacement. <!-- FR-ITEM-03, NFR-PERF-03 | planned -->
11. When files such as bank CCTV clips are uploaded, the system asks for the source's signed Part A certificate and shows at acceptance when it is missing. <!-- FR-CRT-03 | planned -->
12. Case submitted only with the Investigating Officer's DSC signature. One signature covers the case and every item shown on the review screen and creates one ledger block. <!-- FR-CASE-03 | shipped -->

## 3. Workflow and Chain of Custody
1. Twelve-step laboratory workflow: registration, evidence items, acceptance check, priority, assignment of each item to an analyst, receipt and verification, examination and report, technical review, final review, release to the Investigating Officer, re-seal of items, signed return of items. <!-- FR-WF-01 | planned -->
2. Steps taken only in order and only by the role responsible; out-of-order or unauthorised actions refused and recorded. <!-- FR-WF-01, FR-AUTH-03 | planned -->
3. Acceptance check by the Lab Manager (seals, documents, condition), recording who handed over and who received the items, with acceptance or rejection with a recorded reason. <!-- FR-WF-02 | shipped -->
4. Priority set by the Lab Manager as Critical, Urgent or Routine; the priority the Investigating Officer asked for is kept and shown beside it. <!-- FR-WF-03 | shipped -->
5. Assignment by the Team Lead of an analyst to each item; items of one case may go to different analysts; each analyst's open items are shown. One click on "Sign" may assign items of several cases, with every item listed; each case gets its own signed block. A later change of analyst is signed by both, or by the Team Lead with a reason if the first is absent. <!-- FR-WF-04 | shipped -->
6. Receipt by the analyst in one signature covering seal condition and, for an uploaded file, the fingerprint check against intake; the person who handed the item over is recorded. For a device, a second signed block records the fingerprint taken when the image was made and the one taken at verification. A mismatch stops the step. <!-- FR-WF-05 | planned -->
7. Report uploaded for each assigned item, naming the tool and version used, with the tool's own log attached, and signed by the analyst with DSC. <!-- FR-WF-06 | shipped -->
8. Technical review by the Team Lead and final review by the Lab Manager, each able to approve or return with a recorded reason. Every reason is kept. <!-- FR-WF-07 | shipped -->
9. A review by the person who wrote the report is refused, and the final review is refused to the person who did the technical review. <!-- FR-WF-11 | planned -->
10. Technical review starts only when every item of the case has a signed report. <!-- FR-WF-12 | planned -->
11. Release of the report and court package to the Investigating Officer. <!-- FR-WF-08 | planned -->
12. Re-seal of each item by the analyst, recording the new seal number, condition and photograph. <!-- FR-WF-13 | shipped -->
13. Signed return of each item to the Investigating Officer. The case closes when every item is returned, or the Lab Manager has signed the reason for keeping it. <!-- FR-WF-14 | shipped -->
14. Every recorded action creates one ledger block in the same transaction. Custody and decision actions need the officer's DSC signature: submit, case rejection, acceptance with priority, assignment, receipt, imaging fingerprints, fingerprint mismatch, lock-PIN reveal, report, both reviews, release, re-seal and its reassignment, return, reason for keeping, change of analyst or IO, "Not examined", every correction, case reopening, hold placed, restored and released, incident record, user, role and certificate changes, maintenance window, revocation-list import, erasure. Only the report download at step 10 and comments are session actions: they change no record, and the block is marked "session". <!-- FR-WF-09 | planned -->
15. A case on hold refuses every step until released by the Auditor and the Lab Manager together. <!-- FR-WF-10 | shipped -->
16. Reopening of a released case by the Lab Manager for an amended report. The old report stays and the new version states what changed. The Lab Manager names the items and gives a reason, and signs; this is possible for a released or closed case that is not on hold. The named items are examined, reported, reviewed and released again. Each amended report is signed by the analyst of the latest assignment or change of analyst, not by one named only for re-sealing. It states what changed, and its file differs from every file signed before the reopening. The court package holds every released report with its version. <!-- FR-WF-16 | shipped -->
17. After a fingerprint mismatch, an item signed "Not examined" by the Lab Manager with the reason. <!-- FR-WF-17 | shipped -->
18. Change of IO signed by the Lab Manager and the new IO; re-sealing given to another analyst when the first is absent. <!-- FR-WF-18 | shipped -->
19. Custody timeline per case showing each step, the officer, the signature status, where the record is saved and its ledger block. <!-- FR-DASH-02 | planned -->
20. Where an action needs more than one officer, each signs the same content in his or her own session, in a fixed order, within 10 minutes. Nothing is saved before the last signature. The officer whose turn it is can refuse, and the first officer can withdraw. <!-- FR-WF-09, FR-WF-18 | shipped -->

## 4. Hash-Chained Ledger and Integrity
1. Hash-chained ledger with one block per recorded action, holding the block number, the case's own running number, time, case, action, officer and role, every recorded field, file fingerprints, DSC signature and the signer's certificate (or, for a session action, the number of the sign-in record) and the code of the previous block. <!-- FR-LED-01 | shipped -->
2. Block code calculated as SHA-256 of the whole block, including the signature and certificate when present and the previous block's code; a change to any block breaks the link to every later block. <!-- FR-LED-02 | shipped -->
3. Ledger stored add-only; changes and deletions refused by the application and by database permissions. No person can sign in as the owner of the ledger tables. <!-- FR-LED-03 | shipped -->
4. The ledger is the master copy. Case tables are a working copy that can be rebuilt from the blocks, with identical result. <!-- FR-LED-04 | planned -->
5. A mistake corrected only by a new DSC-signed block that names the earlier block and gives the reason. After acceptance, only free-text fields, and identity fields with the Lab Manager's second signature; nothing after release. Never a user, role, certificate, fingerprint, accepted seal number, decision or assignment. <!-- FR-LED-05 | shipped -->
6. Several officers can sign at the same time without any being refused; block numbers are given when saved. <!-- FR-LED-06 | shipped -->
7. With every signature, the signer's full certificate chain and the newest revocation list held at that moment. <!-- FR-SIG-01 | planned -->
8. Merkle tree over all ledger blocks to RFC 6962, with inclusion proofs for single blocks and consistency proofs showing that the ledger has only been added to. <!-- FR-MRK-01, FR-MRK-02 | shipped -->
9. Merkle tree over each case's block codes. <!-- FR-MRK-03 | shipped -->
10. Signatures checked as at the time the Auditor received them, so that a signature can be checked after its certificate has expired. <!-- FR-SIG-02 | planned -->
11. New revocation lists accepted on removable media as a recorded two-person step; a warning when the newest is more than 7 days old. <!-- FR-SIG-03 | shipped P2 -->
12. The signing program on the officer's computer shows what is about to be signed, opens files with its own picker and works out their fingerprint itself, refuses to sign if it differs, reads a large disk image once and shows the progress, checks each Auditor receipt and warns when one is missing after 5 minutes, and checks the report received at step 10. It reaches the Auditor server directly, read-only, to check receipts. <!-- FR-SIG-04 | shipped -->
13. The DSC PIN asked for once per sitting, at sign-in, in the signing program only and never in the web page. After that, each DSC signature is one click on "Sign" after the content has been shown. Nothing is signed that the officer was not shown. <!-- FR-SIG-05 | shipped -->
14. Hash algorithm name stored with every hash value. <!-- NFR-INT-01 | planned -->
15. Times stored in UTC and shown in Indian Standard Time. <!-- NFR-INT-02 | planned -->

## 5. Auditor Server, Alerts and Checks
1. Separate Auditor server with its own administrator and credentials. Each whole block is sent to it as it is created, and it answers with a signed receipt. <!-- FR-AUD-01 | planned -->
2. Check every hour: chain and Merkle root recalculated, every new signature checked, case tables compared with the ledger, all compared with the Auditor's copy, and a signed checkpoint stored. <!-- FR-AUD-02 | planned -->
3. On a mismatch, the changed block or blocks found by comparing the Merkle tree from the top, and the changed record or records identified. <!-- FR-AUD-03 | planned -->
4. Check on demand, and at once after any live alert. The Auditor server takes the request from the main server and from **Run check now** on its own pages. <!-- FR-AUD-04 | shipped -->
5. The database's own command log sent to the Auditor as it is written. Within 60 seconds, an alert on any sign-in or command not made by a service account, or if the log stops. Also an alert on a change of case or user data that is made without a ledger record. <!-- FR-ALR-02 | shipped -->
6. A case checked against its blocks every time it is opened. Before a report or court package is released or downloaded, the fingerprints of its files are also recalculated. On failure the action is refused and an alert is raised. Built for opening a case, release, download and the court package. The case's records are also compared with the ledger before every action is saved, and the action is refused if they differ. <!-- FR-AUD-05 | shipped -->
7. Fingerprints of stored files recalculated every night by the Auditor server, so that every file is covered at least once in 30 days; an alert for a file that is changed, missing or cannot be read. A storage that holds none of the files and not its mark is reported as not readable and holds no case. Files that records name are read first; an alert when no check of the files has finished for 48 hours, and the last finished check is shown on the Auditor server's screens. <!-- FR-AUD-07 | shipped -->
8. On a mismatch, the affected case placed on hold at once, and an alert in the application and on the Auditor server's screens to the Lab Manager and the Auditor. An alert raised out of hours is shown at their next sign-in. A signature that only a later list of cancelled DSCs makes doubtful is alerted and holds nothing, and the case still opens. Built for a difference in the records and for a changed, missing or unreadable evidence file. <!-- FR-ALR-01 | shipped -->
9. The hold kept on the Auditor server. The main server asks it before every step, and the Auditor refuses a receipt for any block of a case on hold; changing the main database, or disconnecting the Auditor server, does not lift the hold. A change that belongs to no single case holds the whole ledger; so does a change that names an unknown case, more than 50 cases at once, or a record or table that cannot be read. While the Auditor is disconnected, the main server goes by the last list of holds that the Auditor signed. <!-- FR-ALR-03 | shipped -->
10. A hold released only after an incident record (what changed, the cause, how it was restored from the Auditor's copy) is signed by both the Auditor and the Lab Manager. The Auditor writes and signs on the Auditor server's pages; the Lab Manager signs under Alerts on the main server. <!-- FR-ALR-04 | shipped -->
11. Release and export refused until every block of the case has the Auditor's receipt; an alert when a block waits more than 5 minutes. Built for release and download; export is not built yet, and the alert is recorded in the server's log, in the audit log and as an alert of the Auditor server, one for one outage. <!-- FR-AUD-06 | shipped -->
12. The Auditor server is the clock for all servers; an alert when the main server differs by more than 60 seconds; a monthly comparison with Indian Standard Time recorded. <!-- FR-AUD-08 | shipped -->
13. Auditor sign-in, screens and alerts run on the Auditor server itself and work when the main server is down. Built; there is no screen yet for the first set-up of the Auditor's password and authenticator. <!-- FR-AUD-09 | shipped -->
14. Case tables and block codes on the main server compared with the Auditor's copy every 30 seconds, so that a change is found whichever account made it. <!-- FR-AUD-10 | shipped -->
15. Before giving a receipt, the Auditor server checks that the signer may take that action on that case in that state. It refuses a block marked "session" for an action that needs the DSC; It checks that the time signed by the officer is at most 11 minutes before saving and 60 seconds after it; for a session action it checks the role, case, state and that its saving time lies between the receipt of the block before it and its own receipt, so blocks queued during an outage are accepted. Before a hold or restore, it checks its own copy. <!-- FR-AUD-11 | planned -->
16. At step 10, the IO downloads the report only through the signing program. It fetches the release block and the item report blocks it names directly from the Auditor, checks their signatures and receipts with the installed Auditor key, and compares each report received with the fingerprint named in the release block. A difference is shown to the IO and sent to the Auditor as an alert. The download is a session action that records the fingerprints. <!-- FR-AUD-12 | shipped -->
17. If the Auditor's own check fails or it is restored from backup, the whole ledger held until two people sign the block count against a checkpoint kept on removable media; the Auditor's log chained to the main server. Built: the whole-ledger hold and its release by two signatures; `cms-auditor checkpoint` writes the newest checkpoint for the removable media and checks such a copy against the records. The copy and the comparison are started by a person. The chaining of the Auditor's log is not built yet. <!-- FR-AUD-13 | planned -->
18. Hourly check of 100,000 blocks completes in under 5 minutes. <!-- NFR-PERF-02 | planned -->

## 6. Administration and Audit Log
1. Audit log of every action and attempt with user, role, IP address, time and result, stored on the Auditor server and add-only. Entries are numbered without gaps, so that a removed entry is found. For requests without a signed-in officer, at most 60 entries a minute are recorded for one address and 600 in all; the log says when a limit was reached and how many requests were left out. Requests of signed-in officers, and sign-ins whose password, code or signature was checked, are always recorded. Attempts refused before anything was checked, and refused installation steps, are limited in the same way, and counted by user when the officer's DSC was shown. <!-- FR-LOG-01 | shipped -->
2. The Super Admin has no right to read, create, change, approve, sign or delete case records; they see users, server health and backup status only. Attempts are refused and recorded. <!-- FR-ADM-01 | shipped -->
3. Administrators cannot open their own activity log: no one can read the log on the main server. <!-- FR-ADM-02 | shipped -->
4. The Super Admin's database account may view health figures only, with no read or write on case tables. Backups run under a service account and are encrypted. <!-- FR-ADM-03 | shipped -->
5. Any change to a user, role or certificate made in two signed steps: the Super Admin proposes and the Lab Manager confirms; the Auditor confirms changes to the Lab Manager's account. Both steps become ledger blocks. The officer is told at the next sign-in, and the Auditor's Notices page lists every change. An officer whose account was deactivated cannot sign in and is not told there. <!-- FR-ADM-04 | shipped -->
6. The Auditor server looked after by one named person from outside the laboratory's IT staff, with no account in the system. Its disk and backups are encrypted. Built: the encrypted nightly backup of the Auditor server. The signed checkpoint states the audit log, so an emptied log is found by the full check and the restore drill. The named person and the disk encryption are steps of the installation guide. <!-- FR-ADM-05 | shipped -->
7. One named person for the main server, who also carries out database upgrades and restores in a maintenance window and runs the restore drill, and one for the evidence storage; the master password sealed in two halves. Built: the restore drill that this person runs, and the maintenance window. The named persons, the sealed password and the storage mode are set at installation. <!-- FR-ADM-06 | planned -->
8. Administrator access to servers and the database only through an access gateway that records every session and command and copies the record to the Auditor server. Built with OpenSSH and sudo of the distribution (ADR-038). Tried on one computer that stood in for the machines. It does not record a person who controls the gateway itself or who works at a server's console. <!-- FR-GW-01 | shipped -->

## 7. Presentation, Reporting and Court Package
1. Dashboard for each role as in the user-interface specification. <!-- FR-DASH-01 | planned -->
2. Auditor screens: integrity checks, hash-chained ledger, alerts, incidents and audit log. <!-- FR-DASH-03 | planned -->
3. Status shown as plain text with an icon; refused, mismatch and on-hold states marked in red. <!-- NFR-USE-01 | planned -->
4. Lab Manager view of turnaround time, time spent at each step, and rejections by unit with reasons. <!-- FR-DASH-04 | shipped -->
5. Court package per case: report, custody timeline, case blocks, case Merkle root, inclusion proofs, signed Auditor checkpoint, file fingerprints, incidents and certificates. <!-- FR-CRT-01 | shipped -->
6. Certificate pre-filled under the law that applies: Section 63(4) of the Bharatiya Sakshya Adhiniyam, 2023, with Part A, Part B and every Schedule field; or Section 65B of the Indian Evidence Act, 1872, for a matter pending before 1 July 2024. A Part A for the system's own records is pre-filled for the Lab Manager to sign. <!-- FR-CRT-02 | shipped --> *The certificate is a draft: what the records do not state, including the statutory statements, is left marked for the person who signs.*
7. Every incident of a case printed in its court package. <!-- FR-ALR-05 | shipped -->
8. Every case's blocks numbered 1, 2, 3 and so on, with the Auditor's signed count in the court package, so that a missing block is visible. <!-- FR-CRT-05 | shipped -->
9. The record described in court documents as a "hash-chained, add-only ledger with an independent auditor", and nothing more. <!-- FR-CRT-04 | shipped -->
10. Offline verifier program that checks a court package on any computer without access to the system and reports pass, or fail with the exact item. <!-- FR-VER-01 | shipped -->

## 8. System Validation
1. Validation record of this system, signed before it is used for casework: requirements, tests run and results. Built: the tool that makes the record from a real run of the tests (ADR-039). Not yet done: the record of the final version and the signatures. <!-- FR-LAB-07 | planned P2 -->

## 9. Storage over Time
1. Retention period for each case. The Lab Manager signs the last day, in IST, on which the files are kept, with a reason, from acceptance on. A period can be made longer and never shorter. There is no default period. <!-- FR-RET-02 | shipped P3 -->
2. Files erased only after that period or on a court order, with two signatures, following NIST SP 800-88. The ledger record and fingerprints stay. The Lab Manager and a Team Lead sign one order for a closed case that is not on hold. A separate command on the main server then deletes the files from both stores, only when the Auditor server has receipted the order, and can be run again until it is finished. A file that another case names is kept until that case is erased too. The order states the method for the media (clear, purge or destroy) and who carries it out; the software itself deletes files and does not clear or destroy a disk. <!-- FR-RET-02 | shipped P3 -->

## 10. Security
1. Passwords stored with a memory-hard hash; no secrets in logs, addresses or error messages. No passwords, one-time codes or DSC PINs written anywhere in clear. <!-- NFR-SEC-01 | planned -->
2. All network traffic between users, servers and the Auditor encrypted with TLS. <!-- NFR-SEC-02 | planned -->

## 11. Deployment and Administration
1. Runs on two servers at minimum (application server and separate Auditor server) with write-once storage and backup; a live standby server and a backup site can be added without software change. <!-- reference: hardware PDF | planned -->
2. No graphics processor required. <!-- hardware PDF | planned -->
3. Nightly encrypted backup and a tested restore procedure. Built: nightly timers for the database of both servers, and a restore drill that writes a report. A nightly run that fails is marked as a failed unit on the server; nobody is told of it in the application. The weekly off-site copy is not built. After a restore of the main server from an older backup, the records that the backup did not have are put back from the Auditor server's copy (`cms-auditor copy-out`, then `cms-server put-back` with the server stopped): each block is checked, nothing that is there is changed, and the hold ends only with the two signatures. <!-- NFR-AVL-01 | shipped -->
4. Evidence files copied every night to a second write-once store. <!-- NFR-AVL-02 | shipped -->
5. Pages respond in under 2 seconds for 50 simultaneous users on the Option 1 hardware, including the check made when a case is opened. <!-- NFR-PERF-01 | planned P2 -->

## Remarks and Limitations
- **Scope:** Not a forensic analysis or imaging tool. Images are made by the laboratory's own tools; the system records their fingerprints and the custody of the items.
- **Integrity:** The ledger is tamper-evident, not tamper-proof. A change made through the database account is refused. A change made by someone who controls the whole server cannot be refused by any software; it is detected, normally within 60 seconds, confirmed by the hourly check, and cannot leave the laboratory unnoticed.
- **Detection:** "Detected" means an alert in the application to the Lab Manager and the Auditor, the changed block and record pinpointed, and the case on hold. It does not mean the change was prevented.
- **Server-level control:** A person who controls the whole server can read its disks. Encrypted backups, encrypted secrets and the access gateway limit this.
- **Independence:** The Auditor server is inside the organisation. If the Auditor's administrator and a system administrator act together, the checks can be defeated. The upgrade, if wanted, is to carry a signed checkpoint each week to an outside timestamping service by hand.
- **Evidence before entry:** The system proves that a record is unchanged since entry. It does not prove that evidence was genuine before it was entered.
- **Certificates:** The wording of the certificates under Section 63 and Section 65B, and of the description of the ledger in court documents, needs the approval of the organisation's law officer before use.
- **Storage:** Full forensic images are not stored in the default configuration; only their fingerprints are.
- **Signing:** Each officer, and each administrator, needs a Class 3 DSC token. The system cannot sign on a person's behalf.
- **Token left in the computer:** an officer who leaves the token plugged in leaves a 30-minute window in which someone else could click "Sign". The idle lock, the computer's screen lock and the rule that officers take the token when they leave the desk reduce this.
- **Session actions:** a session action rests on the server's record and the Auditor's receipt, not on the officer's own signature. For that reason a session action never changes a record, custody or decision, and the Auditor refuses one that tries to.
- **Phases:** Clauses marked planned P2 or P3 in the maintenance comments are delivered after the first version (P1).
