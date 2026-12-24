# M9: review record

F9.1 (backups and restore drill), F9.2 (hardening and the recorded gateway), F9.4 (installation guide), F9.5 (records put back after a restore). F9.3, the load test, is a measurement and comes later.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at ec2488b, 2026-12-24)
"Run" means shown with a small test. "Read" means read in the code or the guide.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `storage/again.go`, `cms-server/putback.go`, guide §13 | When the storage lost a file and the second store is not named in the settings, `put-back` records the file with size 0 for good, although the second store holds it. It can then never be downloaded. | Run | open |
| C2 | Should fix | `dblog/recordings.go` | One recording of the gateway that cannot be read stops the copy of all later ones, and nobody is told. | Run | open |
| C3 | Should fix | Guide §15 | On Ubuntu 24.04 the step that turns off ordinary SSH leaves it on (`ssh.socket`). | Read | open |
| C4 | Should fix | Guide §15.6, firewall examples | The gateway with Option 1 (two servers) cannot work or pass its check as written. | Read | open |
| C5 | Should fix | Guide §13, §15 | After a restore of the Auditor, recordings made since the backup do not come back, and nobody is told. | Run | open |
| C6 | Should fix | Guide §13 | A genuine backup that is ahead of the Auditor is refused, which is safe, but the guide does not say what to do next. | Read | open |
| C7 | Should fix | `storage/again.go`, `storage.go` | After `put-back` the same PDF sent again from the signing program is refused, because its type was written differently. | Run | open |
| C8 | Should fix | Guide §14.3, user guide | A check expects health figures from a computer that the guide itself keeps out. | Read | open |
| C9 | Minor | `cms-server/putback_test.go` | No test runs the command to its successful end. | Read | open |
| C10 | Minor | Installation guide, user guide | Five statements or steps are not true or not complete. | Read | open |
| C11 | Minor | `deploy/` units | The units could hold fewer rights. | Run | open |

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
