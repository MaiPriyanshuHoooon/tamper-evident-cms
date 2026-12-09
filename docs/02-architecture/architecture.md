# Architecture: the pipeline

This is the approved architecture from `../reference/CMS-Pipeline-Architecture.pdf`, plus **Merkle trees** added on 2026-12-09 ([ADR-002](adr/ADR-002-merkle-trees.md)). How each part works inside is in [../03-design/SDS.md](../03-design/SDS.md).

## 1. Case workflow (10 steps)
```mermaid
flowchart TD
  S1[1. IO registers case] --> S2[2. IO adds evidence items]
  S2 --> S3{3. Lab Manager<br/>acceptance check}
  S3 -- rejected, with reason --> S2
  S3 --> S4[4. Lab Manager sets priority<br/>Critical / Urgent / Routine]
  S4 --> S5[5. Team Lead assigns analyst by workload]
  S5 --> S6[6. Analyst receives and verifies<br/>seals, image, fingerprint]
  S6 --> S7[7. Analyst examines, writes report, DSC]
  S7 --> S8{8. Team Lead technical review}
  S8 -- returned --> S7
  S8 --> S9{9. Lab Manager final review}
  S9 -- returned --> S7
  S9 --> S10[10. IO receives report and court package]
```
Every step is signed with the officer's DSC, saved in the database or evidence storage, and **added to the blockchain ledger**.

## 2. System pipeline
```mermaid
flowchart LR
  U[Users: IO, Lab Manager,<br/>Team Lead, Analyst] -->|password + OTP + DSC| APP[Application server<br/>Go API + React web]
  APP --> DB[(Database<br/>case records)]
  APP --> ST[(Evidence storage<br/>write-once)]
  APP --> LED[(Blockchain ledger<br/>hash chain + Merkle tree<br/>add-only, with the database)]
  LED -->|each new block code| AUD[Auditor server<br/>separate machine, own admin]
  AUD -->|hourly check| LED
  AUD -->|mismatch| AL[Alert: Lab Manager + Auditor<br/>case on hold]
  ADM[Super Admin / DB Admin] --> GW[Access gateway<br/>records every session]
  GW --> APP
  GW -->|session copy| AUD
```

| Part | Holds | Who can write |
|---|---|---|
| Application server | The API and the web UI | — |
| Database | Case, item, user and workflow records | The application only, inside the same transaction as the ledger block |
| Evidence storage | Uploaded files (write-once), named by SHA-256 | The application only, once per file |
| Blockchain ledger | One block per action, the hash chain and Merkle tree nodes | The application only, add-only |
| Auditor server | Its own copy of every block code, hourly checkpoints, the audit log, alerts | The Auditor service only |
| Access gateway | Recordings of admin sessions | The gateway only |

## 3. How the blockchain is used
1. **Block per action.** A block holds the time, case, action, officer, DSC signature, file fingerprints and the **previous block's code**.
2. **Hash chain.** Block code = SHA-256(content + previous code). Changing any block breaks every link after it.
3. **Ledger Merkle tree.** All block codes are leaves of one Merkle tree. Every hour the Auditor signs a **checkpoint** (number of blocks + Merkle root).
4. **Pinpointing a change.** On a mismatch, the Auditor compares the tree from the top down and finds the changed block in about log₂(n) steps (≈ 17 steps for 100,000 blocks) without reading the whole ledger.
5. **Case Merkle tree.** Each case's blocks form a small tree. Its root and a proof linking each block to a signed checkpoint go into the court package, so one case is verified **without the rest of the ledger**.
6. **Independence.** The Auditor server receives each block code as it is created and keeps its own copy, so a rewrite on the main server can't also rewrite the Auditor's copy.

No consensus, nodes or tokens: one organisation and one writer ([ADR-001](adr/ADR-001-own-server-ledger.md)).

## 4. Prevention and detection
| Prevent the change | Detect the change |
|---|---|
| The app has no edit or delete option for records | Broken hash chain |
| Ledger and audit tables are add-only (database permissions) | DSC signature fails |
| Write-once evidence storage | Hourly Merkle root ≠ the Auditor's signed checkpoint |
| Admins reach servers only through the recorded gateway | Gateway recording names who, when and the exact command |
| DSC signature on each step | The changed block is pinpointed by the Merkle tree |

## 5. Administrator situations (as in the pipeline PDF)
1. **The Super Admin tries to edit an evidence item:** the app has no edit option, so the attempt is refused and recorded.
2. **The Super Admin tries to open or delete their own activity log:** it is stored only on the Auditor server, so the attempt is refused and recorded.
3. **The Database Admin edits a row directly:** the gateway records the command, the signature fails, and the next hourly check raises an alert and pinpoints the block.

## 6. Deployment
The default is **Option 1** of `../reference/CMS-Hardware-Requirement.pdf`:
- **Server 1:** application, database, ledger and access gateway.
- **Auditor server:** a separate machine.
- **Storage:** a write-once NAS.
- **Backup:** nightly, with a weekly off-site copy.

Options 2 and 3 add a live standby and then a backup site, with no change to the software. There is no GPU and no outside network.
