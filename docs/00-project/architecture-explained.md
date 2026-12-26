# The architecture, explained from start to end

A briefing for explaining the system to a senior officer. It follows `docs/reference/CMS-Pipeline-Architecture-v2.pdf`. Where something is not yet decided, this says so.

---

## Part 1. The whole idea in one page

**What it is:** a web application for the laboratory's own use. It records who had each piece of digital evidence, when, and what was done to it: the chain of custody.

**The problem it solves:** in an ordinary database, a person with enough access can quietly change a record, and nobody can prove it later. In court, the defence can ask: "How do you know this record was not changed?"

**The answer, in three parts:**

| Part | What it does | Everyday comparison |
|---|---|---|
| **1. Officer's DSC signature** | Each custody step and decision is signed with the officer's own Class 3 DSC | Signing a paper register, but the signature cannot be copied |
| **2. Hash-chained ledger** | Every action becomes a "block". Each block carries the code (SHA-256) of the block before it, so the blocks form a chain | Numbered register pages, where each page repeats a code from the page before |
| **3. Auditor server** | A second, separate machine, looked after by a different person, keeps its own copy of every block and checks the main server all the time | An outside auditor who keeps a photocopy of every page |

**One sentence for the senior:** *"No one person, not even the main server's administrator, can change a record without it being found within about a minute."*

We say **tamper-evident** (a change is found), never call it "tamper-proof". No software can stop the person who owns the machine; our system makes sure the change is detected, the case is held, and the original is restored.

---

## Part 2. The people (6 roles)

| Role | What they do | What they can never do |
|---|---|---|
| **Investigating Officer (IO)** | Registers the case, adds evidence items, downloads the report, takes items back | See other IOs' cases |
| **Lab Manager** | Accepts or rejects a case, sets priority, gives final approval | Approve their own work |
| **Team Lead** | Assigns each item to an analyst, does the technical review | Review a report they wrote |
| **Analyst** | Receives items, examines them, writes the report, re-seals | See cases not assigned to them |
| **Super Admin** | Manages user accounts and server health | Read, create, edit, approve or sign any case record. Change a user alone: the Lab Manager must confirm |
| **Auditor** | Uses the Auditor server's screens: alerts, checks, incidents, hold release | Work on cases |

There is also the **Auditor server's administrator**: one named person from outside the laboratory's IT staff, with no account in the system.

**Rule:** administrators run the machines but cannot see case data. This is enforced by the database itself, not only by the screens.

---

## Part 3. The 12 steps of a case

```mermaid
flowchart TD
  S1[1. IO registers the case] --> S2[2. IO adds evidence items]
  S2 --> S3{3. Lab Manager: accept?}
  S3 -->|rejected, with reason| S2
  S3 -->|accepted| S4[4. Lab Manager sets priority]
  S4 --> S5[5. Team Lead assigns EACH item to an analyst]
  S5 --> S6[6. Analyst receives item: seal + fingerprint checked]
  S6 --> S7[7. Analyst examines, writes and signs report]
  S7 --> S8{8. Team Lead technical review<br/>never the author}
  S8 -->|returned| S7
  S8 --> S9{9. Lab Manager final review}
  S9 -->|returned| S7
  S9 --> S10[10. IO downloads the report<br/>checked against the Auditor]
  S10 --> S11[11. Analyst re-seals items]
  S11 --> S12[12. IO signs for returned items: case closed]
```

Step by step, in plain words:

1. **Register the case.** The IO fills in the FIR number, sections, police station, court and the legal due date. Signs with DSC.
2. **Add items.** For each item: type (phone, SIM, laptop…), make, model, serial or IMEI, seal number, condition, and the lock PIN or pattern if known. The lock PIN is **encrypted** the moment it reaches the server. Uploaded files (for example CCTV clips) are fingerprinted with SHA-256 and kept in write-once storage.
3. **Acceptance.** The Lab Manager checks the case. If something is missing, it is rejected with a reason and goes back to the IO.
4. **Priority.** The IO's requested priority and the Lab Manager's approved priority are both kept: Critical, Urgent or Routine.
5. **Assignment.** The Team Lead gives each item to an analyst. Items of one case can go to different analysts.
6. **Receipt.** The analyst confirms the seal is intact, and, for a file, that the fingerprint matches, all in one signature. A device is imaged later; the image fingerprints go in a second signed block.
7. **Examination and report.** The analyst works in the forensic tool (outside our system), then writes and signs the report.
8. **Technical review.** The Team Lead checks it. **The reviewer can never be the author.** The report can be returned with a reason.
9. **Final review.** The Lab Manager approves it and releases the report.
10. **Report download.** The IO downloads it **through the signing program**. The program fetches the release record directly from the Auditor server and checks that the file received is the exact one that was approved.
11. **Re-seal.** The analyst re-seals the items and signs.
12. **Return.** The IO signs for the items returned. The case closes.

**Signatures per case:** with one device, about 10 DSC signatures in all (IO 2, Lab Manager 2, Team Lead 2, analyst 4). Only the report download and comments use no DSC, because they change nothing.

---

## Part 4. How signing works for an officer

### The three things an officer needs
| Thing | What it is | Where it comes from |
|---|---|---|
| **Password** | Known only to the officer | Set at first sign-in |
| **One-time code** | 6 digits that change every 30 seconds | An authenticator device. **No SMS**, because SMS needs an outside network |
| **DSC token + PIN** | A USB device holding the officer's signing key; the PIN unlocks it | Issued by a licensed Certifying Authority. The PIN is set by the officer and remembered, like an ATM PIN. Nothing is sent to the officer |

### The signing program
- A small app installed once on each officer's PC, next to the token's driver.
- **Why it is needed:** browsers are not allowed to talk to USB tokens.
- The web page sends it "please sign this". The program opens its own window, **shows exactly what will be signed**, and the officer clicks "Sign". The token does the signing; the key never leaves the token.
- Indian government portals (Income Tax, MCA, GeM) work the same way with their own DSC utilities.
- **It is our own small program,** `cms-signer` (ADR-017). It has been tried with software tokens only, not yet with a real USB token.

### A normal day
```mermaid
sequenceDiagram
  participant O as Officer
  participant W as Web page
  participant P as Signing program
  participant S as Main server
  participant A as Auditor server
  O->>W: password + one-time code
  W->>P: unlock the token
  P->>O: type PIN (once)
  O->>W: clicks "Sign" on a step
  W->>S: prepare
  S-->>P: exact content to sign
  P->>O: shows content
  O->>P: clicks "Sign"
  P->>S: signature
  S->>S: checks signature, saves block
  S->>A: sends the whole block
  A-->>P: signed receipt (checked by the program)
```

- **PIN:** typed at sign-in, and again only if the token has locked.
- **Idle lock:** after **30 minutes with no use of the application**, only the token locks. The officer stays signed in; the next signature asks for the PIN. Any click or key in the application restarts the 30 minutes.
- **Sign-out or pulling out the token** ends the sign-in.
- **Receipts:** if the Auditor's receipt does not arrive within 5 minutes, the program warns the officer.

---

## Part 5. The hash-chained ledger, in simple terms

### SHA-256 (the fingerprint)
- Any file or text goes in; a 64-character code comes out.
- Change even one letter, and the code is completely different.
- You cannot work backwards from the code to the content.

### A block
Every action becomes one block. It holds:
- what was done, by whom, when, and **every field on the screen**;
- the officer's DSC signature and certificate (or, for a session action, the sign-in record number);
- the fingerprints of any files;
- the code of the block before it.

### The chain
```mermaid
flowchart LR
  B1["Block 1<br/>prev: 000…"] --> B2["Block 2<br/>prev: code of 1"] --> B3["Block 3<br/>prev: code of 2"] --> B4["Block 4<br/>prev: code of 3"]
```
Change block 2, and its code changes, so block 3 no longer points at it.

**Honest point:** someone with full control of the server can change block 2 **and** recalculate all later codes. This is fast (100,000 blocks in about 0.3 seconds in our test). **So the chain alone is not enough.** Two things stop this:
1. **The signature inside the block.** After a change it no longer fits. A new one needs the officer's own token and PIN.
2. **The Auditor's copy.** The changed block no longer matches it.

### Master copy and working copy
- The **ledger (blocks) is the master copy**.
- The **case tables** (what the screens show) are a **working copy built from the blocks**.
- Both are written **in one database transaction**: either both are saved, or neither.
- If they ever differ, the blocks are right.
- **Add-only:** no one is allowed to UPDATE or DELETE a block. The database refuses it twice: by permissions and by a trigger.

### Merkle tree
- A way to combine all block codes into **one code** (the "root").
- Every hour, the Auditor calculates the root, signs it with the block count and time, and stores it. This is a **checkpoint**.
- If two roots differ, comparing the two trees from the top down leads straight to the changed block.
- In Phase 2, a court package carries one case's blocks with a proof that they are part of the ledger, so the court needs no other case's data.

### Why not Bitcoin, Ethereum or Hyperledger?
- Those are for many organisations that do not trust each other, sharing one ledger. They need consensus, tokens and many nodes.
- We have **one organisation and one writer**. What we need is an **independent copy**, which is the Auditor server.
- They also need outside networks, and some need cloud services. We have **no outside network**.
- Bitcoin's 10-minute "puzzle" (proof of work) would make every "Sign" click slow and would not stop an attacker who controls the only server.

---

## Part 6. The Auditor server and the four layers

### Why a separate server?
A ledger kept on one server proves little: its administrator controls everything on it. The Auditor server is **a different machine, in a separate room, looked after by a different person, with no shared password**. To hide a change, two people would have to work together.

### What the Auditor server does
- Receives **every whole block** and answers with a **signed receipt**.
- Keeps **holds** (a case "on hold" cannot be worked on).
- Runs the checks and raises alerts.
- Keeps the **audit log**: every action and every refused attempt.
- Is the **clock** for all servers (there is no internet time).
- Has **its own screens**, so it does not depend on the server it checks.

### Four layers of protection
| Layer | What happens | How fast |
|---|---|---|
| **1. Blocked** | Administrators' database accounts cannot read or change case tables at all. An attempt is refused and raises an alert | Always |
| **2. Live alert** | (a) The database's own command log streams to the Auditor; any command from an unexpected account raises an alert. (b) Every 30 seconds the Auditor reads the records itself and compares them with its own copy | Normally within 60 seconds |
| **3. Check on use** | Each time a case is opened, it is checked against its blocks. Files are re-fingerprinted before release or download | Every time |
| **4. Full check** | Every hour: chain, signatures, Merkle root, case tables and the Auditor's copy. Every night: stored files | Hourly and nightly |

### The 30-second check, simply
1. The Auditor already knows what every record **should** say, because it has every block.
2. Every 30 seconds it reads the records from the main database with its **own read-only account**.
3. It compares. Same: fine. Different, or no answer for 60 seconds: **alert, hold the case, run the full check**.
4. **Cost:** in our laptop test with 100,000 blocks, this took well under a second, about 1–2% of one processor core. Reading does not block officers' work.
5. **If the data grows very large:** read only the rows that changed since the last round, and move the full read to the hourly check.

---

## Part 7. When something goes wrong: what to do

### A. Someone changes a record (the main case)
```mermaid
flowchart TD
  A[Check finds a difference] --> B[Auditor holds the case<br/>alerts Lab Manager and Auditor]
  B --> C[All work on the case is refused]
  C --> D[Lab Manager + Auditor together<br/>open the sealed emergency account]
  D --> E[Original put back from the Auditor's copy]
  E --> F{Full check matches?}
  F -->|no| D
  F -->|yes| G[Incident record: what, when, which account, cause]
  G --> H[Auditor AND Lab Manager both sign]
  H --> I[Hold released, recorded as a new block]
  I --> J[Incident printed in the court package]
```
- The **hold lives on the Auditor server**, so changing the main database cannot switch it off.
- **One signature cannot release a hold.**
- The emergency password is in **two sealed halves**: one with the Lab Manager, one with the Auditor. It is changed after each use.
- Out of hours, the hold is automatic; the alert is shown at the next sign-in.

### B. Everyday problems
| Problem | What happens | What we do |
|---|---|---|
| **Officer typed something wrong** | Not an incident | The officer adds a signed **correction** block naming the earlier one. Free text: the officer alone. Identity fields (serial, IMEI…): officer **and** Lab Manager. Nothing can be corrected after release. The old block stays |
| **Auditor server is off or cut off** | Officers keep working. New blocks show "Signed, awaiting Auditor" | Nothing is **released or exported** until every block has its receipt. Cases on hold stay on hold. When it is back, it receives the waiting blocks and checks them |
| **Main server down** | No one can work | Phase 1: restore from backup. Option 2 hardware adds a live standby that takes over |
| **Power cut in the middle of signing** | The block and the records are saved in one transaction: either both or neither | The officer signs again if it was not saved. UPS in the hardware plan |
| **Two officers sign at the same moment** | They wait in turn for a fraction of a second | Nothing. None is refused |
| **Officer forgets the DSC PIN, or the token locks after wrong tries** | They cannot sign | The Certifying Authority's process to reset or reissue. The Super Admin proposes the new certificate and the Lab Manager confirms it |
| **DSC expires** | Old signatures stay valid: they are checked as at the time the Auditor received them | The officer gets a new DSC; it is registered by the two-person change |
| **Token lost or officer leaves** | | Certificate withdrawn by the two-person change; items reassigned by the Team Lead |
| **Report received at step 10 does not match** | The signing program refuses to save it and alerts the Auditor directly | Treated as an incident |
| **A stored evidence file is changed or damaged** | The nightly check, or the check before release, finds it; the case is held | Restored from the second write-once store. If it cannot be restored, the release record says so |
| **Server clock drifts** | The Auditor is the clock for all servers; a block whose time is too far off is marked "late" with an alert | Check the time service |
| **Auditor server itself is restored from backup** | The whole ledger is held | It fetches the missing blocks and checks its own receipts. The Lab Manager and Auditor compare with a daily signed checkpoint kept on removable media, and sign |

### C. What the system cannot do (say this openly)
- It cannot **stop** the person who fully controls a server. It **detects** the change.
- If the Auditor server's administrator and a main server administrator **work together**, the checks can be defeated. That is why they must be different people, in different reporting lines.
- A token left plugged in leaves up to 30 minutes in which someone else could click "Sign". Officers take their token when they leave the desk.

---

## Part 8. The technology

| Part | Choice | Why |
|---|---|---|
| Server, Auditor, verifier | **Go** | One small program file to copy to a server, with no internet needed. Its standard library already has SHA-256, certificates, TLS and web serving, so we add very few outside libraries |
| Database | **PostgreSQL** | Free, mature, and its built-in command log gives the live alert. Runs on both servers |
| Web screens | **React + TypeScript** | Common and well supported. Built once and served by the Go server; nothing is downloaded from the internet |
| Fingerprints | SHA-256 | The standard; the algorithm name is stored next to every hash |
| Merkle tree | RFC 6962 | The same method used by Certificate Transparency on the web |
| Lock PIN encryption | AES-256-GCM | Standard library |
| One-time codes | TOTP (RFC 6238) | Works offline on an authenticator device |
| Passwords | Argon2id | Slows down guessing. Library chosen by an ADR in B1 |
| Officer signatures | Class 3 DSC on a USB token | Legally recognised in India |
| Evidence files | Write-once storage (NAS) | Files can be added but never changed or deleted |

**Three programs, built from one code base:**
- `cms-server`: runs on Server 1. Screens, workflow, ledger.
- `cms-auditor`: runs on the Auditor server.
- `cms-verify`: runs on any PC, offline, to check a court package.

**Decided since:** our own signing program `cms-signer` (ADR-017), the Go project's own library for Argon2id, and the PostgreSQL driver `pgx`. The installation guide is written for Debian and Ubuntu servers.

---

## Part 9. Hardware and going to the site

### Minimum hardware (Option 1)
| Item | What runs on it |
|---|---|
| **Server 1** | Application, database, ledger; the access gateway in Phase 2 |
| **Auditor server** | Separate machine, separate room, own administrator |
| **Write-once storage (NAS)** | Evidence files, copied every night to a second write-once store |
| **Backup** | Tape or disk, nightly, encrypted; weekly copy kept off site |
| Network and power | Firewall, switch, UPS |

Sizes in the hardware PDF are **planning assumptions** (for example 120 users, 2,000 cases a year), to be replaced with the laboratory's real numbers. **No GPU** and **no outside network**. Officers need no new computer, only a Class 3 DSC token. Full device images stay on the laboratory's existing forensic storage; we keep only their fingerprints.

### What we do on site (proposed order)
This is the plan in short. The full steps are in `docs/07-product/installation-guide.md`; it has not been followed on clean machines yet.

1. **Rooms and people.** Server 1 in the data centre; the Auditor server in a separate room. Name the Auditor server's administrator (not from the lab's IT staff).
2. **Install the servers.** Operating system, PostgreSQL, then copy our program files. Everything comes on removable media: there is no internet.
3. **Network.** Firewall rules: officers reach only the application; the Auditor reaches the database read-only; admins come only from one named PC (the gateway in Phase 2).
4. **Certificates and keys.** TLS certificates for the servers; the Auditor's signing key, created **on the Auditor server only**; the CCA root certificate and revocation lists for DSC checks.
5. **Clock.** All servers take their time from the Auditor server.
6. **Database accounts.** Create the separate accounts (application, Auditor read-only, backup, admin health-only). The table owner cannot sign in. Seal the two halves of the emergency password.
7. **Officers' PCs.** Install the token driver and the signing program; check each token.
8. **Installation ceremony.** The first blocks register the Super Admin, Lab Manager and Auditor, **signed by all three together**.
9. **Users.** The Super Admin proposes each user and certificate; the Lab Manager confirms.
10. **Tests on site.** Run a sample case end to end. Deliberately change a record from the database and show that the alert fires and the case is held. Do a backup and a restore drill.
11. **Training and pilot.** Train each role; run the pilot (Phase 2).

### Later: updates and maintenance
- A new version comes on removable media; we check its SHA-256 before installing.
- Updates happen in a **maintenance window**, opened and closed by the Auditor **and** the Lab Manager (each signs). At most 4 hours; no officer actions are saved during it. Before it closes, a full check must match.
- Database changes in an update use the emergency account, by the same two people.
- Backups: nightly, encrypted with a key kept off the server by the same two people.

---

## Part 10. Phases

| Phase | Build steps | What the laboratory gets |
|---|---|---|
| **1. MVP** | B0 setup, B1 ledger and sign-in, B2 intake, B3 the 12 steps and screens, B4 Auditor server and admin limits | The full working system: all 12 steps, the ledger, the Auditor and the four layers |
| **2. Court and pilot** | B5 court package, B6 operations and pilot | Section 63 certificate (Part A and B) and court package with offline checker; access gateway; backup drill; acting officers; amended reports; pilot |
| **3. Retention** | B7 | Retention periods and court-ordered erasure, with two signatures |

Each feature is built test-first and stops for review; each module gets a code review and a security audit. **The software of all three phases is built and tested with made-up cases.** The installation on real machines, the test with real DSC tokens and the pilot are still to be done.

---

## Part 11. Questions your senior may ask

**"Is this a real blockchain?"**
No. It is a hash-chained ledger with Merkle trees, the same building blocks blockchains use. The product was renamed "Tamper-Evident Case Management System" for this reason. It has no consensus or tokens, because there is one organisation and one writer. Its independence comes from the Auditor server. In court we call it "a hash-chained, add-only ledger with an independent auditor", and we do not overstate it.

**"Can the system administrator change a record?"**
They cannot even read case data: the database refuses them. Someone with full control of the machine could force a change, but it is found within about 60 seconds, the case is held, and the original is restored from the Auditor's copy. The incident is printed in the court package.

**"What if the administrator deletes everything?"**
The Auditor server has every block, and the nightly encrypted backups and the second write-once store keep the data and files. The deletion itself raises an alert.

**"What if the Auditor server's administrator is corrupt?"**
Alone, they cannot change the main server's data or forge an officer's DSC signature. Their own log is chained to the main server, so deleting it shows. If they work together with a main administrator, the checks can be defeated; that is why the two must be different people in different reporting lines.

**"Why do we need a DSC? Isn't a password enough?"**
A password shows who signed in, not who did each step. A DSC signature ties each custody step to one officer, and it cannot be denied or copied. No law we found asks for a DSC at every step; we use it only for custody and decision steps, so it is not a burden.

**"Is this valid in court?"**
The Bharatiya Sakshya Adhiniyam, Section 63 asks for a certificate (Part A and Part B) with the hash value, and for a chain of custody that can be shown. Phase 2 prints both from the ledger. The wording must be approved by the law officer.

**"What if the DSC expires after the case?"**
The signature stays valid. It is checked as at the time the Auditor received it, and the Auditor's signed receipt proves that time.

**"Why not cloud, or Hyperledger?"**
The system runs on the laboratory's own servers with no outside network. Hyperledger and similar systems are built for many organisations sharing one ledger; they add servers and complexity without adding protection here.

**"Can an analyst see other cases?"**
No. An IO sees only their own cases, and an analyst only the items assigned to them.

**"How is the phone's lock PIN protected?"**
It is encrypted the moment it reaches the server. Only the analyst assigned to that item can reveal it, and each reveal is a signed block.

**"Will the checks slow the system down?"**
No. Measured on a laptop with 100,000 blocks, the 30-second check uses about 1–2% of one processor core, and it only reads.

**"What if the server goes down during a case?"**
Every save is all-or-nothing, so nothing is half saved. Phase 1 recovers from the nightly backup; Option 2 hardware adds a live standby.

**"How many people can use it at once?"**
The design target is about 50 signed in at once, tested in the Phase 2 load test (under 2 seconds per action). Real numbers come from the laboratory.

**"What happens to evidence images that are hundreds of GB?"**
They stay on the laboratory's forensic storage. The system stores their SHA-256 fingerprints and checks them when used.

**"Can a report be changed after it is released?"**
No. The IO's signing program checks the downloaded report against the fingerprint in the release record, fetched directly from the Auditor. A change later needs an amended report (Phase 2), which keeps the original.

**"How long will it take to build?"**
It is built. What remains is the installation on the laboratory's machines, the test with real DSC tokens and the pilot.
