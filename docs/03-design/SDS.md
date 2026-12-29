# Software Design Specification (SDS)

How the system works inside, precise enough to build P1 from. The layout follows the IEEE 1016 viewpoints: composition, data, algorithms, states, interfaces and security. Data movement step by step is in [data-flow.md](data-flow.md). Requirement IDs refer to [../01-requirements/SRS.md](../01-requirements/SRS.md). Everything is P1 unless marked P2 or P3.

## 1. Composition: programs and packages
Three programs, built from one Go module:

| Program | Runs on | Purpose |
|---|---|---|
| `cms-server` | Server 1 | API, web UI, workflow, ledger writer. `cms-server dblog` runs as a second service: the log forwarder (§6). `cms-server gatewaylog` runs on the access gateway (§6.1). `backup` and `filecopy` are jobs of their own (§2.9, §5.5) |
| `cms-auditor` | Auditor server | Keeps every whole block, gives receipts, runs the checks, holds, incidents, audit log, its own screens |
| `cms-verify` | Any PC, offline | Verifies a court package |

Code layout:
```
server/
  cmd/cms-server/  cmd/cms-auditor/  cmd/cms-signer/  cmd/cms-verify/
  internal/
    api/        the addresses of the main server             (SDS 11)
    auditlog/   add-only event log and its queue             (FR-LOG)
    auditor/    receipts, checks, checkpoints, file check,
                holds, incident records, its pages           (FR-AUD, FR-ALR)
    auth/       sign-in, one-time codes, sessions, roles,
                signatures and revocation lists              (FR-AUTH, FR-SIG)
    backup/     encrypted database backups and the drill     (FR-ADM-03)
    cases/      cases, items, documents                      (FR-CASE, FR-ITEM)
    config/     configuration files of the server programs
    courtpkg/   the court package                            (FR-CRT)
    crlfolder/  takes revocation lists from a folder         (FR-SIG-03)
    db/         migrations, connection, database accounts
    dblog/      forwards the database's command log          (FR-ALR-02)
    feed/       main server's side of the Auditor link       (FR-AUD-01)
    ledger/     canonical JSON, blocks, receipts             (FR-LED)
    merkle/     RFC 6962 tree and proofs                     (FR-MRK)
    netcheck/   test helper: no outside connection           (NFR-OPS-01)
    pin/        one accepted TLS certificate for each link
    secrets/    lock PIN encryption and reveal               (FR-ITEM-05)
    signer/     the signing program; token/ its PKCS#11 part (ADR-017)
    storage/    streamed hashing, write-once file store      (FR-ITEM-03)
    users/      users as the ledger gives them               (FR-ADM-04)
    workflow/   12-step state machine                        (FR-WF)
web/            React + TypeScript (Vite); screens in ../04-ui/ui-spec.md
```
The three server programs and the verifier use the same `ledger`, `merkle`, `cases` and `workflow` code, so that they reach the same result.

## 2. Data design (PostgreSQL)

### 2.1 Rules
- **The ledger is the master copy.** Case tables are a working copy built from the blocks by one function, `project` (§3.4).
- **Working-copy tables hold nothing that is not in a block:** no generated numbers, no `now()`, no default values. Otherwise a rebuild would not give identical tables (FR-LED-04).
- **Every hash has its algorithm name beside it** (NFR-INT-01). Times are UTC (NFR-INT-02).

### 2.2 Main database: master copy (add-only)
```
ledger_blocks(
  n          bigint PRIMARY KEY,       -- 1, 2, 3… with no gap
  case_ref   text NULL,                -- NULL for user and certificate blocks
  case_seq   int  NULL,                -- 1, 2, 3… inside the case
  action_id  text UNIQUE,              -- the one-time ID (signed, for a DSC action)
  alg, code,                           -- 'SHA-256', SHA-256(envelope)
  envelope   bytea,                    -- the whole block, exact bytes: content, then sig and cert, or the sign-in record number (§3.2)
  UNIQUE(case_ref, case_seq))
receipts(n PRIMARY KEY, alg, code, received_at, late, sig) -- the Auditor's signed receipt
revocation_lists(sha256 PRIMARY KEY, alg, issuer, issued_on, body)
```
- The signature and certificate (or, for a session action, the sign-in record number) are **inside** `envelope`, so the code covers them. The other columns are copies used for searching, and every check compares them with the envelope.
- `envelope` is `bytea`, not `jsonb`: PostgreSQL reorders the keys of `jsonb`, which would change the bytes and the code.
- There is **no** `merkle_nodes` table (recalculated, §4) and **no** `on_hold` column (the hold is on the Auditor server, §7).

### 2.3 Main database: working copy (built from blocks)
```
users(user_id, name, role, cert_sha256, cert_alg, active, last_block)
user_changes(id, user_id, change, proposed_block, confirmed_block NULL)   -- FR-ADM-04
cases(case_ref, registered_on, unit, io, offence, exam_required,
      fir_no, fir_date, gd_no, gd_date, order_no, order_date,             -- at least one pair
      police_station, sections, court, pending_before_2024_07_01,         -- FR-CASE-04
      due_date, due_reason,                                               -- FR-CASE-05
      priority_requested, priority_reason, priority_approved,             -- FR-WF-03
      status, last_block)
items(case_ref, mark, type,
      make, model, colour, serial_no, imei, uin, uid, mac, cloud_id,      -- BSA s.63 Schedule
      type_fields, seal_no, seized_on, seized_place, seized_by,
      condition_seized, condition_arrived, condition_resealed,            -- FR-ITEM-06, FR-WF-13
      lock_held,                                                          -- yes or no, never the PIN
      status, analyst, new_seal_no, kept_reason, last_block)
case_files(case_ref, mark NULL, sha256, alg, kind, name)                  -- kind includes source Part A
reports(case_ref, mark, version, kind, sha256, alg, tool, tool_version, author, block)
decisions(case_ref, block, step, by, decision, reason, handed_by, received_by)
```

### 2.4 Main database: other tables (not in the ledger)
```
files(sha256, alg, size, media_type, path, stored_at)       -- what is in write-once storage
auditor_heads(received_at, statement, sig)                  -- the Auditor's signed heads, one an hour; add-only, §7.4a
file_uploads(sha256, user_id)                               -- who uploaded which file; add-only
drafts(id, io, case_ref, body, locks, updated_at)           -- a case before the IO signs it; lock secrets encrypted
pending_actions(id, user_id, content, expires_at, signers)  -- prepared actions, not yet saved
pending_signatures(action_id, position, signature, signed_at) -- collected before the last; add-only
pending_lists(action_id, list, issuer)                      -- the list of an import that waits (§8.1)
item_secrets(id, case_ref, mark, registration, key_id, nonce, ciphertext) -- lock PIN, encrypted (§9)
                                                             -- one for each item and version of the registration
user_secrets(user_id, password_hash, totp_enc, totp_last_step,
             password_reset, totp_reset)                    -- the reset block each was set under; 0 never (ADR-042)
sign_ins(no, user_id, at, ip, cert_sha256, cert_not_after,  -- one row for each sign-in; add-only; the DSC
         cert_alg)                                           -- fingerprint and end date say which DSC (ADR-054)
sessions(id_hash, user_id, created, last_seen, ip, csrf, sign_in)  -- id_hash is SHA-256 of the token
-- every other column that holds a hash has the name of its algorithm beside it (NFR-INT-01)
audit_queue(id, event, no)                                  -- waiting to be sent to the Auditor; no is the entry's number
audit_numbering(one, last)                                  -- the last number given; one row
hold_lists(id, time, answer)                                 -- the Auditor's signed hold lists (§7.2); add-only
receipt_alerts(n, alerted_at)                               -- blocks alerted as waiting too long; add-only
```
- A file may be named in an action or a draft only by the officer who uploaded it, or in a case whose blocks already name it.
- A draft keeps each lock secret encrypted and bound to the draft, the case and the mark. In the transaction of the registration it is encrypted again under the block number, stored in `item_secrets`, and that draft is removed (D-33).
- The commit of a registration or resubmission names the draft that is signed and, for each item, the lock secret that the form holds: `draft: {id, locks: {mark: name}}`, beside the signed actions and not part of the signed content. The name is given when the secret is saved (header `Cms-Lock`, and `lock_ids` in `GET /api/drafts/{id}`); it is the nonce, which tells nothing about the secret.
  - Only that draft of that IO is read and removed. Other drafts of the case are kept, and the answer says how many (`other_drafts`).
  - If an item holds a lock and the draft does not hold the secret of that name (replaced or removed in another tab, draft gone, or another IO's draft), nothing is saved (409 `draft_lock`, with the item's mark).
  - `limit:` a page of an older version names no draft. Then the only draft of the case is taken, and its secrets only for items that are exactly as signed; with several drafts and a held lock it is refused; with no draft of the case the registration is saved and no secret is stored, also when an item says that a lock is held. It cannot see that the same draft was changed in two tabs.
- A prepared action lasts 10 minutes and one officer has at most 100. One officer has at most 200 drafts.
- `sign_ins.no` is given by the database and never used again. A session and its `sign_ins` row are written together. The row stays after the session ends, because a session action carries its number (§3.7).

### 2.5 Auditor database (separate server, add-only)
```
blocks(n, case_ref, case_seq, action_id, alg, code, envelope, received_at)  -- full copy; action_id used once
receipts(n, alg, code, received_at, late, sig)
checks(id, time, kind, blocks, alg, root_main, root_auditor, result, alert_no)
checkpoints(id, size, alg, root, time, sig, audit_entries, audit_code)
case_counts(case_ref, count, last_code, time, sig)                   -- signed count, §3.6
holds(alert_no, case_ref, since, after_check)                        -- §7; empty case = whole ledger
releases(alert_no, case_ref, block, time)                            -- the block that released a hold
hold_losses(id, alert_no, case_ref, blocks, spoiled, time)           -- holds for records lost at the end, §7.3
hold_ends(alert_no, case_ref, block, time)                           -- a hold that ended by itself
whole_checks(check_id, blocks)                                       -- how far a matching check found all receipts
held_blocks(n, late)                                                 -- stored during a hold; no receipt yet
incident_records(id, alert_no, written_by, account, session, cause, restoration, time)
prepared(id, alert_no, case_ref, action, action_id, content, record, time)      -- waiting for signatures
prepared_signatures(prepared, position, signature, time)
alerts(alert_no, time, kind, detail, after_check, reason, session, from_line)   alert_notes(alert_no, time, by, note)
audit_log(event_no, received, main_no, again, time, user_id, role, ip, action, target, result, alg, code)
audit_heads(id, time, entries, alg, code)                            -- the newest code of audit_log, at each batch
db_log(received_at, time, account, address, session, line, program, result, command, notice)  -- §6
signature_checks(id, blocks, lists)                                  -- how far signatures are checked, §5.3
open_writes(session, state, write_time)                              -- §6; may be rewritten
file_checks(id, time, sha256, alg, result, second) clock_checks(id, time, server, difference_ms)
secrets(case_ref, mark, ciphertext)                                   -- encrypted lock PIN, no key
alert_chain(no, alert_no, alg, code)                                 -- the chain of the alerts, §7.4a
gateway_parts(id, received_at, session, number, file, at, data, alg, sha256, ended)  -- §6.1
```
A case is **on hold** when `holds` has a row without a row in `releases` or `hold_ends`. An incident is **open** until it has a row in `releases`.

**Accounts of this database:** `cms_owner` owns the tables and cannot sign in; `cms_auditor` is the service account; `cms_auditor_backup` only reads, for the backup (§2.9).

**Built so far:** `blocks`, `receipts`, `revocation_lists`, `checks`, `signature_checks`, `checkpoints`, `alerts`, `alert_chain`, `db_log`, `audit_log`, `audit_heads`, `clock_checks`, `file_checks`, `gateway_parts` and the tables of §7. All are add-only. An alert's `kind` is `mismatch`, `no_comparison`, `command`, `log`, `case_check` (a case reported by the main server, §5.1), `late` (a block stored as late, §3.6), `audit_log` (§2.8), `clock` (§12), `file` and `files_overdue` (§5.4), `held_block`, `refused` or `restored` (§7), `report_mismatch`, `no_full_check` (§5.3), `receipt_overdue` (§3.6) or `auditor_changed` (a confirmed change of the record of a user who is or was an Auditor, raised when the block is stored; the first Auditor, made at installation, raises none) or `certificate_and_reset` (a new certificate and a reset of sign-in of one account within 7 days of each other, either first; or a block `account.renewed` of the account within 7 days after a new certificate) or `second_setup` (an entry `account.setup` with result `ok` for a user who has an earlier one, with no reset confirmed since; raised when the entry of the audit log arrives). `detail` holds the differences of an alert; `after_check` is the last check stored when the alert was raised.

**Open transactions (may be rewritten).** `open_writes` holds, for each database session with a transaction that is still open, what the command log has shown of it (§6). It proves nothing; the records are in `db_log`. It is kept so that a restart of the Auditor forgets nothing.

**Working places (may be rewritten).** The schemas `expected` and `rebuilt` hold the expected rows: what `cases`, `case_files`, `items` and `users` on the main server should hold. The Auditor writes them from its own blocks. `expected.built` says up to which block.
- They are **not add-only**, on purpose. They record nothing and prove nothing. They can be built again from `blocks` at any time, and every hourly check does so.
- The main database is never used for this. The Auditor only reads it.
- `expected` is kept between the 30-second comparisons. The hourly check builds in `rebuilt`, so that the comparisons go on meanwhile, and then replaces `expected`.
- Their columns are those of the main database, without links and checks. A change to a working table there needs the same change in a migration of the Auditor's database.

### 2.6 Tables added in later phases
- **P2:** acting officers, court packages exported. Reports gain the kind "amended". The validation record has no table: it is a printed document that people sign (ADR-039).
- **P3:** retention periods.

### 2.7 Database accounts and rights (main database)
| Account | Used by | Signs in from | Case tables | `ledger_blocks`, `receipts` | `item_secrets`, `user_secrets` |
|---|---|---|---|---|---|
| `cms_app` | `cms-server` | Server 1 | read, insert, update | read, insert | read, insert, update |
| `cms_auditor_ro` | `cms-auditor` | Auditor server, with its own TLS certificate | read | read | `item_secrets`: the encrypted value only (no key exists in the database) |
| `cms_auditor` | `cms-auditor`, on **its own database** on the Auditor server, not the main database | Auditor server | — (that database has only `blocks` and `receipts`: read, insert) | — | — |
| `cms_backup` | Backup job and nightly file copy (§5.5) | Server 1 | read | read | read (already encrypted). No right on `sessions`; the backup leaves it out |
| `cms_admin_<name>` | Super Admin, one database account each, for health figures | The access gateway only (§6.1) | **none** | **none** | **none** |
| `cms_health` | Nobody: `NOLOGIN`. The Super Admin accounts are its members | — | **none** | **none** | **none** |
| `cms_owner` | Nobody: `NOLOGIN` | — | owns all tables | owns | owns |
| `cms_emergency` | Lab Manager and Auditor together | Server 1 | may act as `cms_owner` | may act as `cms_owner` | may act as `cms_owner` |
| `postgres` | Nobody: no line in `pg_hba.conf` lets it sign in | — | — | — | — |

- **Super Admin's database account:** membership of `cms_health` only. It connects to the database `postgres` and reads `SELECT * FROM public.cms_health()`: the size of the system's database, the client sessions, their limit and the running time. Nothing else is given (FR-ADM-03, ADR-024).
  - The function runs with the rights of its owner, the superuser. Its `search_path` is fixed with `pg_temp` last. `bootstrap` makes it in the database `postgres` and puts the name of the system's database into it.
  - `bootstrap` stops when a `cms_admin_` account has a role attribute (superuser, create role or database, replication, bypass of row security), a right of its own in any database, or an object of its own in the system's database.
  - **Not `pg_monitor`:** it shows the statements that other sessions are running, which can hold case data. `bootstrap` takes it away from every `cms_admin_` account of an earlier installation.
- There is no separate Database Admin role (ADR-014 #10); upgrades and restores are done on the server by the named server person in a maintenance window (FR-ADM-06). Not `pg_maintain`: it allows `LOCK TABLE`, which would stall the checks. Advisory-lock functions are revoked from PUBLIC and granted to `cms_app` alone. `SELECT` and `UPDATE` are refused (FR-ADM-03).
- **Add-only, twice:** nobody is granted `UPDATE`, `DELETE` or `TRUNCATE` on add-only tables, and a trigger raises an error on them (FR-LED-03).
- **Emergency account:** its password is in two sealed halves, one with the Lab Manager and one with the Auditor. It is changed and sealed again after each use, with psql's `\password`, so that the new one does not appear in the command log. Using it raises a live alert (§6), which is expected and is noted in the incident.
- **Sign-in records:** `cms_app` may give only the user, time, address and DSC fingerprint and end date of a new `sign_ins` row. It cannot choose the number, which a session block carries.
- **Connections are limited**, so that no account can use up those the database has (`max_connections`, 100 as installed). `cms-server` holds at most 40 to the main database, `cms-auditor` at most 40 to its own and 10 to the main one. `bootstrap` sets `CONNECTION LIMIT 5` on every `cms_admin_` account. A saved action or a received block reads inside its own transaction, so it never waits for a second connection while it holds one.
- **`cms_app` may delete** only in `drafts`, `pending_actions`, `sessions` and `audit_queue`. It has no `UPDATE` on `audit_queue`.
- **`cms_app` may make temporary tables.** The check on opening a case writes the rows that the blocks give into temporary tables of the same form and compares them (§5.1). They end with the transaction. `bootstrap` grants the right; on an installation made before it, run `bootstrap` again.
- **`cms_backup` reads the numbering** of the identity columns too, which `pg_dump` needs. A refused command of this account is a live alert.
- **Database changes in a software update** need the table owner, so they also use the emergency account.
- **Backups** are encrypted with a public key as they are made (§2.9). The private key is kept off the server by the same two people.

### 2.8 Audit log (FR-LOG-01, FR-ADM-01, FR-ADM-02)
**One entry for each request** to `cms-server` under `/api/`, also for an unknown address and for a request refused before it reaches its page. Sign-in and account set-up write their own entry, which counts as that one.
- **An entry holds:** time (UTC), user ID, role, IP address, action, target and result. The result is `ok` or `refused:<reason>`. The action is the method and address, or the workflow action. When a case is opened by an officer who acts for another at that time, the action also names the role acted in (`acting as team_lead`). The target is the case. No query text and no request body is kept. A target of many cases that is too long is cut between two case numbers and says how many more there are. An entry is at most 4 KiB.
- **Not logged when successful:** the sign-in challenge, "who am I", the waiting list, the dashboard, the user list, the installation check and the set-up challenge. The pages ask these on their own. A refusal of any of them is logged.
- **Limit for requests without a session (D-59).** Anyone on the network can send them, and nothing is removed from the log. At most 60 entries a minute are written for one address and 600 a minute in all. The first request over a limit gives one entry `audit.limit`, with the address, or with none for the limit in all. When the minute ends, one entry `audit.left_out` says how many more requests had no entry. Both have the result `alert`. The requests are answered as before. A request of a signed-in officer is never limited or left out. A sign-in or set-up whose password, code or DSC was really checked always has its own entry; sign-in and account set-up write it and have limits of their own on the attempts. An attempt refused before anything was checked (by one of those limits, or for an expired set-up) and a refused installation step are limited in the same way as above, by a separate count: single entries first, then the number left out. When the caller showed the DSC of a registered officer the count is by user, so that strangers cannot hide it. The Auditor applies the same limit to calls on the officers' address without a good certificate (none, not registered, of a switched-off user, or withdrawn); a certificate registered to a user is counted by user, so that strangers do not hide the use of a withdrawn DSC. Every call of an officer with a good certificate is recorded.
- **Written before the answer.** If the entry of a read, or of a refusal (status 400 or above) of any method, cannot be written, the answer is not given (500). A change that is already saved keeps its answer, and the failure is written to the server's log.
- **Numbers:** the database gives each entry the next number from the one row of `audit_numbering`, in the transaction that queues it. So numbers have no gaps, and entries are committed in the order of their numbers. That row is locked until the transaction ends: entries are written one at a time.
- **Sending:** `cms-server` sends the queue in order, at most 200 entries at a time (`POST /events`). It removes them only on 204. A row that is not an entry is sent as `audit.unreadable`, so it does not hold back the others. When the oldest entry has waited 5 minutes, one entry `audit.overdue`, result `alert`, joins the queue.
- **On the Auditor:** `audit_log` is add-only and chained: each row's code is SHA-256 of the code before and the row's values. `audit_heads` stores the newest code at each batch. The hourly check verifies the chain against the heads. It also verifies the chain against every signed checkpoint: the heads lie in the same database as the log, but nobody can write a checkpoint without the signing key. So a log emptied together with its heads, for example by a false backup of the Auditor, is found. `limit:` a person who also removes every checkpoint that states more is not found from this database alone; only a checkpoint kept outside it shows that: `cms-auditor checkpoint -compare` with the file on removable media also checks that the audit log still holds the entry that the file names. An entry received twice with the same content is stored once. An alert of kind `audit_log` is raised for a missing number, a number used twice with other content, an unreadable row, a limit that was reached (the entry `audit.limit`: one alert for a flood, a new one only after an hour without such an entry; floods of the main server, of the Auditor's own addresses and of each known user are told apart) and a chain that does not hold.
- **Who reads it:** nobody on the main server, in any role. So an administrator cannot open their own activity log (FR-ADM-02). The Auditor reads it on the Auditor server's pages (§11). Entries of those pages are written there directly, with no number of the main server.
- **Super Admin and case records:** every case address refuses the Super Admin, and the refusal is logged.

`limit:` a main server in wrong hands can leave out an entry before it gets a number, or send false entries. The command log (§6) and the ledger are the other controls.

`limit:` the chain heads are stored on the Auditor only. Someone who can switch off the Auditor database's triggers can remove the newest entries and heads together. Sending the head to the main server is not built.

### 2.9 Encrypted backups and the restore drill (FR-ADM-03, FR-ADM-05, NFR-AVL-01, ADR-024, ADR-032)
Both servers use package `backup`. `cms-server backup -config <file>` and `cms-auditor backup -config <file>` each make one backup. `cms-server backup-open -key <private key> -in <backup> -out <dump>` opens it for `pg_restore`.
- **Account:** `cms-server` signs in as `cms_backup` and `cms-auditor` as `cms_auditor_backup`, each as no other. The configuration holds `database` (a `postgres://` address), `public_key` and `dir`, and only its owner can use it.
- **Dump:** `pg_dump`, custom format. Server 1 leaves out the table `sessions`. The Auditor keeps the table of its own pages' sessions, `page_sessions`, and leaves out its rows. The password goes to `pg_dump` in its environment, not on its command line.
- **Streamed:** the dump goes from `pg_dump` into the encryption. The plain dump never reaches a disk, and memory does not grow with the database.
- **File:** `cms-<UTC time>.dump.enc`, on the Auditor server `cms-auditor-<UTC time>.dump.enc`, mode 0600. It is written under a temporary name and gets this name only after `pg_dump` ended well and the file is on disk. No file is replaced. A folder that is not there is not made.
- **Form:** HPKE (RFC 9180), base mode, DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, AES-256-GCM, one context for the whole file. Numbers are big endian.

| Part | Size |
|---|---|
| `CMSBACKUP1` and a line feed | 11 bytes |
| Length of the name | 2 bytes |
| Name of the file itself | as said |
| HPKE encapsulated key | 32 bytes |
| Records, each: length of the ciphertext, then the ciphertext | 4 bytes and the ciphertext |

  - The HPKE `info` is the first three parts. The additional data of a record is one byte: `0x01` for the last record, else `0x00`.
  - Every record but the last holds 65536 bytes of the dump. The last holds 0 to 65536.
- So a changed, cut, added, moved or renamed backup is refused. `backup-open` writes the dump only when the whole file was accepted.
- The private key file must be usable by its owner only; `backup-open` and `restore-drill` refuse any other.
- **Limit:** anyone who has the public key can make a backup, and a forged one can run programs while a superuser restores it. So each job prints the SHA-256 of the file it made (it is in the service's log), the value is kept away from that server, and it is compared before every restore and drill. After a restore the database must match the Auditor's copy (§5.3).
- **Account `cms_auditor_backup`:** made by `cms-auditor install`. `CONNECT` on the Auditor's database, `USAGE` on the schemas `public`, `expected` and `rebuilt`, `SELECT` on their tables and numberings, also on those of later migrations (migration 0070 sets default rights). It is a member of no account.
- **Nightly runs:** systemd timers in `deploy/systemd/`, carried in the release. A failed run is a failed unit. **Limit:** nothing tells a user of the application.

**Restore drill:** `restore-drill -config <file> -key <private key> -in <backup> -report <new file>`, in both programs.
1. Refuse a report name that exists. Work out the SHA-256 of the backup. Refuse an account that was made a member of `pg_execute_server_program`, `pg_read_server_files` or `pg_write_server_files`; the report names the role. `limit:` a superuser is not refused.
2. Refuse a database that holds any table, view or numbering. Nothing is written to it.
3. Open the whole backup and throw the result away. Only an accepted backup is restored.
4. Open it again into `pg_restore` (one transaction, `--no-owner --no-privileges`). The plain dump never reaches a disk.
5. Check the copy: every block against its code and the chain (§3), every receipt against its block and the Auditor's key (§3.6). Auditor server only: the audit log against its heads and the signed checkpoints (§6); the report says how many entries it holds and how many the newest checkpoint states. A block without a receipt is no fault; the report says how many there are. A copy without any block fails the drill.
6. Server 1 only, when the configuration names the Auditor: the signed count of each case (§3.6). The copy may hold fewer blocks than the Auditor, never more; with the same number the newest must be the same. No answer: the report says "not compared". A wrong answer fails the drill.
7. Write the report (`PASSED` or `FAILED`, file, fingerprint, start in IST, time taken, last record, blocks without a receipt, reason). The exit code is 0 only when passed.

- The drill places no hold and leaves the restored database for a person to remove.
- **Removal of old backups (M9 F9.7):** `Job.RemoveOld`, run by both `backup` commands after the new file has its name. It looks only at plain files of the job's folder whose name is exactly the job's prefix, the UTC time and `.dump.enc`. Kept: every file of the last 90 days, the newest of each calendar month (UTC) of the last year, and always the 90 newest. A name with a time after now removes nothing. Each removed name is printed; a failed removal is printed and does not fail the run. Nothing goes to the audit log, which the job does not write today. The units need no new right: the folder is in `ReadWritePaths` and belongs to the job's account. A store that writes once refuses the removal. `limit:` the age comes from the server's clock.
- **Not built:** the off-site copy.

## 3. Ledger

### 3.1 What the officer signs: the content
The same content is made for every recorded action. A DSC action is signed (§3.2); a session action is not (§3.7).
Canonical JSON (RFC 8785: sorted keys, no spaces; text, whole numbers and yes/no values only):
```json
{"action":"item.imaged","actor":"prao","case":"318/2026",
 "data":{"alg":"SHA-256","imaged":"b42e…0c19","item":"A","verified":"b42e…0c19"},
 "id":"<one-time id>","role":"analyst","time":"2026-12-09T04:18:11Z"}
```
- `id` is the **one-time ID**: 16 random bytes, made by the server. The block number is not signed, because it is not known yet (FR-LED-06).
- `data` holds **every field recorded** on the screen. Of a lock PIN it says only that one is held (`"lock_held": true`). The PIN itself is encrypted and stored apart (§9), after the registration is saved (D-33). `limit:` the block holds no fingerprint of the encrypted PIN, so the ledger cannot prove later which PIN was stored (D-43).
- **The bytes are made once and stored.** The signature and the code are always checked over the stored bytes, which are never rebuilt.

### 3.2 The block: the envelope
```json
{"alg":"SHA-256","case_seq":5,"content":{…as signed…},"n":48223,"prev":"e17d…a903",
 "saved_at":"2026-12-09T04:18:11Z",
 "signatures":[{"by":"prao","certs":["signer","issuer","root"],"crls":["<SHA-256>"],"sig":"…"}]}
```
- **`code` = SHA-256(envelope bytes).** The code is not inside the envelope. Block 1 uses 32 zero bytes as `prev` (FR-LED-02).
- `sig` is over the `content` bytes exactly as they stand in the envelope. In Go they are read as `json.RawMessage`, never decoded and re-encoded.
- `certs` is the full certificate chain. `crls` is the fingerprint of each revocation list used; the lists themselves are in `revocation_lists` and at the Auditor (FR-SIG-01).
- **What a list covers (M8 F8.9, ADR-033):** an Issuing Distribution Point may limit a list to user certificates or to authority certificates. Such a list counts for that kind only, and the newest list is taken for each kind. An officer with only the list for authorities held is refused, and so is an authority when only the list for users of the authority above it is held. Delta lists, lists of some reasons, indirect lists and lists of attribute certificates are refused.
- A **session action** has no `signatures`. In its place the block holds `"session":{"no":<sign-in record number>}` and the kind `"session"`. The number is not secret. It is never the session ID or token. A session block is a case block: it has the case's running number `case_seq` and is counted with the others. The code covers it in the same way (§3.7).
- Normally there is one signature. A hold release has two. A hold block is signed with the Auditor server's own key.

`limit:` the full chain is repeated in every block; store issuer certificates once by fingerprint if the ledger's size becomes a problem.

### 3.3 Append
**Prepare** (`POST …/prepare`)
1. Check the session, role, state and hold (§7).
2. Make the content and its one-time ID. Keep the bytes in `pending_actions` for 10 minutes. Return them to the browser. Where several officers sign, the answer also names them in their order (below). Installation is different: it keeps the bytes in memory (§11).

**Commit** (`POST …/commit` with the ID, signature and certificate; a session action sends the ID only, and the server uses the sign-in)
1. *Before any lock:* load the stored content by ID. It must belong to this user and not have expired. Check the signature over those bytes, the certificate chain and the revocation lists. A revocation list that the block names and the server does not hold refuses it. Ask the Auditor about the hold.
2. `BEGIN` at `READ COMMITTED`.
3. `SELECT pg_advisory_xact_lock(1)`, **as a statement of its own**. Only then read the head. At a stricter isolation level, or in one statement, the head read would be from before the wait.
4. **Re-check under the lock:** the one-time ID is not used; the user is active, with this role and this certificate; the case's rows equal `project` of its blocks; the action is allowed from the present state. If the rows differ, roll back and go to §5.1 step 5: **the application never repairs a row**, because that would hide a change.
5. Set `n` = head + 1 and `case_seq` = the case's last + 1. Build the envelope and its code.
6. Insert the block, write the rows that `project` now gives, delete the pending action, `COMMIT`. Any failure undoes all of it (FR-WF-09).
7. After commit, send the envelope to the Auditor and store the receipt. A block without a receipt is sent again, in order of `n`, until it has one. An Auditor that was restored from a backup is also sent the blocks it lost, although they have receipts (§7.4, ADR-034).

- **Replay protection:** the one-time ID is unique in `ledger_blocks`, and the content names the user, case and action. A signature cannot be used twice or for anything else.
**Several officers sign one action** (F5.9; which actions, and in which order: §10.3).
- Prepare keeps the content, its signers and their order. Only the first signer can prepare it.
- Each officer signs the same bytes in his or her own session, and only when it is that officer's turn. A signature is checked against the officer's registered certificate when it is given.
- At every signature the server checks the case again as it is now: hold, state, roles, signers and that every signer is an active user.
- A signature that is not the last is kept in `pending_signatures`, which is add-only. Nothing is in the ledger yet. The answer is `waiting`, with the officer who signs next.
- The last signature saves the block, with all signatures in order. The waiting action and its signatures are removed in the same transaction. If the action is no longer waiting (withdrawn, refused, used or expired), nothing is saved.
- **Time:** all signatures within 10 minutes of prepare. After that the first signer starts again. The limit of 11 minutes in §3.6 is not changed (D-49).
- The officer whose turn it is can refuse; the first signer can withdraw. Both remove the waiting action and are recorded in the audit log.
- Being asked to sign gives no access to the case, only to the content to be signed.

**A confirmed user change** (`user.confirmed`) names the user's ID, name, role, certificate fingerprint and whether the account stays open, with the number of the proposal. A confirmation saved without the user ID stays valid. An older server or Auditor refuses a confirmation with it, so both are updated together. The server refuses a value that differs from the proposal (D-46, D-49).

- **Officers signing together** wait for the lock in turn; none is refused. If the *same* case changed while the officer was signing, the officer is shown the change and signs again.

**An earlier block that cannot be read.** The case's blocks are read once for each action. If one cannot be read, the action is refused and the refusal names that block (`ledger.ErrDamagedBlock`).

**As built: the rows are compared before every action** (step 4; `workflow.compareRows`).
- **The case's rows** of `cases`, `case_files` and `items` are compared with what its blocks give, by the same code as on opening (§5.1): the blocks are written into temporary tables inside a savepoint, compared both ways, and the savepoint is rolled back. A case that has blocks and no rows fails. This is done after every other check, just before the new rows are written.
- **The users the action relies on** (the actor, the other signers and the officers named in the data): each row of `users` must equal the record that the user blocks give at that moment. A registration compares the row of the officer who registers.
- **A difference** refuses the action (`ErrCheckFailed`): no block is saved and no row is written. The web address answers `check_failed`, as for a failed opening check, the refusal is recorded (audit action `case.check`) and the Auditor is told.
- One click for several cases compares each case; one changed row refuses the whole click. A reveal of a lock PIN is compared before its block is saved, so no block says that a secret was shown when it was not.
- The temporary tables must never be committed: a prepared statement of the same connection would then keep writing to the real tables behind them.
- Time added to one action, measured on a shared 4-core machine under other load: about 10 to 40 ms for a case of 100 blocks, and about 10 to 150 ms for 400 blocks, most when many of them are corrections.
- `limit:` the blocks of the case are written again for each action, under the one lock. For very large cases the expected rows could be kept between actions.
- `limit:` not compared here: sign-ins, sessions, secrets, files of the store, and the rows of users the action does not rely on. A change of users does not compare the row that it replaces.

**Limits on what is entered** (refused when the block is made, and by every later check):
- The case number looks like `311/2026`: no leading zero, and a year from 2000 to the year of saving in India.
- A case has at most 500 items.
- A text needs at least one letter or digit, and no hidden character that changes the reading order.
- A text holds no character that nobody can see: format characters such as the zero width space and the soft hyphen, line and paragraph separators, variation selectors and other characters that Unicode leaves out of the picture. The two joiners (U+200C, U+200D) are allowed only in a text with Hindi (Devanagari) letters.
- A serial number, UIN, UID, Cloud ID and ICCID have plain (ASCII) letters, digits and signs only.

`limit:` one lock means one block is saved at a time; that is enough for about 50 users at once.

### 3.4 `project(blocks) → rows`
One pure function: no database, clock or random values. It takes one case's blocks in order (or the user blocks) and returns that case's rows in every working-copy table. It fails on an unknown action or a move the state machine forbids.

The latest registration of a case (`case.registered` or `case.resubmitted`) counts everywhere: items, seal numbers, fingerprints and requested priority. Earlier blocks stay. The working tables keep two things from earlier versions:
- An item that the new version leaves out keeps its row, with the status "removed". No list, count or remaining step of the screens has it; the history keeps it.
- `case_files` is add-only. A fingerprint that is already listed is not listed again, and rows of earlier documents stay.

| Used for | How |
|---|---|
| Saving | Rows after the new block are written in the same transaction |
| Checking | Rows in the database must equal `project(blocks)`, field by field |
| Rebuilding | Rows are written to empty tables |

An action name is never reused with a new meaning, so old blocks always project the same way.

### 3.5 Correcting a mistake
A block with the action `record.corrected` names the earlier block, the fields, their new values and the reason. Every correction is a DSC action, free text included. Only the fields below can be corrected (FR-LED-05); any other is refused. The earlier block is unchanged.

**Data** (exact keys; unknown, repeated and null are refused):
```json
{"block":48223,"reason":"Typing mistake at entry","lab_manager":"kmenon",
 "changes":[{"field":"offence","value":"Forgery"},{"field":"model","mark":"M-1","value":"X2"}]}
```
| Key | Meaning |
|---|---|
| `block` | The ledger block number `n` of the block corrected, as a whole number. Not the case's running number |
| `reason` | Text, 1 to 500 characters |
| `changes` | At least one. No field of one item (or of the case) twice |
| `field` | The name from the table below |
| `mark` | The item's mark, exactly. Given for an item field, left out for a case field |
| `value` | The new value: text; true/false for `pending_before_2024_07_01`; a list of texts for `sections` |
| `lab_manager` | The user ID of the Lab Manager who also signs. Given exactly when an identity field is changed |

| Block that can be corrected | Free text | Identity |
|---|---|---|
| The latest `case.registered` or `case.resubmitted`, case fields | `offence`, `exam_required`, `priority_reason`, `due_reason` | `pending_before_2024_07_01`, and the legal details (D-76): `fir_no`, `fir_date`, `gd_no`, `gd_date`, `order_no`, `order_date`, `sections`, `court`, `police_station` |
| The same, item fields | `colour`, `seized_place`, `damage` (condition at seizure) | `make`, `model`, `serial_no`, `imei`, `uin`, `uid`, `mac`, `cloud_id` |
| `case.accepted` | `notes` (of the checks); of an item `damage` (condition on arrival) | — |

No other block can be corrected.

**Rules**
- A value is only replaced. A field the block left out cannot be added, and none can be removed.
- The corrected data must pass the same checks as the first data: the parser of the registration or of the acceptance reads it. So a corrected number is not empty, a corrected date is not after the registration day, and at least one section stays.
- **Legal details (D-76).** A number and its date are two fields of one reference of the case form (`fir`, `gd`, `order`). A reference that the registration did not hold cannot be added. The case reference, the unit, the IO and the registration day are never corrected. No rule of the form ties the sections to 1 July 2024: which law the certificate follows is the recorded answer `pending_before_2024_07_01` (FR-CRT-02), corrected as its own field.
- **Back to the technical review (D-77, Q10).** A correction of what identifies a device (the identity item fields above) or of `exam_required`, made while the case is in final review, puts the case back in technical review. The reports and item states stay. The technical review no longer counts: no release before the Team Lead has approved again, or returned items. Every other correction, the legal details included, changes no state. It is worked out from the correction block alone, without a further signature, by the same code on the main server, on the Auditor and at rebuild. The record and the timeline mark that correction and show its old and new value. Who may review or release does not change. Before the technical review there is nothing to undo; after release no record is corrected.
- **Where old and new value show.** The timeline and the record of the case (all corrections) and the pages that draw them. For the legal details also the court package: `timeline.txt` and the certificate. A package with no such correction reads byte for byte as before.
- A value that already counts is refused. A MAC address is compared and stored in lower case.
- A correction is never itself named. To correct it, a new correction names the first block again. The latest counts.
- The signer must have signed the first block, in the same role, and still be active. **One exception** (ADR-035): an acceptance signed by an acting officer (`for` set) can also be corrected by a Lab Manager in the own role, who was never the IO of the case, once the appointment under which it was signed is no longer in force at the saving time. For the registration, the signer must also still be the IO of the case. After a change of IO, nobody can correct the registration.
- The signer, the IO and the value that counts come from the case's blocks, never from the working rows.
- While the case is submitted or rejected, the action is out of order. A case cannot be resubmitted after acceptance, so a correction is never overtaken by a new version.

**Reading a case from the ledger.** `cases.Project` gives the registration with its corrections applied. `cases.Log.Current` gives one block, the acceptance included, as it counts now. A later reader must use these, not the data of the first block alone.

| When | What may be corrected | Who signs |
|---|---|---|
| Before acceptance | Anything, by resubmitting a rejected case (`case.resubmitted`) | IO (DSC) |
| After acceptance, until release | Free text: offence, examination asked, reasons, colour, place of seizure, damage, notes | The officer who signed the earlier block (DSC) |
| After acceptance, until release | Identity: make, model, serial number, IMEI, UIN, UID, MAC, Cloud ID, "pending before 1 July 2024", and the legal details of the case (D-76) | That officer **and** the Lab Manager (DSC) |
| After release | Nothing. Only an amended report (FR-WF-16) | — |

Never correctable: users, roles, certificates, fingerprints, seal numbers after acceptance, decisions and assignments.

### 3.6 Receipts and the signed count
On each block the Auditor checks the following, from its own blocks, its own root certificates and its own revocation lists (table `revocation_lists` in its database). The rules of checks 4 and 5 are the same program code as on the main server. The one exception: the Auditor has no file store, so it does not check that a file named in a block is stored (the nightly file check does that, §5.4).
1. `n` is its last + 1, and `prev` is its own code for the block before.
2. The code is SHA-256 of the envelope.
3. `case_seq` is its own count for the case + 1.
4. The signatures are valid, and each signer held that role and certificate according to the user blocks. A revocation list that a signature names and the Auditor does not hold does not fail this check; see 6. A block marked "session" is **refused** for any action whose kind in §10.3 is DSC. For a session action there is no signature; the Auditor checks the sign-in record number is present.
5. **Permission (FR-AUD-11):** the one-time ID is in no earlier block of the whole ledger, so an old signed action cannot be sent again. Sending the same block again is not a reuse; it gets the same receipt. For a session action too, role, case and state are checked. Content `actor` equals the signer, content `case` equals `case_ref`, and the action passes every rule of §10.3, the two-person rule and "never the author". Where an action needs several signers, each must hold the required role and the set of signers must be exactly the one the action needs. `project` enforces all of these, so the same code serves here and in every check.
6. **Time.** A block fails this check in any of these cases:
   - The main server's clock, sent with the request (header `Cms-Server-Time`, RFC 3339), is missing or more than 60 seconds from the Auditor's.
   - A signed block was not saved within 60 seconds of the Auditor's receipt.
   - A session block was saved more than 60 seconds before the receipt of the block before it, or more than 60 seconds after its own receipt. So a block queued during an outage is accepted.
   - The signed `time` is more than 11 minutes before `saved_at`, or more than 60 seconds after it. The main server applies the same rule to every block, user changes included. A hold release, which may wait for its second signature, is the exception.
   - A signature names a revocation list that the Auditor does not hold, such as one newer than its own. Every other signature and check still runs.
7. The case, and the ledger as a whole, are not on hold. The exceptions are the three hold actions, and replacing the Auditor's or the Lab Manager's certificate (`user.proposed`, `user.confirmed`).

| Result | What the Auditor does |
|---|---|
| All pass | Stores the block and returns a receipt: its signature over `n`, code, case, `case_seq` and time |
| 1–5 fail | Answers 409 with the number of the failed check and does not store it. Alerts at once. The refusal places no hold by itself; the next comparison does, on the whole ledger, when the record stands in the main database (D-62). After the incident, the honest blocks queued behind it are saved again from their signed content, with new numbers (§7). A certificate that expired or was withdrawn between `saved_at` and receipt does not fail check 4; it is treated as 6. Nor does a block fail check 4 when the Auditor holds no revocation list that was current at `saved_at`, or does not hold a list that the block names: every other part is checked, and it is treated as 6 |
| 6 fails | Stores it, gives a receipt marked "late", and alerts |
| 7 fails | Stores it, answers 423, gives no receipt until the hold is released, and alerts |

- A certificate that the newest list shows as withdrawn at or before `saved_at` is refused, even if that list was issued later.
- **A block that is already saved**, on the main server (opening a case, rebuild, court package, and reading the user records and appointments): the list that the block itself names, by its SHA-256, is the one that withdraws. A block names no list of the authorities above its issuer, so a cancellation of an authority is not judged again either. A list loaded later, whatever date it carries, stops none of these, because nothing can be restored (D-62). The Auditor finds it and alerts (§5.2). A new block is judged by the newest list held, when the main server saves it and when the Auditor receives it, so naming an old list does not pass. `cms-verify` is as before.
- A block that fails check 6 has passed checks 1 to 5. A time failure never skips the signature check.
- Built so far: checks 1 to 7 and the answers. A block stored as late stores one alert of kind `late` in the same transaction; it names the block and its case. A block sent again raises none. The next comparison also finds a refused block on the main server.
- A block that is ahead of the Auditor's copy fails check 1, and the 409 answer also holds `next`, the number the Auditor waits for. The header `Cms-Receipt` of `POST /blocks` holds the receipt the main server already has for the block (§7.4).
- **What is kept between blocks.** The Auditor keeps in memory the blocks of no case with the users they give, and the case of the block last stored. Each use first finds the block that this ends at still stored with the same code. A code covers the one before it, so this also holds after a restore of the database. The case is taken out for use and put back only after the next block is stored: a refusal or a transaction that did not commit leaves nothing.
- **Texts of a user (M6 A1).** A new block that proposes a user is refused, on both servers, when the user ID or name holds a control, zero or hidden character or is longer than 500 characters: the same rule as for the texts of a case. Records already stored are not judged again. The signing program refuses a confirmation that does not show the name, role and certificate.
- **A stored record that cannot be worked out or written** ends no comparison or check. It is alerted as `unworkable`, holds the whole ledger once, and afterwards blocks no release, like a record of a withdrawn certificate. A record that waits on the main server counts as added.
- `limit:` a block of another case than the one before reads its case again, so cases worked on in turn are each read again. A user change reads and replays all blocks of no case. Measured on a shared 4-core machine, 900 comments on one case one after the other took 3.8 s (before: 3 minutes 7 s).

The **signed count** is the Auditor's signature over the case, its number of blocks, the last code, the time, the incidents and the user records in force for the signatures (`users`). It is given on request, and goes into the court package (FR-CRT-05, P2). A block that waits more than 5 minutes for its receipt raises an alert (FR-AUD-06). The Auditor does not believe a record number more than 10,000 above its newest block, and alerts that once. The main server logs it and queues an audit entry; when the entry arrives, the Auditor stores an alert of kind `receipt_overdue`, one for one outage. A block kept during a hold has its own alert and gets none of this kind.

**As built (F6.8, F6.9).**
- `GET /cases/{ref}?nonce=…` on the Auditor, with the main server's certificate. The case number is escaped in the path. The nonce is 1 to 64 characters; the main server sends a new random one each time.
- The answer is JSON with the case, the count, the code of the newest block, the algorithm, the Auditor's time, the nonce, `held`, `holds` and the signature. The signature is ECDSA P-256 over SHA-256 of the canonical JSON of `alg`, `case`, `code`, `count`, `held`, `holds`, `nonce`, `time`; `holds` is left out when empty. A case the Auditor does not know has count 0. `holds` lists what is on hold and touches the case; an empty name is the whole ledger (§7.2).
- `GET /holds?nonce=` gives the same form for no case: every hold in force. Its count is then the number of the newest block that the Auditor holds, and its code is that block's. The erasure compares them with the main server's ledger (§10.4).
- The main server takes an answer only if the Auditor's key signed it for this case and this nonce, so an old answer cannot be given again.
- **No answer** means: the connection failed, it took more than 5 seconds, or the status was 5xx, as while the Auditor starts again. Any other status, and any 200 that is not such a signed answer, fails the check.
- `POST /checks` with `{"case": ref}` stores an alert of kind `case_check` before it answers. The same case raises no second one until a full check has matched.
- A receipt counts only after its signature, number, code, case and `case_seq` are checked with the Auditor's key. A row in `receipts` alone proves nothing.
- **Sending again.** The feed sends each block without a row in `receipts`. Because the Auditor takes blocks only in order, a row that is not its receipt is found when it refuses a later block, or when it is on the newest block: the feed then goes down to the newest genuine receipt and sends the blocks above it.
- **The 5 minutes.** While it runs, `cms-server` looks every 15 seconds for blocks saved more than 5 minutes ago with no genuine receipt. Each gets one audit event, `receipt.overdue`, with result `alert`, and a line in the server's log. The row in `receipt_alerts` stops a second one.

`limit:` the alert for a waiting block reaches the Auditor server, and so its pages, only when the audit log is sent there.

`limit:` receipts already checked are not checked again by this watch until the server restarts; opening the case checks them each time.

`limit:` if the Auditor cannot be told of a failed case, the report is not sent again. The refusal is in the audit queue and the server's log, and the Auditor's own comparison looks at the same data.

### 3.6a Change of the Auditor server's key (F6.21, ADR-049)
- **The block** is `auditor.key_changed`, of no case. `data` holds `old_key` and `new_key` (base64 of the public key in PKIX form), `reason` (`planned`, `lost`, `stolen`), `from` (0 in a planned change: the block's own number), `waiting` (records below `from` without a receipt) and, in a planned change, `old_sig`: the old key's signature over the canonical JSON of `kind` = `auditor key change`, `old_key`, `new_key`, `reason`. An Auditor signs first, then the Lab Manager.
- **Which key counts** (`ledger.Keys`): for a receipt, the key at its record number. For a checkpoint, a signed answer, `hold.placed` and `hold.ended`, that key, or an earlier one not yet replaced at the time the text states. An answer given now is checked with the newest key; the main server also takes the key before it until it holds the Auditor's receipt of the change.
- **Order of a change:** `cms-auditor new-key`; the new key in `signing_key`; restart; the Auditor proposes and signs (`/api/keys`); the Lab Manager signs on the main server (the keys and the waiting change are in `GET /api/alerts`; the signature is sent like a release, with alert number 0); the main server fetches the block (`GET /key-change/block`) and saves it; the Auditor receives it, gives its receipt with the new key and runs a full check, which signs a checkpoint with the new key. A court package is refused until that checkpoint is there.
- **While the old key is gone** the Auditor server stores what arrives and answers 423 (no receipt). No checkpoint, count, statement, `hold.placed` or `hold.ended` is made.
- **Refused:** a change that does not replace the newest key; a new key that the Auditor's configuration does not name, or that was used before; a proposal made before the records or keys changed, also when it arrives as a block; a planned change while any record waits for its receipt. A change that is refused this way is not offered to the main server (`/key-change/block`, `/system-blocks`). The main server saves a planned change only under the ledger lock with a receipt for every record.
- **Court package:** `keys/<n>.json`, `keys/<n>.receipt`, `keys/<n>.sig` for each change. `auditor.pem` is the newest key.
- **Signing programs** ask `GET /keys` on the officers' address when an answer does not verify. It answers 204 when the key was never changed.
- A change block passes every hold, as a release does.

### 3.7 Signing sitting and session actions
- **DSC actions** are the custody and decision actions listed in FR-WF-09 and marked "DSC" in the "Kind" column of §10.3. That column is the authoritative list. **Session actions** are only the report download at step 10 and comments that change no record. They never change a record, custody or decision (ADR-014).
- **Signing sitting (FR-SIG-05):** the officer types the token PIN once, at sign-in, into the signing program on the officer's own computer, never into the web page. After the signing program has shown the content, one click on "Sign" gives one signature. After 30 minutes idle the token locks, but the officer stays signed in; the next signature asks for the PIN again, in the signing program. Sign-out or removing the token ends both the sign-in and the sitting (ADR-014 #6). Idle means no use of the application or the signing program; each click, key or signature restarts the 30 minutes, so an officer who keeps working is never asked again. (As built, the signing program sees only its own window and requests to sign or pick a file, so it can lock earlier; D-31.) Work in another program, such as a forensic tool, does not count. Time that the computer sleeps counts. A clock set back by more than a minute locks the token too. Reading a picked file is not use: the token may lock during a long reading, and the PIN is then asked at signing. Signing unseen actions in a batch is refused. One click may sign the assignments of several cases shown on one screen, but the signing program makes one signed block for each case.
- **Token removal and the web sign-in:** while somebody is signed in, the page asks the signing program every 5 seconds whether the token was taken out (`GET /v1/token`, not counted as use). If it was, the page signs out on the server. The question needs no bearer, so it also works after the page was loaded again. Another token put in between two looks counts as taken out. `limit:` with the program closed or no page open, the server session ends only by its own limits (§12).
- **A page that stops waiting** (cancel, leaving the screen, closing or reloading) tells the program (`POST /v1/cancel/{id}`, a browser beacon). The program forgets the request; a sign-in pairing that was never collected ends and the token is locked. So no window stays behind that would unlock the token for nobody.
- **A token that cannot be read** (a driver error, or a second token plugged in) is not a removal. The program locks the token at once and signs nothing. After 30 such looks in a row, about 30 seconds, it ends the sitting and says that the token could not be read.
- **Signing out** always reaches the program. The page sends its bearer (`POST /v1/end`). A page that lost the bearer, after a reload or in a second tab, sends `POST /v1/signout`, which needs no bearer and only ends the sitting and locks the token. A sign-in cancelled while the server checks it locks the token at once and ends the session if one was made.
- **A large file (D-66):** a request does not expire while its file is read, and its 10 minutes start again afterwards. The page waits as long as the program says it is reading, and shows the bytes read; "Cancel" stops the reading. At "Sign", files whose first reading took up to 2 minutes in all are read again. A file that took longer is kept open from the pick. It is signed only if the same open file still has the same size and time of change and its path still leads to it; the window says when it was read. Two minutes, because the click on "Sign" is answered only after the reading and a browser gives up after about 5 minutes. `limit:` a change that also sets the time of the file back is found only at the next comparison of the fingerprint.
- **Long work and the web sign-in:** the page asks the server once before a pick, so the officer's click restarts the 2 idle hours. Nothing is sent during the reading. `limit:` a reading of more than 2 hours ends the web sign-in; the officer signs in again.
- **A receipt warning** can be put aside only in the sitting of the certificate that signed. Others see only that a record of another officer waits. A list that could not be saved is saved again later.
- **A token put in while the program runs:** when an officer is about to use a token and none is seen, the program starts the PKCS#11 driver again (`C_Finalize`, `C_Initialize`), because some drivers list tokens only at start.
- **Session action:** it is made, saved and sent to the Auditor in the same way as any other (§3.3, without the signature checks). The Auditor receipts it. The block holds the sign-in record number in place of a signature.
- **Several signers:** an action stays with one officer for the sitting (D-31), except `case.io_changed`, `item.reassigned` and a `record.corrected` that names a Lab Manager. These the signing program also signs for the further officers, and says that more than one officer signs.
- **Which sign-in:** the number is `sign_ins.no` of the server's own session, never one sent by the browser. Under the ledger lock the server refuses the block unless that sign-in is the actor's and is live at the saving time: the session still exists, began at or before that time, and is inside its age and idle limits (§12). Rebuilding the tables and the Auditor have no table of sessions, so they only check that the number is there.
- `limit:` a token left plugged in leaves a 30-minute window in which someone else could click "Sign". The idle lock, the computer's screen lock and the rule that officers take their token reduce this.
- `limit:` a session action rests on the main server's record and the Auditor's receipt, not on the officer's signature. A person with full control of the main server could add a false comment or download record. That is why session actions never change a record, custody or decision, and the Auditor refuses one that tries to (§3.6).

### 3.8 Acting officers (FR-AUTH-06, ADR-035)
- **Blocks.** `acting.proposed` holds `user_id`, `for`, `role`, `from`, `until` (UTC, whole seconds), or `ends` with the one-time ID of the appointment to end. `user.confirmed` confirms it. Both are blocks of no case. No table holds appointments.
- **First day.** `from` is later than the signing of the proposal, or is the start of that day in India (an absence that starts today). No other past time is accepted.
- **In force** at a time when it was confirmed by an earlier block, not ended by an earlier block, `from` <= time < `until`, the time is not before the saving time of the confirming block, and both persons are active with the needed roles. A block of an acting officer must also not be signed before that saving time.
- **A block of an acting officer** has `for` in its content and the role acted in as `role`. It is accepted only if the appointment is in force at the saving time, the actor could not take the action in the own role, and the actor is not on both sides of it. Server, rebuild, Auditor and court package use the same check. A court package holds the appointment, its early end if it had one, and the registration of the officer acted for.
- **Requests.** Routes that an acting officer may use are marked. The server looks up the appointment at each request and checks the signatures of its two blocks. The session keeps its own role.
- **Pages.** `GET /api/me` adds `acting`. `GET /api/dashboard?as=<role>` gives the dashboard of the role acted in. `GET /api/acting` lists appointments for the Super Admin, Lab Manager and Auditor, and apart from them (`waiting`) the proposals that can still be confirmed.
- `limit:` once an appointment was ever proposed, every user block is read for each such request. A table of appointments built from the blocks would remove that.

## 4. Merkle trees (RFC 6962)
- Leaf hash = SHA-256(0x00 ‖ block code). Node hash = SHA-256(0x01 ‖ left ‖ right).
- The tree for n leaves splits at the largest power of two below n (RFC 6962 §2.1), so any size works without padding.
- **Recalculated, not stored.** Each check reads the codes and builds the tree in memory.
- **Pinpointing:** compare the two trees from the root down and go into each child that differs. The walk ends at the changed blocks.
- **Proofs:** inclusion (this block is in the tree) and consistency (the old tree is the start of the new one).
- **Case tree:** the same tree over one case's block codes, in case order, for the court package (`courtpkg.CaseTree`, FR-MRK-03).

## 5. Checks on records and files

### 5.1 On opening a case (`cms-server`)
1. Ask the Auditor for the case's hold and signed count. If the Auditor cannot be reached, the page says so and goes on.
2. *Then*, in one `REPEATABLE READ` transaction, read the case's blocks and rows. The blocks must be 1 to k with no gap. If the count is above k, a block has been removed. (Asking first means that a block saved in between is not taken for a removal.)
3. For each block: SHA-256 of the envelope equals the code; the Auditor's receipt is valid for that `n`, code and `case_seq`; the DSC signature is valid (§8). A block still waiting for a receipt is shown as "Awaiting the Auditor".
4. The case's rows equal `project(blocks)`, field by field.
5. **On failure:** refuse to open the case, alert the Auditor, which runs the full check (§5.3), and record the refusal.

**As built (F5.7 and F6.8, `workflow.Guard.Open`).**
- Steps 1 to 4 in this order, then on failure: the Auditor is told (`POST /checks`), the refusal is recorded (audit action `case.check`) and the answer is 409 `check_failed`. No row is repaired.
- The Auditor's count may not be above k, and the code of its newest block must be the code of that block here.
- The rows are compared by writing what the blocks give into temporary tables with the function that the Auditor uses, and comparing the case's rows of `cases`, `case_files` and `items` both ways. The transaction is rolled back.
- Before the tables are made, the server runs `SET LOCAL search_path TO pg_temp, public` (`workflow.PrivatePathSQL`), so that a plain name means the temporary table whatever path the sign-in asked for. It holds for that transaction only, or until the savepoint is rolled back. The statements after it find the same tables and functions as before; statements that the connection had prepared are resolved again.
- Each block is judged by the rules of the action as at its receipt, signatures included; the signature of a hold block and the blocks of users are taken as judged when they were saved.
- If the Auditor gives no answer, the other checks are still made, the page says the Auditor's copy was not compared, and a block removed from the end of the case is not seen.
- The report starts the full check of step 5 when it stores a new alert (F6.7).

Time measured on a shared 4-core machine, with test blocks most of which are comments: 0.1 s for a case of 100 blocks, 0.3 to 0.5 s for 400.

`limit:` dashboards and lists read the working copy without this check; only opening a case runs it. Whether a case is on hold is read from the hold blocks of all cases, with one indexed query.

### 5.2 Before a release or download
1. Run §5.1. The Auditor **must** be reachable, the case not on hold, every block receipted, and the count equal to k.
2. Recalculate the SHA-256 of each file being released or downloaded. Each must equal the fingerprint in its block. A file named as not restorable in a signed release is skipped and marked so.
3. On a release, save the release block. The IO can download only after that block also has its receipt.
4. **The IO's own check (step 10, FR-AUD-12):** the IO downloads the report only through the signing program, never by a plain browser download. The program connects **directly to the Auditor server** over TLS (a read-only endpoint for signing programs, and an alert endpoint). It fetches the `report.released` block and the item `report.signed` blocks it names, checks the analysts' DSC signatures and the Auditor's receipts with the Auditor key installed with it, fingerprints each downloaded item report and compares it with the fingerprint **named in the release block**, so an older superseded version cannot pass. A difference is shown to the IO and sent straight to the Auditor as an alert. The download is a session action that records the fingerprints computed; there is no signed `report.received`. This catches a report changed by someone who controls the main server.
5. On failure, refuse and alert.

**As built (F6.8, F6.9, `workflow.Guard.Apply` and `CheckDownload`).**
- `report.released` and `report.downloaded` are saved only after step 1. A refusal says which part failed: `check_failed`, `no_auditor`, `held`, `awaiting_auditor` or `case_changed`. Only a failed check raises an alert.
- **Every file that a block of the case names** is read again from storage, in pieces: documents, photographs, uploaded evidence files, every report and tool log, superseded ones too, and seal impressions. A changed or missing file fails the check.
- The files are read before the ledger lock is taken. Under the lock the case must still have exactly the blocks that were checked.
- Before a release or a download is saved, the working rows are compared once, under the lock (§3.3), not also before the files are read. A download that saves nothing (`CheckDownload`) compares them in the check of step 1.
- The reading stops if the page that asked is closed. A release that has passed is saved even then. These two requests may take up to one hour.
- The receipt of an uploaded evidence file (`items.received`) reads that file again first. It needs no Auditor. Recording a mismatch stays possible.
- A rebuild of the tables and the Auditor's checks read no file.
- Measured on a shared 4-core machine: a 2 GB file took 2.6 s to read.

`limit:` not built: sending the report to the IO and the IO's own check (step 4), and skipping a file named as not restorable.

`limit:` a file changed after it was read and before the block is saved is not seen here; the IO's own check and the nightly file check (§5.4) are the controls.

`limit:` a file is read in full once to check it and again to send it.

### 5.3 Full check (`cms-auditor`): hourly, on demand, and at once after any live alert
1. Note the Auditor's own last block number, N. *Then* open one `REPEATABLE READ, READ ONLY` transaction on the main database, so that everything is read as at one moment. It must hold at least N blocks; any above N are **waiting**.
2. **Chain:** for each block in order, the code is SHA-256 of the envelope, `prev` is the code before, and the search columns equal the envelope.
3. **Copy:** every code equals the Auditor's own; both Merkle roots are equal; the first `size` codes still give the root of the last signed checkpoint. Both trees are taken at size N.
4. **Signatures:** check every signature added since the last check that matched. When a list of cancelled DSCs has been stored since that check, by any way, check **every** signature again. Each signature is judged as at its saving, and a certificate that the newest list withdraws at or before the saving is named, even if that list was issued later (§3.6). A signature that fails **only** because of a list that reached the Auditor after the block was received is named in an alert as *withdrawn by a later list*, each block once, and places no hold: nothing was changed, and no release could put it right. A signature that was bad when the block was received still holds. The arrival of the list counts, not the date on it, because a block that a list already there makes bad is not receipted as good.
5. **Tables:** for every case, and for the users, the rows equal `project` of **the Auditor's own blocks**, followed by any waiting blocks, once these pass §3.6 checks 1–5. The expected rows are frozen at N, so a block that arrives meanwhile is not a false alarm.
- **Erased files (FR-RET-02).** Full check only; the quick comparison reads no block for this. A row of `erased_files` must be explained by the Auditor's own blocks: at the time of an erasure order that counts, every case that then named the file had one, and the file was no court order. Another row is a difference. It holds the cases that name the file and have no order, or the whole ledger when no case names it.
6. **If anything differs:** pinpoint the block (§4) and the record and field, place the hold (§7), alert.
- **What cannot be read on the main server (M6 A4).** The columns of `ledger_blocks` and `receipts` must be those of the schema; a column added, removed or of another type is a difference of the table, and its rows are not read. A receipt with an empty number, algorithm, time or lateness, or a time that is none, and a working row with a value that cannot be read, are differences. Each holds the whole ledger.
7. **Every hour,** sign and store a checkpoint (size, root, time, and the audit log: number of entries and newest code) over the Auditor's **own** copy, whether or not the main server matches. The result of the comparison is stored separately in `checks`.

**Quick comparison, every 30 seconds (FR-AUD-10):** steps 1 and 5, and the codes of step 3 **recalculated** as `sha256(envelope)` with the search columns, without the chain and signature work. It reuses the same code. The expected rows are kept in memory and updated as each block arrives. A difference, or no finished comparison for 60 seconds, starts the full check at once and alerts. Because the Auditor reads the data itself, this finds a change whichever account made it, including `cms_app`. Table names are written with their schema, so a changed search path cannot redirect them.

**As built (F6.3 to F6.5).**
- The expected rows are kept in the Auditor's database (§2.5), not in memory, so a restart does not build them again. They are written by the same code as a rebuild of the main server's tables, without judging the stored blocks again. Only **waiting** blocks are judged, by §3.6 checks 1 to 5. The first one that fails, and every block after it, is named as added.
- The main database is read in one `REPEATABLE READ, READ ONLY` transaction, with a fixed search path and fixed settings for how values are written, and with `row_security` off.
- A table that is missing, is not an ordinary table (a view, for example), has row-level security or cannot be read is a difference of its own, not a failed run.
- A column that is added, removed, renamed or of another type is a difference.
- The quick comparison takes the codes worked out by the main database. The full check brings every envelope over and works them out itself.
- One incident raises one alert. The same list of differences raises no second one until a check that could have seen it has matched. A changed list raises a new one.
- A comparison that raises a new alert starts the full check. So does an alert for a missing comparison.
- The 60 seconds are counted from the last finished comparison, or from the start of `cms-auditor`. A comparison is given up after 5 minutes and a full check after 30 minutes, so that the next can start.
- **No finished full check for 3 hours** is an alert of kind `no_full_check`: two hourly runs in a row have not finished. A ledger or an audit log made so large that every run is given up would otherwise end the full check without a word. The 3 hours are counted from the last full check, or from the start of `cms-auditor` when that is later, so that a start or a long first check raises nothing. `limit:` a server restarted more often than every 3 hours is not caught.
- The full check verifies the Auditor's own copy first. If it fails, the main database is not compared and no checkpoint is signed; the differences name the table `auditor_copy`. If only a signature does not hold, the copy is as it was received, so the checkpoint is signed.
- A checkpoint is the signature (ECDSA P-256, SHA-256) over the canonical JSON of `alg`, `root`, `size` and `time`, and, when the audit log holds entries, `audit_entries` and `audit_code` (hex). Checkpoints signed before these two existed have neither and still verify.
- The signature check of a stored block does not look again at the revocation lists the block itself names; see §8.
- A full check that matches stores, in `signature_checks`, the number of blocks and the number of revocation lists stored when it began. The lists are add-only, so another number means a new list. A list that is loaded again is not new. The first check after an upgrade checks every signature.
- `limit:` while a signature does not hold, no check matches, so every signature is checked again every hour.
- **An overtaken full check does not count.** It reads the main server first and is written to `checks` at its end. If a comparison has meanwhile found a difference that the full check did not, the full check raises its own alerts and holds but writes no row, and another is asked for. So it cannot count as a check made since a restore (§7), and it ends no alert.
- A block is named by its number and case, with the two codes, never the envelope. A row is named by table, case and key (item mark, file fingerprint or user ID), with the column, the right value and the value found.
- Measured with 100,000 test blocks on a shared 4-core machine: the full check took 1 minute 14 seconds (NFR-PERF-02: under 5 minutes).

**Check on demand and after an alert (F6.7).**
- A stored command alert, log alert or failed case starts a full check at once, as a mismatch or a missing comparison does.
- `POST /checks/full` asks for one. It answers 202 before the check runs.
- While a check runs, any number of further alerts and requests give one more check after it, because the running one may have read before the change.

In a maintenance window the comparison with the main server pauses (§7.5). The check of the Auditor's own copy and of the audit log goes on. The 3 hours of `no_full_check` and the 60 seconds of `no comparison` count from the end of the window. An alert is stored on the Auditor server, written to the program's log, and shown on the pages of §11.

`limit:` a row changed and changed back between two comparisons is not seen. The command log (§6, F6.6) is the control for that. The same applies to a setting that shows the application, but not the Auditor, another table (for example a search path set for `cms_app`).

`limit:` not compared: `receipts`, `files`, sign-ins, sessions, secrets and the audit queue of the main database (D-39).

`limit:` waiting blocks are judged again at every comparison. After a long break in the block feed this takes longer, until the Auditor has received them.

`limit:` a checkpoint signed with an older signing key does not verify. Changing the key needs a step that is not built.

`limit:` a comparison stores one row in `checks` every 30 seconds, about 2,900 a day.

`limit:` every case row is read each time. Measured on a laptop with 100,000 test blocks and 30,000 item rows: recalculating every block code took 0.3 s and one digest per case 0.05 s, about 1–2% of one core every 30 seconds. Upgrade path, inside `cms-auditor` only: each round reads only rows whose PostgreSQL row version (`xmin`) changed since the last round (any SQL change gives a new `xmin`; freezing keeps it), and the full read moves to the hourly check, which still finds a change made by editing the database files directly.

### 5.4 Stored files, every night (`cms-auditor`)
The Auditor reads the evidence storage, mounted read-only (`storage` in its configuration). The list of files comes from **its own** blocks: every file that a block names, except device images. Any other file in the folder named by a fingerprint is read too.
- **Each night** (from midnight IST) it reads the files never read, then those not read for 28 days, then those read longest ago until 1 in 28 of all files is reached. So each file is read at least once in 30 days. After a day and a half without a run, one starts at once.
- **Results** are `ok`, `changed`, `missing` or `unreadable`, stored in `file_checks`. A result that is not `ok` and differs from the one before raises one alert of kind `file`, naming each case. A folder that cannot be read raises one alert.
- **The store itself.** A disk that is not mounted leaves an empty folder. So a folder that holds **none** of the files that the records name is taken as the store only when it holds the mark of the store, the file `.cms-evidence-store`. Without the mark the store counts as not readable: one alert, no file results, no hold. `cms-server` writes the mark when it starts while no file was ever stored; the nightly copy puts it in the second store. With one named file present, each missing file is its own fault. `limit:` a store made before the mark existed gets none; if all its files are lost, or its only file, the alert names the store and no case is held. A file with a fault is read again every night, so that a file put back is confirmed the next night and a second loss raises a new alert.
- **Held cases:** every file of a case on hold is read on every run, so that a repaired file is found good the next night and the hold can be released (§7.4). A run is once a night; there is no button for it.
- **Care for daily work:** files are read in pieces of 1 MiB at no more than 50 MiB a second, with no lock or transaction held.
- **Device images** that stay on the laboratory's own storage are not in this check; they are checked when used (step 6 and before a release).

`limit:` 50 MiB a second reads about 1 TiB in six hours. A larger store needs a higher rate in the program.

An alert of kind `file` for the first store holds every case that names the file (§7.1). `limit:` a file named as not restorable is not skipped, so its case cannot be released. `limit:` a repaired file waits for the next night's run before the release can be signed.

**The second store (NFR-AVL-02).** When `second_storage` is set, the Auditor reads that folder too, mounted read-only, in the same run. The list of files is again from its own blocks.
- **Missing:** looked for every night. A file is expected there once 36 hours have passed since the Auditor received the block that first names it.
- **Changed or unreadable:** every copy is read at least once in 30 days. A copy with a fault is read again every night.
- Results of the two stores are kept apart (`file_checks.second`), so a fault in one does not silence the same fault in the other. An alert names the table `second_files`.
- A second store that cannot be listed is one alert. The first store is still read.
- Both stores share one reading pace.
- If `second_storage` is empty, the log warns at start.

**Order and time of a run (M6 A3).**
- The files that the records name are read first, in both stores. With them the run is finished. Files that no record names come last: at most 100 a run, for at most an hour.
- A run ends after 12 hours as "not finished" (`file_runs`, add-only). The next one reads the files never read or read longest ago first; the file at which the last was cut off comes last.
- A read that never returns is left behind, so that the program goes on. `limit:` the next run can stop at that file again.
- No finished run for 48 hours raises an alert of kind `files_overdue`. The Auditor's pages show the last finished run.

### 5.5 Nightly copy to the second store (`cms-server filecopy`)
A systemd timer on Server 1 runs it. It signs in as `cms_backup` and only reads the database.
- For each file in the table `files`: if the second store has a file of that name and size, it is left alone. Otherwise it is copied under a temporary name, written to disk, read back from the second store and compared, and then given its name. The source is compared with its fingerprint while it is copied.
- **Nothing is replaced or removed,** in either store. A folder that is not there is not made. The second store may not be the storage, inside it or around it.
- One bad file does not stop the others. Each file at fault is named by its full fingerprint, and the exit code is 1.
- No transaction is open while a file is copied. Reading is at no more than 50 MiB a second.
- **A lost file is put back by hand:** `cms-server filerestore -config <file> -sha256 <fingerprint>`. It checks the copy against the fingerprint and never replaces a file. The nightly copy repairs nothing by itself, so that a loss is noticed.

`limit:` each new file is read twice, so the copy takes in about 25 MiB a second.
`limit:` the read-back may be answered from the memory of Server 1. The Auditor's reading of the second store is the later check.
`limit:` a copy of the right name and size is not read again by this job.
`limit:` a killed run leaves a file whose name begins with `.copy-` in the second store.

## 6. Live alert (PostgreSQL's built-in logging)
```
logging_collector = on            log_destination = 'csvlog'
log_connections   = on            log_disconnections = on
log_statement     = 'all'         log_file_mode = 0640
log_parameter_max_length = 0      # values typed by officers stay out of the log
log_timezone      = 'UTC'         lc_messages = 'C'
log_filename      = 'postgresql-%Y-%m-%d_%H%M%S.log'   log_truncate_on_rotation = off
```
- `log_parameter_max_length` matters. Without it the log would hold case content, which administrators must not see. So `cms_app` always passes values as parameters, never inside the command text.
- The Auditor reads statements by the English words `statement:` and `execute`, and the time as UTC. The file names must sort by time, and an old file is never written again.
- The log directory is outside the data directory. It belongs to `postgres`, with the group of the forwarder's account, so that only PostgreSQL writes and only the forwarder reads.

**Forwarder (`cms-server dblog`).** A service of its own, with its own account and configuration. It holds no database password.
- It reads `*.csv` every second and sends each complete record to `POST /dblog` over pinned mutual TLS, on an address of its own (`dblog_listen`) with a certificate of its own (`dblog_fingerprint`). The main server's certificate is not accepted there. A line that arrives again with other content than the one kept raises an alert.
- It sends the records without the columns `detail`, `hint`, `internal_query` and `context`, which can hold a row's values. Of the message and the query it reads at most 1 MiB each; a record cut in this way is marked, and is never expected.
- It remembers its place in each file, and a SHA-256 of the bytes just before it. The place moves only when the Auditor has stored what was sent. So nothing is lost if the Auditor is away, and a record sent twice is stored once.
- It reports a file that was cut short or replaced, a file removed before it was finished, and bytes that are no log record. A record that was cut off does not hide the records after it.
- A file read to its end, when a newer file exists, may be cleared away.

**What the Auditor keeps** (`db_log`): time, account, address, session, line number, program, result and the command. All literals, quoted text and comments are taken out of the command, and what follows `PASSWORD`. No error message is kept. Records with no account (PostgreSQL's own processes, and lines before sign-in) are not kept.

**Rules.** A record with an account is expected only as below. Anything else raises an alert.

| Account | Expected from | Commands expected |
|---|---|---|
| `cms_app` | Server 1 itself | Reading and writing rows, transactions, `SET`. The three temporary tables of the check on opening a case (§5.1), in exactly the form the program writes them |
| `cms_backup` | Server 1 itself | What `pg_dump` and the file copy (§5.5) do: reading the catalogs, `LOCK`, `COPY`, `PREPARE`, cursors, `SET`, `RESET`. A statement that names a table of the system only in the forms below |
| `cms_auditor_ro` | The Auditor server | Reading, transactions, `SET` |

- **Reading by hand with the backup account.** The program's name proves nothing. So a statement of `cms_backup` that names a table of the system is expected only as `LOCK TABLE public.… IN ACCESS SHARE MODE`, `COPY public.<table> (…) TO stdout`, or the file copy's one `SELECT`. Anything else is alerted, as are the functions that read what a text names (`query_to_xml`, `table_to_xml` and the like, `ts_stat`, `ts_rewrite`). The names are those of the release's migrations.
  - `limit:` not seen: a `COPY <table> TO stdout` typed by hand, which is what `pg_dump` sends, and `pg_dump` itself started by hand on Server 1.
- For the three service accounts an alert is also raised for: the program `psql`; a command refused for lack of right; a refused sign-in; `SET ROLE` or `SET SESSION AUTHORIZATION`.
- **Notice, not alert:** a Super Admin's database sign-in from the expected computer, and commands that only read, or upkeep (`VACUUM`, `ANALYZE`), and that are not refused. The accounts and computers are written in the configuration of `cms-auditor`.
- **A change needs a ledger record (D-50).** `cases`, `case_files`, `items`, `users` and `item_secrets` are changed only by a ledger action. A write to one of them by `cms_app` is expected only in a database transaction that also inserts a block. This does not depend on the name of the program.
  - Only the one statement that the server writes counts as the insert of a block (`ledger.InsertBlockSQL`). A block inserted in another transaction, by another session, or rolled back to a savepoint does not count.
  - The Auditor follows each session's transactions by the virtual transaction number of the records. A single statement is committed when it has run.
  - No alert for a change that was not committed: `ROLLBACK`, a failed command, or a session that ended with the transaction open.
  - A transaction with such a change and no block, still open after 50 seconds, is alerted by the Auditor's clock. So a held transaction or a stopped sender hides nothing.
  - The three temporary tables of §5.1 cover writes under their own names, in their own transaction, only after the exact statement of §5.1 that puts `pg_temp` first ran in that transaction, before they were made. A search path given at sign-in is not in the log, so nothing else counts.
  - The cover ends when anything may have changed the path: `SET search_path` or `SET SCHEMA`, `RESET`, `set_config`, an update of `pg_settings`, a function that runs a text as SQL (`query_to_xml`, `ts_stat`, `ts_rewrite`), or a rollback to a savepoint.
  - Where the text is not certain, it is alerted: several statements in one record that both change data and begin or end a transaction, a name written with codes, or a text that could be read in two ways.
- **One alert per database session** (kind `command`). Later lines of the session belong to it.
- **The log stops** (kind `log`): no record has arrived for one minute; or the probe did not come back. **Probe:** with each 30-second comparison the Auditor runs one statement with a new random value on the main database. If the value has not come back through the log after 45 seconds, it alerts. One silence and one run of missing probes have one alert each.
- A live alert starts a full check at once (§5.3).

`limit:` a person with full control of Server 1 can forward a false log; §5.3 does not depend on it. One who also answers the Auditor's queries falsely hides a change for longer, but cannot change the Auditor's copy or forge a receipt (ADR-011).
`limit:` the program name comes from the client, which can change it. A person on Server 1 who has the password of `cms_app` and names the program differently can **read** rows by hand without an alert. A change of case or user data is alerted by the rule above.
`limit:` the rule covers only the five tables named. `user_secrets` (passwords and codes of accounts) is written by sign-in and account set-up without a ledger record, and so are sessions, drafts, waiting actions, uploaded files, receipts and lists of cancelled DSCs. A change of these by hand raises no alert from this rule.
`limit:` a person who has the password of `cms_app` can also insert a false block in the same transaction as a change. The rule is then quiet; the Auditor refuses that block when it is sent to it.
`limit:` a command is judged by its first words. What a function does inside a `SELECT` is not seen here. A function that runs with its owner's rights can do what the database rights of the caller refuse, and can put a trigger back before the next comparison. The control is the check of the catalog (ADR-056): a function that no migration made is reported at the next comparison and at the start of `cms-server`, and in a maintenance window the command that makes it is marked (§7.5). A function that is made, used and removed between two comparisons is not found by that check; the command that made it is then what remains, alerted outside a window and marked inside one.
`limit:` a log file removed or emptied before the forwarder has seen it at all leaves no report. The probe and the comparison remain.

### 6.1 Access gateway and its recordings (FR-GW-01, ADR-038)
- **Files:** `deploy/gateway/`. The gateway's `sshd` runs one forced command; it starts `cms-gateway-connect` under `sudo` as `cms-gwssh` (holds one onward key for each server administrator) or `cms-gwdb` (holds none, runs `psql` under `prlimit --nproc=0`, so `\!` and every other command of `psql` that starts a program fails). Both targets and both groups of administrators are fixed in `sudoers`.
- **Refusals:** on the servers `AllowUsers *@<gateway>` with root-owned key files; in `pg_hba.conf` the `cms_admin_` lines name the gateway's address; `nftables` on each machine. The Auditor's `admins` setting names the gateway's address, so a sign-in from elsewhere is also a live alert (§6). `cms-server gateway-check -open … -refused …` tries the direct ways from an administrator's computer.
- **Recording:** `sudo` I/O logs, `log_input`, `log_output`, `!log_passwords`, `iolog_flush`, `!ignore_iolog_errors`, in `/var/log/cms-gateway/NN/NN/NN/`, `root:cms-gwlog` 0640.
- **Sender (`cms-server gatewaylog`)**, as `cms-gwlog`, with the gateway's own certificate and a configuration like `dblog`'s. Every second it posts to `POST /gateway`: parts `{session, file, offset, data}`, an end mark when the timing file has lost its write permission, and reports of a file cut or removed before the end. A session is named `<start in seconds>-<number>`. It posts also when there is nothing new.
- **Auditor:** `gateway_listen` and `gateway_fingerprint`, on a port of its own, both or neither. Parts are stored add-only in `gateway_parts` with their SHA-256. Bytes already held must match, else the first stay and an alert is raised. Alerts are of kind `log`: the reports above, other bytes, bytes not arrived, bytes after the end, a number used again, a number missing for a minute, a session not ended after 24 hours, one minute of silence.
- `cms-auditor recordings -config <file> <new folder>` writes the recordings out for `sudoreplay`, checking every fingerprint.

`limit:` root of the gateway can record nothing for a session, or change a recording before it is sent. Root of a server, or a person at its console, is not recorded.
`limit:` the time of the gateway's last message is in the Auditor's memory; after a restart the minute counts from the start.
`limit:` every session folder on the gateway is looked at every second. Finished ones can be cleared away.

## 7. Hold, incident and release
**As built (F6.11, F6.12, F6.16; D-54, ADR-023).**

### 7.1 When a hold is placed
- A comparison or check of the Auditor finds a difference. In the same run the Auditor writes the hold and its alert to its own database. **That entry is the hold.** Only the Auditor's own findings place one. A report from the main server (§5.1) starts a check; it places no hold by itself.
- One finding has one alert number, and that number is the incident number. A finding in two cases places two holds under it.
- A signature that only a later list of cancelled DSCs makes doubtful places no hold (§5.2).
- A difference in one case holds that case. A difference in a user record, in the newest block, or in the Auditor's own copy, signatures or checkpoint holds the **whole ledger** (`case_ref` empty).
- `cms-auditor restored -config <file>` holds the whole ledger after the Auditor's database was restored from a backup. It is run before `serve`. The alert is of kind `restored`.
- The same hold is placed when the command was forgotten. A receipt with the Auditor's own signature for a block that the Auditor does not have proves that its database went back. The quick comparison places the hold when this is still so at the next comparison, so that a block that is just arriving holds nothing. A lost block that comes again with its receipt (§7.4) places it at once, so that the catch-up cannot hide the restore. No second hold is added while one for a restore lasts. `limit:` when the main server holds no receipt for any lost block, nothing shows the loss here; the command and the checkpoint on removable media remain.
- A block that checks 1 to 5 refuse raises an alert of kind `refused` at once, one for one block. The refusal places no hold by itself. The record stands in the main database, so the next comparison, within 30 seconds, finds a record that the Auditor does not have and holds the whole ledger (D-62, which corrects D-54). The hold ends when the record is taken out with the emergency account and both officers sign (Q15).
- The command log (§6) places no hold. Its alerts start a full check, and the check places one if data differs.
- A changed, missing or unreadable evidence file (§5.4) holds every case that names it, under the number of its alert. A fault of the second store places no hold, since the evidence itself is whole.
- Alerts of kind `audit_log` and `clock` place no hold.
- The signed release content carries the differences of the incident: at most 100, each value, case number and field name cut at 200 characters, with the number left out.
- A difference that names a case of which the Auditor holds no block, or a text that is no case number, holds the whole ledger. So do more than 50 cases at once, as one hold (M6 A5).
- The lists given to the main server (alerts, incidents, hold blocks) stay under 3 MiB; incidents that wait for the second signature come first. The signed count lists at most 50,000 held cases, and above that says that the whole ledger is held.

### 7.2 What a hold refuses
- **On the Auditor** (check 7, §3.6): a block of a held case is stored, with an alert of kind `held_block`, and gets no receipt until the release. The exceptions are the three hold actions and a new certificate for the Lab Manager or the Auditor. The feed goes on with the blocks after it.
- **On the main server:** every step asks the Auditor first, at prepare, commit, reveal, several-signer steps and user changes. The signed count of the case (§3.6) carries the holds that touch it, so this is one call. Refused steps answer 409 `held`.
- **Stored list.** The main server keeps each changed signed answer in `hold_lists` (add-only). When the Auditor cannot be reached, the newest one that carries the Auditor's signature decides. It has no age limit: it is the last thing the Auditor said. A row without the Auditor's signature is ignored and logged. So the main server alone cannot lift a hold.
- `limit:` while the Auditor cannot be reached, a step waits up to 5 seconds before the stored list decides. A database superuser of the main server can remove stored rows. The Auditor still refuses the receipts, and no release or download goes out without them.

### 7.3 Restore
- Two people open the emergency account and put back the rows and blocks from the Auditor's copy. This is an operating procedure (ADR-009; installation guide, section 13).
- **Evidence file:** the second write-once store (NFR-AVL-02).
- **Records lost with a restore of the main server:** §7.6.

### 7.4 Incident record and release
- The record holds the alert number, case, time the hold began, the differences (block, record, field, original value, changed value), the database account, session, cause and how it was restored. The Auditor writes the last four; the account and the session stay empty when there was none. It is add-only; a later version replaces an earlier one.
- **Release** needs all of these:
  1. A full check that ran after the hold and found no difference for it. For a file hold, each file of the hold has been read again since and found good.
  2. The incident record, with cause and restoration.
  3. The DSC signatures of **both** the Auditor and the Lab Manager, over the same bytes, in that order.
- The release content does not expire after 10 minutes. It waits on the Auditor server for the second signature. If the record changes or the difference returns, it is made again. It is also made again when an officer who signed it is no longer active in that role.
- A release of the whole ledger is not prepared while the main server is known to hold blocks that the Auditor lacks (§7.4, blocks lost with a restore), so that the number of blocks signed is not too small. The number is kept in `unheld_receipts`, so a restart does not forget it.
- **Blocks.** After the difference is gone, the Auditor offers its blocks to the main server: `hold.placed` (actor `auditor-server`, signed with the Auditor server's key), `incident.restored` (the Auditor) and `hold.released` (both). The main server fetches them every 5 seconds and saves them (`SyncHolds`). One block that cannot be saved does not stop the others; only a later block of the same hold waits. The release needs no `incident.restored` block.
- The hold ends when the Auditor receives the `hold.released` block and its own checks of it pass. A release block that it did not make, or whose difference has returned, is refused or does not lift the hold.
- One incident with several cases is released one case at a time.
- **A hold that ends by itself (FR-ALR-04, D-74, ADR-045).** A check that finds only records missing at the end of the main ledger, with every other block equal and the rows as those blocks give them, marks the holds it places (`hold_losses`, `lossend.go`). Any other difference found while such a hold stands marks it spoiled. It may end when: it is not spoiled; no alert since names a record or a file; no hold of another cause stood beside it; and the newest full check since it was placed matched with every lost block and first receipt back. The Auditor then offers `hold.ended` (actor `auditor-server`, its own key) and checks all this again when it receives the block. A comparison that matches while such a hold waits asks for a full check at once. The later release carries `hold_ended`; it closes the incident and lifts nothing on the main server.
- **After `restored`:** hold blocks that the Auditor lost with the restore are accepted again when their signatures are valid. A lost case hold is placed again.

**Blocks lost with a restore of the Auditor (ADR-034).**
- *How the main server learns it.* The Auditor refuses a block that is ahead of its copy and names the number it waits for (`next`). The main server sends everything from that number again, in order. Once a minute it also sends its newest receipted block, so that this happens when no new block waits (`CatchUp`). The number only makes blocks be sent again. The Auditor never replaces or removes anything, and takes a block number once.
- *Proof of the lost blocks.* Each block goes with its receipt. When the Auditor's own key signed that receipt for this number:
  - a block with another code is refused (check 1) with an alert, and the number stays free;
  - the same block, following the Auditor's copy, is stored with **that** receipt: the same time and the same late mark. Checks 4 and 5 (signers, permission, state) are made again, because a stolen key that still counts makes such a receipt too (ADR-049). Checks 6 and 7 (time, holds) are not. This is so during a hold too: no new statement is signed. Both servers, the court package and `cms-verify` see one receipt for one block.
- *Blocks without a receipt* (saved while the Auditor was away, or held) are received as any new block. During the whole-ledger hold they are stored without a receipt and get it after the release.
- *The release* is unchanged. It names the number of blocks of the last checkpoint, so a full check is run after the blocks are back and before the release is prepared.
- `limit:` without the receipt (a person with full control of Server 1 removed it) a block is judged as a new one. The comparison of receipts (§5.3) and the checkpoint on removable media are then what shows a change.
- `limit:` the audit log entries sent after the backup cannot be sent again: the main server removes them from its queue once the Auditor has stored them. The Auditor raises an `audit_log` alert for the missing numbers.

### 7.4a Heads of the Auditor's log and alerts (FR-AUD-13, ADR-057)
- **Chains.** The audit log is chained as in §2.8. The alerts are chained in `alert_chain`: the database adds one row for each alert, when the alert's transaction ends. Its code is SHA-256 of the code before and every stored value of the alert. The full check and the restore drill work both chains out again.
- **Statement.** Each hour `cms-server` asks `GET /heads?audit_log=N&alerts=M`, where N and M are the numbers of the heads it kept last (0 for none). The Auditor signs canonical JSON: `kind` `auditor heads`, `alg`, the number and code of the newest entry of each chain, the code it has now at N and at M, and the time.
- **Kept.** `cms-server` checks the signature with the Auditor keys that counted at that time and stores statement and signature in `auditor_heads` (add-only).
- **Alert.** A newest number below the kept one, or another code at the kept number, means that the Auditor's records were put back or changed. `cms-server` queues the audit event `auditor.head` with result `alert`. The Auditor server raises an alert of kind `audit_log` for it, which the Auditor and the Lab Manager see. The next statement is compared with the new one, so one change is alerted once. It is also written in the log of `cms-server`.
- **Auditor off.** Nothing is kept and nothing is refused. The statement is taken when the Auditor answers again.

### 7.5 Maintenance window (FR-AUD-10, FR-ADM-06, ADR-041)
- **Opening.** The Auditor writes what the work is for, who does it, the versions or migrations (may be empty), and the planned start and end (at most 4 hours). The Auditor signs the text, then the Lab Manager, by the steps of a release (§7.4). Acting officers are treated as for a release. The first signature is that of the officer named in the text, as the main server requires (§7.4). A newer proposal takes the place of one that has one signature.
- **Refused:** a start in the past, or signed after the planned start; longer than 4 hours; while a hold stands; while another window is not closed.
- **Tables** (Auditor database, add-only): `windows`, `window_ends`, `window_entries`. The texts are in `prepared` and become the blocks `maintenance.opened` and `maintenance.closed`.
- **Inside it:** the main database is not compared, and nothing else stops. Commands of `cms_emergency` from Server 1 itself that were not refused and were written from the planned start on are not alerted and are shown with the window. Those that are not, byte for byte, a migration of this release are marked and listed first, with the tables and accounts they name; a DO block of such a command is marked as unreadable. Such a command is also marked **not fully readable** (`readInPart`) when the record does not show all that it does: longer than the 2000 characters kept, the forwarder's cut mark, a text that is not certain to read (`U&"…"` among them), or a statement that makes or replaces a function, procedure, trigger, event trigger or rule. A command whose text was cut is kept with the window and also alerted. At most 1000 are shown, the rest are counted, and passing 1000 raises an alert. A stopped log, and a probe that did not come back, are kept as entries, one for each sort. Every other command and failed sign-in alerts as before.
- **The main server** learns of the window from the signed count (§3.6) and keeps it with the list of holds. It refuses every case action (`maintenance`). If the Auditor cannot be reached, it goes by the stored answer until the planned end. Opening a case and reading a file at review save nothing, and are allowed in both cases.
- **End:** a second text signed by both, or the planned end. A full check is asked at once. The window is closed by the first full check after its end that matches. A check during which a window opened or ended is not written down, and is run again. A difference is alerted and held as always.
- **Hold at the start:** if a hold stands when the planned start comes, the window ends there with the reason `hold`, and the comparison does not pause. A hold placed after the start does not end it.
- **Alerts of silence:** an alert of no comparison or no full check raised before a window ended does not count for a silence after it.
- **Blocks:** the main server saves each signed text on its own. A closing waits for the opening of its window. A signed text that has not arrived at the Auditor as a block after one hour is alerted once (`refused`).
- **Clock:** all times are the Auditor server's. The Auditor keeps in memory the latest time it has seen since the window was agreed. After a restart it starts from the largest time stored, checkpoints included, up to the planned end. If its clock is found more than 60 seconds behind that, the window ends and a `clock` alert is raised.
- **Restart** of `cms-auditor` keeps the window: it is read from the tables.
- **Updates that change a ledger table:** the Auditor's program is updated first, then the main server's (installation guide, section 6.4).
- `limit:` a value changed and changed back between the last comparison and the end of the window is not seen. A clock put back by less than 60 seconds is not noticed. One put back while the program is stopped is noticed only if a time after the new one was stored before. A clock that was once ahead by less than the length of a window, and then set right, ends that window.

### 7.6 Records lost with a restore of the main server (F9.5, ADR-043)
Two commands and a file between them. The Auditor server opens no new connection and shares no credentials.

**`cms-auditor copy-out -config <file> <new file>`** (account `cms_auditor`, reads only)
- Runs the own-copy check first (§3.6, FR-AUD-11). A later withdrawal of a DSC does not stop it.
- Writes JSON lines: every block with its receipt, then the named lists of cancelled DSCs that it holds, then a statement signed with the Auditor's key. The file is new, mode 0600, and removed when the command fails.
- The statement: kind `ledger copy`, number of blocks, Merkle root over the block codes, highest audit number held, the `account.setup` entries, the list fingerprints, time.

**`cms-server put-back -config <file> -in <file>`** (account `cms_app`, run by hand, server stopped)
1. Refuse when something answers on `listen`, or the storage lacks its mark.
2. `ledger.ReadCopy`: statement signature, then each block's number, chain link and receipt, then count and root.
3. One transaction under the ledger lock:
   - the database's blocks must be the first blocks of the copy, byte for byte;
   - each missing block is judged as `rebuild` judges a stored block (officers' signatures, roles, order, data rules; `hold.placed` and `hold.ended` against the Auditor's key);
   - blocks are added with the ledger's one insert statement, then receipts, rows of named files, user rows, case rows;
   - files that an erasure removed are recorded in `erased_files`;
   - the audit numbering is moved past the highest number the Auditor holds, and one entry `ledger.putback` is queued.
4. After the commit, the numbering of sign-ins is moved past the highest number a block names, in a transaction that is rolled back (a number once given is not given again).

- **Why the order of the rollbacks matters:** the Auditor reads the command log. A rollback to a savepoint after a change would look as if the block record was taken back. So the only savepoint is before the first change.
- `limit:` the copy is held in memory. One row is updated for each audit number passed over.
- `limit:` a file that neither store holds gets a row of size 0, which cannot be corrected later (`files` is add-only).

### 7.7 Not built
- The comparison of the block count with the checkpoint on removable media after a restore of the Auditor. It is done by hand before the two signatures.
- **Blocks queued behind a refused block:** after the incident, they are to be saved again from their signed content. Not built.

## 8. Signatures
- **What the block keeps** (`auth.SignatureCerts`): the path that verified, signer first, up to the root, with the authorities between. Not what the token sent: a token may hold no root. The servers are given roots only, so the token must hold every authority between; else the signature is refused with words that say so. The signature itself is over the content alone and is not changed.
- **What the web page sends** (F5.7): the certificate chain and the signature, as the signing program gives them. The chain may be the officer's certificate alone. The server finds the path by verifying the certificate up to a root, keeps that path in the block, and adds the SHA-256 of the newest stored list of that issuer.
- **At saving:** the certificate is the one registered for this officer, is within its dates, chains to the CCA root held offline, and is not on the newest revocation list held.
- **At every later check, from P1:** the same tests **as at the time the Auditor received the block** (FR-SIG-02), with the newest revocation list the Auditor then held. A certificate that has expired since does not fail. As built: the list used is the newest one held that was issued by the time of saving, and the lists named in the block are not looked at again. They were judged at receipt, and a block marked "late" may name a list the Auditor never held. The proof of time is the receipt, and the next signed checkpoint (FR-SIG-02).
- The signature is a plain RSA or ECDSA signature with SHA-256, checked with Go's `crypto/x509`.
- **Revocation lists** are loaded from a folder at installation, and in daily work by the recorded two-person step (FR-SIG-03, §8.1). The folder stays for the case that nobody can sign in; that way writes no block.

### 8.1 Import of a list (`revocation.imported`, ADR-033)
- **Who:** the Super Admin prepares and signs first; any active Lab Manager signs second. One block of no case. Its `data` is `{alg, sha256, issuer, number, this_update, next_update}` of the list.
- **The list is accepted** only if it is DER, has a number, is signed by the given certificate authority which chains to a trusted root, is inside its dates, and is newer (date and number) than the list held for that authority.
- **The signers** must be good by the lists held **and** by the new list. A list that cancels one of them refuses that signer. A held list of the new list's authority that has run out does not refuse, as the new one replaces it.
- **Saving:** the list is judged again under the ledger lock. The block and the row in `revocation_lists` are written in one transaction.
- **Kept until the second signature** in `pending_lists(action_id, list, issuer)`, deleted with its `pending_actions` row.
- **Later checks:** `users.project` judges the block at every rebuild and at the Auditor. The Auditor judges its signatures by its own lists and does not take a list from the block.
- **Refused:** during installation, and while the whole ledger is held.
- **Warning:** `GET /api/me` gives `list_warning` to the Super Admin, Lab Manager and Auditor when the newest list of an authority is more than 7 days old. Both servers also log it.

## 9. Lock PIN, password or pattern (FR-ITEM-05)
- **Encrypt:** AES-256-GCM with a random 12-byte nonce. The item (case and mark) and the block number of the registration are bound in as additional data, so a ciphertext cannot be moved to another item or version. This is done the moment the value reaches the server, including in a draft.
- **Length hidden:** before encryption the value is filled up to one fixed length (2 bytes for its length, the value, then zeros), so every stored record has the same size.
- **One version, one secret:** a secret belongs to one version of the registration. When a rejected case is sent again, the IO types it again. It is stored only for the latest registration, and only for an item that version lists with a lock held. Only the secret of the latest version is ever shown.
- **Key:** 32 random bytes in a file readable only by the `cms-server` account. It is not in the database or its backups. A sealed copy is kept with the emergency account.
- **Reveal:**
  1. The analyst **assigned to that item** asks, after receiving the item. The server prepares the content `secret.revealed`, which names one item and not the value.
  2. The analyst signs. The block is saved as in §3.3. It is refused if the latest registration says no lock is held, or if no secret is stored for that version.
  3. Only then does the server decrypt and show the value, once, with `Cache-Control: no-store`.
  4. If the value cannot be decrypted, the block stays and the analyst is told that nothing was shown.
- Only this route writes `secret.revealed`. A rebuild judges such a block from the ledger alone.
- **Analyst's queue:** `GET /api/dashboard` marks with `reveal` each own item whose reveal the server would take now (the transition table, no hold, a stored secret of the latest registration). `next` is the first item on which the analyst can receive, image, report or re-seal, judged by the same table.
- Each reveal is a DSC action (one click on "Sign") and makes a new block. Everyone else, including the IO, sees "Held, hidden".

## 10. Workflow state machine

### 10.1 Each item (steps 5–7 and 11–12)
```mermaid
stateDiagram-v2
  [*] --> Registered
  Registered --> Assigned: Team Lead assigns (5)
  Assigned --> Assigned: analyst changed
  Assigned --> Received: device: analyst signs receipt and seal (6)
  Assigned --> Verified: uploaded file: one signature for receipt, seal and fingerprint (6)
  Received --> Verified: device: item.imaged, fingerprints equal (6)
  Received --> Assigned: analyst changed (§10.3)
  Assigned --> SealBroken: receipt records a broken seal with the right number (6)
  SealBroken --> Received: device: Lab Manager lets the work go on
  SealBroken --> Verified: uploaded file: Lab Manager lets the work go on
  SealBroken --> NotExamined: Lab Manager sends the item back
  Assigned --> NotExamined: seal or file fingerprint mismatch, Lab Manager's reason
  Received --> NotExamined: image fingerprint mismatch, Lab Manager's reason
  Verified --> Assigned: analyst changed (§10.3)
  Verified --> Reported: report signed (7)
  Reported --> Verified: returned by a reviewer (8 or 9)
  Reported --> Resealed: case released, new seal (11)
  Resealed --> Returned: IO signs (12)
  Reported --> Kept: case released, Lab Manager's reason or uploaded file
  Resealed --> Kept: Lab Manager's reason
  Returned --> [*]
  Kept --> [*]
  NotExamined --> Resealed: case released, device re-sealed (11)
  NotExamined --> Kept: case released, Lab Manager's reason
```
"Not examined" ends an item only for the technical review and the release. After release the item is re-sealed and returned, or kept, like any other (FR-WF-14). An uploaded file has no seal and is not returned: the release of the case keeps it (D-76, ADR-052). The Lab Manager's release signature covers it, with no separate step.

### 10.2 The case
```mermaid
stateDiagram-v2
  [*] --> Submitted: IO signs case and items (1-2)
  Submitted --> Rejected: Lab Manager rejects (3)
  Rejected --> Submitted: IO corrects and signs the whole registration again
  Submitted --> Accepted: Lab Manager accepts, sets priority (3-4)
  Accepted --> Assigned: every item assigned (5)
  Accepted --> InExamination: first item received
  Assigned --> InExamination: first item received (6)
  InExamination --> TechReview: every item reported (7)
  TechReview --> InExamination: Team Lead returns items
  TechReview --> FinalReview: Team Lead approves (8)
  FinalReview --> TechReview: correction of a device's identity or of the examination asked
  FinalReview --> InExamination: Lab Manager returns items
  FinalReview --> Released: Lab Manager releases (9-10)
  Released --> Resealed: every item re-sealed or kept (11)
  Resealed --> Closed: every item returned or kept (12)
  Closed --> [*]
```
Accepted, Assigned, InExamination, TechReview, Resealed and Closed follow from the states of the items. `project` works them out. Items may be assigned until release, so an item left unassigned at the first receipt can still be examined.

### 10.3 Actions
Each action makes exactly one block. One signature covers everything on the screen, so one action may name several items. The "Kind" column shows how the block is made: **DSC** (signed, FR-WF-09) or **session** (§3.7). This column is the authoritative list.

| Step | Action | Kind | Who | Extra rule |
|---|---|---|---|---|
| 1–2 | `case.registered`, `case.resubmitted` | DSC | IO | The case and all its items, with the same checks for both. Resubmission: only a rejected case, only its present IO. A mark may not differ from an earlier one only in letter case |
| 3 | `case.rejected` | DSC | Lab Manager | Reason |
| 3–4 | `case.accepted` | DSC | Lab Manager | Priority; condition on arrival; who handed over and who received |
| 5 | `items.assigned` | DSC | Team Lead | The analyst for each item; allowed until release. Items of several cases may be on one screen with one click on "Sign"; the signing program makes one signed block for each case |
| 5 | `item.reassigned` | DSC | Team Lead; after receipt also the present and the new analyst, in that order | Only the Team Lead starts it. An item never received since the latest registration: the Team Lead alone. Once received, every later change needs all three, or the Team Lead and the new analyst with the reason why the present one cannot sign. A present analyst who has another role by now does not sign; the reason is given instead. The new analyst is active and not the present one. Items in one block need the same signers |
| 6 | `items.received` | DSC | The item's analyst | Receipt, seal condition and who handed it over. For an uploaded file, also the fingerprint check against intake, in the same signature. If it differs, the step is refused and `item.mismatch` is signed instead. A broken seal with the right number is accepted only with `seal.note` and `seal.photographs` (stored files); the item becomes `seal_broken` and takes no step until the decision |
| 6 | `item.imaged` (device) | DSC | The item's analyst | A second block, signed when imaging ends: the fingerprint at imaging = at verification. If not, `item.mismatch` is signed instead |
| 6 | `item.mismatch` | DSC | The item's analyst | The seal numbers or fingerprints that differ: seal and file before receipt, image after. Followed by `item.not_examined` |
| 6 | `item.seal_accepted` | DSC | Lab Manager | Of one item in `seal_broken`: {`items`, `reasons`; `upload` true for an uploaded file}. Work goes on. Not by whoever recorded the broken seal |
| 6 | `item.not_examined` | DSC | Lab Manager | After `item.mismatch` or a broken seal, and not by whoever signed it. The reason; counts as finished for FR-WF-12 |
| 7 | `report.signed` | DSC | The item's analyst | Tool and version. The report and its log are different files |
| 8 | `review.approved`, `review.returned` | DSC | Team Lead | Not an author, not whoever received an item of the case as its analyst, and not whoever signed an `item.mismatch` in the case. Approval: names every item with the fingerprint of its latest report, or "not examined". Return: items and reason |
| 9 | `report.released`, `final.returned` | DSC | Lab Manager | Not an author, not whoever received an item of the case as its analyst, and not the step 8 reviewer. §5.2. In a release, the entry of each uploaded file also says `"kept": true`; the item becomes Kept, and a case of uploaded files only closes (D-76, ADR-052) |
| 10 | `report.downloaded` | session | IO | The download, only through the signing program. It records the fingerprints computed, after the signing program has compared them with the release block (§5.2, FR-AUD-12). From release on, also after the case is closed (D-41). No change of state |
| 11 | `item.reseal_assigned` | DSC | Team Lead | If the analyst is absent, another analyst re-seals. The reason |
| 11 | `items.resealed` | DSC | The item's analyst, or the one named for re-sealing | New seal (letters, digits and `- / . _`; used once in the case, letter case ignored), condition, photograph. An uploaded file is not re-sealed; the release keeps it (D-76) |
| 11 | `item.kept` | DSC | Lab Manager | The reason for keeping. For an uploaded file only after a release signed before D-76, which keeps none |
| 12 | `items.returned` | DSC | IO | Only items that are re-sealed; who handed them over |
| any | `case.io_changed` | DSC | Lab Manager and the new IO | The reason. The old IO loses access |
| any | `secret.revealed` | DSC | The item's analyst | One item, received or verified. §9 |
| any | `comment.added` | session | Any officer on the case | Free text; changes no record |
| any | `record.corrected` | DSC | The officer who signed the earlier block; for identity fields then any active Lab Manager, named in the data | §3.5. From acceptance until release. No change of state, but one: in final review, a correction of a device's identity or of `exam_required` puts the case back in technical review |
| any | `case.reopened` | DSC | Lab Manager | Amended report (FR-WF-16). `{items, reason}`. Released or closed, not on hold; each item had a released report and is reported, re-sealed, returned or kept. The items go to Verified, the case to In examination |
| — | `case.retention_set` | DSC | Lab Manager | Retention period of a case, from acceptance on; never shortened |
| — | `erasure.ordered` | DSC, two signatures | Lab Manager, then a Team Lead | Closed case, not on hold; the case becomes erased (section 10.4) |
| — | `hold.placed`, `hold.ended`, `incident.restored`, `hold.released` | DSC (`hold.placed` and `hold.ended` signed with the Auditor server's key) | Auditor server; Auditor server; Auditor; Auditor and Lab Manager | §7 |
| — | `user.proposed`, `user.confirmed` | DSC | Super Admin; Lab Manager | The Auditor confirms changes to the Lab Manager. For the Super Admin's own record, the Lab Manager proposes and the Auditor confirms. With `reset` and `reason` it is a reset of sign-in (FR-ADM-04, ADR-042): the record must be the one in force and active; not during installation |
| — | `account.renewed` | DSC | The officer alone | A new password or authenticator of the own account (D-75, ADR-042). Data: `factor`. Changes no user record; the stored account then names this block. Not during installation |
| — | `maintenance.opened`, `maintenance.closed` | DSC | Auditor and Lab Manager | §7.5 |
| — | `clock.compared` | DSC | Auditor | The monthly comparison with Indian Standard Time |
| — | `revocation.imported` | DSC | Super Admin, then a Lab Manager | §8.1 |

- An IO acts only on their own cases, and an analyst only on their own items (FR-AUTH-03).
- Whoever registered a case, or was its IO, may not accept, reject, review or release it, even after a change of role (FR-WF-11).
- Whoever was ever the analyst of an item of the case, that is, signed its `items.received` or was named by an `item.reassigned` after a `case.reopened` (no receipt follows there), does neither review (`review.*`, `final.returned`, `report.released`), also after a change of analyst and as an acting officer. Who was only assigned and never received it is not barred. A review is of the whole case, so the bar is for the whole case. Where the only Team Lead is barred, an analyst with no part in the case is appointed to act as Team Lead (§3.8).
- The signed time of an action may not be earlier than the case's last block, nor more than 11 minutes before or 60 seconds after the time of saving (§3.6).
- A case **on hold** refuses every action except the three hold actions (FR-WF-10).
- The Auditor checks role, case, state and time for every action (FR-AUD-11). For a session action there is no signature to check; a block marked "session" for a DSC action is refused (§3.6).
- **Amended report (FR-WF-16, ADR-036):** `case.reopened` moves the named items back to Verified. The old report stays, and the new version says what changed.
  - While reopened, `record.corrected` is refused, and so is every item action on an item that was not named. The case state is derived from the named items only.
  - A reopened item can be given to another analyst by `item.reassigned`, with the same signers as always. The item stays Verified: nothing is received again, and the new analyst works from the stored image.
  - `secret.revealed` is in order for a reopened item before its new report, for the analyst who has it now. The sealed value is stored add-only, so it is still there.
  - The reopening ends a naming for re-sealing: the report of a reopened item is signed by the analyst of its latest `items.assigned` or `item.reassigned`.
  - `report.signed` then carries `changes`, one text for each reopened item. The new report file is in no earlier `report.signed` block of the case, as report or log, and no file named is an earlier report. An unchanged tool log may be named again as the log (D-72).
  - `report.released` lists every item: the named ones with their new report, the others as last released. It gives each item back its earlier custody state.
  - `report.downloaded` stays allowed and takes the last release.

### 10.4 Retention and erasure (FR-RET-02, ADR-037)
- `case.retention_set` {`keep_until` (YYYY-MM-DD, a day in IST), `reason`}: after the day of signing, and after the day set before. No default.
- `erasure.ordered` {`ground` (`period_over` or `court_order`), `reason`, `method` (`clear`, `purge`, `destroy`), `media_by`, `team_lead`; for a court order also `order_no` and `order` {alg, sha256}}. Signed by the actor and then `team_lead`. Refused with `for`. `period_over` needs a period that has ended, by the clock of the main server and by the time in an answer that the Auditor signs at prepare and at saving (no answer: 409 `no_auditor`). Self-review (FR-WF-11): neither signer was an IO of the case or signed `items.received`, `item.imaged`, `item.mismatch`, `report.signed` or `items.resealed` in it; the Lab Manager also did no technical review of it.
- The block removes nothing. Case state `closed` → `erased`. In `erased` only `comment.added` and hold actions are accepted.
- `cms-server erase`, one run at a time (database lock) and not during the nightly copy (lock of the mark file):
  1. For each erased case, the checks of a release (Auditor reached, no hold, every block receipted, rows and blocks unchanged). For `period_over` also: the IST day of the Auditor's receipt of the order is after `keep_until`.
  2. It takes the ledger lock and asks the Auditor again with `GET /holds`. Nothing is removed unless no receipt is above the Auditor's newest block, the chain of the main ledger is good, and the main ledger holds that block with that code. A case held by now is dropped; a hold of the whole ledger drops all.
  3. With a second store, nothing is removed when a due file is in the storage, is not in the second store and has no row in `erased_files`.
  4. It removes each file whose every naming case passed, except court orders: the second store first, then the storage. Before that it notes the fingerprint in `erased_files`. Before the first removal of a case it queues the audit event `case.erase` with the result `started`, and removes nothing when that cannot be stored; the event at the end has `ok` or `failed`. Before each file it asks the Auditor what is on hold, and keeps the files of a held case; it also asks the connection that holds the lock. When either does not answer, it stops.
  - The nightly copy skips a noted file that is in neither store, and says how many it skipped.
  - The case page counts the files named by the case's own blocks, without the court order, that are still in the storage. No block of another case is read for it.
- The case record gives `files_remaining` only when the storage folder is the store: a file of the case is there, or the court order, or the mark. Otherwise it is left out and the page says that the files cannot be counted.
- A new block that names a file is refused when the file is not in the storage, since the row of `files` stays after an erasure. The same is refused at prepare, before anybody signs (422 `file`).
- The Auditor does not report a file as missing when every case that names it has an erasure order that the Auditor has receipted, by its own blocks, and that counts: for `period_over`, the IST day of the receipt is after `keep_until` (the rule of step 1 and of `put-back`). Court order files are still looked for. While a hold lasts, an erased file that was read as good in a store after the hold began is expected there again.

## 11. Interfaces
- **Command of `cms-auditor` after its database was restored:** `restored -config <file>` (§7.1).
- **Commands of `cms-server`:** `bootstrap -db`, `migrate -db`, `check -config`, `serve -config`, `dblog -config` (§6), `gatewaylog -config` and `gateway-check -open -refused` (§6.1). Exit code 0 is done, 1 is refused. `check` does everything `serve` checks, and neither listens nor writes.
- **Configuration:** one JSON file that only its owner can use: `listen`, `origin`, `database`, `tls_cert`, `tls_key`, `root_certs`, `crl_dir`, `totp_key`, `lock_key`, `storage`, `web`, `auditor_url`, `auditor_fingerprint`, `auditor_key`. All are required, others are refused, and no message shows a value of the database password or a key. `cms-auditor` reads its files by the same rules.
- **Configuration of `dblog` and `gatewaylog`:** `log_dir`, `place`, `auditor_url`, `auditor_fingerprint`, `tls_cert`, `tls_key`. All are required.
- **Command of `cms-auditor` for the gateway:** `recordings -config <file> <new folder>` (§6.1).
- **Configuration of `cms-auditor`:** `listen`, `database`, `signing_key`, `tls_cert`, `tls_key`, `main_fingerprint`, `roots`, `main_database`, `crl_dir`, `auditor_address`, `admins`, `storage`. All are required, so that the log is never left unwatched.
- **Start:** `serve` refuses a database account other than `cms_app`, a database whose migrations are not exactly those of the release, and a stored ledger that fails the chain check.
- **Web pages:** `cms-server` serves the built pages from the `web` folder. No path or link leaves that folder. Files under `assets/` are cached for a year, everything else is asked again. An address without a file ending gets `index.html`; a missing file gets 404.
- **Web API:** JSON over HTTPS under `/api/`. Session cookies (HttpOnly, Secure, SameSite=Strict) and a CSRF token on writes. Each endpoint lists the roles allowed; anything not listed is refused (FR-AUTH-03).
- **Signing:** `prepare`, then `commit` (§3.3).
- **Endpoints of the case screens** (F5.7). All need a sign-in; a request with another `Origin` is refused (403).

| Call | Roles | What it does |
|---|---|---|
| `POST /api/sign-out` | all | Ends the session; audit event `signout` |
| `POST /api/actions/prepare` | IO, Lab Manager, Team Lead, Analyst | `{action, case_ref, data}` gives `{id, content}`, the bytes to sign |
| `POST /api/actions/commit` | the same | `{actions: [{id, chain, signature}]}` gives `{blocks: [{block, code}]}`; all or none. Only assignments go together |
| `POST /api/actions/{id}/reveal` | the same | Saves the signed reveal and answers the secret once |
| `POST /api/uploads?case=`, `POST /api/uploads/{id}/part?offset=`, `POST /api/uploads/{id}/finish`, `POST /api/uploads/{id}/stop` | IO, Lab Manager, Analyst | A large file in parts of 8 MiB (ADR-050). Start takes `{name, size, sha256, type}` and gives `{id, received, part_size}`, or `{sha256, alg}` when the server already has this file from this officer. Finish gives what `POST /api/files` gives |
| `POST /api/files` | IO, Lab Manager, Analyst | Form with `file` and, after it, an optional `sha256`; a file that does not match is not stored. At most 20 GiB and one hour |
| `POST /api/drafts`, `PUT /api/drafts/{id}`, `PUT …/items/{mark}/lock` | IO | Own drafts; the lock secret is never sent back |
| `POST /api/drafts/check` | IO | Judges a form by the rules of `prepare` and saves nothing. Without `items` only the case, its documents and a new reference are judged; `again` for a case sent again |
| `POST /api/drafts/{id}/delete` | IO | Own draft, removed with its lock secrets. No ledger block; in the audit log |
| `GET /api/drafts`, `GET /api/drafts/{id}` | IO | Own drafts, to open one again; only the marks whose lock secret is held |
| `GET /api/dashboard` | IO, Lab Manager, Team Lead, Analyst | The lists of the signed-in role |
| `GET /api/revocation-lists` | Super Admin, Lab Manager, Auditor | The newest list of each authority, and the imports that wait for the Lab Manager |
| `POST /api/revocation-lists/prepare` | Super Admin | `{list, issuer}` (DER, base64) gives `{id, content}` |
| `POST /api/revocation-lists/commit` | Super Admin, then Lab Manager | `{id, chain, signature}` gives `{waiting: true}`, then `{block, code}` |
| `GET /api/reminders` | Every role | Due cases whose next step is the caller's, broken seals (Lab Manager) and DSCs that end within 30 days (own; Super Admin: all). Computed on each read with a fixed number of queries; the end date of a DSC is that of the sign-in with it (ADR-054). Admin and Auditor accounts get no case data |
| `GET /api/figures?month=YYYY-MM` | Lab Manager | Turnaround, time at each step and rejections by unit of one month of IST, worked out from the blocks (F10.3). One query reads every block of the cases with a block in the month, through the index `ledger_blocks_saved`. One request is worked out at a time; another gets 503 `busy` |
| `GET /api/users` | Super Admin | Accounts and the waiting change; no case content |
| `GET /api/cases/record?case=` | IO, Lab Manager, Team Lead, Analyst (own case) | The checked record of one case: registration and acceptance as they count now, items with seal, analyst and report fingerprints, reasons of the last return, and whom an action of several signers may name |
| `GET /api/cases/receive`, `/return` | Analyst, IO | The items of one own case at step 6 and step 12 |
| `GET /api/cases/timeline?case=` | IO, Lab Manager, Team Lead, Analyst | The checked history of one case, with each correction's old and new value and reason |

  - **Own case:** the Lab Manager and the Team Lead see every case, an IO the cases he or she holds now, an analyst those with an item assigned to him or her. An unknown case and another officer's case give the same answer (404 `not_found`).
  - **Refusals** carry a fixed code in the header `Cms-Error` and plain words. Nothing from inside the server is sent.
  - A refusal `invalid` of a value that a form has names the field as the page calls it, and the item's mark. It never repeats the value. The case reference is judged at `prepare` as it is when saved, year included.
  - The page checks these rules itself at each step (case reference, seal number, plain identifiers, IMEI, MAC address, and the rule for every text). Server and page are tested with one file of values, `server/internal/cases/testdata/rules.json`.
  - A release and a download are saved by `commit` after the checks of §5.2.
  - For an action with several signers, `prepare` also answers `signers`, in order. `commit` by any signer but the last answers `{blocks: [], waiting: {id, name}}`. It goes alone, not with other actions.
- **Endpoints for several signers and user changes** (F5.9). Same rules for sign-in and `Origin`.

| Call | Roles | What it does |
|---|---|---|
| `GET /api/waiting` | IO, Lab Manager, Team Lead, Analyst, Auditor | Actions waiting for your signature, actions you started that wait for another officer, and user changes you can confirm. Each with its content and, for signing, its 10-minute end time |
| `POST /api/actions/{id}/refuse` | IO, Lab Manager, Team Lead, Analyst | The officer due refuses, or the first signer withdraws. Only for an action with several signers |
| `POST /api/users/changes/prepare` | Super Admin, Lab Manager, Auditor | A proposal, or the confirmation of one: `{id, content}`, kept 10 minutes. Who may do which: the rules of `user.proposed` and `user.confirmed` |
| `POST /api/users/changes/commit` | the same | `{id, chain, signature}` gives `{block, code}` |

  - A reset of sign-in is prepared with `{action: "user.proposed", reset: {user_id, what, reason}}`; the server fills in the record in force. `GET /api/waiting` gives `reset` and `reason` for it.

  - A change of users that the rules do not allow is refused (422 `user_rules`). An action whose signer lost the role or the account is refused (409 `signer_changed`).
  - `limit:` no list is paged. Request bodies of actions and drafts are at most 1 MiB.
- **Court package** (ADR-028). Two addresses on `cms-server`, for the Lab Manager and the IO who holds the case. Another IO is answered as if the case did not exist (404 `not_found`).

| Call | Answer |
|---|---|
| `GET /api/cases/court-package?case=` | the ZIP, as an attachment `court-package-<ref>.zip`, never cached |
| `GET /api/cases/certificate?case=` | `certificate.txt` as plain text, for printing |

  - Both make the same checks and build the same package in memory (the reports are not held, only named). No database transaction is open while the file is written.
  - Refusals: 409 `held`, `check_failed`, `not_released`, `not_checked`, `no_auditor`. A refusal writes no byte of the file. `not_checked` also asks the Auditor for a full check (`POST /checks/full`); the Auditor keeps at most one such wish waiting.
  - A failure after the first byte breaks the connection, so a part file is never taken for a whole one. The write time is extended to one hour.
  - Audit events: `case.export` and `case.certificate`, or the address with the refusal code.
  - `cms-server` asks the Auditor with `POST /cases/{ref}/export` `{"blocks": [ledger numbers]}`, under the same TLS as the block feed. The answer is the signed case statement, the newest signed checkpoint and one inclusion proof for each number. 423 means the case is on hold, 409 that no checkpoint covers every block yet.
- **`cms-verify`:** `-auditor <sha256> -root <sha256> [-root …] [-crl file] <ZIP or folder>`. Exit code 0 passed, 1 a check failed, 2 the check could not be made.
  - A ZIP file must be byte for byte what `zip.Writer` makes of its names and compressed contents (`cms-verify/layout.go`). Names are printable ASCII, clean, and differ in more than case.
  - Before the result: `CHECKED: case …, N blocks, as the Auditor stated at … IST`, and a `NOTE` with the number of steps without a signature. Only when the statement is signed with the Auditor's key.
- **Endpoints without a sign-in** (first users and account set-up; nobody has an account yet, the DSC proves the officer):

| Call | Body | Answer |
|---|---|---|
| `GET /api/setup/installation` | | `{open, users, proposals}`; once installation has ended only `{open: false}` |
| `POST /api/setup/installation/prepare` | `user.proposed` with the record and its certificate chain, or `user.confirmed` with the proposal | `{id, content}`; the server reads the fingerprint from the certificate |
| `POST /api/setup/installation/commit` | `{id, chain, signature}` | `{block}`; the server adds the fingerprint of the list of cancelled DSCs |
| `POST /api/setup/challenge` | | `{id, challenge}`, in the sign-in form, held apart from the sign-in challenges |
| `POST /api/setup/account` | `{id, user_id, password, chain, signature}`; `otp` after a reset of the password alone | `{setup_id, secret, otpauth}`, nothing stored. After a reset of the password alone: 204, stored at once |
| `POST /api/setup/account/confirm` | `{setup_id, otp}` | 204; the password hash and the encrypted secret are stored |
| `POST /api/setup/renew/challenge` | | `{id, challenge}` |
| `POST /api/setup/renew` | `{id, user_id, factor, password, otp, chain, signature}` | `{renew_id, content}`, with `secret` and `otpauth` for a new authenticator; nothing stored. Auditor server: no `content`, and 204 for a new password |
| `POST /api/setup/renew/confirm` | `{renew_id, otp, signature}` | 204; stored |

  - Installation is open while the ledger holds only user blocks and no block has ended it (D-9). This is read from the ledger, never from who is active now. `commit` checks it again under the ledger lock. Both calls answer 409 once it has ended.
  - A prepared installation step is held in the memory of the server for 10 minutes, at most 20 for one address and 50 in all. Any `commit` uses it up. A restart loses it; the officer prepares it again.
- **DSC in the browser:** a local signing helper on the officer's PC talks to the USB token over PKCS#11. It **shows the content it was given to sign**. The token PIN is typed once per sitting, at sign-in; after that each signature is one click on "Sign" (§3.7, FR-SIG-05). It opens any file being uploaded **with its own file picker**, works out its SHA-256 itself and refuses if it differs; for an action that adds files (`case.registered`, `case.resubmitted`, `case.accepted`, `items.received`, `item.imaged`, `report.signed`, `items.resealed`) it refuses content that names the fingerprint of a file the officer did not pick in this sitting; for `item.mismatch` it refuses a value `computed`, `imaged` or `verified` of a file that was not picked, and shows the registered fingerprint as not checked by this program; for every other action it shows the fingerprints. It refuses an action it has no words for. The sign-in challenge has a form of its own, `cms-sign-in:v1:` and 64 hexadecimal characters, so that it can never be read as an action. It keeps a list of what was signed, in its reports folder, and asks the Auditor for each receipt (`GET /receipts/{action_id}`). It checks the receipt with the Auditor's key, installed with it, against the block and the exact bytes that were signed. It asks 2 seconds after signing, then less often: about every 30 seconds until 5 minutes, then every 5 minutes, and only while that officer's token is unlocked. A new sign-in asks at once. An entry with no receipt after 5 minutes, and at once one that the Auditor contradicts, is shown to the officer as a warning, which opens the window once. The officer can remove a warning after reading it. At step 10 it fingerprints the report received and compares it with the fingerprint named in the release block, fetched directly from the Auditor (§5.2, FR-SIG-04, FR-AUD-12). Which helper is decided by an ADR in B1.
- **Between the servers,** with mutual TLS:

| From → to | Call | Purpose |
|---|---|---|
| Main → Auditor | `POST /blocks` | One envelope, with the main server's clock in `Cms-Server-Time`; the answer is a receipt, or 409 with `{"check": n, "error": text}` |
| Main → Auditor | `GET /cases/{ref}?nonce=` | Hold and signed count (§3.6) |
| Main → Auditor | `GET /holds?nonce=` | Every hold in force, signed (§7.2) |
| Main → Auditor | `GET /heads?audit_log=&alerts=` | The heads of the audit log and the alerts, signed (§7.4a) |
| Main → Auditor | `GET /system-blocks` | The hold blocks to save (§7.4); asked every 5 seconds |
| Main → Auditor | `GET /incidents` | Incidents that wait for the Lab Manager |
| Main → Auditor | `POST /checks` | `{"case": ref}`: a case failed its check. The Auditor stores an alert, starts a full check and answers 204 |
| Main → Auditor | `POST /checks/full` | Ask for a full check at once; 202, the check runs afterwards |
| Main → Auditor | `POST /events` | `{"events":[{"no": n, "event": {…}}]}`, audit entries in order (§2.8); 204 once they are stored |
| Main → Auditor | `GET /clock`, `POST /clock` | The Auditor's time; `{"difference_ms": n}`, how far the main server's clock is off; 204 once stored |
| Main → Auditor, own address and certificate | `POST /dblog` | Database log records (CSV, at most 32 MiB; 204 once records and alerts are stored) |
| Gateway → Auditor | `POST /gateway` | Parts of the recordings (JSON, at most 32 MiB; 204 once stored). Its own port and certificate |
| Main → Auditor | `GET /alerts` | Alerts for the Lab Manager, asked when a page needs them |
| Main → Auditor | `POST /incidents/{no}/sign` | The Lab Manager's signature on a release; 204, or 409 |
| Signing program → Auditor | `GET /receipts/{action_id}` | The block of that action and its receipt, for a block this officer signed; 403 certificate, 404 no such block of yours or no receipt yet |
| Signing program → Auditor | `GET /releases/{case_ref}?nonce=` | The signed count, the release block and the item report blocks it names, each with its receipt; only for a case whose IO is this officer. 403 certificate, 404 not your case, 409 not released, 423 held |
| Signing program → Auditor | `POST /alerts/report-mismatch` | A step-10 mismatch: case, item and both fingerprints; 204, at most 5 per officer per hour (429 after). Raises an alert, no hold |
| Auditor → main | PostgreSQL as `cms_auditor_ro`; storage, read only | Checks |

- **Officers' address** (ADR-030): `officers_listen` of `cms-auditor`, a port of its own. TLS 1.3; the program shows the officer's DSC certificate, and each call checks it against the Auditor's own user records and lists of cancelled DSCs. Each call is an entry of the audit log that the Auditor itself writes (`main_no` is empty).
- **Report download:** the main server gives the IO the bytes (`GET /api/cases/report?case=&mark=`). The page hands them to the signing program (`POST /v1/reports`, `POST /v1/reports/{id}/file?mark=`), which saves them only when every report matches the fingerprint of the release.
- **Certificates:** TLS 1.3 only. `cms-server` uses one certificate for the web pages and for its side of the feed. Each server holds the SHA-256 of the other's certificate and accepts no other, and none outside its validity dates (ADR-019).
- **Size:** `POST /blocks` takes at most 2 MiB: a content of up to 1 MiB with its certificates and signatures. The main server does not save a larger block.
- **Receipt signature:** ECDSA P-256 over SHA-256 of the canonical JSON of `alg`, `case`, `case_seq`, `code`, `late`, `n`, `time` (`case` and `case_seq` left out for a block of no case).
- **Auditor's own screens:** served by `cms-auditor`. The Auditor signs in there with a password and code kept only on that server, and the DSC. They work when the main server is down (FR-AUD-09). See §11.1.

### 11.1 The Auditor's pages and the Lab Manager's alerts (F6.14, ADR-026)
- **Listener:** `screens_listen`, TLS 1.3 with the Auditor server's certificate, no client certificate. It shares no address with the link of the main server, in either direction. Settings `screens_listen`, `screens_origin`, `totp_key`, `web`: all or none.
- **Sign-in:** the code of the main server's sign-in, over its own store. Users come from the Auditor's own blocks; only an open account of role `auditor` exists there. Tables `credentials` and `page_sessions`; sessions follow the Auditor's clock; the cookie is `cms_auditor_session`. Nothing is shared with the main server.
- **Account set-up:** `POST /api/setup/challenge`, `/api/setup/account`, `/api/setup/account/confirm`, as on the main server, with the same screen (§11.1.1). This server has no installation: its build does not show that screen or ask whether it is open.
- **Addresses:** `GET /api/me`, `/api/state`, `/api/checks`, `POST /api/checks/run`, `GET /api/ledger`, `/api/alerts`, `/api/alerts/{no}`, `/api/incidents`, `/api/incidents/{alert}`, `PUT /api/incidents/{alert}/record`, `POST …/prepare`, `POST …/sign`, `GET /api/audit`. All need the role `auditor`. Opening one alert or incident, and every write, is in the audit log; the lists are not.
- **limit:** the list of checks holds the newest 200. Alerts and notices are read a page at a time (below).
- **Signing program:** `-auditor-origin` adds one more address it answers.
- **Main server:** `GET /api/alerts` (Lab Manager) asks the Auditor for the alerts and the holds that wait; nothing is stored on the main server. `POST /api/incidents/{alert}/release` checks the signature and passes it on. The Auditor server gives at most 100 alerts with 20 differences each, and never the lines of the command log. `GET /api/me` gives the Lab Manager the number of open incidents. When the Auditor cannot be asked, the answer is 409 `no_auditor`, never an empty list.
- **Backup:** `page_sessions` has row security, so the backup account reads none of its rows. The table's definition is in the backup, its rows are not (§2.9).

#### 11.1.1 The screens without a sign-in (F5.6)
- **Addresses in the browser:** `#/first-password` on both servers, `#/installation` on the main server only. Both are linked from the sign-in page; installation only while `GET /api/setup/installation` answers that it is open.
- **Installation:** the page keeps no state of its own. The next step is worked out from the records that the server returns, so a reload goes on where it stopped. Step 3 reads the new officer's certificate by having that token sign a set-up challenge; only the certificate is used.
- **Signing:** each step is challenge, pair, `prepare`, sign, `commit`. The page ends the signing sitting after each step and after account set-up, on success, refusal, cancel, and when the page is closed or loaded again.
- **Secrets:** the password is in the form and the one request only. The authenticator key is in memory while it is shown. Neither is put in storage, a cookie or an address of the server.
- A 401 from `/api/setup/` is a refused set-up, not an ended sign-in.
- **Reading the pages again.** Checks, ledger, alerts and notices are read again every 30 seconds, only while the page is in view and was used in the last 5 minutes, so that an unattended sign-in still ends. `GET /api/state` gives `last_full` and `last_quick` apart, and the clock difference last reported.
- **Older entries.** `GET /api/alerts?before=<number>` gives 200 alerts before that one, `GET /api/notices?before=<id>` 50 notices of the command log; both answer `older`. Every alert can be opened by its number.

### 11.2 Finding a case (F5.15)
- `GET /api/cases/search?q=&status=&hold=1&overdue=1&page=`, roles IO, Lab Manager, Team Lead, Analyst (an acting officer: the role acted in). Every parameter is optional. It answers `total`, `page`, `page_size` (50) and `cases`.
- **Who may find what:** the rule of `ownCase` (`api/access.go`, FR-AUTH-03), written as a condition on the working row (`casesSeenBy`, beside it). The dashboards of the IO and the analyst use the same condition. The condition is part of the count and of the page, so nothing answered depends on another's case.
- **Matching:** the text is cut at spaces; every word must be found, each anywhere in the case reference, FIR number, police station, item mark, make with model, serial number, IMEI, or the name or user ID of the IO or an analyst of the case, without regard to letter case. `LIKE` is used with `%`, `_` and `\` escaped, so they are plain characters. At most 100 characters. Lock secrets, comments and reports are not read. Items left out by a resubmission are not searched.
- **Filters:** status as the screens name it; on hold (the hold blocks, as on the dashboards); overdue (legal due date before today in IST, not released, resealed, closed or erased, and no `case.reopened` block).
- **Queries:** the holds, the count and the page: a fixed number, whatever the number of cases. The words are in the query string only; the audit log names the request by its path.
- **Indexes (ADR-062):** `cases_search` and `items_search`, GIN indexes of groups of three characters (`pg_trgm`, in the schema `trgm`). About 10 ms with 20,000 cases and 60,000 items. **limit:** a word of one or two characters is compared with every case (about 0.12 seconds). The matches are sorted before a page is cut.
- The dashboards are not paged: they list every case the officer may see, and their counts are over that list.

## 12. Security design
- **Passwords:** Argon2id. At most 4 password checks run at once, so they use at most 256 MiB.
- **Sign-in challenge:** `cms-sign-in:v2:`, the purpose (`sign-in` or `set-up`), the address of the server's pages, and 64 random hexadecimal characters. The signing program takes it only from a page of that address, and shows both (ADR-040). It works once, for 10 minutes; any attempt uses it up. At most 50 are open for one address and 10,000 in all. A new one over the 50 is refused. When the 10,000 are full, the oldest challenge of the address that holds the most makes room for an address that holds fewer; when no address holds more than one, a new one is refused. Every count by address, here and in the limits below, takes all IPv6 addresses of one /64 as one address.
- **Limits on wrong attempts**, each counted over 15 minutes:

| Attempt | Counted for | Limit |
|---|---|---|
| Shows the officer's registered DSC (certificate and signature over a fresh challenge) | the account | 5 |
| Does not show it | the typed user ID | 5 |
| Does not show it | the address of the connection | 20 |

  - The first count is separate from the other two, so nobody without the token can keep an officer out.
  - The count is taken before the password is checked, so attempts sent at once cannot pass a limit. A limited attempt is recorded as `refused:limit`, is not counted, and is told how long to wait.
  - A success clears the counts of the account, not of the address.
  - At most 10,000 counts are kept for attempts without the token. When full, such attempts for a new ID or address are refused.
  - `limit:` challenges and counts are in the memory of one server process. A restart loses them: an officer only tries again.
- **Refusals:** every refused sign-in gets the same answer. An unknown user ID costs the same password check as a wrong password, and is recorded as `unknown`, because people type passwords there. A sign-in that cannot be recorded does not happen.
- **Sign-in requests:** the address is taken from the connection, never from a header. A request from another web origin, not in JSON, with unknown fields or over 32 KiB is refused.
- **Sessions:** a session ends 12 hours after sign-in, or after 2 hours without use (D-11). A confirmed change of the user's certificate, role or activity, or a reset, removes the user's sessions in the transaction of the confirming block. The Auditor server keeps with each session the number of the user's last change block and ends the session when there is a newer one.
- **Reset of sign-in (FR-ADM-04, FR-AUTH-01, ADR-042):**
  - Each server reads the newest reset blocks of a user from its own copy of the blocks of no case. A stored account whose `password_reset` or `totp_reset` differs is refused at sign-in (audit result `refused:reset`).
  - Confirming removes the user's sessions and moves the stored code step on, so a sign-in under way gets no session. The Auditor server gives no session while its own account waits to be set again.
  - After a reset the sealed secret is bound to the user ID, both block numbers and the password hash.
  - Set-up judges: certificate and active user from the ledger; then "reset pending" from the block numbers; refused after 24 hours, or if another reset arrived after the key was shown. The factor that was not reset must be given.
  - `limit:` all blocks of no case are read at each sign-in.
- **One factor set anew by the officer (FR-AUTH-01, D-75, ADR-042):**
  - Public routes on both servers: `/api/setup/renew/challenge`, `/api/setup/renew`, `/api/setup/renew/confirm`. Their challenges and waiting keys are held apart from those of set-up.
  - The first call proves the token, then the factor that is kept. The account must be one that could sign in: active, this certificate, and stored under the newest reset and renewal blocks.
  - Main server: the officer signs a content `account.renewed`; the block, the new secrets, the end of the sessions and the audit entry (`account.renew`) commit together. A new password: no code of the step used signs in afterwards.
  - Auditor server: its own `credentials` row and its own audit log only. It reads no `account.renewed` block for its accounts.
  - Refused while the whole ledger is held (main server), with the answer of a change of users.
  - `GET /api/me` gives `secrets_changed`, a JSON list in one text: those since the sign-in before.
- **Change of an account (FR-ADM-04):** `GET /api/me` of the main server tells every confirmed change saved since the officer's sign-in before this one: the newest in `account_changed_block`, `account_changed_at`, `_role`, `_active`, `_proposed_by` and `_confirmed_by` (`_reset` for a reset, `_new_cert` with the SHA-256 of a replaced certificate), all text, and those before it in `account_changes_earlier` (a JSON list in one text), and the pages show each with its block number. `GET /api/notices` of the Auditor server gives `user_changes`, the newest 100, from its own copy of the blocks. `limit:` an officer whose account was deactivated cannot sign in and is not told here.
- **Certificate at sign-in:** it may be used for signing (digital signature or non-repudiation; not an authority's certificate), and the newest revocation list of its issuer is current and does not revoke it. The rule is the one a signature has. A withdrawn certificate is not the officer's token for the limits above.
- **Revocation lists:** `cms-server` reads `*.crl` (DER) from `crl_dir` at start and every 5 seconds, and stores new ones. Newest means newest issue time among lists whose signature checks, so an older or forged file changes nothing. The list of the immediate issuer decides about the officer's certificate. A new signature is also refused when a list of an authority above cancels one in its path; where no such list is held, that is not noticed. `cms-auditor` reads its own `crl_dir` by the same code and stores into its own database; its account may add a list, never change or remove one.
- **Headers on every answer:** a Content Security Policy that allows the pages' own files only, calls to the server and to `http://127.0.0.1:47615` only, no framing and no plug-ins; `nosniff`; `Referrer-Policy: same-origin`; `Strict-Transport-Security`.
- **Request limits:** HTTP/1.1 over TLS 1.3. Header: 10 seconds and 16 KiB (Go allows about 4 KiB more). Whole request: 1 minute; answer: 70 seconds; idle connection: 2 minutes. The upload route sets its own longer times with `http.ResponseController`, after the officer is authorised.
- **Stop:** on SIGTERM no new connection is taken, the feed request in flight is cancelled, and running requests have 30 seconds.
- `limit:` the number of connections at once is not limited. The office firewall admits only the officers' computers.
- **One-time codes:** TOTP (RFC 6238) from an authenticator device. No SMS.
- **Two-person user changes:** `user.proposed`, then `user.confirmed`, by two people with DSC. `project` builds `users` from these blocks, so a certificate changed directly in the database does not match and is found. The Auditor works out who holds which certificate from its own blocks.
- **Auditor server:** one named administrator from outside the laboratory's IT staff, with no account in the system; encrypted disk and backups. Replacing the Auditor needs the Super Admin, the Lab Manager and this person (FR-ADM-05).
- **Installation:** six blocks register the Super Admin, the Lab Manager and the Auditor. Each step carries one signature, and each record is proposed by one person and confirmed by another (D-9). A refused `commit` is recorded as `installation`, `refused:…`, user `unknown`, with the fingerprint of the certificate presented.
- **Account set-up** (F5.6):
  - Both calls judge the user and the certificate from the ledger with its signatures checked, not from the `users` table alone: active user, this certificate, not on the current list of cancelled DSCs, no password set, or one of the two reset less than 24 hours ago.
  - A password has at least 12 characters and at most 1024 bytes.
  - The authenticator secret is 20 random bytes, shown once. It waits in memory for 10 minutes, takes 5 codes, and a new start replaces it. The code used is remembered, so it cannot sign in. A stored password is replaced only after a reset.
  - Attempts are limited with the same numbers as sign-in. With the DSC token, each start also counts until a code confirms it.
  - Every refusal of a started attempt gets the same answer. Audit action `account.setup`.
- **Uploads:** size and type limits; stored under the fingerprint only, with no user-supplied path.
- **Uploads in parts (ADR-050):** unfinished files are in a folder of their own, not in the evidence store, readable by the server account only, and no address reads them. Their names are worked out from the officer, the case or draft and the file. Who may, and a hold, are checked at every part and at the end; size, kind and fingerprint are checked at the end, before the store takes the file. At most 5 for one officer, 100 GiB together, removed one day after the last part.
- **Secrets on disk:** files with 0600 permissions, a key file of 32 zeros is refused, never in git. The Auditor's signing key exists only on the Auditor server. The servers share no credentials.
- **Signing programs and the Auditor:** a signing program reaches the Auditor only through the three calls in §11, over TLS with the officer's DSC certificate as its client certificate (the token is unlocked for the sitting). The Auditor checks the certificate against its own user blocks and applies the same rule as FR-AUTH-03: an officer gets receipts only for blocks they signed, and release blocks only for their own cases. Every call is in the Auditor's audit log. Mismatch alerts are limited per officer, and each names the officer who sent it.
- **Clock:** the Auditor server gives the time to all servers through the operating system's time service (FR-AUD-08). `cms-server` compares its clock with the Auditor's at start and every minute, with the delay of the line taken out, and reports the difference. The Auditor stores it in `clock_checks`. A difference of more than 60 seconds raises one alert of kind `clock`, and a new one after the clock has been right again. `limit:` the figure is what the main server reports. The storage's clock is not measured.
- **Monthly comparison with Indian Standard Time (FR-AUD-08, ADR-041):** the Auditor writes the source and the time read there; the time of the Auditor server is taken from the server, within the last hour. The Auditor signs the text with the DSC; it becomes the block `clock.compared` and counts once signed. Table `clock_records`. A difference above 60 seconds raises a `clock` alert with the signature. A record made from the 1st to the 7th counts for the month before when that month has none; the pages remind in those days. A text is not signed more than 60 minutes after its writing, and a month before is made up for only once. From the 8th a missing month is alerted: one `clock` alert names every missing month since the first record that no earlier alert names. No month is missing before the system held records.
- **Audit:** every request writes one audit entry, kept on the Auditor (§2.8, FR-LOG-01). If the Auditor is away, entries wait in `audit_queue`.

## 13. Decided later
Holes found later are closed by [ADR-011](../02-architecture/adr/ADR-011-holes-found-in-design.md) [ADR-012](../02-architecture/adr/ADR-012-holes-found-by-attack.md) and [ADR-013](../02-architecture/adr/ADR-013-second-attack-and-check.md). Signing and the phases were changed by [ADR-014](../02-architecture/adr/ADR-014-verdicts-and-lighter-signing.md). Three choices need an ADR and the user's approval in B1: the signing helper, the Argon2id library and the PostgreSQL driver.
