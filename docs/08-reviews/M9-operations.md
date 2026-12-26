# M9: review record

F9.1 (backups and restore drill), F9.2 (hardening and the recorded gateway), F9.4 (installation guide), F9.5 (records put back after a restore). F9.3, the load test, is a measurement and comes later.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at ec2488b, 2026-12-24)
"Run" means shown with a small test. "Read" means read in the code or the guide.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `storage/again.go`, `cms-server/putback.go`, guide §13 | When the storage lost a file and the second store is not named in the settings, `put-back` records the file with size 0 for good, although the second store holds it. It can then never be downloaded. | Run | `fix(storage): put-back refuses a lost file while the second store is not named or not mounted (M9 C1)` |
| C2 | Should fix | `dblog/recordings.go` | One recording of the gateway that cannot be read stops the copy of all later ones, and nobody is told. | Run | `fix(dblog): an unreadable recording is alerted by name and holds back no other (M9 C2)` |
| C3 | Should fix | Guide §15 | On Ubuntu 24.04 the step that turns off ordinary SSH leaves it on (`ssh.socket`). | Read | `docs(guide): turn off and reload SSH through ssh.socket as well (M9 C3)` |
| C4 | Should fix | Guide §15.6, firewall examples | The gateway with Option 1 (two servers) cannot work or pass its check as written. | Read | `docs(guide): make the gateway on Server 1 work with its own firewall lines and check (M9 C4)` |
| C5 | Should fix | Guide §13, §15 | After a restore of the Auditor, recordings made since the backup do not come back, and nobody is told. | Run | `docs(guide): send the gateway recordings again after a restore of the Auditor (M9 C5)` |
| C6 | Should fix | Guide §13 | A genuine backup that is ahead of the Auditor is refused, which is safe, but the guide does not say what to do next. | Read | `fix(workflow): say what to do when the restored database is ahead of the Auditor (M9 C6)` |
| C7 | Should fix | `storage/again.go`, `storage.go` | After `put-back` the same PDF sent again from the signing program is refused, because its type was written differently. | Run | `fix(storage): a file sent again with no stated type is the same file (M9 C7)` |
| C8 | Should fix | Guide §14.3, user guide | A check expects health figures from a computer that the guide itself keeps out. | Read | `docs(guide): read the health figures through the gateway, which alone may sign in (M9 C8)` |
| C9 | Minor | `cms-server/putback_test.go` | No test runs the command to its successful end. | Read | `test(storage): put-back to its end, of system and acting records, and recordings in the Auditor's backup (M9 C9)` |
| C10 | Minor | Installation guide, user guide | Five statements or steps are not true or not complete. | Read | `docs(guide): correct statements on network encryption, the second store, erasure and two user-guide lines (M9 C10)`, `docs(deploy): the last points of the guide from the review of M9 (M9 C10)` |
| C11 | Minor | `deploy/` units | The units could hold fewer rights. | Run | `feat(deploy): give the services and nightly jobs only the rights they use (M9 C11)` |

### The notes left open before
- **Settled, they work:** the Auditor's backup with recordings; `put-back` of window, clock and hold records; `put-back` of an ended appointment and of a user switched off.
- **Still true:** the gateway units were never run; `make test-gateway` needs an administrator's rights and an SSH server; a session of the gateway's own administrator is not recorded (a stated limit); nobody is told of a failed nightly run (Q16f); the drill compares blocks, receipts and numbers of cases only, and does not refuse a superuser; `filerestore` writes no ledger record (Q16e).
- **Not tested:** `put-back` after a reset of a password (F2.9).

### What is good and must stay
- A backup gets its name only when it is complete, never replaces a file, and never reaches a disk unencrypted.
- `put-back` is one transaction, checks every signature and role as of each block, and has no more rights than the server.
- Large files are never held in memory.

### Not checked
The units under systemd, the guide on a clean machine, a disk that is really full, a large ledger.

### After the fixes (2026-12-24)
- C7: two different stated types are still refused, as an earlier test asks. Only "no type stated" no longer counts as a difference.
- C3, C4, C11: read and checked with the tools, never run on a machine under systemd.
- **Open for the laboratory (NFR-SEC-02):** the evidence files cross the network to the storage unencrypted unless the storage itself encrypts them. The guide now says so and asks for a signature. See Q32.

## Security audit (security-auditor): BLOCKED (read at 34676d1, 2026-12-26) → fixed
No way was found to change a record of the ledger through a backup, a copy, a restore or a maintenance window without the Auditor's comparison finding it. The findings are about rights, triggers, secrets, alerts and keys.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| M1 | **Blocking** | `auditor/window.go` | In a maintenance window only the first 1000 commands were listed, and nothing said so. The removal of the add-only protection could be hidden after them, or in a `DO` block. | Run | `fix(auditor): a maintenance window marks every command that is not a migration, and says and alerts what it does not show` |
| M2 | Should fix | `db`, `cms-server/config.go` | No program checked that the add-only triggers and rights are still there. | Run | `fix(ledger): the programs check the add-only triggers and rights, and refuse or alert when they are not there` |
| M3 | Should fix | Guide, restore | A file `sessions.sql` beside the backups was run as the PostgreSQL superuser and checked by nobody. | Run | `fix(backup): bootstrap makes the table of open sign-ins at a restore, so no SQL file is run as superuser` |
| M4 | Should fix | `backup/drill.go`, `job.go` | A forged backup passed the drill, and the number that shows it was only in the journal of the same server. | Run | `fix(backup): the SHA-256 of a backup goes to the Auditor's audit log, and the drill checks it, the triggers and the rows` |
| M5 | Should fix | `auditor/commandlog.go` | The account of the web server could silence the live alert by sending lines beforehand. | Run | `fix(auditor): the command log has its own address and certificate, and a line that arrives again with other content is alerted` |
| M6 | Should fix | Guide | The emergency password could not be renewed as written. | Run | `fix(install): the emergency account renews its own password once the superuser is closed` |
| M7 | Should fix | Guide | Copies of private keys stayed on the computer that made them. | Read | `fix(install): each server makes its own keys and only certificate requests are carried` |
| M8 | Should fix | Guide | On a shared backup store, Server 1 could be able to change the backups of the Auditor. | Read | `fix(install): each server writes its backups to an export that only its own address can use` |
| M9 | Should fix | Guide | One key opened the backups of both servers. | Read | `fix(install): each server has its own backup key pair` |
| M10 | Minor | `Makefile` | A release could hold changes that are in no commit. | Run | `fix(release): make release stops when there are changes that are in no commit` |
| M11 | Minor | Guide | An exchange of the programs together with their list was not found. | Read | `docs(install): the fingerprint of SHA256SUMS goes on a signed release paper and is compared on each server`, `fix(setup): the laboratory's certificate is trusted only after its fingerprint is shown and confirmed` |
| M12 | Minor | `deploy/gateway`, `deploy/managed` | Outgoing connections were allowed where the guide says that they are refused. | Read | `fix(gateway): the gateway and the storage refuse every outgoing connection that their rules do not name` |
| M13 | Minor | Guide | All officers could reach the server during the installation. | Read | `docs(install): only one computer reaches the server until the first users are set up` |
| M14 | Minor | `cms-gateway-connect` | A database session through the gateway could start a shell. | Read | `fix(gateway): psql of a database session cannot start a shell or any other program` |
| M15 | Minor | Guide | The damaged database kept after a restore was never removed. | Read | `docs(install): the database kept after a restore is removed by a date that two officers sign` |

One more was found while fixing: at a maintenance window the two halves of the emergency password could stand in the recording of the gateway in clear. It is fixed with M6.

### Limits that stay
- A right that is given and taken back between two comparisons, and triggers switched off for one session by a superuser, are seen only in the log of database commands.
- The alert lines of one database session stop at 1000 without saying so. The first ones have raised the alert by then.
- The backups of the Auditor server stand in no audit log. The person writes their SHA-256 down by hand.
- An installation of an earlier version needs a new certificate and port 8449 for the command log when it is updated.

### Not checked
Anything under systemd, two real machines, a real network storage, Windows. `make test-gateway` passes with all 60 checks.
