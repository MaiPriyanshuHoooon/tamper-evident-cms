# Installation guide: two servers (Option 1)

This guide is for the people who install the Tamper-Evident Case Management System on the organisation's own servers.

## 0. Before you start

### 0.1 The system cannot be fully installed yet
- The program `cms-server` has no features yet. It prints a message and stops. `cms-auditor` receives blocks, but nothing sends them until feature F5.5.
- Steps that need software which is not built are marked **"Not available yet"**, with the feature number from the plan.
- Do not use real case data until every "Not available yet" mark has been removed.

### 0.2 What has been tried
- The database commands in sections 5 to 7, and the database checks in section 14, were tried on PostgreSQL 16 on Linux, on one machine.
- The accounts and tables were made with a test program, because no installation command exists.
- The certificate commands and the key-file command were tried.
- **Not tried:** two real machines, encrypted disks, the write-once storage, firewalls, the time service and the officers' computers.
- This guide has not yet been followed from start to end on a clean machine.

### 0.3 What you need
| Item | Purpose |
|---|---|
| Server 1 | Application, database and ledger. The access gateway is added in Phase 2 |
| Auditor server | A separate machine. It keeps its own copy of every block and checks the ledger. It is the clock for all servers |
| Write-once storage (NAS) | Evidence files |
| Second write-once store | Nightly copy of the evidence files |
| Backup store, and a place off site | Encrypted database backups |
| Removable media | Daily copy of the Auditor's checkpoint |
| Build computer | To build the programs. It needs Go 1.26 or later and Node.js |
| One DSC token for each officer and administrator | Class 3 Digital Signature Certificate |

- The servers run Linux. The documents do not name a distribution. The file paths in this guide come from PostgreSQL itself.
- The system uses no outside network and no cloud service.

## 1. Who looks after each server

### 1.1 Rules
- **Main server:** one named person. This person also carries out database upgrades and restores, inside a maintenance window, and runs the restore drill.
- **Evidence storage:** one named person.
- **Auditor server:** one named person from outside the laboratory's IT staff. This person has no account in the system.
- The documents do not say whether one person may look after both the main server and the storage.
- The person for the main server does not hold the emergency account. Upgrades and restores need the Lab Manager and the Auditor to open it (section 7).
- The person for the Auditor server is not the same as the **Auditor**. The Auditor is a user of the system.
- To replace the Auditor, three people are needed: the Super Admin, the Lab Manager and the person for the Auditor server.
- The two servers share no passwords, keys or administrator accounts.

### 1.2 Form of names
| Post | Name | Designation and office | Date from | Signature |
|---|---|---|---|---|
| Person for the main server | | | | |
| Person for the evidence storage | | | | |
| Person for the Auditor server (outside the laboratory's IT staff) | | | | |
| Lab Manager | | | | |
| Auditor | | | | |
| Super Admin | | | | |

- [ ] The person for the Auditor server is not on the laboratory's IT staff.
- [ ] The person for the Auditor server will have no account in the system.

## 2. Prepare the machines

### 2.1 Encrypted disks
- **Auditor server:** the disk and its backups must be encrypted.
- **Server 1:** encrypt the disk too. A person who holds an unencrypted disk can read it.
- Choose full disk encryption when you install the operating system.
- The documents do not say who keeps the disk passphrases, or how a server starts again after a power cut. Decide this and write it here: ______________________

Check on each server:
```
lsblk -o NAME,TYPE,FSTYPE,MOUNTPOINTS
```
Expected: the file systems that hold data sit under a line of type `crypt`.

### 2.2 Accounts on the machines
- The person for the main server has no account on the Auditor server.
- The person for the Auditor server has no account on Server 1.
- Do not copy any password, key or login key from one server to the other.
- The programs run under their own operating system accounts, not under a person's account.

### 2.3 Time
- The Auditor server gives the time to all other servers, through the operating system's time service.
- Set the Auditor server as the only time source of Server 1 and the storage.
- Every month, compare the Auditor server's clock with Indian Standard Time. Record the result.
- Alerts for a clock difference: **Not available yet (feature F6.13).**

## 3. Network rules

- No server, storage or officer's computer of this system connects to an outside network.
- Everything not listed below is refused by the firewall.
- All traffic on the internal network uses TLS.

| From | To | What for |
|---|---|---|
| Officers' computers (browser) | Server 1 | The web application, over HTTPS |
| Officers' computers (signing program) | Auditor server | Receipts, release blocks and mismatch alerts, using the officer's DSC certificate |
| Server 1 | Auditor server | Blocks, receipts, holds, events, the database log, alerts. Both sides prove who they are with certificates |
| Auditor server | Server 1 | Adding system blocks (HTTPS) |
| Auditor server | Server 1, PostgreSQL | Checks, as `cms_auditor_ro`, read only |
| Server 1 | Evidence storage | Writing evidence files once |
| Auditor server | Evidence storage | Nightly file check, read only |
| Super Admin's named computer | Server 1, PostgreSQL | Health figures only (Phase 1). From Phase 2, through the access gateway |
| Server 1 and storage | Auditor server | Time |

- PostgreSQL uses port 5432 unless you change it. The ports of the two programs are not fixed yet.
- The documents do not say from which computer the Auditor opens the Auditor server's screens. Decide this before writing the firewall rules.
- The documents do not say which machine copies files to the second store, or writes the backups. Add those rules when it is decided.

Check: from each machine, try a connection that is not in the table. Expected: refused.

## 4. Build the programs

- Build on a separate computer. Carry the result to the servers on removable media.
- `make build` checks that the code builds. It does not make installable program files.
- Release files for the servers: **Not available yet (feature F5.5).**
- `cms-server` running as a service: **Not available yet (feature F5.5).**
- `cms-auditor`: `cd server && go build ./cmd/cms-auditor`.
- `cms-signer` for Windows needs a C compiler for Windows (MinGW-w64): `GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc go build ./cmd/cms-signer`. This was built on Linux; it has not been run on Windows.

## 5. PostgreSQL on Server 1

Install PostgreSQL 16 from the operating system's packages, carried in without an outside network.

### 5.1 Certificates for network encryption
The documents require TLS. They do not say who issues the certificates. This is one way: the organisation's own certificate authority. Run it on an offline computer. Replace `<days>` and `<Server 1 address>`.

```
umask 077

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -days <days> \
  -keyout ca.key -out ca.crt -subj "/CN=CMS internal CA"

openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout server.key -out server.csr -subj "/CN=Server 1" \
  -addext "subjectAltName=IP:<Server 1 address>"
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -copy_extensions copy -out server.crt

openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout auditor.key -out auditor.csr -subj "/CN=cms_auditor_ro"
printf 'extendedKeyUsage=clientAuth\n' > auditor.ext
openssl x509 -req -in auditor.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -extfile auditor.ext -out auditor.crt

openssl verify -CAfile ca.crt server.crt auditor.crt
```
Expected from the last command: `server.crt: OK` and `auditor.crt: OK`.

| File | Goes to | Rights |
|---|---|---|
| `ca.key` | Kept off both servers, sealed | Owner only |
| `ca.crt` | Server 1, Auditor server, officers' computers | May be read by all |
| `server.crt`, `server.key` | Server 1 | Key: owner `postgres`, mode 0600 |
| `auditor.crt`, `auditor.key` | Auditor server only | Key: the account that runs `cms-auditor`, mode 0600 |

- The name in the Auditor's certificate must be exactly `cms_auditor_ro`.
- Note when each certificate ends. The documents do not say how certificates are renewed.

### 5.2 Settings
Find the settings file with `SHOW config_file;`. Set these lines, then restart PostgreSQL.

```
listen_addresses = '<Server 1 internal address>'
password_encryption = scram-sha-256

ssl = on
ssl_cert_file = '<path>/server.crt'
ssl_key_file = '<path>/server.key'
ssl_ca_file = '<path>/ca.crt'
ssl_min_protocol_version = 'TLSv1.2'

logging_collector = on
log_destination = 'csvlog'
log_connections = on
log_disconnections = on
log_statement = 'all'
log_file_mode = 0600
log_parameter_max_length = 0
```

- The log lines are the source of the live alert. Do not change them.
- `log_parameter_max_length = 0` keeps the values typed by officers out of the log. Without it the log would hold case content.
- The log grows with use. Watch the free disk space.
- Sending the log to the Auditor (`cms-server dblog`): **Not available yet (feature F6.6).**
- The log files belong to `postgres` with mode 0600. The documents do not say how the program that sends the log is allowed to read them.

### 5.3 Create the database
At this point the operating system account `postgres` can still sign in on Server 1. Section 8 closes this. Keep other users off the server until then.

```
sudo -u postgres psql -c "CREATE DATABASE cms"
```
The documents do not fix the database name. This guide uses `cms`.

## 6. Accounts, tables and passwords

### 6.1 Bootstrap and migrations
- **Bootstrap** makes the database accounts and takes rights away from everyone else.
- **Migrations** make the tables. Each table belongs to `cms_owner`, which cannot sign in.
- Both are done once, signed in as `postgres`, before section 8.
- A command to run them: **Not available yet (feature F5.5).** The code is in `server/internal/db`, but no program calls it.

| Account | Used by |
|---|---|
| `cms_owner` | Nobody. It owns the tables |
| `cms_app` | The application on Server 1 |
| `cms_auditor_ro` | The Auditor server |
| `cms_backup` | The backup job on Server 1 |
| `cms_emergency` | The Lab Manager and the Auditor together |

- If bootstrap reports "unexpected account memberships", someone gave a system account extra rights by hand. Find out who and why. Remove the rights, then run it again.

### 6.2 The Super Admin's database account
Make one account for each Super Admin. Use a lower-case name in place of `<name>`.
```
sudo -u postgres psql -d cms -c "CREATE ROLE cms_admin_<name> LOGIN" \
  -c "GRANT pg_monitor TO cms_admin_<name>"
```
- This account sees health figures only. It cannot connect to the database `cms` at all. It connects to the database `postgres`.
- Make these accounts before section 8. The documents do not say how to add one later.

### 6.3 Passwords
Set each password with `\password`. It asks twice and does not show what is typed. Never write a password inside an SQL command.
```
sudo -u postgres psql -d cms
\password cms_app
\password cms_auditor_ro
\password cms_backup
\password cms_admin_<name>
```
- Each password is typed by the person who will hold it.
- The plain password does not go into the database log. Its scrambled form does, and the log is later sent to the Auditor.

## 7. The emergency account, sealed in two halves

The emergency account may act as the owner of the tables. It is used only for database upgrades and for restoring after an incident.

Do this with the Lab Manager and the Auditor both present, **before** section 8.
1. Run `sudo -u postgres psql -d cms`, then `\password cms_emergency`.
2. At the first question, the Lab Manager types the first half. The Auditor then types the second half. Then press Enter.
3. At the second question, they do the same again.
4. Neither sees the other's half.
5. Each writes down their own half, seals it in an envelope, signs across the seal and keeps it.

| Half | Held by | Envelope number | Sealed on | Signature |
|---|---|---|---|---|
| First | Lab Manager | | | |
| Second | Auditor | | | |

- After every use, set a new password in the same way and seal it again.
- To act as the owner, the signed-in account must first run `SET ROLE cms_owner;`.
- Every use raises a live alert. This is expected and is noted in the incident record. Alerts: **Not available yet (feature F6.6).**
- The requirements also say that the main server's **master password** is sealed in two halves. The documents do not say whether this is the emergency account or the operating system's administrator password. Confirm this before go-live.

## 8. Close the doors

### 8.1 The sign-in rules file
Find the file with `SHOW hba_file;`. Keep a `psql` session as `postgres` **open** in another window. You need it to undo a mistake and to run the checks in section 14.

Replace the **whole** file with these lines. Remove every other line, including the lines the package installed.

```
# TYPE    DATABASE   USER               ADDRESS                       METHOD
local     cms        cms_app                                          scram-sha-256
local     cms        cms_backup                                       scram-sha-256
local     cms        cms_emergency                                    scram-sha-256
hostssl   cms        cms_auditor_ro     <Auditor server address>/32   scram-sha-256  clientcert=verify-full
hostssl   postgres   cms_admin_<name>   <Super Admin computer>/32     scram-sha-256
```
- Add one `cms_admin_` line for each Super Admin.
- There is no line for `postgres` or `cms_owner`. Neither can sign in.

Check the file **before** you load it, from the open session:
```
SELECT line_number, type, database, user_name, address, auth_method, options, error
FROM pg_hba_file_rules;
```
Expected: one row for each line above, and the `error` column empty.

Then load it:
```
sudo systemctl reload postgresql
```

### 8.2 What this does not do
- A person with full control of Server 1 can change this file back. The system cannot stop that. The Auditor's checks are there to detect changes.
- Some operating system tools sign in to PostgreSQL as `postgres`. They stop working.
- Keep the operating system's administrator access to the named person.

## 9. Keys and certificates

Keys are files on disk. They are never put in the database, in a backup of the database or in the code.

| Key | Where | Rights | How it is made |
|---|---|---|---|
| Lock PIN key | Server 1 | The account that runs `cms-server` only; mode 0400 or 0600 | Exactly 32 random bytes; see below |
| One-time code (TOTP) key | Server 1 | Same | Loading it from a file: **Not available yet (feature F5.5)** |
| Auditor signing key | Auditor server only | The account that runs `cms-auditor` only; mode 0600 | `openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out auditor-signing.key`; its public half goes to Server 1 and the officers' computers |
| TLS keys | Section 5.1 | Mode 0600 | Section 5.1 |

Lock PIN key:
```
(umask 077; head -c 32 /dev/urandom > lockpin.key)
stat -c '%a %s %U' lockpin.key
```
Expected: `600 32` and the owner's account name. Then give the file to the account that runs `cms-server`.
- The file must be a real file, not a link.
- Keep a sealed copy of this key with the emergency account. If the key is lost, the stored lock PINs cannot be read.
- The documents do not say how to back up the one-time code key, or how to change any key.
- How the programs are told where each key is: **Not available yet (feature F5.5).**

Other items loaded at installation:
- The root certificate of the Controller of Certifying Authorities (CCA), and the certificate revocation lists, brought in on removable media. A way to load them: **Not available yet (feature F5.5).** Later updates as a two-person step: **Not available yet (feature F8.6).**
- Phase 2: the Auditor's public key and the verifier's fingerprint, printed on paper and signed. **Not available yet (feature F8.7).**

## 10. Evidence storage and the Auditor server

### 10.1 Write-once storage
- Use a storage mode in which **no one** can delete a file before its retention period ends. This includes the storage's own administrator.
- Retention period set on the storage (the organisation decides): ______________________
- In Phase 1 nothing is erased.
- Server 1 writes each file once. The Auditor server can only read.
- The program makes the file read-only and then gives it its final name with a second (hard) link. Ask the supplier whether the storage allows this in its write-once mode. Some storage locks a file as soon as it is made read-only.
- Device images stay on the laboratory's own storage. Only their fingerprint is in the ledger.
- Telling the program where the storage is: **Not available yet (feature F5.5).**
- Nightly copy to the second write-once store: **Not available yet (feature F7.7).**
- Nightly check of stored files: **Not available yet (feature F6.10).**

Checks, using a test file that may stay on the storage until its retention period ends:
1. Try to delete it as the storage administrator. Expected: refused.
2. Try to change it from Server 1. Expected: refused.
3. Try to write any file from the Auditor server. Expected: refused.

### 10.2 Auditor server
Done by the person for the Auditor server.
- Encrypted disk (section 2.1) and encrypted backups.
- Install PostgreSQL from the operating system's packages.
- Store `auditor.crt`, `auditor.key` and `ca.crt` (section 5.1).
- Make an empty database, then run `cms-auditor install -db <URL>` as the PostgreSQL superuser. It makes the tables and the account `cms_auditor`. Then set that account's password with `\password cms_auditor` in `psql`.
- Write the configuration file (JSON, mode 0600) with `listen`, `database`, `signing_key`, `tls_cert`, `tls_key`, `main_fingerprint` and `roots`.
  - `main_fingerprint` is the SHA-256 of the main server's certificate: `openssl x509 -in main.crt -outform DER | sha256sum`.
  - `roots` is a PEM file with the root certificates that officers' DSC certificates must lead to (the CCA root). Bring it on removable media. Only its owner may be able to change it (mode 0644 or 0600). This is not the `ca.crt` of section 5.1.
- The Auditor keeps its own certificate revocation lists, in its own database. A way to load them: **Not available yet (feature F5.5).** Until a current list is loaded, the Auditor marks every signed block "late", and a certificate that has been withdrawn is not found.
- Start it with `cms-auditor serve -config <file>`.
- A new certificate on either server must be entered on the other one before it is used (ADR-019).
- The Auditor's sign-in and screens: **Not available yet (feature F6.14).**
- The audit log: **Not available yet (feature F7.1).**
- Encrypted backup of the Auditor server: **Not available yet (feature F9.2).**

## 11. First users

The first accounts are made together, in one sitting. They are the first blocks of the ledger.

**Before you start**
- The first Super Admin, Lab Manager and Auditor are present, each with their own DSC token.
- Only these people and the installers can reach the server.

**Order of steps** (each step is signed with the DSC of the person who acts)
1. The Super Admin proposes their own record.
2. The Lab Manager proposes their own record.
3. The Super Admin proposes the Auditor.
4. The Lab Manager confirms the Auditor.
5. The Auditor confirms the Super Admin.
6. The Auditor confirms the Lab Manager. Installation ends here.

**Rules**
- Use one user ID and one certificate for each person.
- Make only these three kinds of record during installation.
- The Auditor checks the first blocks before the system is used.
- If a mistake is made and installation cannot end, throw away the database and start again. Do this only before go-live.
- Every later user is proposed and confirmed by two people.

**What is not built**
- The rules above are in the program. A screen or command to carry them out: **Not available yet (feature F5.6).**
- Signing with the token: the signing program is built; the pages that use it are **not available yet (feature F5.4)**.
- Setting each person's password and authenticator device: **Not available yet (feature F5.6).**

## 12. Officers' computers

- A web browser, on the internal network only.
- The token maker's driver (PKCS#11) for the officer's DSC token. Most officers use Windows.
- Install `ca.crt` so that the browser and the signing program trust the servers.
- Lock the screen when away. Officers take their token with them.
- The signing program: `cms-signer -driver <path of the token's driver> -origin https://<CMS address>`. It listens on 127.0.0.1 only, port 47615.
- Starting it by itself when the officer signs in to Windows: not decided yet.
- Checking the Auditor's receipts in the signing program: **Not available yet (feature F2.5, second part, with M6).**
- **Browser policy.** Chrome and Edge block the call from the web page to the signing program unless it is allowed. Allow it for the CMS address only, by group policy. The setting for calls to the officer's own computer is the narrowest one. Its name differs between browser versions (`LoopbackNetworkAllowedForUrls`, or the wider `LocalNetworkAccessAllowedForUrls`). **To check** against the policy list of the browser version you install; it has not been tried here.
- The signing program was tried in Chromium on Linux with a software token. It has not been tried with a real token or on Windows. Try each token model before the pilot.

## 13. Backups and restore (outline)

| What | How often | Where | State |
|---|---|---|---|
| Database, encrypted with a public key as it is made | Nightly | Backup store | **Not available yet (feature F9.2)** |
| Off-site copy of the backup | Weekly | A place away from the site | **Not available yet (feature F9.2)** |
| Evidence files | Nightly | Second write-once store | **Not available yet (feature F7.7)** |
| Auditor's signed checkpoint | Daily | Removable media kept by the Lab Manager | **Not available yet (feature F6.4)** |

- The private key that opens the backups is kept off the server, by the Lab Manager and the Auditor.
- **Known fault:** at present `cms_backup` cannot take a full backup. It has no right to read the table `sessions` or the numbering of two tables. A backup with `pg_dump` under this account stops with "permission denied". This must be fixed before F9.2.

**Restoring the main server**
1. Done by the person for the main server, inside a maintenance window opened and closed by the Auditor and the Lab Manager.
2. The emergency account is opened by the Lab Manager and the Auditor together.
3. Restore the backup and the key files.
4. A full check must match the Auditor's copy before work starts again.

- Maintenance windows, holds and release: **Not available yet (features F6.11 and F6.12).**
- The restore drill: **Not available yet (feature F9.2).**

**Restoring the Auditor server**
- The whole ledger is held until the Lab Manager and the Auditor sign the block count against the checkpoint on the removable media. **Not available yet (feature F6.16).**

## 14. Checks after installation

### 14.1 Database, from the open `postgres` session
Run these in the database `cms`.

**Settings**
```
SELECT name, setting FROM pg_settings WHERE name IN
('ssl','logging_collector','log_destination','log_connections','log_disconnections',
 'log_statement','log_file_mode','log_parameter_max_length','password_encryption',
 'listen_addresses') ORDER BY name;
```
Expected: the values of section 5.2.

**Accounts**
```
SELECT rolname, rolcanlogin, rolsuper, rolcreaterole FROM pg_roles
WHERE rolname LIKE 'cms\_%' ORDER BY rolname;
```
Expected: `cms_owner` cannot log in. All other `cms_` accounts can. None is a superuser or may create roles.

**Memberships**
```
SELECT r.rolname AS role, m.rolname AS member, a.inherit_option, a.set_option, a.admin_option
FROM pg_auth_members a
JOIN pg_roles r ON r.oid = a.roleid JOIN pg_roles m ON m.oid = a.member
WHERE m.rolname LIKE 'cms\_%' ORDER BY 1, 2;
```
Expected: `cms_owner` given to `cms_emergency` with inherit `f`, set `t`, admin `f`. `pg_monitor` given to each `cms_admin_` account with admin `f`. No other row.

**Tables and protection**
```
SELECT version, alg, sha256 FROM schema_migrations ORDER BY version;

SELECT c.relname, pg_get_userbyid(c.relowner) AS owner FROM pg_class c
WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r' ORDER BY 1;

SELECT c.relname, t.tgname FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
WHERE NOT t.tgisinternal ORDER BY 1, 2;
```
Expected:
- One row for each migration file of the release, each with `SHA-256`.
- Every table is owned by `cms_owner`.
- `ledger_blocks`, `receipts`, `revocation_lists`, `schema_migrations`, `files`, `case_files` and `item_secrets` each have an `_add_only` and a `_no_truncate` trigger.

Close the `postgres` session when all checks pass.

### 14.2 Sign-ins
Each command asks for a password where one is needed.

| # | From | Command | Expected result |
|---|---|---|---|
| 1 | Server 1 | `sudo -u postgres psql -d cms` | Refused: `no pg_hba.conf entry` |
| 2 | Server 1 | `psql -U cms_owner -d cms` | Refused: `no pg_hba.conf entry` |
| 3 | Server 1 | `psql -U cms_app -d cms -c "SELECT current_user"` | `cms_app` |
| 4 | Server 1 | `psql -U cms_app -d cms -c "DELETE FROM ledger_blocks WHERE false"` | Refused: `permission denied` |
| 5 | Server 1 | `psql -U cms_app -d cms -c "UPDATE ledger_blocks SET n = n WHERE false"` | Refused: `permission denied` |
| 6 | Auditor server | Command A below | `cms_auditor_ro` |
| 7 | Auditor server | Command A without `sslcert` and `sslkey` | Refused: `requires a valid client certificate` |
| 8 | Auditor server | Command A with `sslmode=disable` | Refused: `no pg_hba.conf entry` |
| 9 | Super Admin's computer | Command B below | Refused: `no pg_hba.conf entry` |
| 10 | Super Admin's computer | Command B with `dbname=postgres` | One row for `cms` with its size |

Command A:
```
psql "host=<Server 1 address> dbname=cms user=cms_auditor_ro sslmode=verify-full
  sslrootcert=ca.crt sslcert=auditor.crt sslkey=auditor.key" -c "SELECT current_user"
```
Command B:
```
psql "host=<Server 1 address> dbname=cms user=cms_admin_<name> sslmode=verify-full
  sslrootcert=ca.crt" -c "SELECT datname, pg_database_size(datname) FROM pg_stat_database WHERE datname = 'cms'"
```
- Do not test with the emergency account. Each use needs two people and raises an alert.

### 14.3 Log
```
ls -l <log directory>
```
Expected: `.csv` log files, owner `postgres`, rights `-rw-------`. Find the log directory with `SHOW data_directory;` and `SHOW log_directory;` **before** you close the `postgres` session.

### 14.4 Checks that cannot be run yet
| Check | State |
|---|---|
| Change a test row: an alert within 60 seconds | **Not available yet (features F6.3 and F6.6)** |
| The Super Admin is refused case records and their own activity log | **Not available yet (features F7.2 and F7.3)** |
| Release is refused when the Auditor cannot be reached | **Not available yet (feature F6.9)** |
| Restore drill | **Not available yet (feature F9.2)** |
| Pages respond in time under load | **Not available yet (feature F9.3)** |
| Administrator sessions are recorded | **Not available yet (feature F9.1)** |

## 15. Sign-off

Software version (commit): ______________________  Date of installation: ______________________

| # | Item | Done | Remarks |
|---|---|---|---|
| 1 | Form of names filled in (section 1.2) | [ ] | |
| 2 | Disks of both servers encrypted and checked | [ ] | |
| 3 | Auditor server backups encrypted | [ ] | |
| 4 | Firewall rules in place and tested; no outside network | [ ] | |
| 5 | PostgreSQL settings and sign-in rules checked | [ ] | |
| 6 | Emergency account sealed in two halves | [ ] | |
| 7 | Master password of the main server sealed in two halves | [ ] | |
| 8 | Keys in place with the right file rights; sealed copy of the lock PIN key | [ ] | |
| 9 | Write-once storage refuses deletion; retention period recorded | [ ] | |
| 10 | First users registered and first blocks checked by the Auditor | [ ] | |
| 11 | Checks of section 14 passed | [ ] | |
| 12 | Items still "Not available yet" listed and accepted | [ ] | |

| Role | Name | Signature | Date |
|---|---|---|---|
| Person for the main server | | | |
| Person for the evidence storage | | | |
| Person for the Auditor server | | | |
| Lab Manager | | | |
| Auditor | | | |
| Head of the facility | | | |
