# Data flow

## Level 0: context
```mermaid
flowchart LR
  IO[Investigating Officer] -->|case, items, files, DSC| SYS((Case Management System))
  LAB[Lab Manager / Team Lead / Analyst] -->|decisions, reports, DSC| SYS
  SYS -->|report, court package| IO
  SYS -->|block codes, audit events| AUD[Auditor server]
  AUD -->|alerts, checkpoints| SYS
  ADM[Super Admin / DB Admin] -->|via access gateway| SYS
  SYS -->|court package| CRT[Court / defence: offline verifier]
```

## Level 1: inside the main server
```mermaid
flowchart TB
  UI[Web UI] --> API[API + role check]
  API --> WF[Workflow state machine]
  WF --> SIG[DSC verify]
  SIG --> TX{{One database transaction}}
  TX --> CS[(cases / items)]
  TX --> LB[(ledger_blocks)]
  TX --> MN[(merkle_nodes)]
  API --> STO[Streamed SHA-256] --> FS[(write-once storage)]
  LB -->|after commit: n, code| FEED[Feed to Auditor]
  API --> AL[Audit event] --> AUDLOG[(Auditor audit log)]
```

## Sequence: an officer records an action
```mermaid
sequenceDiagram
  participant B as Browser
  participant H as DSC helper (officer PC)
  participant S as cms-server
  participant D as PostgreSQL
  participant A as cms-auditor
  B->>S: POST /api/…/prepare
  S-->>B: canonical content
  B->>H: sign(content)
  H-->>B: signature (token PIN entered by officer)
  B->>S: POST /api/…/commit {signature}
  S->>S: verify signature + role + state
  S->>D: BEGIN; lock head; insert block + Merkle nodes + state; COMMIT
  S->>A: feed {n, code}
  S->>A: audit event
  S-->>B: done (block n)
```

## Sequence: file upload
1. The browser streams the file to the server.
2. The server hashes it while writing to a temporary file in the storage area.
3. When the fingerprint is final, the file is moved into write-once storage, named after its fingerprint. If the fingerprint already exists, the file is not stored again.
4. The fingerprint goes into the next signed action's block content.

## Sequence: hourly check and alert
```mermaid
sequenceDiagram
  participant A as cms-auditor
  participant D as main DB (read-only)
  participant W as web app
  A->>D: read blocks 1..n
  A->>A: recompute chain + Merkle root
  alt matches own copy
    A->>A: sign + store checkpoint
  else differs
    A->>A: walk tree top-down → changed block(s)
    A->>W: alert (Lab Manager, Auditor) + case on hold
  end
```

## Sequence: court package verification (offline)
1. The verifier reads the package: blocks, case root, inclusion proofs, signed checkpoint and files.
2. It recomputes the block codes and checks the DSC signatures.
3. It rebuilds the case root and checks each inclusion proof against the checkpoint root.
4. It checks the Auditor's signature on the checkpoint.
5. It re-hashes the files and compares them with the fingerprints in the blocks.
6. It prints PASS, or FAIL with the exact item.
