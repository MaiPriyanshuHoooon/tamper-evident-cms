# Software Design Specification (SDS)

How the system works inside. The layout follows the IEEE 1016 viewpoints: composition, data, interfaces, algorithms, states and security. Data movement step by step is in [data-flow.md](data-flow.md). Requirement IDs refer to [../01-requirements/SRS.md](../01-requirements/SRS.md).

## 1. Composition: programs and packages
Three programs, built from one Go module:

| Program | Runs on | Purpose |
|---|---|---|
| `cms-server` | Server 1 | API, web UI, workflow, ledger writer |
| `cms-auditor` | Auditor server | Receives block codes, hourly checks, checkpoints, alerts, audit log |
| `cms-verify` | Any PC, offline | Verifies a court package |

Planned code layout (created in phase B0):
```
server/
  cmd/cms-server/  cmd/cms-auditor/  cmd/cms-verify/
  internal/
    auth/       sign-in, OTP, sessions, role checks            (FR-AUTH)
    dsc/        verify DSC signatures and certificate chain    (FR-WF-09)
    cases/      cases, items, documents                        (FR-CASE, FR-ITEM)
    workflow/   10-step state machine                          (FR-WF)
    storage/    streamed hashing, write-once file store        (FR-ITEM-03)
    ledger/     blocks, hash chain, canonical JSON             (FR-LED)
    merkle/     RFC 6962 tree, inclusion + consistency proofs  (FR-MRK)
    auditor/    feed, hourly check, pinpoint, checkpoints      (FR-AUD)
    alerts/     alert records, case hold                       (FR-ALR)
    auditlog/   add-only event log                             (FR-LOG)
    courtpkg/   export package                                 (FR-CRT)
    db/         migrations, connection, add-only grants
web/            React + TypeScript (Vite); screens in ../04-ui/ui-spec.md
```
`ledger`, `merkle` and `dsc` are pure packages with no database access, shared by all three programs. That is why the verifier gives the same result as the server.

## 2. Data design (PostgreSQL)
```
users(id, user_id, name, role, cert_serial, cert_subject, password_hash, otp_secret_enc, active)
cases(id, ref, registered_on, unit, io_id, offence, exam_required, priority, status, on_hold)
items(id, case_id, mark, type, fields_json, seal_no, seized_at, seized_place, seized_by)
files(sha256, size, media_type, stored_path, first_block)   -- write-once, key = fingerprint
case_files(case_id, item_id NULL, sha256, kind)              -- links files to case/item
ledger_blocks(n, prev_code, code, time_utc, case_id, action, actor_id, role,
              content_json, sig, sig_cert_serial)           -- ADD-ONLY
merkle_nodes(level, idx, hash)                               -- ADD-ONLY, ledger tree cache
alerts(id, time_utc, kind, case_id, block_n, detail, status, cleared_by)
sessions(id, user_id, created, last_seen, ip)
```
- **Current state** (`cases.status`, `on_hold`) is written **in the same transaction** as the ledger block that records the action. If either fails, both roll back (FR-WF-09).
- **Add-only:** the application's database role has `INSERT, SELECT` only on `ledger_blocks` and `merkle_nodes`. `UPDATE` and `DELETE` are revoked, and a trigger raises an error on them (FR-LED-03).
- **Auditor database** (separate server): `block_codes(n, code)`, `tree(level, idx, hash)`, `checkpoints(size, root, time_utc, sig)`, `audit_log(...)` and `gateway_sessions(...)`. All are add-only.

## 3. Ledger algorithm
### 3.1 Block content (canonical)
`content_json` is canonical JSON (RFC 8785: sorted keys, no extra whitespace):
```json
{"n":48221,"time":"2026-12-09T04:18:11Z","case":"318/2026","action":"item.imaged",
 "actor":"prao","role":"analyst","data":{"item":"A","sha256":"b42e…0c19","alg":"SHA-256"}}
```
### 3.2 Append (one transaction)
1. Lock the ledger head (`SELECT … FOR UPDATE` on the last block), so only one writer at a time.
2. `prev` = the head's code, or 32 zero bytes for block 1.
3. `code` = SHA-256(content_json bytes ‖ prev).
4. Verify the DSC signature `sig` over `content_json` against the actor's registered certificate. If it is invalid, reject.
5. Insert the block, the new Merkle nodes (§4.1) and the case state change, then commit.
6. After commit, send `(n, code)` to the Auditor. If the Auditor can't be reached, queue the code and retry. The hourly check reports any gap.

`limit:` a single ledger head means one writer at a time. That is enough for about 50 users (around 100 blocks per hour); shard per case only if measured throughput needs it.

## 4. Merkle trees (RFC 6962)
- leaf hash = SHA-256(0x00 ‖ block code); node hash = SHA-256(0x01 ‖ left ‖ right)
- The tree for n leaves splits at the largest power of two < n (RFC 6962 §2.1), so any tree size is valid without padding.

### 4.1 Incremental update
When block n is appended, only the nodes on its right edge change: about log₂ n new hashes, stored in `merkle_nodes`.

### 4.2 Hourly check (Auditor)
1. Read all blocks with `n` ≤ the current size from the main database (read-only user).
2. **Chain check:** for each block, recompute the code and confirm it equals the stored code and that `prev_code` = the previous code. Record the first break.
3. **Tree check:** recompute the root over the main database's codes and compare it with the Auditor's own tree root for the same size.
4. **Consistency check:** prove that the last signed checkpoint is a prefix of the new tree (RFC 6962 consistency proof).
5. **If everything matches:** sign the checkpoint `(size, root, time)` with the Auditor key and store it.
6. **If anything differs, pinpoint the change:**
   - Walk down from the root. At each node, compare the main tree's hash with the Auditor's.
   - Go into the child that differs. When both children differ, follow both.
   - The walk ends at the changed leaves in about log₂ n comparisons each.
   - Raise an alert for each affected case and set `on_hold`.

### 4.3 Case tree and proofs (court package)
- **Case tree:** a Merkle tree over the case's block codes in order, giving the case root.
- **Inclusion proof:** for each case block, the proof that it is in the ledger tree at the latest signed checkpoint.
- **Verifier (`cms-verify`):**
  - Recompute each block code from its content.
  - Check the DSC signatures.
  - Rebuild the case root.
  - Check each inclusion proof against the checkpoint root.
  - Check the Auditor's checkpoint signature.
  - Re-hash any supplied files.

## 5. Workflow state machine
```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> Submitted: IO signs (step 1–2)
  Submitted --> Rejected: LM rejects
  Rejected --> Submitted: IO corrects + signs
  Submitted --> Accepted: LM accepts + priority (3–4)
  Accepted --> Assigned: TL assigns (5)
  Assigned --> InExamination: Analyst receives, fingerprints match (6)
  InExamination --> TechReview: report signed (7)
  TechReview --> InExamination: TL returns
  TechReview --> FinalReview: TL approves (8)
  FinalReview --> InExamination: LM returns
  FinalReview --> Released: LM releases (9–10)
  Released --> [*]
```
- Each transition names the only role allowed to make it.
- `on_hold = true` blocks every transition (FR-WF-10).
- Every transition writes one block.

## 6. Interfaces
- **Web API:** JSON over HTTPS, under `/api/`. It uses session cookies (HttpOnly, Secure, SameSite=Strict) and a CSRF token on writes.
- **Signing endpoints:** two steps.
  1. `POST …/prepare` returns the canonical content to be signed.
  2. `POST …/commit` takes the DSC signature.
- **DSC in the browser:** a local signing helper on the officer's PC talks to the USB token over PKCS#11. Which helper is decided by an ADR in B1.
- **Server → Auditor:** mutual-TLS feed, `POST /feed {n, code}`. The Auditor reads the main database through a read-only database user.
- **Auditor → users:** alerts are pulled by the web app from the Auditor's API. The SMS gateway is internal and decided in R1.

## 7. Security design
- **Passwords:** hashed with Argon2id. Brute force is limited per account and per IP.
- **OTP:** TOTP (RFC 6238) by default. SMS OTP only if the organisation provides an internal gateway.
- **Certificates:** the DSC chain is checked against the CCA root and intermediates, which are stored offline in the deployment.
- **Uploads:** size and type limits, stored by fingerprint name only (no user-supplied paths).
- **Secrets:** stored in environment files with 0600 permissions, never in git. Auditor keys exist only on the Auditor server.
- **Audit:** every request with a security effect writes an audit event (FR-LOG-01).
