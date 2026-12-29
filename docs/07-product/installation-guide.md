# Installation guide: two servers (Option 1)

This guide is for the people who install the Tamper-Evident Case Management System on the organisation's own servers.

## 0. Before you start

### 0.1 The system cannot be fully installed yet
**What can be installed now**
- The database of Server 1 (accounts, tables, rights).
- `cms-server` as a service: it serves the web pages, sign-in and sign-out, and sends every saved block to the Auditor server.
- `cms-auditor`, which receives the blocks, checks the main database against its own copy and watches the database log.
- `cms-server dblog` as a service, which sends the database log to the Auditor server.

- The first users, and each officer's first password and authenticator device, on both servers (section 11).

**What is still missing**
- Each missing step is marked where it belongs.

**Rules**
- Steps that need software which is not built are marked **"Not available yet"**, with the feature number from the plan.
- Do not use real case data until every "Not available yet" mark has been removed.

### 0.2 What has been tried
- The Auditor's pages and the release of a hold (section 10.2) were tried with the built programs, software tokens and test certificates on one machine. Not tried: a real token, two machines.
- The backups of both servers, the restore drill and a restore of the Auditor server (section 13) were tried with the built programs on three PostgreSQL 16 test servers on one machine.
- On 2026-12-24 the guide was followed again with the released programs, on one Linux computer. Each machine of the guide was a separate set of folders, processes and network, with systemd 255 running its own services, PostgreSQL 16, the shipped units and the example firewall rules. Software tokens stood in for DSC tokens. Followed: sections 2.3, 3 to 11, 13 (backups, nightly jobs, drill, `filerestore`, checkpoint, restore of the main server), 14 and 6.4, a first case up to receipt by the analyst, and restarts after the processes were killed in the middle of work.
- A maintenance window was tried with the built programs, software tokens and two PostgreSQL 16 servers on one machine: an update with one added migration inside a window, and a seal number changed inside a second window, which the check after it found. Not tried: the steps of section 6.4 with the shipped units, and a restore inside a window.
- Putting back the records that a restored backup lacks (section 13, steps 6 to 8) was tried with the built programs and software tokens on one computer, with one PostgreSQL 16 server for both databases. Not tried: two machines, the shipped units and the accounts `cms` and `cms-auditor`.
- **Not tried:** real machines and a real restart, encrypted disks, the write-once storage and its mounting, a restore of the Auditor server and the release of a hold in this run, the time service with a clock being set, and the officers' computers (Windows, a real token, the browser's group policy).
- The access gateway of section 15 was tried with `make test-gateway` on one Linux computer: each machine was a separate network, with the shipped files, and the real `sshd`, `sudo`, `nftables` and PostgreSQL. **Not tried:** separate machines, real accounts made with the commands of section 15, the systemd units of the gateway, a storage appliance, hardware Option 1.
- This guide has **not** yet been followed on clean, separate machines. Do that before go-live, with section 16.
- The units of the services and of the nightly jobs give each program few rights. They were checked with `systemd-analyze verify` and `systemd-analyze security --offline=true`, **not run** under systemd with these rights. If a unit fails to start, read `journalctl -u <unit>` and report it.

### 0.3 What you need
| Item | Purpose |
|---|---|
| Server 1 | Application, database and ledger |
| Access gateway | The only way in for administrators (section 15). A small machine of its own is best; in Option 1 it runs on Server 1 |
| Auditor server | A separate machine. It keeps its own copy of every block and checks the ledger. It is the clock for all servers |
| Write-once storage (NAS) | Evidence files |
| Second write-once store | Nightly copy of the evidence files |
| Backup store, and a place off site | Encrypted database backups |
| Removable media | Daily copy of the Auditor's checkpoint |
| Build computer | To build the programs (section 4) |
| One DSC token for each officer and administrator | Class 3 Digital Signature Certificate |

- The servers run Linux. The documents do not name a distribution. The file paths in this guide come from PostgreSQL itself.
- The system uses no outside network and no cloud service.

## 1. Who looks after each server

### 1.1 Rules
- **Main server:** one named person. This person also carries out database upgrades and restores, inside a maintenance window, and runs the restore drill.
- **Evidence storage:** one named person.
- **Auditor server:** one named person from outside the laboratory's IT staff. This person has no account in the system.
- One person does not look after both the main server and the storage: that person could change both.
- **Disk passphrases, the CA key and the renewal of certificates:** two named persons, with a sealed copy in a safe.
- The person for the main server does not hold the emergency account. Upgrades and restores need the Lab Manager and the Auditor to open it (section 7).
- The person for the Auditor server is not the same as the **Auditor**. The Auditor is a user of the system.
- To replace the Auditor, three people are needed: the Super Admin, the Lab Manager and the person for the Auditor server.
- The two servers share no passwords, keys or administrator accounts.

### 1.2 People for the daily work
Name these people before go-live.
- **Two Auditors**, so that one is always there. The Auditor confirms an acting Lab Manager, signs the release of a hold and signs maintenance windows.
- **One named person of the IT staff** brings the lists of cancelled DSCs every week. The Super Admin loads them and the Lab Manager confirms (user guide, "New list of cancelled certificates"). The same files also go to the Auditor server (section 10.2).
- **A broken record** (a hold after a change outside the system) is investigated by the Lab Manager and the Auditor together.

### 1.3 Form of names
| Post | Name | Designation and office | Date from | Signature |
|---|---|---|---|---|
| Person for the main server | | | | |
| Person for the evidence storage | | | | |
| Person for the Auditor server (outside the laboratory's IT staff) | | | | |
| Lab Manager | | | | |
| Auditor | | | | |
| Second Auditor | | | | |
| Person of the IT staff who brings the lists of cancelled DSCs | | | | |
| Super Admin | | | | |
| Certificates and disk passphrases, first person | | | | |
| Certificates and disk passphrases, second person | | | | |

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
- Set the Auditor server as the only time source of Server 1, the storage and the gateway.
- Every month, from the 1st to the 7th, the Auditor compares the Auditor server's clock with Indian Standard Time and records it. On the Auditor server's pages, open **Time comparison**:
  1. Write where the time was read, for example the name of the time signal that the laboratory uses. The system does not prescribe a source. The system has no outside connection, so a person reads it.
  2. Write the time read there, and at the same moment select **Note the server time now**.
  3. Select **Sign with DSC and record**. A difference of more than 60 seconds raises an alert. If no record is made by the 7th, an alert is raised.
- The system also compares the two clocks every minute. A difference of more than 60 seconds is stored as an alert on the Auditor server.
- The clock of the storage is not measured by the system.

One way is `chrony`, from the distribution's packages (it takes the place of `systemd-timesyncd`). Remove the `pool` and `server` lines of `/etc/chrony/chrony.conf` on each machine, then add:

| Machine | Lines |
|---|---|
| Auditor server | `local stratum 10` and `allow <Server 1 address>` (one `allow` line for each machine that takes the time) |
| Server 1, storage, gateway | `server <Auditor server address> iburst` |

Then `sudo systemctl restart chrony`. On Server 1, `chronyc sources` must show the Auditor server with `^*` in front.

## 3. Network rules

- No server, storage or officer's computer of this system connects to an outside network.
- Everything not listed below is refused by the firewall, incoming and outgoing. On a storage appliance this depends on its own settings.
- The system's own programs and PostgreSQL use TLS on the network.
- **The evidence files are not covered by this.** The programs read and write them in a folder. What crosses the network is the file service of the storage, and NFS 4 as usually mounted does not encrypt it. A person who can listen on the network can then read the files.
- **The laboratory must encrypt that traffic** (NFR-SEC-02): use an encryption that the storage offers, for the storage and the second store, on Server 1 and on the Auditor server. For NFS this is RPC-with-TLS (`xprtsec=tls`) or Kerberos with privacy (`sec=krb5p`). Both need settings that this guide does not give. Neither was tried with this system. Until it is in place, this requirement is not met.
- Time (NTP) crosses the network unencrypted. The gateway's sessions are encrypted by SSH.

| From | To | What for |
|---|---|---|
| Officers' computers (browser) | Server 1 | The web application, over HTTPS |
| The Auditor's computer (browser) | Auditor server, the port of `screens_listen` | The Auditor's own pages, over HTTPS |
| Officers' computers (signing program) | Auditor server, port of `officers_listen` | Receipts of the records the officer signed, release blocks and mismatch alerts, using the officer's DSC certificate |
| Server 1 | Auditor server | Blocks, receipts, holds, events, alerts. Both sides prove who they are with certificates |
| Server 1 (`cms-dblog`) | Auditor server, port of `dblog_listen` | The database log, with a certificate of its own (section 10.4) |
| Auditor server | Server 1 | Adding system blocks (HTTPS) |
| Auditor server | Server 1, PostgreSQL | Checks, as `cms_auditor_ro`, read only |
| Server 1 | Evidence storage | Writing evidence files once |
| Server 1 | Second store | The nightly copy of the files |
| Server 1 and Auditor server | Backup store, if it is on another machine | The nightly backups, each server into its own export (section 13) |
| Auditor server | Second store | Nightly file check, read only |
| Auditor server | Evidence storage | Nightly file check, read only |
| Administrators' computers | Gateway, SSH | The only way to the servers and the database (section 15) |
| Gateway | Server 1 and storage, SSH; Server 1, PostgreSQL | Recorded sessions; health figures for the Super Admin |
| Gateway | Auditor server, port of `gateway_listen` | The recordings of the sessions |
| Server 1, storage and gateway | Auditor server | Time |

- PostgreSQL uses port 5432 unless you change it. The ports of the two programs are set in their configuration files (`listen`).
- The Auditor opens the Auditor server's pages from a computer on the internal network. The documents do not say which one. Decide this, and allow only that computer to reach the port of the pages.
- The documents do not say which machine copies files to the second store, or writes the backups. In this guide Server 1 does both (sections 10.5 and 13).

**Example rules** are in `firewall/` of the release (`deploy/firewall/` in the source), for `nftables`: `server1.nft` and `auditor.nft`. On each of the two servers:
1. Copy the file to `/etc/nftables.conf`. Replace the example addresses at the top with the site's own.
   - **On Server 1, until section 11.3 is finished,** set `officers` to the address of **one** computer: the one of section 11. The pages of installation need no sign-in. Section 11.4 opens the officers' network.
2. Check it, then load it at every start:
```
sudo nft -c -f /etc/nftables.conf
sudo systemctl enable --now nftables
sudo nft list ruleset
```
- They refuse everything that is not in the table, in both directions, on the server itself. The console is how you look after the server. SSH comes only with the gateway (section 15).
- The port for the storage in the examples is the one of NFS 4. Change it for your storage.
- The examples open **one** storage address. If the second store or the backup store is another machine, add a line for it to `chain output` of each server that uses it. Without that line the nightly jobs and the file check fail.
- The ports of the Auditor server in the examples are those of section 10.2 (8445, 8446 and 8448) and of section 10.4 (8449).

Check: from each machine, try a connection that is not in the table. Expected: refused.

## 4. Build the programs

- Build on a separate computer. Carry the result to the servers on removable media.
- In a clean copy of the release, run `make release`. It puts the files in `dist/`.
- The build computer needs `git`, `make`, a C compiler, Go and Node.js, and it must be able to fetch the Go modules and npm packages that `server/go.sum` and `web/package-lock.json` name. It is the only computer that needs this.

| In `dist/` | Goes to |
|---|---|
| `cms-server`, `web/` | Server 1 |
| `cms-auditor`, `web-auditor/` (the Auditor's pages) | Auditor server |
| `cms-signer` (for the build computer's system) | Officers' computers (not Windows) |
| `windows/` (only with `make release-windows`): `cms-setup.exe`, `cms-signer.exe` | Officers' Windows computers (section 12) |
| `systemd/` | The units of the services and of the nightly jobs (sections 10 and 13) |
| `firewall/` | Example firewall rules of both servers (section 3) |
| `cms-verify`, `cms-verify.exe` | Courts and defence experts, with a court package |
| `gateway/` | The gateway, and the settings it needs on the servers (section 15) |
| `VERSION`, `SHA256SUMS` | With the files |

- `make release` stops when the copy has changes that are in no commit. `VERSION` must not end in `-dirty`.
- **The release paper.** `SHA256SUMS` travels with the programs, so whoever exchanges a program can exchange the list too. Its own fingerprint therefore goes on paper. On the build computer, after `make release` (or `make release-windows`):
```
sha256sum dist/SHA256SUMS
sha256sum dist/windows/SHA256SUMS     # only with make release-windows
```
  Print the form below, sign it, and hand it over apart from the removable media.

| Release paper | Entry |
|---|---|
| Version (the line in `VERSION`) | |
| SHA-256 of `SHA256SUMS` | |
| SHA-256 of `windows/SHA256SUMS`, if built | |
| Built by: name, signature, date | |
| Checked on Server 1 by: name, signature, date | |
| Checked on the Auditor server by: name, signature, date | |

- On each server, after copying, the person of that server runs `sha256sum SHA256SUMS` in the folder that holds the copy. All 64 characters must be those of the signed paper. If not, use nothing from the media.
- Then: `sha256sum -c SHA256SUMS --ignore-missing`, in the same folder. Expected: `OK` on every line. Keep the signed paper with the installation record.
- The programs live in `/opt/cms/`. The service accounts must be able to read them, so do not copy them with a restrictive `umask`. On Server 1, from the folder that holds the copy:
```
sudo install -d -m 0755 /opt/cms
sudo install -m 0755 cms-server /opt/cms/
sudo cp -r web /opt/cms/
sudo install -m 0644 VERSION /opt/cms/
sudo chmod -R a+rX /opt/cms
```
- On the Auditor server the same, with `cms-auditor` and `web-auditor`.
- For officers on Windows run `make release-windows` instead. It does the same and adds `dist/windows/`. It needs a C compiler for Windows (MinGW-w64). The Windows programs were built on Linux; they have not been run on Windows.

## 5. PostgreSQL on Server 1

Install PostgreSQL 16 from the operating system's packages, carried in without an outside network. The search needs the extension `pg_trgm`, which is part of PostgreSQL. On systems of the Red Hat family it is in the package `postgresql-contrib`: carry that in too.

### 5.1 Certificates for network encryption
The documents require TLS. They do not say who issues the certificates. This is one way: the organisation's own certificate authority, on an offline computer (the CA computer).

**A private key never leaves the computer that made it.** Each server makes its own keys. Only the certificate requests (`.csr`) go to the CA computer, and only certificates (`.crt`) come back. Neither is secret. Replace `<days>`, `<Server 1 address>` and `<Auditor server address>`.

1. **On the CA computer**, make the authority:
```
umask 077
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -days <days> \
  -keyout ca.key -out ca.crt -subj "/CN=CMS internal CA"
```
2. **On Server 1**, as the administrator (`sudo -i`, then `mkdir -m 0700 /root/cms-keys` and `cd /root/cms-keys`):
```
umask 077
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout server.key -out server.csr -subj "/CN=Server 1"
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout main.key -out main.csr -subj "/CN=Server 1 web"
```
3. **On the Auditor server**, in the same way:
```
umask 077
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout auditor.key -out auditor.csr -subj "/CN=cms_auditor_ro"
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout auditor-server.key -out auditor-server.csr -subj "/CN=Auditor server"
```
4. The person of each server carries its two `.csr` files to the CA computer. **On the CA computer**, first read the name in each request. It must be the name typed above: `openssl req -in <file>.csr -noout -subject -verify`. Then sign:
```
printf 'subjectAltName=IP:<Server 1 address>\n' > server.ext
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -extfile server.ext -out server.crt

printf 'extendedKeyUsage=clientAuth\n' > auditor.ext
openssl x509 -req -in auditor.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -extfile auditor.ext -out auditor.crt

printf 'subjectAltName=IP:<Server 1 address>\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth,clientAuth\n' > main.ext
openssl x509 -req -in main.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -extfile main.ext -out main.crt

printf 'subjectAltName=IP:<Auditor server address>\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\n' > auditor-server.ext
openssl x509 -req -in auditor-server.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -extfile auditor-server.ext -out auditor-server.crt

openssl verify -CAfile ca.crt server.crt auditor.crt main.crt auditor-server.crt
```
Expected from the last command: `OK` for each of the four files.
- If officers reach Server 1 by a name, write `DNS:<name>` in place of `IP:<Server 1 address>` in `main.ext`.

5. Carry back: `ca.crt`, `server.crt` and `main.crt` to `/root/cms-keys` on Server 1; `ca.crt`, `auditor.crt` and `auditor-server.crt` to a folder `/root/cms-keys` on the Auditor server.

| File | Goes to | Rights |
|---|---|---|
| `ca.key` | Kept off both servers, sealed | Owner only |
| `ca.crt` | Server 1, Auditor server, officers' computers | May be read by all |
| `server.crt`, `server.key` | Server 1, for PostgreSQL | Key: owner `postgres`, mode 0600 |
| `auditor.crt`, `auditor.key` | Auditor server only, to sign in to the database of Server 1 | Key: the account that runs `cms-auditor`, mode 0600 |
| `main.crt`, `main.key` | Server 1, for `cms-server`: the web pages and the connection to the Auditor server | Key: the account that runs `cms-server`, mode 0600 |
| `auditor-server.crt`, `auditor-server.key` | Auditor server, for `cms-auditor` | Key: the account that runs `cms-auditor`, mode 0600 |

On Server 1, put the files for PostgreSQL in a folder of their own (`<path>` in section 5.2), from `/root/cms-keys`:
```
sudo install -d -m 0755 /etc/cms-postgresql
sudo install -m 0644 ca.crt server.crt /etc/cms-postgresql/
sudo install -o postgres -g postgres -m 0600 server.key /etc/cms-postgresql/
```
- The other files are put in place in sections 10.2 and 10.3.

- `umask 077` makes every file readable by its owner only, the certificates too. A certificate is not secret. On each server give the certificates (`.crt`) mode 0644, so that the program that needs one can read it: `chmod 644 *.crt`.
- The name in `auditor.crt` must be exactly `cms_auditor_ro`.
- The two servers know each other by these certificates (ADR-019):
  - `auditor_fingerprint` in the configuration of `cms-server` is the fingerprint of **`auditor-server.crt`**, not of `auditor.crt`: `openssl x509 -in auditor-server.crt -outform DER | sha256sum`.
  - `main_fingerprint` in the configuration of `cms-auditor` is the fingerprint of **`main.crt`**: `openssl x509 -in main.crt -outform DER | sha256sum`.
- Note when each certificate ends. The documents do not say how certificates are renewed.

### 5.2 Settings
Find the settings file with `SHOW config_file;`. Set these lines, then restart PostgreSQL with `sudo systemctl restart postgresql`. `<path>` is `/etc/cms-postgresql` (section 5.1).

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
log_directory = '/var/log/cms-postgresql'
log_filename = 'postgresql-%Y-%m-%d_%H%M%S.log'
log_truncate_on_rotation = off
log_file_mode = 0640
log_parameter_max_length = 0
log_timezone = 'UTC'
lc_messages = 'C'
```

**Start after the network.** PostgreSQL now listens on the server's own address. If it starts before that address is set, it stops with `could not create any TCP/IP sockets`, and everything waits. Make it wait for the network:
```
sudo mkdir -p /etc/systemd/system/postgresql@.service.d
printf '[Unit]\nWants=network-online.target\nAfter=network-online.target\n' | sudo tee /etc/systemd/system/postgresql@.service.d/cms.conf
sudo systemctl daemon-reload
```
This is for the Debian and Ubuntu packages. Check it with a restart of the machine before go-live.

**Before the restart**, make the account that sends the log, and the log folder:
```
sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin cms-dblog
sudo install -d -o postgres -g cms-dblog -m 2750 /var/log/cms-postgresql
```
- PostgreSQL writes the files. The group `cms-dblog` can only read them. The `2` in `2750` gives each new file this group.
- Put no other account in the group `cms-dblog`, and not the account of `cms-server`.
- The folder is outside the data folder, so that nobody needs a right on the database files.
- If the system uses SELinux or AppArmor, PostgreSQL may need a rule to write there. **Not tried.**

- The log lines are the source of the live alert. Do not change them.
- `log_parameter_max_length = 0` keeps the values typed by officers out of the log. Without it the log would hold case content.
- `log_timezone` and `lc_messages` matter too: the Auditor reads the time as UTC and the messages in English.
- The file names must sort by date and time, and a file must never be written over. Do not use names by weekday.
- The log grows with use. Watch the free disk space. A file may be removed when a newer file exists and `cms-server dblog` has been running since; a file it had not finished is reported as an alert.
- The log is sent to the Auditor by the service of section 10.4.

**Connections.** PostgreSQL takes a fixed number of connections at a time (`max_connections`, 100 as installed, 3 of them kept for the superuser). Do not set it below 100. The system limits its own share:

| Who | Most connections |
|---|---|
| `cms-server`, as `cms_app` | 40 |
| The Auditor server, as `cms_auditor_ro` | 10 |
| Each Super Admin's account | 5 |

- The rest is left for the backup job, the copy to the second store and the emergency account.
- With more than five Super Admins, raise `max_connections` by 5 for each further one.
- The Auditor server holds at most 40 connections to its own database. Leave its `max_connections` at 100 or more.
- When all of its connections are busy, a server makes the next request wait.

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
- At installation both are run once, as the operating system account `postgres`, **before** section 8. Put `cms-server` where that account can run it, for example `/opt/cms/`.

```
sudo -u postgres /opt/cms/cms-server bootstrap -db "host=/var/run/postgresql dbname=cms"
sudo -u postgres /opt/cms/cms-server migrate   -db "host=/var/run/postgresql dbname=cms"
```
- Expected: each command ends without a message. Exit code 1 and a message means nothing is to be trusted until it is solved.
- Both are safe to run again.
- `bootstrap` also lets `cms_app` make temporary tables, which the check of a case needs. It is run again at each software update (section 6.4).
- The path `/var/run/postgresql` is the one of PostgreSQL's packages on many systems. Check it with `SHOW unix_socket_directories;`.

**A later software update** is described in section 6.4.

| Account | Used by |
|---|---|
| `cms_owner` | Nobody. It owns the tables |
| `cms_app` | `cms-server` on Server 1. It starts as no other account |
| `cms_auditor_ro` | The Auditor server |
| `cms_backup` | The backup job on Server 1 |
| `cms_emergency` | The Lab Manager and the Auditor together |

- If bootstrap reports "unexpected account memberships", someone gave a system account extra rights by hand. Find out who and why. Remove the rights, then run it again.

### 6.2 The Super Admin's database account
Make one account for each Super Admin. Use a lower-case name in place of `<name>`.
```
sudo -u postgres psql -d cms -c "CREATE ROLE cms_admin_<name> LOGIN CONNECTION LIMIT 5" \
  -c "GRANT cms_health TO cms_admin_<name>"
```
- Run `bootstrap` first. It makes the role `cms_health` and the function `cms_health()`.
- The account may hold 5 connections at a time (section 5.2). `bootstrap` sets this limit again on every run.
- Give it nothing else: no role attribute and no right of its own. `bootstrap` stops if it finds one.
- This account sees health figures only. It cannot connect to the database `cms` at all. It connects to the database `postgres` and runs:
```
SELECT * FROM public.cms_health();
```
| Figure | Meaning |
|---|---|
| `database_bytes` | Size of the system's database |
| `connections` | Client sessions on the server now |
| `connections_limit` | The most sessions allowed |
| `uptime_seconds` | Time since PostgreSQL started |

- **An installation made before this release:** `bootstrap` takes `pg_monitor` away from the accounts. Give each one `cms_health` with the `GRANT` line above.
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

### 6.4 Updating to a new release
Done in a maintenance window, with the person for the main server, the person for the Auditor server, the Lab Manager and the Auditor. Nobody works in the system meanwhile.

**The maintenance window.** Without it, an update can raise alerts and put the whole ledger on hold.
- Before step 3, while both servers run: on the Auditor server's pages open **Maintenance**, write what the work is for, who does it, the versions or migrations, the planned start and the planned end (at most 4 hours later), and sign (the Auditor who writes the plan signs it). Then the Lab Manager ticks and signs on the main server, before the planned start. Both pages then show the window.
- Start step 3 after the planned start. From then on no case action can be saved, and the main server is not compared with the Auditor's copy. Everything else is still checked.
- Keep this order: **Auditor server first**, then Server 1. If a release changes a table and only Server 1 is updated, no check matches.
- After step 7, close the window: the Auditor selects **Sign the end of the window with DSC**, then the Lab Manager signs on the main server. Without this it ends by itself at the planned end.
- A full check then runs at once. The page **Maintenance** shows **Full check matched** with a time. If it does not, a difference is alerted and held as at any other time.
- `bootstrap` of step 5 is run as the PostgreSQL superuser. It raises command alerts also inside a window.
- If a case is on hold when the planned start comes, the window does not start. Do not update; settle the hold first.
- After the window, **Maintenance** shows the commands that the emergency account ran inside it. Read them.
- A command shown as **Not fully readable** must be explained by the person who ran it. The commands of an update are not marked so. A command typed by hand that is longer than is kept also raises an alert inside the window.
- A release that first brings the maintenance window cannot use it: update the Auditor server, then open the window, then update Server 1.

1. Build the release (section 4), carry it to the servers and check `SHA256SUMS` against the signed release paper of this release (section 4). Run the commands below in the folder that holds the copy.
2. **Back up both servers** (section 13): `sudo systemctl start cms-filecopy cms-backup` on Server 1, `sudo systemctl start cms-auditor-backup` on the Auditor server. See that no unit failed.
3. **Auditor server first.** Stop, put the new program in place, prepare its database, start:
```
sudo systemctl stop cms-auditor cms-auditor-backup.timer
sudo install -m 0755 cms-auditor /opt/cms/
sudo rm -r /opt/cms/web-auditor && sudo cp -r web-auditor /opt/cms/
sudo install -m 0644 VERSION /opt/cms/ && sudo chmod -R a+rX /opt/cms
sudo cp systemd/cms-auditor.service systemd/cms-auditor-backup.service systemd/cms-auditor-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo -u postgres /opt/cms/cms-auditor install -db "host=/var/run/postgresql dbname=cms_auditor"
sudo systemctl start cms-auditor cms-auditor-backup.timer
journalctl -u cms-auditor -n 20
```
4. **Server 1.** Stop and put the new programs in place:
```
sudo systemctl stop cms-server cms-dblog cms-filecopy.timer cms-backup.timer
sudo install -m 0755 cms-server /opt/cms/
sudo rm -r /opt/cms/web && sudo cp -r web /opt/cms/
sudo install -m 0644 VERSION /opt/cms/ && sudo chmod -R a+rX /opt/cms
sudo cp systemd/cms-server.service systemd/cms-dblog.service systemd/cms-filecopy.service systemd/cms-filecopy.timer systemd/cms-backup.service systemd/cms-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
```
Your drop-ins stay. A newer `cms-server.service` can ask systemd for a new folder, for example `/var/lib/cms-uploads` for large files (section 10.3).

5. **Run `bootstrap` again.** It needs the PostgreSQL superuser, which section 8 closed. Open it for this one command, at the console, and close it again:
```
H=$(sudo sh -c 'ls /etc/postgresql/*/main/pg_hba.conf')     # the file of `SHOW hba_file;`
sudo sed -i '1i local all postgres peer' "$H" && sudo systemctl reload postgresql
sudo -u postgres /opt/cms/cms-server bootstrap -db "host=/var/run/postgresql dbname=cms"
sudo sed -i '1d' "$H" && sudo systemctl reload postgresql
sudo -u postgres psql -d cms -c "SELECT 1"      # must be refused again
```
This raises alerts on the Auditor server. Note the time and the names of those present.

6. **Change the tables**, as `cms_emergency` (section 7):
```
read -rsp 'Password: ' PGPASSWORD; export PGPASSWORD      # each types their half, then Enter
/opt/cms/cms-server migrate -db "host=/var/run/postgresql dbname=cms user=cms_emergency"
unset PGPASSWORD
```
   Run `unset PGPASSWORD` also when a command above failed. Keep the word `Password:` in the first line: without it, a recorded session (section 15) would keep the halves in clear text.
7. Check, then start:
```
sudo -u cms /opt/cms/cms-server check -config /etc/cms/cms-server.json
sudo systemctl start cms-server cms-dblog cms-filecopy.timer cms-backup.timer
journalctl -u cms-server -u cms-dblog -n 20
```
8. Run the checks of section 14.1. Then set a new password for the emergency account and seal it again (section 7, "Renewing the password").
9. Put the new `cms-signer` on each officer's computer.
10. **With the access gateway (section 15),** update its copy of `cms-server` too, on the gateway:
```
sudo systemctl stop cms-gatewaylog
sudo install -m 0755 cms-server /opt/cms/
sudo systemctl start cms-gatewaylog
```

- `cms-server` does not start on a database that is not up to date. A release may add entries to a configuration file: the program names a missing entry.
- There is no step back to the release before. If an update fails, restore the backups of step 2 (section 13).
- Ledgers from versions before 1.0 are not supported, and from the first real ledger on, a new stricter rule needs a mark in the record or a starting point.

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

- After every use, set a new password and seal it again (below).
- To act as the owner, the signed-in account must first run `SET ROLE cms_owner;`.
- Every use raises a live alert. This is expected and is noted in the incident record.
**Renewing the password.** `sudo -u postgres psql` is closed (section 8), so the account sets its own new password. The Lab Manager and the Auditor do this together at the console of Server 1, after every window, restore or other use. Take the two halves out of their envelopes.
1. If `PGPASSWORD` was set in this shell, run `unset PGPASSWORD`.
2. Sign in:
```
psql -U cms_emergency -d cms
```
3. At `Password for user cms_emergency:`, the Lab Manager types the **old** first half. The Auditor then types the old second half. Press Enter.
4. At `cms=>`, type `\password`.
5. At `Enter new password for user "cms_emergency":`, the Lab Manager types a **new** first half. The Auditor then types a new second half. Press Enter.
6. At `Enter it again:`, they type the same two new halves. Then type `\q`.
7. Before sealing, sign in once with the new halves, each from their own note:
```
psql -U cms_emergency -d cms -c "SELECT current_user"
```
Expected: `cms_emergency`. The old halves no longer work.

8. Each seals the new half as above. Destroy the old envelopes. Write the new envelope numbers in the register.

- Each sign-in raises an alert, as every use does. Note it in the record of the window or incident.
- If the new password does not work, open the superuser with the two `sed` lines of section 6.4, step 5, run `\password cms_emergency` in `sudo -u postgres psql -d cms`, and close it again. Check that it is closed.
- While `PGPASSWORD` holds the password in a shell, the person whose shell it is can read both halves. So always run `unset PGPASSWORD`, also after a command that failed, and renew the password after every window or restore.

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
hostssl   postgres   cms_admin_<name>   <gateway address>/32          scram-sha-256
```
- Add one `cms_admin_` line for each Super Admin. `<name>` is also the person's account on the gateway (section 15). The Super Admin's computer itself cannot sign in.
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
- On Debian and Ubuntu, the package's own start script tries to sign in as `postgres` after each start of PostgreSQL, about ten times, to see that the server answers. PostgreSQL starts all the same, a few seconds later. Each refused try is an **alert** on the Auditor server once section 10.4 runs. So every start or restart of PostgreSQL on Server 1 gives a group of such alerts (`postgres`, from `[local]`, refused). Check that the time is that of a start you know of, and note it.
- Do not point a monitoring tool, or `pg_isready`, at the database of Server 1. Asked while PostgreSQL starts, it is refused, the log records this under the account that asked, and the Auditor raises a command **alert** for that account. Watch the service with `systemctl is-active` (section 14.6) and the page **System health**.
- Keep the operating system's administrator access to the named person.

## 9. Keys and certificates

Keys are files on disk. They are never put in the database, in a backup of the database or in the code.

Make each key on the server that uses it, in the folder `/root/cms-keys` of section 5.1, which only the administrator can read. Sections 10.2 and 10.3 copy them into place. Remove the folder as section 11.4 says, once the sealed copies are made.

| Key | Where | Rights | How it is made |
|---|---|---|---|
| Lock PIN key | Server 1 | The account that runs `cms-server` only; mode 0400 or 0600 | Exactly 32 random bytes; see below |
| One-time code (TOTP) key | Server 1 | Same | Exactly 32 random bytes, a **different** key; see below |
| One-time code (TOTP) key of the Auditor | Auditor server only; the entry `totp_key` | The account that runs `cms-auditor` only; mode 0400 or 0600 | Exactly 32 random bytes, **not** the key of Server 1; see below |
| Auditor signing key | Auditor server only | The account that runs `cms-auditor` only; mode 0600 | See below; its public half goes to Server 1 and the officers' computers |
| TLS keys | Section 5.1 | Mode 0600 | Section 5.1 |

On Server 1:
```
(umask 077; head -c 32 /dev/urandom > lockpin.key; head -c 32 /dev/urandom > totp.key)
stat -c '%a %s %U %n' lockpin.key totp.key
```
Expected: `600 32`, the owner's account name and the file name, for each. Then give both files to the account that runs `cms-server` (made in section 10.3, step 1).

On the Auditor server:
```
(umask 077; openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out auditor-signing.key)
openssl pkey -in auditor-signing.key -pubout -out auditor-signing.pub
```
Carry only `auditor-signing.pub` to Server 1.

Also on the Auditor server, if the Auditor's pages are used (section 10.2):
```
(umask 077; head -c 32 /dev/urandom > auditor-totp.key)
```

- Each key file must be a real file, not a link.
- **Private keys stay on the server that made them.** Only `.csr`, `.crt` and `.pub` files go on removable media. Section 11.4 removes the folders `/root/cms-keys`. The sealed copies named below are the only copies kept elsewhere.
- Keep a sealed copy of the lock PIN key with the emergency account. If it is lost, the stored lock PINs cannot be read.
- If the one-time code key is lost, no officer can sign in until each authenticator is set up again.
- Keep a sealed copy of the Auditor's one-time code key. It is **not** in the Auditor's backup. Without it the Auditor cannot sign in after a restore, and nothing can yet set the account up again.
- The documents do not say how to back up the one-time code key of Server 1, or how to change any key other than the Auditor signing key (section 9a).

**Keys of the database backups**
A server holds only the key that locks its backup. The key that opens it is kept off the servers. **Each server has its own pair.** One key then never opens the backups of both.

| Pair | Public key, on the server | Private key, off the servers |
|---|---|---|
| Server 1 | `/etc/cms-backup/backup-server1.pub` | `backup-server1.key` |
| Auditor server | `/etc/cms-auditor-backup/backup-auditor.pub` | `backup-auditor.key` |

The Lab Manager and the Auditor make both pairs on the CA computer (section 5.1), which is offline. They work directly on an encrypted removable medium, so that no private key is written to the computer's disk:
```
cd <folder on the first encrypted medium>
(umask 077; openssl genpkey -algorithm X25519 -out backup-server1.key)
(umask 077; openssl genpkey -algorithm X25519 -out backup-auditor.key)
openssl pkey -in backup-server1.key -pubout -out <folder on the carrying medium>/backup-server1.pub
openssl pkey -in backup-auditor.key -pubout -out <folder on the carrying medium>/backup-auditor.pub
cp -p backup-server1.key backup-auditor.key <folder on the second encrypted medium>/
```
- Carry only the two `.pub` files to the servers: `backup-server1.pub` to Server 1, `backup-auditor.pub` to the Auditor server. Do not copy the public key of one server to the other.
- Unmount each encrypted medium. Seal each one in an envelope. The Lab Manager and the Auditor sign across the seal. Only these two know the passphrase of the media.
- The second envelope is kept in another building.
- To use a key (restore or drill), both are present. After the use they seal the medium again and write the new envelope number.
- **If a private key is lost, no backup of that server can be opened.** There is no other way in.
- `backup-open` and `restore-drill` refuse a key file that others than its owner can use. Removable media that shows every file as readable by all (FAT, exFAT) must be mounted so that only its owner can read it.
- The documents do not yet fix the places and the holders (question Q16). Write them here:

| Copy | Envelope number | Held by | Place | Date |
|---|---|---|---|---|
| First | | | | |
| Second | | | | |

**Root certificates and lists of cancelled DSCs (on Server 1)**
- `root_certs` is one PEM file with the root certificate of the Controller of Certifying Authorities (CCA). Bring it on removable media. It holds certificates and nothing else. Only its owner may be able to change it (mode 0644 or 0600). This is not the `ca.crt` of section 5.1.
- **Each officer's token must hold the certificate of every authority between the officer's certificate and the root**, besides the officer's own. The server is given the root only. It need not be on the token. Check this with the first token of each authority.
- `crl_dir` is a folder with the lists of cancelled DSCs: files ending `.crl`, in DER form. It must hold the current list of each authority that issued an officer's DSC. Put the list of the root authority (CCA) in as well: without it a cancelled issuing authority is not noticed, and the log warns of this. Other files are not read.
  - A full list is taken. So is a list that is for user certificates only, or for authority certificates only; the two stand side by side, and each counts for its own kind. A delta list (only the changes since another list), a list of some reasons only, an indirect list and a list of attribute certificates only are refused and named in the server log.
  - If an authority above the officers' authority gives such a pair, put its list for authority certificates in the folder. With only its list for user certificates, its authorities cannot be checked, and their officers cannot sign in or sign.
  - No list of a real authority has been tried. Try one of each authority before the system is used.
  - A list in PEM form is changed with `openssl crl -in list.pem -outform DER -out list.crl`.
- **The folder is for installation, and for the case that nobody can sign in.** A list put into the folder is **not recorded in the ledger**: no block says who brought it or when. Note it in the site's paper record.
- **In daily work a new list is brought in on the pages**, by the Super Admin and a Lab Manager (user guide, section 1a). That is recorded as one block with both signatures.
- **A new list in the folder:** copy it into the folder under a name that does not end in `.crl`, then rename it. The server takes it in within a few seconds, without a restart. A broken or older file never replaces a good list; the log names it.
- The account that runs `cms-server` must be able to read the folder, the lists and `roots.pem`. A copy made by an administrator with `umask 077` cannot be read: `chmod 644` each list and `roots.pem`.
- A list that cannot be read stops the server at its next start. Make it readable, or remove it.
- **Nobody can sign in or sign with a DSC when the newest list of its authority is past its next update.** The log then says "past its next update".
- Who brings the new lists, and how often, is **not decided** (question Q9). Decide this before installation: ______________________
- Loading later **root certificates** as a two-person step: **Not available.** A new root is put into `root_certs` by the server person, and the servers are started again.
- Both servers warn in their log when the newest list of an authority is more than 7 days old.

**Fingerprints on paper, for checking court packages**
Print these at installation and have them signed. A court needs them, and must not take them from a court package.

| What | How to work it out | Fingerprint |
|---|---|---|
| The Auditor's signing key | `openssl pkey -pubin -in auditor-signing.pub -outform DER \| sha256sum` | |
| The root certificate (one line for each) | `openssl x509 -in <root certificate> -outform DER \| sha256sum` | |
| The program `cms-verify` | the line for it in `SHA256SUMS` | |
| The program `cms-verify.exe` | the line for it in `SHA256SUMS` | |

- **Never send the paper with a court package.** A person who checks a package must get it apart from the package. A paper that travels with a package proves nothing.
- The reader can also take the root certificate from the CCA itself and work out its fingerprint. The paper's line for the root must match it.
- A new release has new program fingerprints. Keep the old sheets with the packages made under them.

### 9a. Changing the Auditor server's key
Do this by plan every few years (the organisation decides: ______), and at once after the key is lost or stolen.

On the Auditor server, as the administrator:
```
cd /etc/cms-auditor
sudo /opt/cms/cms-auditor new-key auditor-signing-2.key
```
It writes the private key, mode 0600, and the public half `auditor-signing-2.key.pub`, and prints the fingerprint. Give the private key to the account that runs `cms-auditor`. It never leaves this server.

Change the configuration of `cms-auditor`:

| Case | `signing_key` | The entry for the key before |
|---|---|---|
| Planned change | the new private key | `old_signing_key`: the old private key |
| Old key lost or stolen | the new private key | `old_public_key`: the old **public** key (`auditor-signing.pub`) |

- Start `cms-auditor` again. Both officers then sign the change (user guide, section 6).
- A planned change is refused while any record waits for its receipt, as during a hold. Release the holds first.
- Keep the old private key until the page **Maintenance** says that the planned change is recorded. Then replace `old_signing_key` by `old_public_key`, and destroy or seal the old private key.
- After a second change, the entry names only the key before the newest.
- `auditor_key` of `cms-server` stays the **first** key. Do not change it, with one exception: to run `put-back` after a change for a lost or stolen key, set it to the **new** public key.
- After a change for a lost or stolen key, `auditor_key` of `drill.json` (section 13.1) must name the **new** public key. With the old one the drill fails.
- **Never remove the entry for the key before.** Without it `cms-auditor` refuses to start on records of that key.
- Add a new line to the paper of fingerprints, with the date. Keep the old line. After a theft, write beside the old line the date from which it is no longer to be trusted.
- Officers' computers: after a planned change nothing is needed. After a loss or theft carry the new public key to each computer and give it with `-auditor-key`.
- Keep a sealed copy of the new private key, as of the first one.

## 10. Evidence storage and the Auditor server

### 10.1 Write-once storage
- Use a storage mode in which **no one** can delete a file before its retention period ends. This includes the storage's own administrator.
- Retention period set on the storage (the organisation decides): ______________________
- Files are removed only by the erasure of section 10.6. A store that locks each file refuses that until the lock ends.
- Server 1 writes each file once. The Auditor server can only read.
- The program makes the file read-only and then gives it its final name with a second (hard) link. Ask the supplier whether the storage allows this in its write-once mode. Some storage locks a file as soon as it is made read-only.
- Device images stay on the laboratory's own storage. Only their fingerprint is in the ledger.
- The entry `storage` of `cms-server` names the folder. The program stores here the files that officers upload.
- At its first start, before any file is stored, `cms-server` writes the file `.cms-evidence-store` into this folder. Do not remove it. The Auditor server uses it to tell the store from the empty folder of a disk that is not mounted. The nightly copy puts it in the second store.
- A second write-once store gets a copy of the files every night (section 10.5). It must be another device than the first.
- Every night the Auditor server reads stored files again, so that each is read at least once in 30 days. Mount the folder of `storage` on the Auditor server **read only** (section 10.2).

**Who may read the files.** `cms-server` writes them, the nightly copy reads them, and the Auditor server reads them over the network. A network file system compares account **numbers**, not names, so use one group with the same number on both servers. Choose a number that is free on both (`getent group <number>` shows nothing), and run on Server 1 and on the Auditor server:
```
sudo groupadd -g <number> cms-evidence
```
Sections 10.2, 10.3 and 10.5 put the accounts into this group and make the folders.

Checks, using a test file that may stay on the storage until its retention period ends:
1. Try to delete it as the storage administrator. Expected: refused.
2. Try to change it from Server 1. Expected: refused.
3. Try to write any file from the Auditor server. Expected: refused.

### 10.2 Auditor server
Done by the person for the Auditor server.
- Encrypted disk (section 2.1) and encrypted backups.
- Install PostgreSQL from the operating system's packages. Its settings file is not changed.
- Copy `cms-auditor`, `web-auditor/` and `systemd/` of the release as in section 4.

1. Make the account of the program, with no login, and put it into the group of section 10.1:
```
sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin cms-auditor
sudo usermod -aG cms-evidence cms-auditor
```
2. Put the files in place. `ca.crt`, `auditor.*` and `auditor-server.*` are those of section 5.1, `auditor-signing.key` and `auditor-totp.key` those of section 9, `roots.pem` and the lists those of section 9 on removable media:
```
sudo install -d -m 0755 /etc/cms-auditor /etc/cms-auditor/crl
sudo install -m 0644 ca.crt auditor.crt auditor-server.crt roots.pem /etc/cms-auditor/
sudo install -o cms-auditor -g cms-auditor -m 0600 auditor.key auditor-server.key auditor-signing.key auditor-totp.key /etc/cms-auditor/
sudo install -m 0644 *.crl /etc/cms-auditor/crl/
```
3. Make the empty database, the tables and the account `cms_auditor`, and set that account's password. This guide calls the database `cms_auditor`.
```
sudo -u postgres psql -c "CREATE DATABASE cms_auditor"
sudo -u postgres /opt/cms/cms-auditor install -db "host=/var/run/postgresql dbname=cms_auditor"
sudo -u postgres psql -d cms_auditor
\password cms_auditor
\password cms_auditor_backup
```
4. **Let the two accounts sign in.** Find the sign-in rules file with `SHOW hba_file;`. Add these lines **above** the line `local all all peer` that the package installed, then run `sudo systemctl reload postgresql`. Without them `cms-auditor` is refused with `Peer authentication failed`.
```
local     cms_auditor   cms_auditor                           scram-sha-256
local     cms_auditor   cms_auditor_backup                    scram-sha-256
```
5. Write `/etc/cms-auditor/cms-auditor.json`, owner `cms-auditor`, mode 0600. The ports are this guide's choice; `<SHA-256 of main.crt>` is explained below.
```
{
  "listen": "<Auditor server address>:8445",
  "officers_listen": "<Auditor server address>:8446",
  "database": "postgres://cms_auditor:<password>@/cms_auditor?host=/var/run/postgresql",
  "signing_key": "/etc/cms-auditor/auditor-signing.key",
  "tls_cert": "/etc/cms-auditor/auditor-server.crt",
  "tls_key": "/etc/cms-auditor/auditor-server.key",
  "main_fingerprint": "<SHA-256 of main.crt>",
  "roots": "/etc/cms-auditor/roots.pem",
  "crl_dir": "/etc/cms-auditor/crl",
  "main_database": "postgres://cms_auditor_ro:<password>@<Server 1 address>:5432/cms?sslmode=verify-full&sslrootcert=/etc/cms-auditor/ca.crt&sslcert=/etc/cms-auditor/auditor.crt&sslkey=/etc/cms-auditor/auditor.key",
  "auditor_address": "<Auditor server address>",
  "admins": {},
  "storage": "<folder where the evidence storage is mounted, read only>",
  "second_storage": "<folder where the second store is mounted, read only>"
}
```
6. Run it as a service:
```
sudo cp systemd/cms-auditor.service /etc/systemd/system/
sudo systemctl edit cms-auditor.service    # only if the storage is mounted: [Unit] RequiresMountsFor=<both folders>
sudo systemctl daemon-reload
sudo systemctl enable --now cms-auditor
journalctl -u cms-auditor
```
Expected: `listening on` the address of `listen`, and the lists `revocation list stored`.

**The entries of the configuration file**
- `listen`, `database`, `signing_key`, `tls_cert`, `tls_key`, `main_fingerprint`, `roots`, `main_database`, `crl_dir`, `auditor_address`, `admins` and `storage` are required. The Auditor's pages need four more (below).
  - `officers_listen` is the address and port for the officers' signing programs, for example `"<Auditor server address>:8446"`. Use a port of its own, not the port of `listen`. Without it signing programs cannot check receipts and IOs cannot collect reports; the log warns of this at start. Open this port to the officers' computers only.
  - `tls_cert` and `tls_key` are `auditor-server.crt` and `auditor-server.key`.
  - `main_database` is the address of the main database, signed in as `cms_auditor_ro`, the read-only account of section 6. It holds that account's password, so the file must stay readable by its owner only. It must say `sslmode=verify-full`. In one line:
    `postgres://cms_auditor_ro:<password>@<Server 1 address>:5432/cms?sslmode=verify-full&sslrootcert=<path>/ca.crt&sslcert=<path>/auditor.crt&sslkey=<path>/auditor.key`
  - Write characters such as `@ : / ? # %` in the password in percent form (for example `%40` for `@`).
  - `database` is the Auditor's own database, signed in as `cms_auditor`. It is not the main database.
  - `main_fingerprint` is the SHA-256 of `main.crt` (section 5.1): `openssl x509 -in main.crt -outform DER | sha256sum`.
  - The account `cms-auditor` must be able to read every file that this configuration names, and the lists in `crl_dir`. Each new list copied there needs mode 0644.
  - `roots` is a PEM file with the root certificates that officers' DSC certificates must lead to (the CCA root). Bring it on removable media. Only its owner may be able to change it (mode 0644 or 0600). This is not the `ca.crt` of section 5.1.
  - `storage` is the folder where the evidence storage is mounted on the Auditor server. Mount it read only. The account that runs `cms-auditor` must be able to list the folder and read the files in it: the files are written by `cms-server`; the group `cms-evidence` of section 10.1 gives this right. A folder or file that cannot be read raises an alert.
  - `second_storage` is the folder where the **second** store is mounted on the Auditor server, also read only, with the same rights to read. Without it the Auditor does not watch the copy, and its log warns of this at start.
  - `auditor_address` is the IP address of the Auditor server as Server 1 sees it: the address in the `cms_auditor_ro` line of section 8.1.
  - `admins` names each Super Admin's database account and the IP address of the gateway, as in section 8.1. For example: `"admins": {"cms_admin_asha": "<gateway address>"}`. Write `{}` if there is none.
- The Auditor keeps its own copy of the lists of cancelled DSCs. `crl_dir` is a folder on the Auditor server with the lists: files ending `.crl`, in DER form, as on Server 1 (section 9). Bring each new list on removable media to **both** servers. The two-person step on the pages gives the list to Server 1 only: put the same file into the Auditor's folder as well, best before the Lab Manager signs. If the Auditor's list is out of date, it marks blocks "late".
  - `cms-auditor` reads the folder at start and every few seconds after. A new list is used without a restart. A broken or older file never replaces a good list; the log names it.
  - `cms-auditor serve` does not start when the folder holds no list, or a file that cannot be read.
  - While the newest list of an authority is past its next update, the Auditor marks every block signed with a DSC of that authority "late".
- While it runs it compares the main database with its own copy every 30 seconds, and every hour checks everything and signs a checkpoint.
- Watch the free disk space of its database. Records are only added. The table `checks` grows by about 2,900 rows a day, `db_log` with every command of the main database, and `file_checks` and `clock_checks` with every night's file check and every report of the clock.
- It keeps the audit log that Server 1 sends: every action and every refused attempt.
- Every night it reads stored files again. A changed, missing or unreadable file raises an alert.
- It reads the second store too. A file that is not there 36 hours after its record arrived raises an alert, and so does a changed or unreadable copy.
- It also watches the database log that Server 1 sends (section 10.4):
  - a sign-in or command that is not the ordinary work of a service account raises an alert within seconds;
  - if no log record arrives for one minute, or the Auditor's own test statement does not come back through the log, it raises an alert;
  - a Super Admin's sign-in and health queries from the named computer are kept as notices, not alerts.
- The Auditor's database keeps one row for every database command, with all values removed. Watch its disk space.
- An alert is stored in the table `alerts` of the Auditor's database and written to the program's log. The Auditor sees it on the Auditor server's pages, and the Lab Manager on Server 1.
- After a software update, run `cms-auditor install -db <URL>` again before `serve`. It adds the new tables. Section 6.4 gives the order of an update.
- A new certificate on either server must be entered on the other one before it is used (ADR-019).
- After its database was restored from a backup, run `cms-auditor restored -config <file>` before `serve` (section 13).
- A case or the whole ledger is put on hold when a check finds a difference. The log names the alert number.
- The audit log is read on the Auditor's pages.
- The Auditor server's database is backed up every night, encrypted (below).

**The Auditor's pages.** The Auditor signs in on this server itself, so the pages work when Server 1 is down.
1. Copy the folder `web-auditor` of the release to `/opt/cms/`. The account that runs `cms-auditor` must be able to read it, not change it.
2. Make `auditor-totp.key` (section 9).
3. Add four entries to the configuration file. Give all four, or none.
```
  "screens_listen": "<Auditor server address>:8448",
  "screens_origin": "https://<Auditor server address>:8448",
  "totp_key": "/etc/cms-auditor/auditor-totp.key",
  "web": "/opt/cms/web-auditor"
```
  - `screens_listen` is a port of its own, not the one of `listen`, of `officers_listen` or of `gateway_listen` (section 15.5, which uses 8447).
  - `screens_origin` is the address the Auditor types in the browser, in small letters, with no `/` at the end and without `:443`.
  - No key file, the configuration file or the storage may be inside the `web` folder.
4. The pages use the certificate of `tls_cert` and `tls_key` (`auditor-server.crt`). It already names the address of the server (section 5.1). The Auditor's computer must trust `ca.crt`.
5. Start the service again (`sudo systemctl restart cms-auditor`). The pages ask for no client certificate. They answer no request of Server 1, and the port of `listen` answers no request of a browser.
6. On the Auditor's computer, start the signing program with both addresses (section 12).

**The first set-up of the Auditor's account.** The account on this server is separate from the account on Server 1: another password and another secret on the authenticator device. Only a user whose record in the ledger says `auditor`, and is open, can set one up. So do it after installation (section 11).
1. On the Auditor's computer, start the signing program with both addresses (section 12).
2. Open the `screens_origin` address. Select **First sign-in? Set your password and authenticator**.
3. Follow section 11.3. Choose a password that is **not** the one of Server 1.
4. The authenticator device now has two entries with the same name, `CMS:<user ID>`. Rename the new one, for example to "CMS Auditor server".

- These pages have no installation.
- A password that is set is replaced by the officer alone, with the DSC and the authenticator, or after a reset by two persons (user guide, 1.0a).

**The backup account and the nightly backup.** `cms-auditor install` also makes the database account `cms_auditor_backup`. It can read every table of the Auditor's database and change nothing. It has no right on the main server.
1. Its password and its sign-in line are set in steps 3 and 4 above.
2. Make an operating system account with no login. It must be able to **write** its own place on the backup store (section 13, "A place for each server") and nothing else. It must not read the keys or the configuration of `cms-auditor`.
```
sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin cms-auditor-backup
sudo install -d -m 0755 /etc/cms-auditor-backup
sudo install -d -o cms-auditor-backup -g cms-auditor-backup -m 0700 <folder of the backup store>
```
3. Copy `backup-auditor.pub` (section 9) to `/etc/cms-auditor-backup/`. Write `/etc/cms-auditor-backup/backup.json`, owner `cms-auditor-backup`, mode 0600:
```
{
  "database": "postgres://cms_auditor_backup:<password>@/cms_auditor?host=/var/run/postgresql",
  "public_key": "/etc/cms-auditor-backup/backup-auditor.pub",
  "dir": "<folder of the backup store>"
}
```
4. Install the units `cms-auditor-backup.service` and `.timer` as in section 13.

- The signing key, the TLS key, the key of the authenticator secrets (`totp_key`) and the configuration files are **not** in the backup. Keep sealed copies of them (section 9).

### 10.3 `cms-server` on Server 1
Do this after section 8.

1. Make the account of the program, with no login, and put it into the group of section 10.1:
```
sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin cms
sudo usermod -aG cms-evidence cms
```
2. `cms-server` and the folder `web` are in `/opt/cms/` (section 4). The account `cms` can read them, not change them.
3. Put the files in place (`main.*` of section 5.1; the keys, `roots.pem`, the lists and `auditor-signing.pub` of section 9), and make the folder of the evidence files on the storage. The `2` in `2750` gives every file the group.
```
sudo install -d -m 0755 /etc/cms /etc/cms/crl
sudo install -m 0644 main.crt roots.pem auditor-signing.pub /etc/cms/
sudo install -m 0644 *.crl /etc/cms/crl/
sudo install -o cms -g cms -m 0600 main.key /etc/cms/
sudo install -o cms -g cms -m 0400 totp.key lockpin.key /etc/cms/
sudo install -d -o cms -g cms-evidence -m 2750 <folder on the write-once storage>
```
4. Write `/etc/cms/cms-server.json`, owner `cms`, mode 0600. It holds the database password.

```
{
  "listen": "<Server 1 address>:8443",
  "origin": "https://<Server 1 address>:8443",
  "database": "host=/var/run/postgresql dbname=cms user=cms_app password='<password of cms_app>'",
  "tls_cert": "/etc/cms/main.crt",
  "tls_key": "/etc/cms/main.key",
  "root_certs": "/etc/cms/roots.pem",
  "crl_dir": "/etc/cms/crl",
  "totp_key": "/etc/cms/totp.key",
  "lock_key": "/etc/cms/lockpin.key",
  "storage": "<folder on the write-once storage>",
  "second_storage": "<folder on the second write-once store>",
  "web": "/opt/cms/web",
  "database_folder": "/var/lib/postgresql",
  "auditor_url": "https://<Auditor server address>:<port>",
  "auditor_fingerprint": "<64 characters, section 5.1>",
  "auditor_key": "/etc/cms/auditor-signing.pub"
}
```

- Every entry but `second_storage`, `database_folder` and `upload_folder` is required. No other entry is allowed.
- **Large files wait in `/var/lib/cms-uploads` until they are complete.** `cms-server.service` makes this folder (`StateDirectory`), for the account `cms` only. It is not evidence, it is not backed up, and half-sent files are removed after one day.
  - All half-sent files together can take up to 100 GiB. Give the disk of the folder that much free room, or expect the message that the server's disk is full.
  - To use another disk, make a folder there with `sudo install -d -o cms -g cms -m 0700 <folder>`, add the entry `"upload_folder": "<folder>"`, and add a second `ReadWritePaths=<folder>` line to the drop-in of step 6. It must not be inside the storage folder or the `web` folder.
  - If the server cannot make or write this folder, it warns of it in its log when it starts. Large files are not taken until this is put right.
  - The disk of this folder holds evidence files for a short time: encrypt it like the server's other disks (section 2.1).
- `database_folder` is a folder on the disk that holds the database. **System health** shows the free space of that disk. `/var/lib/postgresql` is its place on Debian and Ubuntu; give the right one if the database was moved. Without the entry the page says "Not known".
- `second_storage` is the folder of the second store (section 10.5). `cms-server` itself does not use it, and starts when that disk is off. `put-back` (section 13) and `erase` (section 10.6) need it. The account `cms` must be able to read the folder: the group of section 10.1 gives this.
- `origin` is the address officers type in the browser, in small letters, with no `/` at the end and without `:443`. The signing program's `-origin` must be exactly the same.
- In the password, write `\\'` for `'` and `\\\\` for `\`, or choose a password without these characters.
- No secret file and not the storage folder may be inside the `web` folder.

5. Check it. This reads everything and starts nothing:
```
sudo -u cms /opt/cms/cms-server check -config /etc/cms/cms-server.json
```
Expected: `the configuration and the installation are in order`. A refusal names the entry to correct.

6. Run it as a service. The unit is in `systemd/` of the release. The folder of `storage` is the site's own, so it is added in a drop-in:
```
sudo cp systemd/cms-server.service /etc/systemd/system/
sudo systemctl edit cms-server.service
```
In the editor, between the two comment lines, write:
```
[Unit]
RequiresMountsFor=<folder on the write-once storage>

[Service]
ReadWritePaths=<folder on the write-once storage>
# Only if `listen` uses port 443:
# AmbientCapabilities=CAP_NET_BIND_SERVICE
```
Then:
```
sudo systemctl daemon-reload
sudo systemctl enable --now cms-server
journalctl -u cms-server
```
Expected: `listening`, and no "Auditor cannot be reached". Without the drop-in an upload is refused, because the service cannot write the storage.

**What the program does at start**
- It does not start if a configuration entry is wrong, the database is not up to date, or the check of the whole ledger fails. **A failed ledger check is an incident:** tell the Lab Manager and the Auditor, and change nothing.
- It does not start either when the add-only protection is not as the program made it, or the database holds something the program did not make: a rule, a trigger, a child table, a function, an event trigger, an extension (other than `pg_trgm` in the schema `trgm`), a setting of `search_path`, `role` or `session_replication_role`. The message names it. Do not add such things to the database. Treat one that you did not add as an incident.
- If the Auditor server cannot be reached, it runs on and says so in the log. Blocks wait and are sent later.
- If the log says "the Auditor refuses a block", tell the Lab Manager and the Auditor.
- On stop, running requests have 30 seconds to finish.

### 10.4 Sending the database log (`cms-server dblog`)
Do this on Server 1, after the Auditor server runs.

This service runs as `cms-dblog` (section 5.2), not as `cms`. It needs no database account.

1. Make its folder and a certificate of its own. The Auditor server takes the database log with this certificate only, on a port of its own, so that the account of the web server cannot post lines into the log:
```
sudo install -d -o root -g cms-dblog -m 0750 /etc/cms-dblog
sudo openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc -days <days> \
  -keyout /etc/cms-dblog/dblog.key -out /etc/cms-dblog/dblog.crt -subj "/CN=cms-dblog"
sudo chown cms-dblog:cms-dblog /etc/cms-dblog/dblog.key /etc/cms-dblog/dblog.crt
sudo chmod 0600 /etc/cms-dblog/dblog.key
openssl x509 -in /etc/cms-dblog/dblog.crt -outform DER | sha256sum
```
- On the Auditor server, add two entries to `/etc/cms-auditor/cms-auditor.json` and restart `cms-auditor`: `"dblog_listen": "<Auditor server address>:8449"` and `"dblog_fingerprint": "<the 64 characters of the last command>"`. Give both. Without them the Auditor takes the database log from nobody, warns of this at start, and raises the alert that no log arrives.
- Open port 8449 from Server 1 to the Auditor server. The example rules of section 3 hold this line.
- An installation of an earlier release must do this step too: remove `/etc/cms-dblog/main.crt` and `main.key` afterwards.
2. Write `/etc/cms-dblog/dblog.json`, owner `cms-dblog`, mode 0600:
```
{
  "log_dir": "/var/log/cms-postgresql",
  "place": "/var/lib/cms-dblog/place",
  "auditor_url": "https://<Auditor server address>:8449",
  "auditor_fingerprint": "<64 characters, section 5.1>",
  "tls_cert": "/etc/cms-dblog/dblog.crt",
  "tls_key": "/etc/cms-dblog/dblog.key"
}
```
3. Run it as a service. The unit is in `systemd/` of the release and needs no change.
```
sudo cp systemd/cms-dblog.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now cms-dblog
journalctl -u cms-dblog
```
Expected: `sending the database log`.

- At its first start it sends the whole log. The work done during installation then appears as alerts. Note them in the installation record.
- If it stops, the Auditor raises an alert after about one minute. When it starts again it goes on where it stopped; nothing is lost while the log files are still there.
- When this certificate is renewed, give the Auditor server its new fingerprint.

### 10.5 Nightly copy to the second store (`cms-server filecopy`)
Do this on Server 1.

1. Make an account with no login. It must be able to **read** the folder of `storage` (the group of section 10.1 gives this) and to **write** the second store. It must not be able to change the files of `storage`. The `<folder of the backup store>` is Server 1's own place (section 13, "A place for each server"). Make the folders:
```
sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin cms-backup
sudo usermod -aG cms-evidence cms-backup
sudo install -d -m 0755 /etc/cms-backup
sudo install -d -o cms-backup -g cms-evidence -m 2750 <folder on the second write-once store>
sudo install -d -o cms-backup -g cms-backup -m 0700 <folder of the backup store>
```
2. Write `/etc/cms-backup/filecopy.json`, owner `cms-backup`, mode 0600:
```
{
  "database": "postgres://cms_backup:<password>@/cms?host=/var/run/postgresql",
  "storage": "<folder on the write-once storage>",
  "second_storage": "<folder on the second write-once store>"
}
```
- Write characters such as `@ : / ? # %` in the password in percent form.
- `second_storage` must be another folder, not inside `storage` and not around it.
- The folder must exist. The program does not make it, because an absent folder can be a store that is not mounted.

3. Install the units `cms-filecopy.service` and `.timer` as in section 13. The drop-in names the folder of the second store:
```
[Unit]
RequiresMountsFor=<folder on the second write-once store>

[Service]
ReadWritePaths=<folder on the second write-once store>
```
Run it once by hand: `sudo systemctl start cms-filecopy`, then `journalctl -u cms-filecopy`. It runs every night at 22:00.

- Expected: `N files recorded, N copied now, N left out because they were erased`. A failed run names each file at fault by its fingerprint. Tell the Lab Manager and the Auditor.
- The first run copies every file and can take long. The program reads at no more than 50 MiB a second and each new file twice, so about 1 TiB takes 12 hours.
- Nothing is replaced or removed. A file in the second store that does not fit its record stays, and is named every night until a person has looked.
- The write-once mode of the second store needs the same test as the first (section 10.1). The program gives a copy its name with a hard link.
- A file whose name begins with `.copy-` is left by a run that was stopped. It is not used.
- A file that was erased (section 10.6) is not copied again. The line above counts these files.
- A file that was erased, attached again for a new case and then lost from both stores is counted in the same way. The nightly check of the Auditor server names it.

**Putting a lost file back.** Only by hand, after the loss is noted as an incident. `filerestore` must be able to write `storage`, so run it as `cms`. Make `/etc/cms/filerestore.json` for it (owner `cms`, mode 0600), with the entries `storage` and `second_storage` of `filecopy.json`, without the database entry:
```
sudo -u cms /opt/cms/cms-server filerestore -config /etc/cms/filerestore.json -sha256 <fingerprint>
```
- It puts the file back only when it is missing, and only when the copy has that fingerprint. It never replaces a file.
- Remove `/etc/cms/filerestore.json` afterwards.
- It writes no ledger record. Note it in the incident record.

### 10.6 Erasing the files of a case (`cms-server erase`)
The officers order an erasure in the application (user guide). The order removes nothing. This command does, and only when somebody runs it on Server 1.

1. Make `/etc/cms/erase.json`, owner `root`, mode 0600. It is a copy of `cms-server.json`. It must hold the entry `second_storage` (section 10.3).
2. After an order, after the nightly copy has ended, and **outside working hours**, run:
```
sudo /opt/cms/cms-server erase -config /etc/cms/erase.json
```
3. Expected: one line for each erased case, then `nothing is left to remove`. Exit code 0.
   - `N files stay because another case names them` is a second line for a case. Those files go when the other case is erased too.
   - `nothing was removed; the reason is named below` means that the order did not count in this run.

While the command removes files it holds the lock under which records are saved, and it reads the whole ledger. Officers cannot save until it ends.

- Run it as `root`. It removes files from both stores. The accounts of the web server and of the copy get no new right.
- It removes a file only when every case that names it has an order that counts. The file of a court order is kept.
- An order counts only when the Auditor server answers, has a receipt for every record of the case, holds no hold on it, and nothing of the case is changed. The Auditor server and `cms-server` must be running. Both must be of the same release.
- **It removes nothing at all** when the main server does not hold the newest record that the Auditor server holds, or has a receipt for a later one. One of the two servers was then restored from an older backup, or records were changed. Do not try to get round it. Follow section 13, and tell the Lab Manager and the Auditor.
- **It removes nothing at all** when a file that is to go is in the storage and not in the second store. Check `second_storage`, then run `sudo systemctl start cms-filecopy`, then run the command again.
- After the retention period, an order that the Auditor server received on or before the last day kept is refused, and stays refused. Check the time service of the main server (section 2.3) and tell the Lab Manager.
- A run that stops, or a file that cannot be removed, ends with an error that names it. Correct the cause and run the command again. The case page shows how many files are still in the storage.
- A hold placed while the command runs stops the removal of the files of that case. Run the command again after the release.
- The audit log has `case.erase` for each case: `started` before its first file is removed, then `ok` or `failed`. A `started` with nothing after it is a run that was stopped. Run the command again.
- It refuses to run while the nightly copy or another erasure runs, and when a store does not hold the file `.cms-evidence-store`.
- **Write-once storage.** A store that locks each file for a period refuses the removal. Set the lock period of the store with the retention rules of the laboratory in mind.
- **The disks.** The command deletes files. It does not clear, purge or destroy a disk (NIST SP 800-88). The person named in the order does that, and the laboratory records it.
- **Other copies.** It does not remove: backups of the database (they hold no evidence file), court packages already made, copies that officers saved, files that no record names, and the leftover files whose names begin with `.put-` or `.copy-`. Look for these by hand.

## 11. First users

The first accounts are made together, in one sitting. They are the first blocks of the ledger. Then each person sets a password and an authenticator device.

**Before you start**
- The first Super Admin, Lab Manager and Auditor are present, each with their own DSC token and PIN.
- Each has an authenticator device (a phone or device that shows one-time codes).
- One computer with a browser, the signing program and the token driver. Set it up first (section 12). The people use it in turn, each with their own token.
- Only these people and the installers can reach the server. These pages need no sign-in. So the firewall of Server 1 opens port 8443 to this one computer only (section 3). Check before you start: in `/etc/nftables.conf` of Server 1, `define officers` is the address of this computer, and `sudo nft list ruleset` shows it. From another computer of the officers' network the address of the system does not open.
- The server holds the current list of cancelled DSCs of each authority (section 9).
- Each person notes the SHA-256 fingerprint of their own certificate from their own certificate file:
```
openssl x509 -inform der -in <certificate file> -noout -fingerprint -sha256
```
This command shows capital letters with colons. The system shows small letters without colons. Leave out `-inform der` for a file in text form (it begins with `-----BEGIN CERTIFICATE-----`).

### 11.1 Order of steps
1. Open the address of the system (the `origin` of section 10.3). The sign-in page shows **The system has no users yet: start the installation**. Select it.
2. The page shows six steps, the step to do now, and the records made so far. Each step is signed with the DSC of the person who acts.

| Step | Who acts | What to do on the page |
|---|---|---|
| 1 | Super Admin | Token in. Type your own user ID and name. **Sign** |
| 2 | Lab Manager | Token in. Type your own user ID and name. **Sign** |
| 3 | Auditor, then Super Admin | Type the Auditor's user ID and name. Auditor's token in: **Read the Auditor's certificate**. Then the Super Admin's token in: **Sign** |
| 4 | Lab Manager confirms the Auditor | Token in. **Sign** |
| 5 | Auditor confirms the Super Admin | Token in. **Sign** |
| 6 | Auditor confirms the Lab Manager | Token in. **Sign**. Installation ends here |

**At each step**
- Put the token of the person who acts in the computer **before** you select the button. Take it out after the step.
- The signing program opens its window for the PIN, then a second window that shows what is signed. Select **Sign** there, or **Cancel**.
- The page locks the token after each step. The next step asks for a PIN again.

**Before each signature**
- For a proposal, the signing program shows the user ID, name, role and certificate fingerprint (`cert_sha256`). The person who signs compares the fingerprint with the note of its owner. Nobody types it.
- For a confirmation, the signing program shows the number of the proposal in the field `proposal`, then the user ID, name, role, certificate fingerprint and whether the account is open. Compare the number with the column **One-time ID of the proposal** on the page. It is not the line "One-time ID" of the same window, which numbers the confirmation itself. Compare the fingerprint with the note of its owner.

### 11.2 Rules
- Use one user ID and one certificate for each person. A step with a certificate that another user holds is refused.
- Make only these three kinds of record during installation.
- A step must be signed within 10 minutes after it is prepared. After that, or after a refusal, select the button again.
- An installation that was interrupted, or a page that was loaded again, goes on where it stopped. Finished steps stay. At step 3 the Auditor's certificate is read again.
- When installation has ended, these steps can never be opened again. The sign-in page no longer offers them.
- The Auditor checks the first blocks before the system is used (**Hash-chained ledger** on the Auditor server's pages, after sections 10.2 and 11.3).
- If a mistake is made and installation cannot end, throw away the database and start again. Do this only before go-live.
- Every later user is proposed and confirmed by two people (see the user guide). For these, the **DSC certificate file** is chosen on the page, not read from the token. It is one PEM file with the officer's certificate first and then the certificate of the authority that issued it, for example `cat officer.pem issuer.pem > officer-chain.pem`. A file with the officer's certificate alone is refused ("does not lead to an installed root").

### 11.3 Password and authenticator device
Each person does this alone. Nobody else looks at the screen. It is the same for every officer added later.
1. Put your DSC token in the computer. Open the address of the system and select **First sign-in? Set your password and authenticator**.
2. Type your user ID, and a new password of at least 12 characters twice.
3. Select **Continue with your DSC**. Type your PIN in the signing program's window.
4. The page shows a key in groups of four characters. Add an account on your authenticator device and type the key by hand: time-based code (TOTP), 6 digits, 30 seconds. The page shows the key only once. There is no picture code to scan. If the authenticator is a program on the same computer, the link on the page may open it.
5. Type the code that the device shows and select **Confirm**. Only now are the password and the device saved.
6. Select **Go to sign-in**. Wait for the next code: the code you typed cannot be used again.

- The code must be confirmed within 10 minutes. Five wrong codes end the attempt. Then select **Start again**: a new key is shown; remove the old entry from the device.
- If the page is loaded again or left, the key is gone. Start again.
- A refused set-up does not say why. Check the user ID, the token, and that no password was set before. After 5 tries in 15 minutes there is a wait.
- A forgotten password or a lost device is set anew by the officer alone. With both lost, two persons reset them (user guide, 1.0a). Nobody can reset when two of the only Super Admin, Lab Manager and Auditor are locked out: give a second person an account for one of these roles.

### 11.4 After the first users
Do this when section 11.3 is finished for the first users.
1. See that the sealed copies of section 9 and section 10.2 are made, and that both services run.
2. On Server 1 and on the Auditor server:
```
sudo rm -r /root/cms-keys
sudo ls /root/cms-keys      # expected: No such file or directory
```
3. Look at every removable medium used so far. It holds no file ending `.key`. (The sealed backup keys of section 9 are on their own encrypted media.)
4. **Open the system to the officers' computers.** On Server 1, in `/etc/nftables.conf`, set `define officers` to the officers' network. Then:
```
sudo nft -c -f /etc/nftables.conf && sudo systemctl reload nftables
```
Check: the address of the system now opens on a second computer of that network.

## 12. Officers' computers

**Windows** computers are set up with `cms-setup.exe` (12.1). It has been built and tested on Linux only. **It has never been run on Windows.** Try it on one computer first, and check every point of 12.3 by hand.

Every officer's computer needs:
- A web browser (Chrome or Edge), on the internal network only.
- The token maker's driver (PKCS#11) for the officer's DSC token. Install it first.
- The officers' computers must reach the Auditor server on the port of `officers_listen`.
- Lock the screen when away. Officers take their token with them.
- **Browser history.** The address of a page can hold a case reference, and the browser keeps it in its history. On a computer that several officers use, give each officer an own operating-system account. Where that cannot be done, set the browser to clear its history when it is closed, and officers close it when they leave.
- A token with an RSA key must offer RSA-PSS or raw RSA signing. Try each token model: a token that offers neither cannot connect to the Auditor server, and the program says so.

### 12.1 With the set-up program (Windows)
**Prepare once**, on the build computer: `make release-windows`. It needs MinGW-w64. It makes `dist/windows/` with `cms-setup.exe`, `cms-signer.exe` and `SHA256SUMS`, the list of their fingerprints.

Put these beside them, on removable media:
- `ca.crt` of section 5.1. Only the certificate. Never a file with a private key.
- `auditor-signing.pub`, the public half of the Auditor's signing key. On the Auditor server: `openssl pkey -in <signing_key file> -pubout -out auditor-signing.pub`.
- `station.json`, the settings. It holds no secret. In a Windows path write every `\` twice.
```
{
  "origin": "https://<Server 1 address>:8443",
  "driver": "C:\\Windows\\System32\\<the token's driver>.dll",
  "auditor": "https://<Auditor server address>:<port of officers_listen>",
  "auditor_fingerprint": "<64 characters>",
  "auditor_key": "auditor-signing.pub",
  "ca_cert": "ca.crt"
}
```
- `auditor_fingerprint`: run `openssl x509 -in auditor-server.crt -outform DER | sha256sum` on the Auditor server.
- On the Auditor's computer add `"auditor_origin"`: the `screens_origin` of section 10.2.
- `auditor`, `auditor_fingerprint` and `auditor_key` go together. Without them the program signs, but cannot check receipts, and reports cannot be collected.

**Before the media leave, the IT person adds these three files to the release paper.** They are in no list of fingerprints, and an exchanged `ca.crt` would become a trusted root. Where the three files are prepared, run:
```
openssl x509 -in ca.crt -outform DER | sha256sum
sha256sum station.json auditor-signing.pub
```

| Release paper, officers' media | SHA-256 |
|---|---|
| `ca.crt` (the certificate, first command) | |
| `station.json` | |
| `station.json` of the Auditor's computer | |
| `auditor-signing.pub` | |
| IT person: name, signature, date | |

**On each computer**, before `cms-setup.exe` is run for the first time, and each time the media were out of your hands, run these in the folder of the media. Not tried on Windows.
```
certutil -hashfile SHA256SUMS SHA256
certutil -hashfile cms-setup.exe SHA256
certutil -hashfile station.json SHA256
certutil -hashfile auditor-signing.pub SHA256
```
- The first is the line for `windows/SHA256SUMS` on the signed release paper (section 4). The second is the line for `cms-setup.exe` inside `SHA256SUMS`. The last two are on the paper for the officers' media. If one differs, run nothing from the media.
- `ca.crt` is compared in the next step, by what `cms-setup.exe` shows. `certutil -hashfile ca.crt` gives another number: that of the file, not of the certificate.

**Then install**, in a command prompt opened as administrator, in the folder of the media:

| Command | What it does |
|---|---|
| `cms-setup.exe install` | Sets up, or brings up to date. Safe to run again. Ends with a check. Before it first trusts `ca.crt`, it shows the owner and the SHA-256 of the certificate. Compare both with the release paper. Type `yes` only if they are the same; any other answer changes nothing. |
| `cms-setup.exe check` | Says `OK` or `NOT OK` for each part |
| `cms-setup.exe remove` | Takes out what `install` put in. Run it from the media, not from the installed folder. The officers' `CMS Reports` folders stay. If the program folder is gone already, it says what may be left on the computer and where to look. |

- `install` changes nothing if the settings are wrong or a program does not match the list.
- The list comes on the same media as the programs. It finds a damaged or mixed-up copy. It does not protect against somebody who changes both: keep the media safe. The programs have no Windows code signature, so Windows may warn before it runs them.
- To update to a new release, close the signing program on every account (or restart the computer), then run `install` from the new media.

### 12.2 What it sets
| Part | Value |
|---|---|
| Program folder | `C:\Program Files\CMS Signing Program`. Only an administrator can change it. |
| Certificate | `ca.crt` in the computer's **Trusted Root Certification Authorities** |
| Browser policy | `LoopbackNetworkAllowedForUrls` of Chrome and of Edge: the CMS address is added. Values that are there already stay. |
| Start at sign-in | `HKLM\...\CurrentVersion\Run`, value `CMSSigningProgram`. A console window of the signing program opens; closing it stops the program. |
| Reports folder | `CMS Reports` in the officer's Documents, made at the first start. On a disk that supports hard links (NTFS). |

### 12.3 Check by hand
- The browser policy is what Chrome and Edge need: open `chrome://policy` and `edge://policy`. Older browser versions know only the wider `LocalNetworkAccessAllowedForUrls`, which the set-up program does not set. **To check** against the policy list of the version you install.
- If your organisation manages browser policy by group policy, set it there as well. A group policy can replace the computer's own values.
- Sign out of Windows and in again: the signing program's window opens, and the sign-in page reaches it.
- Sign in to the system with a real token. Not tried: a real token, Windows, Edge.
- Tried: Chromium 159 on Linux blocked the call without the policy and signed in with it, with a software token.

### 12.4 By hand (the Auditor's computer on Linux, or without the set-up program)
- Compare the certificate with the release paper: `openssl x509 -in ca.crt -outform DER | sha256sum` (section 12.1). Then install `ca.crt` so that the browser and the signing program trust the servers.
- Start the program: `cms-signer -driver <path of the token's driver> -origin https://<CMS address>`. It listens on 127.0.0.1 only, port 47615.
- For receipts and reports add all four: `-auditor`, `-auditor-fingerprint`, `-auditor-key <file>` and `-reports <full path of a folder>`. The folder must exist, and only the officer should be able to open it.
- On the Auditor's computer add `-auditor-origin https://<Auditor server address>:<port for the pages>`.
- Set the browser policy `LoopbackNetworkAllowedForUrls` to the same addresses, for example `["https://<Server 1 address>:8443"]`.

## 13. Backups and restore

| What | How often | Where | State |
|---|---|---|---|
| Database of Server 1, encrypted with a public key as it is made | Nightly, 23:00 | Backup store | Built |
| Database of the Auditor server, encrypted the same way | Nightly, 23:00 | Backup store | Built (section 10.2) |
| Off-site copy of the backup | Weekly | A place away from the site | By hand: a named person carries the copy. No program does it |
| Evidence files | Nightly, 22:00 | Second write-once store | Built: section 10.5 |
| Auditor's signed checkpoint | Daily | Removable media kept by the Lab Manager | The Auditor makes one every hour. A named person copies the newest one (below) |
| Restore drill | Every 3 months | A spare computer | Built (below) |


**Daily copy of the checkpoint**
1. On the Auditor server: `sudo -u cms-auditor /opt/cms/cms-auditor checkpoint -config /etc/cms-auditor/cms-auditor.json <new file>`, with the new file in a folder that this account can write, for example `/tmp`. Use a new name each day, for example `checkpoint-2026-12-23.json`. The program never writes over a file.
2. It shows the number of records, the root and the time of signing. Write these three in the register of the Lab Manager.
3. Copy the file to the removable media and keep it with the Lab Manager.

- The private keys that open the backups are kept off both servers, sealed, by the Lab Manager and the Auditor (section 9).
- Times are those of the server's clock. A run missed while the server was off is made at the next start.
- **Each nightly job removes its own old backups** (below, "Old backups").
- The Super Admin looks at the page **Backups** every working day, and tells the person for the main server the same day when a backup failed or is missing. The Auditor server's own backup is not on that page: the person for that server looks at it.
- A sealed second copy of both private keys is kept in another building.

**The backup of Server 1**
Write `/etc/cms-backup/backup.json`, owner `cms-backup`, mode 0600:
```
{
  "database": "postgres://cms_backup:<password>@/cms?host=/var/run/postgresql",
  "public_key": "/etc/cms-backup/backup-server1.pub",
  "dir": "<folder of the backup store>"
}
```

**A place for each server.** A backup store that both servers use has **one export for each server**. A network file system compares account numbers, not names: the backup account of Server 1 may have the same number as the backup account of the Auditor server. A shared folder, or one export for both, would then let Server 1 change the Auditor's backups.
- Make two folders on the store, one for each server. Export each one to the address of that server only. Export no folder above the two.
- Never mount the export of one server on the other.
- Each folder belongs to the number of the backup account of its server (`id -u cms-backup` on Server 1, `id -u cms-auditor-backup` on the Auditor server). Set the owner and mode 0700 **on the store**; a server usually cannot do it over the network. Where the store is another machine, mount the export on the server in place of the `install -d` line of section 10.2 or 10.5 for this folder.
- A disk of one server is not used as the backup store of the other.

On a store that runs Linux with NFS, `/etc/exports` has these two lines. Then run `sudo exportfs -ra` and `sudo exportfs -v`. On a storage appliance, set the same in its own settings.
```
<folder on the store>/server1   <Server 1 address>(rw,sync,no_subtree_check,root_squash)
<folder on the store>/auditor   <Auditor server address>(rw,sync,no_subtree_check,root_squash)
```
**Check it, before the first backup.** On Server 1, try to reach the Auditor's place:
```
sudo mkdir /mnt/check
sudo mount -t nfs4 <backup store>:<folder on the store>/auditor /mnt/check
```
Expected: the mount is **refused**, so nothing can be written there from Server 1. If it succeeds, run `sudo umount /mnt/check`, correct the exports and try again. Do not go on until it is refused. Do the same on the Auditor server with the export of Server 1. Then `sudo rmdir /mnt/check` on both.
- These lines and this check were **not tried** here: no network file system was available. The path that a client gives can differ on your store.
- `limit:` the store knows a server by its address. A person with full control of one server can take the other's address. Kerberos on the store would close this; this guide does not set it up.

**The units.** The release holds them in the folder `systemd/`. They need no change. Copy them from `systemd/` of the release. The folder that a job writes to is the site's own, so it is added in a drop-in.

| Server | Units | Time | Drop-in names |
|---|---|---|---|
| Server 1 | `cms-filecopy.service`, `.timer` | 22:00 | the second store (section 10.5) |
| Server 1 | `cms-backup.service`, `.timer` | 23:00 | the backup store |
| Auditor server | `cms-auditor-backup.service`, `.timer` | 23:00 | the backup store |

On Server 1, for the backup (the folders were made in section 10.5; `backup-server1.pub` is the file of section 9):
```
sudo install -m 0644 backup-server1.pub /etc/cms-backup/backup-server1.pub
sudo cp systemd/cms-backup.service systemd/cms-backup.timer /etc/systemd/system/
sudo systemctl edit cms-backup.service
```
In the editor, write the drop-in **between the two comment lines** that the editor shows (it is saved as `cms-backup.service.d/override.conf`):
```
[Unit]
RequiresMountsFor=<folder of the backup store>

[Service]
ReadWritePaths=<folder of the backup store>
```
Then:
```
sudo systemctl daemon-reload
sudo systemctl enable --now cms-backup.timer
sudo systemctl start cms-backup
journalctl -u cms-backup
```
Expected: `backup made:`, the name of the new file, `cms-<UTC time>.dump.enc`, and its SHA-256. On the Auditor server do the same with `cms-auditor-backup`; the file is `cms-auditor-<UTC time>.dump.enc`.

- Without the drop-in the job cannot write, and the unit fails.
- `pg_dump` of the same PostgreSQL version as the server must be on the computer.
- The plain dump never reaches a disk. A backup that fails leaves no file.
- The folder must exist. A file is never replaced. Keep the file name: a renamed backup is refused.
- A file whose name begins with `.backup-` is left by a run that was stopped. It cannot be opened. Remove it.
- The table of open sign-ins is left out. After a restore, every officer signs in again.
- **Keep the SHA-256 of each backup away from that server**, for example in the register of the Lab Manager, with the file name. Anybody who has the public key can make a file that opens, so the file does not show who made it. A forged file can run programs when it is restored. For Server 1, the SHA-256, name and size of each backup are also in the audit log of the Auditor server, as the entry `backup.made`, within a few minutes while `cms-server` runs; take the SHA-256 from there. **Before every restore and every drill**, run `sha256sum <file>` and compare. If it differs, do not restore the file.
- A backup made in this way raises no alert. A command that is refused, the use of `psql` with this account, or reading a table with it in any other way than the backup does, raises one.
- **Not seen:** somebody with this password who copies a table with the same command as the backup, or who runs `pg_dump` on Server 1. So keep the configuration files that hold this password closed to other users.

**Old backups.** After a backup that was made, the job of Server 1 and the job of the Auditor server each remove the old backups of their own kind.
- **Kept:** every backup of the last 90 days, and the newest backup of each calendar month for a year. Months are those of UTC, as in the file names.
- **Never removed:** the 90 newest files, whatever the clock or the file names say. So after a long time without a good backup, old ones stay.
- **Only the job's own files** in its folder: plain files named `cms-<UTC time>.dump.enc`, on the Auditor server `cms-auditor-<UTC time>.dump.enc`. A file with another name, a link or a folder is left alone.
- **Nothing is removed** when the backup of this run failed, or when a file name holds a time in the future. Then see the server's clock and that file.
- **What was removed** is in the job's log: `journalctl -u cms-backup` or `journalctl -u cms-auditor-backup`, one line `removed old backup:` for each file. It is not written to the audit log.
- **A removal that fails** is a line `old backups were not removed:` in the same log. The backup still counts as made: the unit does not fail and the page **Backups** shows success. So the named person reads this log once a month.
- **A backup store that writes once** refuses every removal. The job then says so each night once there is something to remove. The store's own rule decides how long a backup stays there: set it to this rule or longer.
- The clock of the server must be right. With a clock that is far ahead, only the rule of the 90 newest files protects the older ones.
- **The removal does not wait for a restore drill.** Do the drill every 3 months all the same (section 13.1).
- The copies that were carried off the site are not removed. A named person looks after them.

**The page Backups of the Super Admin** shows when the backup and the file copy of Server 1 last ended and whether they succeeded. It warns when a run is missing, failed or older than 26 hours. Each of the two units writes this to `/var/lib/cms-jobs`, a folder that systemd makes (`StateDirectory`). A run by hand, outside systemd, is not recorded. So after an installation or an update the page says "No record of a run" until the unit has run once. An update needs the new unit files and `sudo systemctl daemon-reload`.

**No alert is raised, and no page shows the backup of the Auditor server.** So the named person of each server looks every working day:
```
systemctl --failed
ls -l <folder of the backup store>
```
Expected: no failed unit, and a backup file of last night.

### 13.1 The restore drill
The drill shows that a backup can be restored and that the copy is right. It restores into an **empty** database on a spare computer. It does not touch a running database and it puts nothing on hold.

**Who takes part**
- The named person of the server whose backup is tested runs the drill: for Server 1 the person for the main server, for the Auditor server the person for the Auditor server.
- The Lab Manager and the Auditor bring the private key **of that server** (section 9), and take it away again.

**Once: prepare the spare computer**
1. Its disk is encrypted (section 2.1). The restored copy holds case data.
2. Install PostgreSQL with `pg_trgm` (section 5), the same major version as the servers, and copy `cms-server` and `cms-auditor` to `/opt/cms/`.
3. Make the account of the drill. It needs no right except to own the empty database. Do not use a superuser, and do not make it a member of `pg_execute_server_program`, `pg_read_server_files` or `pg_write_server_files` (the drill refuses these three; it cannot refuse a superuser):
```
sudo -u postgres psql -c "CREATE ROLE cms_drill LOGIN" -c "\password cms_drill"
```
Allow it to sign in: add `local all cms_drill scram-sha-256` to `pg_hba.conf` **above** the line `local all all peer`, then `sudo systemctl reload postgresql`.

4. For drills of the Auditor's backup, make the accounts that its database names. Without them the drill fails with `role "cms_auditor" does not exist`:
```
sudo -u postgres psql -c "CREATE DATABASE cms_setup"
sudo -u postgres /opt/cms/cms-auditor install -db "host=/var/run/postgresql dbname=cms_setup"
sudo -u postgres psql -c "DROP DATABASE cms_setup"
```

**Each drill**
1. Make the empty database:
```
sudo -u postgres psql -c "CREATE DATABASE drill OWNER cms_drill"
```
2. Bring the newest backup file on removable media, the private key of that server, and the Auditor's public signing key `auditor-signing.pub`.
3. Find the SHA-256 that was kept for the file: for Server 1 in the audit log on the Auditor server (`backup.made`). Write `drill.json`, mode 0600:
```
{
  "database": "postgres://cms_drill:<password>@/drill?host=/var/run/postgresql",
  "auditor_key": "<path>/auditor-signing.pub"
}
```
`auditor_key` is the first key of the Auditor server, or a later one. After a change for a lost or stolen key it must be the **new** public key (section 9a).

4. Run it. Use a new report name each time; a report is never replaced. Give the SHA-256 with `-sha256`; without it the drill runs, and the report says `Expected SHA-256: none given`.
```
/opt/cms/cms-server  restore-drill -config drill.json -key backup-server1.key -in cms-<UTC time>.dump.enc -report drill-<date>.txt -sha256 <SHA-256>
/opt/cms/cms-auditor restore-drill -config drill.json -key backup-auditor.key -in cms-auditor-<UTC time>.dump.enc -report drill-auditor-<date>.txt -sha256 <SHA-256>
```
The first line is for a backup of Server 1, the second for one of the Auditor server. Each needs its own empty database.

5. Read the report. It begins with `Result: PASSED` or `Result: FAILED`. A failed drill names the reason. Tell the Lab Manager and the Auditor, and keep the backup file.
6. Remove the copy, and take the private key away:
```
sudo -u postgres psql -c "DROP DATABASE drill"
```
7. Fill in the form below and keep it with the report.

**What the drill checks**
- When `-sha256` is given: the file has that SHA-256. If not, nothing of it is restored.
- The whole backup is accepted before anything is restored: not changed, not cut, not renamed, and this key.
- The add-only triggers of the copy are there. Owners and rights are not restored in a drill, so they are not checked.
- For Server 1: the rows of cases, files, items and users are what the blocks of the copy give. The report line is `Rows against the ledger:`.
- Every block against its code and the chain.
- Every receipt against its block and the Auditor's key. The report says how many blocks have no receipt. A few of the newest may wait for one; a larger number needs a reason.
- A backup that holds no record of the ledger fails the drill.
- For the Auditor server: the audit log against its heads and the signed checkpoints. The report line `Audit log:` gives the number of entries and the number the newest checkpoint states. `no checkpoint states it` needs a reason.
- For Server 1, if `drill.json` names the running Auditor: for each case, the Auditor's signed count.

**Comparing with the running Auditor (Server 1 only).** Keep a second file for the Auditor's drill: it refuses these entries. Add to the `drill.json` of Server 1's drill the four entries `auditor_url`, `auditor_fingerprint`, `tls_cert` and `tls_key`, as in `cms-server.json` (section 10.3).
- The Auditor answers only the main server's certificate. So the spare computer then needs `main.crt` and `main.key`, and a firewall rule to the Auditor's port. With that key it can act as Server 1 towards the Auditor. Decide this with the Auditor, and remove the key and the rule after the drill.
- Without these entries, or when the Auditor does not answer, the drill goes on and the report says `Auditor: not compared`.
- An answer that the Auditor did not sign fails the drill.
- The blocks that belong to no case (user changes) are not compared with the Auditor.

**Form: result of a restore drill**

| Item | Entry |
|---|---|
| Date of the drill | |
| Server (main or Auditor) | |
| Backup file | |
| SHA-256 of the backup (from the report) | |
| Result (PASSED or FAILED) | |
| Last record (from the report) | |
| Blocks without a receipt (from the report) | |
| Auditor compared (main server only) | |
| Time taken | |
| Spare database removed and private key taken away | |
| Remarks, and the reason if failed | |
| Name and signature of the person who ran it | |
| Name and signature of the Lab Manager | |
| Name and signature of the Auditor | |

- Tried on test data of 232 MB (Server 1) and 334 MB (Auditor): the backups took 3 and 7 seconds, each drill under 5 seconds. Real data will differ. **Not tried:** two real machines.

**Restoring the main server**
**Use the newest backup, and know what it lacks.** A record made after the backup was made is not in it. The Auditor server still has its block, names it as missing and holds the **whole ledger**. Step 6 puts such records back from the Auditor's copy. When all are back and match, the hold ends by itself (step 8). The restore is an incident: the Auditor and the Lab Manager write and sign the incident record all the same.

**Do not start `cms-server` between the restore and step 6.** A server that runs writes new records under the numbers of the missing ones. Then nothing can be put back: restore the backup again. The one exception is under "The database is ahead of the Auditor" below.

1. Done by the person for the main server. Stop the programs: `sudo systemctl stop cms-server cms-dblog cms-filecopy.timer cms-backup.timer`.
2. The emergency account is opened by the Lab Manager and the Auditor together.
3. Compare the SHA-256 of the backup file with the one that was kept when it was made (above). If it differs, stop. Then open the backup on a computer with `cms-server` and the private key. Do this on an encrypted disk: the opened dump holds case data.
```
cms-server backup-open -key backup-server1.key -in cms-<UTC time>.dump.enc -out cms.dump
```
It writes `cms.dump` only when the whole backup was accepted. A refusal means the file was changed or cut, was renamed, or the key is another one.

4. Restore into an empty database.
   - **On a server that is already closed** (section 8), open the superuser for this work, and close it again after it (the `sed` lines of section 6.4, step 5):
```
H=$(sudo sh -c 'ls /etc/postgresql/*/main/pg_hba.conf')
sudo sed -i '1i local all postgres peer' "$H" && sudo systemctl reload postgresql     # open
```
     After the last command of this step, and also if the work stops half way:
```
sudo sed -i '1d' "$H" && sudo systemctl reload postgresql                              # close
sudo -u postgres psql -d cms -c "SELECT 1"      # must be refused: no pg_hba.conf entry
```
     If it answers `1`, the door is still open: remove the line `local all postgres peer` from `$H`, reload, and check again.
   - **On a server whose database is still there,** keep it for the examination. Rename it first. The Auditor server's connection must be shut out:
```
sudo -u postgres psql -v ON_ERROR_STOP=1 -c "ALTER DATABASE cms WITH ALLOW_CONNECTIONS false" \
  -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'cms'" \
  -c "ALTER DATABASE cms RENAME TO cms_damaged"
```
   - **On a new server,** the accounts must exist first: make them with `bootstrap` on a spare database, then remove it.

Then:
```
sudo -u postgres psql -c "CREATE DATABASE cms_setup"
sudo -u postgres /opt/cms/cms-server bootstrap -db "host=/var/run/postgresql dbname=cms_setup"
sudo -u postgres psql -c "DROP DATABASE cms_setup"

sudo -u postgres psql -c "CREATE DATABASE cms_restore"
sudo -u postgres pg_restore --exit-on-error -d "host=/var/run/postgresql dbname=cms_restore" cms.dump
sudo -u postgres /opt/cms/cms-server bootstrap -db "host=/var/run/postgresql dbname=cms_restore"
sudo -u postgres psql -c "ALTER DATABASE cms_restore RENAME TO cms"
sudo -u postgres /opt/cms/cms-server bootstrap -db "host=/var/run/postgresql dbname=cms"
sudo -u postgres /opt/cms/cms-server migrate -db "host=/var/run/postgresql dbname=cms"
```
- `migrate` is for a backup that was made with an earlier release: it changes the tables to this release, as in step 6 of section 6.4. Of a backup of this release it changes nothing.
- **Why another name first:** the Auditor server reads the database `cms` every 30 seconds. A half-restored `cms` is one more difference, and the hold then does not end by itself.
- The second `bootstrap` puts the health figures on the name `cms` again.
- Put `cms.dump` where the account `postgres` can read it (`sudo chown postgres cms.dump`).
- Stop at the first error: a command after a failed one can seem to succeed on the old database.
- `bootstrap` gives the database its access rules and its health figures again. It also makes the empty table of the open sign-ins, which a backup leaves out, from the program itself.
- Run no SQL file that lies beside the backups. A file `sessions.sql` that an earlier release made is not used any more: delete it.
- On a new server, then set the passwords (section 6.3), make the Super Admin accounts (section 6.2) and apply section 8. On the same server they are still there.
- Tried on PostgreSQL 16 as the superuser, on a new test server and on a closed server with its database renamed, restoring straight into `cms`. **Not tried:** restoring as `cms_restore` and renaming it, and with the emergency account.
- Delete `cms.dump` after the restore.
- **If you renamed a database to `cms_damaged`,** fill in this form now and keep it with the incident record. That database holds case data, also data of cases that are erased later, and nothing removes it by itself.

| `cms_damaged` | Entry |
|---|---|
| To be removed on (date) | |
| Lab Manager: name and signature | |
| Auditor: name and signature | |
| Removed on (date), with both signatures | |

  On that date, when the examination has ended, the two open the emergency account (section 7) on Server 1:
```
psql -U cms_emergency -d cms
SET ROLE cms_owner;
DROP DATABASE cms_damaged;
SELECT datname FROM pg_database WHERE datname = 'cms_damaged';
\q
```
  Expected: `DROP DATABASE`, then no row. Then renew the password (section 7). If the database is still needed, write a new date and the reason, and both sign. The command raises an alert; note it in the record.

5. Restore the key files, and the evidence files if they are lost (section 10.5). The folder of the evidence files must be mounted, with its mark `.cms-evidence-store`. Mount the second store too, and see that `/etc/cms/cms-server.json` holds the entry `second_storage` (section 10.3). If a record names a file that the storage does not hold, `put-back` takes its size from the second store. That size can never be corrected, so `put-back` refuses when the entry is missing.
6. **Put back the records that the backup lacks.** Do this also when you do not know whether it lacks any.
   - On the Auditor server, the person for the Auditor server writes the Auditor's copy of the ledger into a **new** file:
```
sudo -u cms-auditor /opt/cms/cms-auditor copy-out -config /etc/cms-auditor/cms-auditor.json /tmp/ledger-copy.jsonl
```
   - The command first checks the Auditor's own copy. If that check fails it writes nothing: stop, this is an incident of the Auditor server.
   - The file holds **case data**. Carry it to Server 1 on encrypted removable media. Delete it on both servers and on the media afterwards.
   - On Server 1, with `cms-server` stopped, the person for the main server gives the file to the account `cms` (`sudo chown cms <file>`) and runs:
```
sudo -u cms /opt/cms/cms-server put-back -config /etc/cms/cms-server.json -in <file>
```
   - It says how many blocks it put back, from which number to which. Keep its whole output with the incident record.
   - It changes nothing that is there. It adds the missing blocks with their first signatures and receipts, and then the case, item and user records that they give. All of it is added, or nothing.
   - Run it again if you are not sure. When nothing is missing it says so.
7. Start the programs: `sudo systemctl start cms-server cms-dblog cms-filecopy.timer cms-backup.timer`. A full check must match the Auditor's copy before work starts again. It runs every hour. If the emergency account was used, renew its password (section 7). Then run the checks of section 14.1.
8. **The hold ends by itself** when every block of the Auditor's copy is back and a full check matches. The Auditor server asks for that check after its next comparison, so this takes a few minutes at most on a small ledger. The pages then say "Work goes on, signatures missing".
   - It does so only when nothing but missing records at the end was ever found. A changed or extra record or row, another hold, a restore of the Auditor server, or a refused or late block while it stood: the hold stays until the two signatures.
9. **Sign the incident**, whether the hold ended or not, as after any hold (below, step 6 of "Restoring records after a hold"). An incident can hold the whole ledger and also single cases: both officers then sign once for each hold, until the page shows the incident as released. The alert stays until then.
10. After the release, if the output named files of erased cases, or an erasure was ordered after the backup, run `cms-server erase` (user guide, section 3).

**If `put-back` refuses, it changes nothing.** It names the block.

| What it says | What it means | What to do |
|---|---|---|
| `cms-server answers on ...: stop it first` | The server runs | Stop it. If it ran since the restore, restore the backup again |
| `block N of this database is not the block that the Auditor holds` | The server ran after the restore, or the database was changed | Restore the backup again. If it happens again, treat it as an incident |
| `this database holds block N, which the Auditor's copy does not have` | The Auditor has less than this database | See below |
| `the copy is refused` | The file was changed, cut, or is from another Auditor server | Make a new file. If it happens again, treat it as an incident |
| `no revocation list was current` or `a revocation list that is not stored` | A list of cancelled DSCs that a record names is missing | Put that list into the folder of `crl_dir` and run it again |
| `put the entry "second_storage"` | A file that a record names is not in the storage, and the settings do not name the second store | Add the entry (section 10.3) and run it again |
| `the second_storage folder does not hold the mark` | The second store is not mounted, or the entry names another folder | Mount it, or correct the entry, and run it again |
| `the storage ... is the disk mounted?` | The folder of the evidence files is not there | Mount it and run it again |

**The database is ahead of the Auditor.** `put-back` says which case it is.
- **The extra blocks have no receipt, and `cms-server` has not run since the restore.** The backup holds blocks that had not yet reached the Auditor. This is the one case in which `cms-server` is started before step 6 is done:
  1. Start it: `sudo systemctl start cms-server`. It sends the blocks by itself, usually within a minute.
  2. Wait until the Auditor's pages show the newest block number of the database under **Ledger**.
  3. Stop it: `sudo systemctl stop cms-server`. Run step 6 again with a **new** copy. It must say that no block is missing.
- **The extra blocks have no receipt, and `cms-server` has run since the restore.** Treat it as an incident.
- **One of them has a receipt.** The Auditor server held the block and no longer does, or the copy is old. Make a new copy. If the new one lacks the block too, this is an incident: change nothing, and see whether the Auditor server was restored ("Restoring the Auditor server", below).

**What no record holds is lost.** The ledger and the Auditor's copy hold records. They do not hold the other tables. For what was done after the backup:

| Table | What is lost | What to do |
|---|---|---|
| `ledger_blocks`, `receipts`, `users`, `cases`, `case_files`, `items` | Nothing, for every record that the Auditor received. Step 6 puts them back | Nothing |
| Records that the Auditor never received | The records of the last moments before the loss, if the server could not send them | Each officer looks at his or her last actions and does a missing one again |
| `files` (the list of stored files) | Put back for the files that a record names. The type is read from the file; the time is that of the first record that names it | Nothing. A file that the storage does not hold is named: put it back with `cms-server filerestore` (section 10.5) |
| `file_uploads` (who uploaded a file) | Uploads of files not yet named by a record | The officer uploads the file again |
| `drafts` (cases typed but not registered) | All drafts saved after the backup | The IO types the case and uploads its files again |
| `pending_actions`, `pending_signatures`, `pending_lists` (waiting for a signature) | Actions that were prepared or half signed | Start the action again |
| `sessions` | All open sign-ins | Every officer signs in again |
| `sign_ins` (record of sign-ins) | The sign-ins after the backup. Their numbers are not used again | Nothing. The audit log on the Auditor server has them |
| `user_secrets` (passwords and authenticators) | A password and authenticator set after the backup. The database has the older ones, or none. `put-back` **names these officers** | Tell each one. An officer with none sets them up again (section 11.3). An officer who set one alone after the backup (user guide, 1.0a) is refused until two officers reset the sign-in. If the older ones work again, have the account's password and authenticator set new, where your release has a reset |
| `item_secrets` (lock codes of devices) | The codes of items registered or corrected after the backup. `put-back` names the items | The record still says that a code is held, and the system no longer has it. The IO gives the code to the analyst by the laboratory's own written procedure |
| `audit_queue` (audit entries not yet sent) | Entries that the lost server had not sent | Nothing can bring them back. `put-back` moves the numbering past the Auditor's, so no number is used twice |
| `erased_files` | Put back from the erasure orders | Run `cms-server erase` if files of an erased case are still there |
| `revocation_lists`, `hold_lists`, `receipt_alerts` | Read again from the folder of `crl_dir` and from the Auditor server | Nothing. Bring the newest lists as always |
| `auditor_heads` (the Auditor's signed heads, one an hour) | The statements after the backup. A new one is taken within a minute of the start | Nothing |

- A restore that is planned while both servers run, and with no hold, is done inside a maintenance window (section 6.4). After a failure of Server 1, or while a hold stands, no window can be opened: the alerts stand, and are written in the incident record. Inside a window the steps are the same, `put-back` included and before `cms-server` is started. The main server is not compared until the window is closed, so close it and wait for **Full check matched**.
- Before a restore is needed, the drill of section 13.1 shows that the backup is good.

**Restoring records after a hold**
1. Read the alert on the Auditor server: `SELECT alert_no, detail FROM alerts WHERE kind = 'mismatch';`. It names each record and field, the right value and the value found.
2. The Lab Manager and the Auditor open the emergency account. It runs `SET ROLE cms_owner;`.
3. Put back each row. The case tables can be updated directly.
4. A ledger block is add-only. Take its bytes and code from the Auditor's table `blocks`. In one transaction: `ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only;`, `UPDATE` the columns `envelope` and `code` of that block, then `ALTER TABLE ledger_blocks ENABLE TRIGGER ledger_blocks_add_only;`.
5. Wait for a full check to match. It runs every hour, and at once after the alerts that the restore raises.
6. Release the hold. The Auditor opens the alert on the Auditor server's pages, writes the incident record and signs. Then the Lab Manager signs on Server 1, under **Alerts** (user guide, sections 3 and 6).

7. Run the checks of section 14.1, and renew the password of the emergency account (section 7).

- There is no command that restores by itself.

**Restoring the Auditor server**
1. Done by the person for the Auditor server. Compare the SHA-256 of the backup file with the one that was kept when it was made. If it differs, stop. Then open the backup with the private key, on an encrypted disk:
```
cms-server backup-open -key backup-auditor.key -in cms-auditor-<UTC time>.dump.enc -out auditor.dump
```
2. Restore into an empty database. **On a new server,** the accounts must exist first:
```
sudo -u postgres psql -c "CREATE DATABASE cms_setup"
sudo -u postgres /opt/cms/cms-auditor install -db "host=/var/run/postgresql dbname=cms_setup"
sudo -u postgres psql -c "DROP DATABASE cms_setup"

sudo -u postgres psql -c "CREATE DATABASE <Auditor database>"
sudo -u postgres pg_restore --exit-on-error -d "host=/var/run/postgresql dbname=<Auditor database>" auditor.dump
sudo -u postgres /opt/cms/cms-auditor install -db "host=/var/run/postgresql dbname=<Auditor database>"
```
The last command gives the database its access rules again.

3. Delete `auditor.dump`. Set the passwords of `cms_auditor` and `cms_auditor_backup`, add the sign-in rules (section 10.2), and put back the keys and the configuration file.
4. Before `serve`, run `cms-auditor restored -config <file>`. It holds the whole ledger. Do not leave this out. The Auditor places the same hold by itself when Server 1 shows a receipt for a block that the Auditor no longer has, but it can do so only for blocks that have a receipt there.
5. Start `cms-auditor serve -config <file>`. Leave `cms-server` running on Server 1. Put back the **same** Auditor signing key: with another key the old receipts prove nothing.
6. Server 1 now sends the blocks that the backup lacks, by itself, usually within a minute. Each lost block comes back with the receipt it had. Blocks made meanwhile are stored without a receipt until the release.
7. On the Auditor's pages, wait until the newest block number under **Ledger** has stopped rising for two minutes, and check that the log of `cms-server` has no new message about a refused block. Then run a check under **Integrity checks** and wait for it to match.
   - **With the access gateway (section 15): send the recordings again.** The gateway remembers what it has sent, and does not send it a second time by itself. Recordings made since the backup are missing on the Auditor server, and no alert says so. On the gateway:
```
sudo systemctl stop cms-gatewaylog
sudo rm /var/lib/cms-gatewaylog/place
sudo systemctl start cms-gatewaylog
```
     Every recording that is still on the gateway is sent from its start. The Auditor server keeps each part once. A recording that was removed from the gateway, and is not in the backup, is lost: note it in the incident record.
8. The Lab Manager and the Auditor bring the newest checkpoint file from the removable media to the Auditor server and run `cms-auditor checkpoint -config <file> -compare <checkpoint file>`. It must say that the records here agree with the checkpoint. It checks the Auditor's signature on the file, works out the root again from the records it has, and checks that the audit log still holds the last entry the file names. If it reports fewer records or another root, do not sign: find the missing records first.
9. Both sign the release: the Auditor on the Auditor server's pages, then the Lab Manager on Server 1. Prepare it only after step 7, because it names the number of blocks of the last check. The number must not be smaller than the number of records in the checkpoint file. The Auditor's password and authenticator come back with the database; the key file `totp_key` must be put back from its sealed copy.

**Alerts that a restore raises.** Write them in the incident record.
- `restored`: the hold itself. If nobody ran the command, this alert names the first block that was found missing.
- `refused (check 1)`, "block ... does not follow block ...": the first block that was ahead of the restored copy. After it the lost blocks are sent.
- `no comparison`: the time the Auditor was off.
- `audit_log`, "entries ... are missing": the audit log entries that Server 1 had sent after the backup. **They cannot be got back.** Server 1 removes an entry once the Auditor has stored it. The text of the alert says they were removed on Server 1 before they were sent; after a restore that is not the reason.
- `audit_log`, "the main server found that this server no longer holds what it stated before": Server 1 keeps, each hour, the number of the last entry of the audit log and of the alerts. After a restore these numbers are lower. It comes once, within about an hour. **Without a restore before it, it means that the Auditor's database was changed:** treat it as an incident of the Auditor server.
- An alert `refused` for a block that "is not the block that this server gave a receipt for" means the ledger on Server 1 was changed. Do not release the hold; treat it as an incident of Server 1.

## 14. Checks after installation

### 14.1 Database, from the open `postgres` session
Run these in the database `cms`.

**Repeat these checks after every restore and every maintenance window.** The programs check the triggers and rights themselves; keep this hand check as well. After section 8 the Lab Manager and the Auditor run them as the emergency account: `psql -U cms_emergency -d cms`, then `SET ROLE cms_owner;`, then the commands below, then `\q`. Renew the password afterwards (section 7). The check raises an alert; note it in the record.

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
SELECT rolname, rolcanlogin, rolsuper, rolcreaterole, rolconnlimit FROM pg_roles
WHERE rolname LIKE 'cms\_%' ORDER BY rolname;
```
Expected: `cms_owner` and `cms_health` cannot log in. All other `cms_` accounts can. None is a superuser or may create roles. Each `cms_admin_` account has a connection limit of 5 or less.

**Memberships**
```
SELECT r.rolname AS role, m.rolname AS member, a.inherit_option, a.set_option, a.admin_option
FROM pg_auth_members a
JOIN pg_roles r ON r.oid = a.roleid JOIN pg_roles m ON m.oid = a.member
WHERE m.rolname LIKE 'cms\_%' ORDER BY 1, 2;
```
Expected: `cms_owner` given to `cms_emergency` with inherit `f`, set `t`, admin `f`. `cms_health` given to each `cms_admin_` account with admin `f`. No other row.

**Tables and protection**
```
SELECT version, alg, sha256 FROM schema_migrations ORDER BY version;

SELECT c.relname, pg_get_userbyid(c.relowner) AS owner FROM pg_class c
WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r' ORDER BY 1;

SELECT c.relname, t.tgname, t.tgenabled FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
WHERE NOT t.tgisinternal ORDER BY 1, 2;
```
Expected:
- One row for each migration file of the release, each with `SHA-256`.
- Every table is owned by `cms_owner`.
- `ledger_blocks`, `receipts`, `revocation_lists`, `schema_migrations`, `files`, `case_files`, `item_secrets`, `sign_ins`, `file_uploads`, `receipt_alerts`, `hold_lists`, `erased_files` and `auditor_heads` each have an `_add_only` and a `_no_truncate` trigger.
- `tgenabled` is `O` on every row. Any other letter means that a trigger is switched off.
- The only other row is `audit_queue` with `audit_queue_number`.
- The programs look at more than these commands show: rules, child tables, functions, settings and the like (section 10.3, what the program does at start).

Close the `postgres` session when all checks pass.

**These checks raise alerts.** Once `cms-server dblog` runs, the sessions of sections 14.1 and 14.3 are recorded on the Auditor server as alerts, because a person typed them. Note in the installation record when they were run.

### 14.2 The server program

| # | Command or action | Expected result |
|---|---|---|
| 1 | `cms-server check -config …` (section 10.3) | In order, and no "past its next update" |
| 2 | Open the `origin` address on an officer's computer | The sign-in page, with no certificate warning |
| 3 | `journalctl -u cms-server` | "listening"; no "Auditor cannot be reached" |
| 4 | `journalctl -u cms-dblog` | "sending the database log"; no "cannot be sent" |
| 5 | Wait five minutes with nobody working in the database | No new alert on the Auditor server |

### 14.3 Sign-ins to the database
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
| 10 | Super Admin's computer | Command B with `dbname=postgres` | Refused: `no pg_hba.conf entry` |
| 11 | Super Admin, through the gateway, after section 15 | `ssh -t <name>@<gateway> database`, then `SELECT * FROM public.cms_health();` | Four health figures |
| 12 | The same session | `\c cms` | Refused: `no pg_hba.conf entry` |

Command A:
```
psql "host=<Server 1 address> dbname=cms user=cms_auditor_ro sslmode=verify-full
  sslrootcert=ca.crt sslcert=auditor.crt sslkey=auditor.key" -c "SELECT current_user"
```
Command B:
```
psql "host=<Server 1 address> dbname=cms user=cms_admin_<name> sslmode=verify-full
  sslrootcert=ca.crt" -c "SELECT * FROM public.cms_health()"
```
- The database takes the Super Admin's sign-in from the gateway's address only (section 8.1). So run checks 11 and 12 once section 15 is done.
- Checks 1, 2, 4 to 10 and 12 each raise an alert. Check 11 is kept as a notice.
- Run checks 9 and 10 before section 15. After it the firewall of Server 1 refuses these connections, and PostgreSQL sees nothing of them.
- Do not test with the emergency account. Each use needs two people and raises an alert.

### 14.4 Log
```
sudo ls -l /var/log/cms-postgresql
sudo -u cms sh -c 'ls /var/log/cms-postgresql'
```
Expected: `.csv` log files, owner `postgres`, group `cms-dblog`, rights `-rw-r-----`. The second command is refused.

### 14.5 Further checks
| Check | State |
|---|---|
| Change a test row: an alert within 60 seconds | On a test system, or before go-live with a case made for this test: as `cms_app`, run `UPDATE cases SET offence = offence \|\| ' x';` in `psql`, wait 60 seconds, then on the Auditor server run `SELECT alert_no, time, kind, reason FROM alerts;` in its database. There are alerts of the kind `command` within seconds, and one of the kind `mismatch`. The command is in the table `db_log`. The case is then on hold: throw the test database away, or follow section 13 |
| The Super Admin is refused case records and their own activity log | Built: on a test system, sign in as the Super Admin. In the same browser open `<origin>/api/cases/record?case=<a case number>`: the page says `You may not take this action.` Open `<origin>/api/activity`: `404 page not found`, because the main server shows the log to nobody. Then on the Auditor server run `SELECT time, user_id, role, action, target, result FROM audit_log ORDER BY event_no DESC LIMIT 5;` in its database: both tries are there, with the results `refused:not_allowed` and `refused:not_found` |
| Release is refused when the Auditor cannot be reached | Built: on a test system, stop `cms-auditor`, then let the officer who releases a report sign the release. It is refused with "The Auditor server cannot be reached", and nothing is saved. Start `cms-auditor` again |
| Restore drill | Built: section 13.1. A nightly run that fails is seen only with `systemctl --failed` |
| Pages respond in time under load | **Not available yet (feature F9.3)** |
| Administrator sessions are recorded, and no direct way is open | Built: section 15.7 |

### 14.6 Starting again after a restart or a power cut
The services and timers start by themselves. Nothing is typed, except the disk passphrase if the site has chosen that (section 2.1). Start the Auditor server first when both are off.

1. On each server: `systemctl --failed` shows nothing, and `systemctl is-active` shows `active` for PostgreSQL (`postgresql@16-main`), `nftables`, and `cms-server` and `cms-dblog` or `cms-auditor`.
2. On Server 1: `sudo -u cms /opt/cms/cms-server check -config /etc/cms/cms-server.json`, and `journalctl -u cms-server -b`.
3. The storage and the second store are mounted: `findmnt <folder>`.
4. Officers sign in again. The signing program is started again on each computer (section 12).
5. A record that was being signed when the server stopped: open the custody history of the case. If the record is there, do not sign it again.

- Blocks that could not reach the Auditor server are sent by themselves. No command is needed.
- Expected alerts: the group of refused `postgres` sign-ins (section 8.2), and `no_comparison` for the time one server was away. A hold on a case or on the ledger is **not** expected: treat it as an incident.
- If `postgresql@16-main` stays at `activating`, look at its newest log in `/var/log/cms-postgresql`, then `sudo systemctl restart postgresql@16-main`.

## 15. Access gateway for administrators
Administrators reach Server 1, the storage and the database **only** through the gateway. Each session is recorded and copied to the Auditor server (ADR-038). Do this after sections 1 to 14.

**Keep the console of each machine at hand** while you do this. A mistake can lock you out of SSH.

**What is needed:** `openssh-server`, `openssh-client`, `openssl`, `sudo`, `nftables` and PostgreSQL's client programs, all from the distribution. No other package.

**The files** are in `gateway/` of the release (in the source: `deploy/gateway/`). Replace every word in `< >` with your value. Lines that start with `#` explain.

| File | Goes to | Owner and rights |
|---|---|---|
| `sshd_config`, `ssh_config`, `pg_service.conf` | Gateway, `/etc/cms-gateway/` | root, 0644 |
| `cms-gateway-shell`, `cms-gateway-connect` | Gateway, `/etc/cms-gateway/` | root, 0755 |
| `sudoers` | Gateway, `/etc/sudoers.d/cms-gateway` | root, 0440 |
| `gateway.nft` | Gateway, loaded by `nftables` | root |
| `managed/sshd-managed.conf` | Server 1 and storage, `/etc/ssh/sshd_config.d/10-cms-managed.conf` | root, 0644 |
| `managed/server1.nft`, `managed/storage.nft` | Server 1, storage | root |

### 15.1 Accounts on the gateway
```
sudo groupadd cms-server-admins
sudo groupadd cms-db-admins
for a in cms-gwssh cms-gwdb cms-gwlog; do sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin $a; done
```
For each administrator:
```
sudo useradd --no-create-home --home-dir /nonexistent --shell /bin/sh --groups <cms-server-admins or cms-db-admins> <name>
sudo usermod -p '*' <name>      # no password sign-in; a "locked" account would be refused by SSH too
```
- The shell must be `/bin/sh`.
- Turn off the machine's ordinary SSH service. It would give a way in that is not recorded. The gateway itself is looked after at its console.
```
sudo systemctl disable --now ssh.socket ssh.service
sudo ss -ltn      # expected: no line with :22
```
  - On Ubuntu 24.04, `ssh.socket` holds port 22 and starts the SSH service at the first connection. Turning off the service alone leaves this way in open.
  - This was read in the Ubuntu package (`openssh-server` 9.6p1). It was **not run** on a machine.
  - On a system without `ssh.socket`, name `ssh.service` only.
- Name one person for the gateway. That person can defeat the recording (15.8).

### 15.2 Keys
On the gateway:
```
sudo install -d -m 0755 /etc/cms-gateway /etc/cms-gateway/admin-keys
sudo install -d -o cms-gwssh -g cms-gwssh -m 0700 /etc/cms-gateway/keys
sudo ssh-keygen -q -t ed25519 -N '' -f /etc/cms-gateway/ssh_host_ed25519_key
```
For each administrator:
- The administrator makes a key on their own computer, with a passphrase, and gives the **public** half. Put it in `/etc/cms-gateway/admin-keys/<name>` (root, 0644).
- For a server administrator, make the key that the gateway uses onwards. The administrator never gets it:
```
sudo -u cms-gwssh ssh-keygen -q -t ed25519 -N '' -f /etc/cms-gateway/keys/<name>
```
Copy the **public** half (`keys/<name>.pub`) to Server 1 and the storage, as `/etc/ssh/cms-keys/<name>` (root, 0644). Make the folder first on each of the two: `sudo install -d -m 0755 /etc/ssh/cms-keys`.

Put the host key of Server 1 and of the storage in `/etc/cms-gateway/known_hosts`, one line each: `<address> ssh-ed25519 <key>`. Read the key from `/etc/ssh/ssh_host_ed25519_key.pub` **at the console** of that machine.

Copy `ca.crt` (section 5.1) to `/etc/cms-gateway/ca.crt`.

### 15.3 Server 1 and the storage
1. Make an account with the same `<name>` for each server administrator.
2. Put the files of 15.2 in `/etc/ssh/cms-keys/`.
3. Install `sshd-managed.conf`. Remove every other `AllowUsers` and `AllowGroups` line. Check, then reload:
```
sudo sshd -t && sudo sshd -T | grep -E 'allowusers|authorizedkeysfile|passwordauthentication'
sudo systemctl daemon-reload
sudo systemctl restart ssh.socket            # only where `systemctl is-enabled ssh.socket` says `enabled`
sudo systemctl try-reload-or-restart ssh
sudo ss -ltn                                 # port 22 listens on the address you expect
```
- Where `ssh.socket` is in use (Ubuntu 24.04), it holds the port: a change of the address or the port takes effect only after these two steps. Read in the package, **not run**.
4. Load the firewall rules of the machine (`server1.nft`, `storage.nft`): make the folder `/etc/nftables.d/`, copy the file into it, add `include "/etc/nftables.d/*.nft"` at the end of `/etc/nftables.conf`, then `sudo systemctl enable --now nftables` and `sudo systemctl reload nftables`.
- If the rules of section 3 are loaded, also change them as their own comments say. A connection is taken only when every table allows it: without this, the gateway is refused.
- `storage.nft` is for a storage that runs Linux. On a storage appliance, limit its management pages and SSH to the gateway's address in its own settings, and turn off every service of its own that connects outwards.
- `storage.nft` and `gateway.nft` also refuse every connection that the machine itself starts, except those the file names. A file service that needs one of its own, for example to a key server for Kerberos, needs a line in `chain output`. After loading the rules, check that the evidence files can still be written and read.

### 15.4 The gateway itself
1. Copy the files of the table above. Check: `sudo visudo -c` and `sudo sshd -t -f /etc/cms-gateway/sshd_config`.
2. Load `gateway.nft` as in 15.3. Set the gateway's time as in section 2.3, then run `chronyc sources`: the Auditor server has `^*` in front.
3. Copy `systemd/cms-gateway-sshd.service` of the release to `/etc/systemd/system/`, then `sudo systemctl enable --now cms-gateway-sshd`.
4. Make the folder of the recordings:
```
sudo install -d -o root -g cms-gwlog -m 0750 /var/log/cms-gateway
```
- Watch its free space. A session that cannot be recorded is ended.
- **Keep a recording on the gateway until a later backup of the Auditor server holds it**: a backup that was made after the session ended and after the recording arrived (section 13). Until then the Auditor server has only one copy, and a restore of that server would lose it.

### 15.5 The copy to the Auditor server
1. Make the gateway's own certificate. **Do not use the main server's certificate.** The key is made on the gateway and never leaves it. On the gateway:
```
sudo install -d -m 0750 -o root -g cms-gwlog /etc/cms-gatewaylog
sudo sh -c 'cd /etc/cms-gatewaylog && umask 077 && openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
  -keyout gateway.key -out gateway.csr -subj "/CN=CMS gateway" && chown cms-gwlog gateway.key'
```
   Carry only `gateway.csr` to the CA computer (section 5.1). There, check the name and sign:
```
openssl req -in gateway.csr -noout -subject -verify
printf 'extendedKeyUsage=clientAuth\n' > gateway.ext
openssl x509 -req -in gateway.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -days <days> -extfile gateway.ext -out gateway.crt
```
   Carry `gateway.crt` back, and on the gateway run `sudo install -m 0644 gateway.crt /etc/cms-gatewaylog/`.
2. On the Auditor server add to the configuration of `cms-auditor`, then start it again:
```
  "gateway_listen": "<Auditor server address>:8447",
  "gateway_fingerprint": "<openssl x509 -in gateway.crt -outform DER | sha256sum>"
```
Open this port to the gateway only. In `/etc/nftables.conf` of the Auditor server, take into use the two lines for the gateway (the recordings and the time), with the gateway's address. Then run `sudo nft -c -f /etc/nftables.conf && sudo systemctl reload nftables`.
3. On the gateway, make the folder with `sudo install -d -m 0755 /opt/cms`. Copy `cms-server` to `/opt/cms/`, and write `/etc/cms-gatewaylog/gatewaylog.json`, owner `cms-gwlog`, mode 0600. The certificate and key of step 1 are beside it:
```
{
  "log_dir": "/var/log/cms-gateway",
  "place": "/var/lib/cms-gatewaylog/place",
  "auditor_url": "https://<Auditor server address>:8447",
  "auditor_fingerprint": "<64 characters, section 5.1>",
  "tls_cert": "/etc/cms-gatewaylog/gateway.crt",
  "tls_key": "/etc/cms-gatewaylog/gateway.key"
}
```
4. Install `systemd/cms-gatewaylog.service` and `sudo systemctl enable --now cms-gatewaylog`.
- A recording that `cms-gatewaylog` cannot read is an alert that names it. The other recordings are still sent. The person for the gateway finds the cause in `journalctl -u cms-gatewaylog`.

### 15.6 The gateway on Server 1 (hardware Option 1)
**Not tried.** The person with root on Server 1 then controls the recording too.

Do sections 15.1 to 15.5 on Server 1, with these differences.

| Where | Difference |
|---|---|
| 15.1, accounts | Make each administrator's account once, as in 15.1. The same account signs in to the gateway and, onwards, to Server 1 |
| 15.1, ordinary SSH | **Do not turn it off.** The gateway connects onwards to it. Let it listen on `127.0.0.1` only: add `ListenAddress 127.0.0.1` to `10-cms-managed.conf` and write `AllowUsers *@127.0.0.1` there. Then run the commands of 15.3, step 3, **before** you start `cms-gateway-sshd` |
| 15.2, `known_hosts` | The line of Server 1 begins with `127.0.0.1` |
| `ssh_config` | `HostName` of `server` is `127.0.0.1` |
| `sshd_config` of the gateway | `ListenAddress` is Server 1's address on the internal network |
| Storage | `AllowUsers *@<Server 1 address>`; in `storage.nft`, `gateway` is Server 1's address |
| Database | `host` in `pg_service.conf`, the `cms_admin_` line of section 8.1 and `admins` of the Auditor are **Server 1's own address** |
| Auditor's firewall | The line for `gateway_listen` names Server 1's address |

**Firewall.** Load **neither** `gateway.nft` **nor** `managed/server1.nft`. Change only `/etc/nftables.conf` of section 3, so that SSH is open to the administrators' computers and PostgreSQL is not:
1. At the top: `define admin = { <administrators' computers> }`.
2. In `chain input`, **replace** the line `ip saddr $admin tcp dport 5432 accept` with:
```
		ip saddr $admin tcp dport 22 accept         # the gateway
```
Do not add a line for `$gateway`. Sessions to the server and to the database stay inside Server 1.

3. In `chain output`, add two lines above `reject`:
```
		ip daddr $auditor tcp dport 8447 accept     # the recordings
		ip daddr $storage tcp dport 22 accept       # sessions on the storage
```
4. Check and load: `sudo nft -c -f /etc/nftables.conf && sudo systemctl reload nftables`.
- `gateway.nft` also limits what each recording account may reach. Without it those accounts can reach whatever Server 1 can reach.

**Checks.** Use these in place of the command of 15.7:
```
cms-server gateway-check -open <Server 1>:22,<Server 1>:8443 -refused <Server 1>:5432,<storage>:22
```
- [ ] From an administrator's computer, `ssh <name>@<Server 1>` answers `Give one of: server, storage, database`. So port 22 on the network is the gateway.
- [ ] On Server 1, `sudo ss -ltn` shows port 22 on `127.0.0.1` and on the internal address, and on no other address.
- The other checks of 15.7 are the same.

### 15.7 Checks
On each administrator's computer, with all servers running:
```
cms-server gateway-check -open <gateway>:22,<Server 1>:8443 -refused <Server 1>:22,<Server 1>:5432,<storage>:22
```
Expected: exit code 0, `answers, as it must` for the first list and `refused` for the second. The first list shows that the computer is on the network. Without it a computer that is switched off from the network would pass.
- [ ] Sign in through the gateway to `server`, `storage` and `database`.
- [ ] In the `database` session, type ``\echo `id` ``. Expected: `Resource temporarily unavailable`, and no line that begins `uid=`. So `psql` cannot start a shell.
- [ ] On the Auditor server, `cms-auditor recordings` lists these sessions, and `sudoreplay` shows what you typed.
- [ ] The database password is not in them: `grep -r <part of the password> <folder>` finds nothing. Then set a new password.
- [ ] Stop `cms-gatewaylog`. Within two minutes the Auditor's pages show an alert. Start it again.

### 15.8 What the gateway does not do
- It does not record a person at the console of a server or of the gateway, or through a management board or a virtual machine host. Decide who holds those, and keep them locked.
- A person with root on the gateway can turn the recording off. The Auditor sees a gateway that stops sending, not a session that was never recorded.
- A person who has root on a server through a recorded session can open another way in. The commands are in the recording; the content of a script may not be.
- The Auditor server is not managed through the gateway. Its own person works at its console.

- All database sessions run as one account, `cms-gwdb`. `psql` is started so that it cannot start a shell or any other program (`prlimit`, part of every distribution). It can still read and write the files that this account can; the account holds no key.

## 16. Sign-off

Software version (commit): ______________________  Date of installation: ______________________

| # | Item | Done | Remarks |
|---|---|---|---|
| 1 | Form of names filled in (section 1.3) | [ ] | |
| 2 | Disks of both servers encrypted and checked | [ ] | |
| 3 | Auditor server backups encrypted | [ ] | |
| 4 | Firewall rules in place and tested; no outside network | [ ] | |
| 5 | PostgreSQL settings and sign-in rules checked | [ ] | |
| 6 | Emergency account sealed in two halves | [ ] | |
| 7 | Master password of the main server sealed in two halves | [ ] | |
| 8 | Keys in place with the right file rights; sealed copies of the lock PIN key and of the keys of section 10.2, with the Auditor's `totp_key` | [ ] | |
| 9 | Write-once storage refuses deletion; retention period recorded | [ ] | |
| 10 | First users registered, their passwords and authenticator devices set, and first blocks checked by the Auditor | [ ] | |
| 11 | Checks of section 14 passed | [ ] | |
| 12 | Items still "Not available yet" listed and accepted | [ ] | |
| 13 | Nightly timers of both servers running, and first backups made | [ ] | |
| 14 | First restore drill of both backups passed (section 13.1) | [ ] | |
| 15 | Person and day named for the daily look for failed runs (section 13) | [ ] | |
| 16 | Access gateway in place; checks of section 15.7 passed; holder of each console named | [ ] | |
| 17 | The evidence files cross the network encrypted (section 3); the way is written here | [ ] | |
| 18 | No private key on removable media or on the CA computer except `ca.key`; `/root/cms-keys` removed on each machine (section 11.4) | [ ] | |
| 19 | Each server has its own export of the backup store; writing from one server to the other's is refused (section 13) | [ ] | |
| 20 | The fingerprint of `SHA256SUMS` on each server is the one on the signed release paper (section 4) | [ ] | |
| 21 | Port 8443 was open to one computer until section 11.3 was finished, and is open to the officers' network now (section 11.4) | [ ] | |
| 22 | On each officer's computer the files of the media and the certificate were compared with the signed release paper (section 12.1) | [ ] | |

| Role | Name | Signature | Date |
|---|---|---|---|
| Person for the main server | | | |
| Person for the evidence storage | | | |
| Person for the Auditor server | | | |
| Lab Manager | | | |
| Auditor | | | |
| Head of the facility | | | |
