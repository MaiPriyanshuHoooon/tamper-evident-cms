# Data flow

How data moves, step by step. The rules behind each step are in [SDS.md](SDS.md). Everything is P1 unless marked.

## Level 0: context
```mermaid
flowchart LR
  IO[Investigating Officer] -->|case, items, files, DSC| SYS((Case Management<br/>System))
  LAB[Lab Manager / Team Lead / Analyst] -->|decisions, reports, DSC| SYS
  SYS -->|report, returned items| IO
  SYS -->|whole blocks, audit events,<br/>database command log| AUD[Auditor server]
  AUD -->|signed receipts, holds, alerts| SYS
  N[Auditor] -->|own screens| AUD
  ADM[Super Admin] -->|users, health figures<br/>no case data| SYS
  SYS -->|court package, P2| CRT[Court / defence:<br/>offline verifier]
```

## Level 1: inside the main server
```mermaid
flowchart TB
  UI[Web UI] --> API[API + role check]
  API --> HOLD[Ask the Auditor:<br/>is the case on hold?]
  HOLD --> WF[Workflow state machine]
  WF --> SIG[DSC check]
  SIG --> TX{{One database transaction,<br/>one at a time}}
  TX --> LB[(ledger_blocks<br/>the master copy)]
  LB --> PR[project: blocks to rows]
  PR --> CS[(case tables<br/>the working copy)]
  API --> STO[Streamed SHA-256] --> FS[(write-once storage)]
  API --> SEC[Lock PIN: AES-256-GCM] --> IS[(item_secrets)]
  LB -->|after commit: whole block| FEED[To the Auditor]
  FEED -->|signed receipt| RC[(receipts)]
  API -->|audit event| FEED
  PG[Database command log] --> FWD[Log forwarder] -->|live| FEED2[To the Auditor]
```

## Sequence: an officer records an action
```mermaid
sequenceDiagram
  participant B as Browser
  participant H as DSC helper (officer's PC)
  participant S as cms-server
  participant D as Main database
  participant A as cms-auditor
  B->>S: prepare
  S->>A: is this case on hold?
  A-->>S: no
  S->>D: store the content with a one-time ID
  S-->>B: the content to be signed
  B->>H: sign
  Note over H: shows what is about to be signed
  H-->>B: signature (one click on Sign; the PIN was typed once, into the signing program)
  B->>S: commit (one-time ID, signature; for a session action, no signature)
  S->>S: check signature and certificate (a session action: check the sign-in record)
  S->>A: is this case on hold?
  A-->>S: no
  S->>D: begin, take the lock
  S->>D: re-check ID, role, state, rows against blocks
  S->>D: add block, write rows, commit
  S-->>B: signed, awaiting Auditor
  S->>A: whole block
  A->>A: check code, previous code, count, signature (not for a session action), permission, time, hold
  A-->>S: signed receipt
  S->>D: store the receipt
  S-->>B: saved as block n
```

## Sequence: file upload
1. The browser streams the file to the server.
2. The page works out the fingerprint of the file on the officer's computer before it sends it. The server hashes it too, while writing to a temporary file in the storage area.
3. When the fingerprint is final, the file is moved into write-once storage, named after its fingerprint. If the fingerprint already exists, the file is not stored again.
4. The fingerprint goes into the next signed action's block.

## Sequence: opening a case
```mermaid
sequenceDiagram
  participant B as Browser
  participant S as cms-server
  participant D as Main database
  participant A as cms-auditor
  B->>S: open case
  S->>A: hold and signed count
  A-->>S: count, not on hold
  S->>D: read the case's blocks, receipts and rows
  S->>S: check codes, receipts, signatures, numbering, rows
  alt all agree
    S-->>B: the case
  else any difference
    S->>A: alert, run a full check now
    S-->>B: refused, the Auditor has been informed
  end
```

## Sequence: release and download
1. The Lab Manager signs the release.
2. The server runs the checks for opening a case. It also needs the Auditor to be reachable and every block to have its receipt.
3. It recalculates the fingerprint of every file being released.
4. If all agree, it saves the release block. If not, it refuses and alerts.
5. When the Auditor's receipt for the release block arrives, the IO can download, only through the signing program. It reads the release block directly from the Auditor, compares each report with the fingerprint named there, and alerts the Auditor on a difference. The download is a session action. Files are checked again on download.

## Sequence: full check (hourly, on demand, or after a live alert)
```mermaid
sequenceDiagram
  participant A as cms-auditor
  participant D as Main database (read only)
  participant S as cms-server
  A->>D: read all blocks, case tables and users, as at one moment
  A->>A: check chain, root, signatures, own copy
  A->>A: compare tables with the Auditor's own blocks
  alt everything matches
    A->>A: record: matches
  else any difference
    A->>A: find the changed block and record
    A->>A: place the hold, open the incident, alert
  end
  A->>A: hourly: sign a checkpoint of its own copy
```
Every night the Auditor also recalculates the fingerprints of stored files.

## Sequence: live alert
```mermaid
sequenceDiagram
  participant P as A person at the database
  participant D as Main database
  participant F as Log forwarder
  participant A as cms-auditor
  participant N as Auditor and Lab Manager
  loop every 30 seconds
    A->>D: read case tables and block codes, with a random value
    A->>A: compare with the Auditor's own copy
    D->>F: log line
    F->>A: the value comes back
  end
  P->>D: signs in, or runs a command
  D-->>P: refused, no right to case tables
  D->>F: log line
  F->>A: log line
  A->>A: not a service account
  A->>N: alert, within 60 seconds
  A->>A: full check at once
```
- If the random value does not come back, the log has stopped. That is also an alert.
- If the command was *not* refused, because the person controls the whole server, the next comparison finds the change, even if the command ran as the application's own account.

## Sequence: incident and hold release
```mermaid
sequenceDiagram
  participant S as cms-server
  participant A as cms-auditor
  participant N as Auditor (officer)
  participant L as Lab Manager
  A->>A: difference found, hold placed
  A->>N: alert (Auditor's own screens)
  A->>L: alert (in the application)
  Note over S: every step on this case is refused
  N->>L: together, open the sealed emergency account
  N->>S: put the original back from the Auditor's copy
  N->>A: run a full check
  A-->>N: matches, same root as the Auditor's copy
  N->>A: sign: original restored
  A->>S: add blocks: hold placed, original restored
  N->>A: complete the incident record and sign the release
  Note over A: one signature, still on hold
  L->>S: sign the release
  S->>A: Lab Manager's signature
  A->>A: both signatures are valid
  A->>S: add a block: hold released
  S->>A: whole block
  A->>A: hold ends
```

## Sequence: revealing a lock PIN
1. The analyst assigned to the item asks to see it. Anyone else sees "Held, hidden".
2. The analyst signs the reveal with one click. It is saved as a block that names the item and not the PIN.
3. The server decrypts the PIN with the key kept outside the database and shows it once.

## Sequence: changing a user, role or certificate
1. The Super Admin proposes the change and signs. This is a block.
2. The Lab Manager confirms and signs. This is a second block, and the change takes effect.
3. For a change to the Lab Manager's own account, the Auditor confirms instead.
4. Replacing the Auditor also needs the Auditor server's own administrator, because that sign-in is kept only there.

## Sequence: item return
```mermaid
sequenceDiagram
  participant N as Analyst
  participant S as cms-server
  participant I as Investigating Officer
  Note over S: the report is released
  N->>S: step 11: new seal number, condition, photograph, DSC
  S->>S: block: items re-sealed
  S-->>I: items ready to collect
  I->>S: step 12: checks the seals, signs for each item with DSC
  S->>S: block: items returned
  Note over S: case closes when every item is returned,<br/>or the Lab Manager signs the reason for keeping it
```

## Sequence: court package verification, offline (P2)
1. The verifier reads the package: the case's blocks, the Auditor's signed count, case root, inclusion proofs, signed checkpoint, incidents and files.
2. It recalculates each block code and checks each DSC signature as at signing time.
3. It checks that the blocks are numbered 1 to the signed count, with none missing.
4. It rebuilds the case root and checks each inclusion proof against the checkpoint root.
5. It checks the Auditor's signatures on the count and the checkpoint.
6. It recalculates the files' fingerprints and compares them with the blocks.
7. It prints PASS, or FAIL with the exact item.
