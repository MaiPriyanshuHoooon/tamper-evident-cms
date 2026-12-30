# Architecture: the pipeline

This is the architecture of `../reference/CMS-Pipeline-Architecture-v2.pdf`. It includes these decisions made after the first pipeline:
- **Merkle trees** ([ADR-002](adr/ADR-002-merkle-trees.md)), 2026-12-09.
- **The review of 2026-12-11** ([ADR-006](adr/ADR-006-ledger-is-master-copy.md) to [ADR-013](adr/ADR-013-second-attack-and-check.md)). What was found and why is in the [gap register](../01-requirements/gap-register.md).

How each part works inside is in [../03-design/SDS.md](../03-design/SDS.md).

## 1. Case workflow (12 steps)
```mermaid
flowchart TD
  S1[1. IO registers case] --> S2[2. IO adds evidence items]
  S2 --> S3{3. Lab Manager<br/>acceptance check}
  S3 -->|rejected, with reason| S2
  S3 -->|accepted| S4[4. Lab Manager sets priority<br/>Critical / Urgent / Routine]
  S4 --> S5
  subgraph ITEM [For each item]
    S5[5. Team Lead assigns<br/>the item to an analyst] --> S6[6. Analyst receives and verifies<br/>seal, fingerprint]
    S6 --> S7[7. Analyst examines,<br/>writes and signs the report]
  end
  S7 -->|every item reported| S8{8. Team Lead<br/>technical review,<br/>never the author}
  S8 -->|returned, with reason| S7
  S8 -->|approved| S9{9. Lab Manager<br/>final review,<br/>a different person}
  S9 -->|returned, with reason| S7
  S9 -->|approved| S10[10. IO downloads the report<br/>program checks it against the Auditor]
  S10 --> S11[11. Analyst re-seals items<br/>NEW]
  S11 --> S12[12. IO signs for returned items<br/>NEW: the case closes]
```
- Every custody step and decision is signed with the officer's DSC. The only session actions are the report download at step 10 and comments. **Every action is added to the hash-chained ledger** and receipted by the Auditor.
- Step 6 is one signature for receipt, seal and (for an uploaded file) fingerprint. A device is imaged later, and a second signed block records its fingerprints.
- Step 10: the IO downloads the report only through the signing program. It reads the release block and the item report blocks directly from the Auditor (read-only) and compares each report with the fingerprint named in the release block; a difference goes straight to the Auditor as an alert.
- The token PIN is typed once per sitting, at sign-in, into the signing program on the officer's computer and never into the web page. Each signature is then one click on "Sign" after the content is shown. After 30 minutes idle the token locks and the next signature asks for the PIN again; the officer stays signed in. Sign-out or removing the token ends both.
- **Steps 5 to 7 are done for each item.** Items of one case may go to different analysts.
- **The reviewer is never the author.** Steps 8 and 9 are done by two different people.
- The report is released in P1. The court package is added in P2.

## 2. System pipeline
```mermaid
flowchart TB
  U[IO, Lab Manager,<br/>Team Lead, Analyst] -->|password + one-time code + DSC| APP
  ADM[Super Admin] --> GW
  N[Auditor] --> SCR
  subgraph MAIN [Server 1]
    GW[Access gateway, P2<br/>records every session]
    APP[Application server<br/>Go API + React web]
    DB[(Database<br/>hash-chained ledger = the master copy<br/>case tables = a working copy)]
    GW -->|users, server health only| APP
    APP -->|block and rows together| DB
    GW -. case data: refused .-x DB
  end
  subgraph AUDS [Auditor server, own administrator]
    SCR[Auditor's own screens] --> AUD[Auditor service<br/>own copy of every block, holds,<br/>checks, audit log, clock]
  end
  APP -->|each whole block| AUD
  AUD -->|signed receipt, hold| APP
  DB -->|database command log, live| AUD
  AUD -->|comparison every 30 seconds,<br/>hourly check, read only| DB
  GW -->|session recordings| AUD
  APP --> ST[(Evidence storage<br/>write-once)]
  AUD -->|nightly file check, read only| ST
  DB -->|encrypted| BK[(Backup)]
```

| Part | Holds | Who can write |
|---|---|---|
| Application server | The API and the web UI | — |
| Hash-chained ledger | One block for each action. **This is the master copy** | The application only, add-only |
| Case tables | Cases, items, users. A **working copy** built from the blocks | The application only, in the same transaction as the block |
| Evidence storage | Uploaded files (write-once), named by SHA-256 | The application only, once per file |
| Auditor server | Its own copy of every **whole block**; receipts, checkpoints, holds, incidents, the audit log, the database command log. Its own screens. It is the clock for all servers | The Auditor service only |
| Access gateway (P2) | Recordings of administrator sessions, copied to the Auditor as they happen | The gateway only |
| Backup | Encrypted copies of the database | The backup service only |

Administrators see users, server health and backup status. They have **no path to case data** ([ADR-007](adr/ADR-007-admins-no-case-content.md)).

## 3. How the hash-chained ledger is used
1. **Block for each action.** A block holds **every recorded field**, the officer's DSC signature and certificate (or, for a session action, the number of the sign-in record and the mark "session"), the file fingerprints and the previous block's code.
2. **Hash chain.** Block code = SHA-256 of the whole block. Changing anything in a block, including the signature, changes its code and breaks the link after it.
3. **Master copy.** The case tables are built from the blocks. If the two differ, the blocks are right.
4. **Two numbers.** Each block has a number in the ledger and a number in its case: 1, 2, 3… The Auditor signs the count, so a missing block is noticed.
5. **Independent copy.** The Auditor receives each whole block and answers with a **signed receipt**. Nothing is released or exported until every block of the case has its receipt.
6. **Merkle tree.** Every hour the Auditor calculates one value, the Merkle root, over all block codes, and signs it with the number of blocks and the time (a **checkpoint**). The tree is recalculated each time and is not stored.
7. **Pinpointing.** When two roots differ, comparing the two trees from the top down leads to the changed block.
8. **Case Merkle tree (P2).** The court package carries one case's blocks and a proof that they are in the ledger, so the court needs no other case's records.

No consensus, nodes or tokens: one organisation and one writer ([ADR-001](adr/ADR-001-own-server-ledger.md)).

## 4. Four layers of protection
| Layer | What happens | When |
|---|---|---|
| **1. Block** | No person's database account can read or change case data. The account that owns the tables cannot sign in | Always |
| **2. Live alert** | The Auditor compares every case record and block code with its own copy every 30 seconds. The database's own command log also streams to it: a command that is not from a service account raises an alert | Within 60 seconds |
| **3. Check on use** | A case is checked against its blocks each time it is opened. Its files are checked too before a release or download | Every time |
| **4. Full check** | Chain, signatures, Merkle root, case tables, and the Auditor's copy | Every hour; stored files every night |

What this does not do:
- It cannot **refuse** a person who has full control of the server itself. No software can. It **detects** the change of a record. A changed record is refused at release, and the IO's signing program compares the report received with the fingerprint named in the release block, fetched directly from the Auditor (ADR-014).
- The web page works out the fingerprint that an officer signs. A person who controls the server and changes that page can have a wrong fingerprint signed, and no check finds it. For a file that is sent, the server's own fingerprint still shows which file it holds. For a disk image, nothing else reads the file ([ADR-063](adr/ADR-063-files-are-chosen-in-the-browser.md)).
- If that person also makes the main server give the Auditor false answers, the change stays hidden for longer. They cannot change the Auditor's copy or forge a receipt, so the false record fails the check of the court package ([ADR-011](adr/ADR-011-holes-found-in-design.md)).
- The Auditor server's administrator alone can move the clock of all servers or lift a hold; their log is chained to the main server, so deleting it shows.
- If the Auditor and an administrator work together, the checks can be defeated ([ADR-001](adr/ADR-001-own-server-ledger.md)).
- A token left plugged in leaves a 30-minute window in which someone else could click "Sign" ([ADR-014](adr/ADR-014-verdicts-and-lighter-signing.md)).
- A session action rests on the server's record and the Auditor's receipt, not on a signature. For that reason session actions never change a record, custody or decision, and the Auditor refuses one that tries to.

## 5. Administrator situations
| | Situation | Result |
|---|---|---|
| 1 | **The Super Admin opens a case** | Refused and recorded. Administrators have no right to see case content |
| 2 | **The Super Admin opens their own activity log** | Refused and recorded. The log is on the Auditor server |
| 3 | **The Super Admin reads or changes a row through the database** | Refused by the database, with a live alert. Their database account may only view health figures |
| 4 | **Someone with full control of the server changes a row and a block** | Cannot be refused. Detected within 60 seconds; the case goes on hold; the original is put back from the Auditor's copy; two signatures release the hold |

## 6. Incident and hold release
```mermaid
flowchart TD
  A[A check finds a difference] --> B[Auditor server puts the case on hold<br/>and alerts the Lab Manager and the Auditor]
  B --> C[Work on the case is refused]
  C --> D[Lab Manager and Auditor together<br/>open the sealed emergency account]
  D --> E[The original is put back<br/>from the Auditor's copy]
  E --> F{Full check:<br/>same root as the Auditor's copy?}
  F -->|no: a new incident| D
  F -->|yes| G[Incident record: what changed, when,<br/>which account, cause, how restored]
  G --> H[Auditor signs]
  G --> I[Lab Manager signs]
  H --> J{Both signed?}
  I --> J
  J -->|yes| K[Hold released<br/>recorded as a new block]
  K --> L[Printed in the court package, P2]
```
- **The hold is kept on the Auditor server.** The main server asks before every step, so changing the main database cannot switch it off. If the Auditor is disconnected, cases already on hold stay refused.
- **If the change is in no single case** (a user record, the newest block), the whole ledger is held.
- **One signature is not enough** to release a hold.
- **The restore is a procedure done by two people,** not a button in the application.
- **An honest mistake is not an incident.** The officer corrects it with a new signed block that names the earlier one. Only free-text fields; identity fields also need the Lab Manager; nothing after release. There is no hold.
- **If the Auditor server cannot be reached,** ordinary steps continue, but nothing is released or exported.
- **Out of hours:** the hold is automatic and nothing on hold can be released until both the Auditor and the Lab Manager sign. An alert raised out of hours is shown at the Lab Manager's and the Auditor's next sign-in.

See [ADR-009](adr/ADR-009-incident-and-hold-release.md).

## 7. Phases
| Phase | Build | What it adds |
|---|---|---|
| **P1** MVP | B0–B4 | Sign-in and roles, case intake, the 12 steps, the ledger, the Auditor server with its own screens, the four layers, incidents and hold release, administrator limits, audit log |
| **P2** Court and pilot | B5–B6 | Court package with the legal certificate and the offline verifier, case Merkle tree, revocation lists on removable media, access gateway, backup with restore drill, amended reports, acting officers, turnaround figures, system validation record, pilot |
| **P3** Retention | B7 | Retention periods and court-ordered erasure |

## 8. Technology
| Purpose | Choice | Where it comes from |
|---|---|---|
| Server, Auditor, offline verifier | Go | **Standard library** for web serving, database access and certificates |
| Database | PostgreSQL | Installed on both servers. Its built-in command log gives the live alert |
| Web | React + TypeScript | Built once and served by the Go server |
| Fingerprints and block codes | SHA-256 | **Go standard library** (`crypto/sha256`) |
| Merkle tree | RFC 6962 | Our own code on the standard library, tested against published values |
| Lock PIN encryption | AES-256-GCM | **Go standard library** (`crypto/aes`, `crypto/cipher`) |
| One-time codes | TOTP, RFC 6238 | **Go standard library** (`crypto/hmac`). The officer uses an authenticator device |
| Passwords | Argon2id | Go's extended library; needs its own ADR in B1 |
| Network encryption | TLS | **Go standard library** (`crypto/tls`) |
| Officer signatures | DSC Class 3 on a USB token, read through PKCS#11 | Checked with the **Go standard library** (`crypto/x509`). The signing helper on the officer's PC is decided by an ADR in B1 |
| Evidence files | Write-once NAS | Hardware |

**Not used:** Hyperledger, Fabric, Ethereum, consensus, tokens, public chains, cloud services. No SMS. No outside network.

## 9. Deployment
The default is **Option 1** of the hardware requirement (two servers; PDF removed from the repository on 2026-12-15):
- **Server 1:** application, database, ledger and access gateway.
- **Auditor server:** a separate machine. It now holds whole blocks. Blocks are text and contain no evidence files, so they are small. It is also the clock for all servers.
- **Storage:** a write-once NAS, copied every night to a second write-once store. Device images stay on the laboratory's own storage; only their fingerprint is in the ledger.
- **Backup:** nightly and encrypted, with a weekly off-site copy.

Options 2 and 3 add a live standby and then a backup site, with no change to the software. There is no GPU and no outside network.
