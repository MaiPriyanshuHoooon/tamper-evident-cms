# M9 · Operations

**Phase:** [Phase 2 · Court and pilot](README.md) · **Build step:** B6 Pilot

## What it is
Running the system safely on real hardware: recorded admin access, tested backups and restore, and proof of speed under load.

## Where
- **Code:** `deploy/` (`gateway/`, `systemd/`), `server/internal/backup/`, `server/internal/auditor/gateway.go`
- **Read first:** `docs/02-architecture/architecture.md` §9; ADR-005; `learn/07`, `learn/08`
- **Exit test:** Restore drill passes; 50 users get pages in under 2 seconds.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F9.1 | Access gateway: admin server and database access only through it, recordings copied to the Auditor | FR-GW-01 | Direct admin access is refused | `feat(gateway): the gateway's recordings are copied to the Auditor, add-only, and a direct way in is checked` |
| ✅ | F9.2 | Nightly encrypted backup and a tested restore drill | NFR-AVL-01 | Restore drill passes | `feat(backup): restore drill of the main server's backup, compared with the running Auditor` |
| ✅ | F9.3 | Load test: 50 simultaneous users | NFR-PERF-01 | Pages under 2 s, including the check on open | `docs(review): the acceptance run, the load test and the 10 GB file are measured and recorded` |
| ✅ | F9.5 | Records that a restored backup of the main server lacks are put back from the Auditor's copy | NFR-AVL-01 | After a restore from an older backup, both copies match again and the hold can be released | `feat(backup): put back from the Auditor's copy the records that a restored backup of the main server lacks (F9.5, NFR-AVL-01)` |
| ✅ | F9.6 | After a restore, the hold ends by itself when all records are put back and the full check matches; the signatures follow (D-74) | — | Restore, put-back and match: work goes on without a signature; one changed record: still held | `feat(auditor): a hold for records lost at the end of the ledger ends by itself once they are back` |
| ✅ | F9.7 | Old backups are removed by the system: kept are 90 days and one of each month for a year (Q16, D-79) | — | Never the newest ones, also with a wrong clock or after failed backups | `feat(backup): the nightly job removes old backups and keeps 90 days and one of each month for a year (F9.7)` |
| 🟡 | F9.4 | Hardware installation guide (Option 1, two servers) | — | Followed on a clean machine | — |

## Module review
- Code review: 2026-12-24, all 11 findings fixed ([record](../../docs/08-reviews/M9-operations.md))
- Security audit: 2026-12-26, blocked by its blocking findings, which are fixed; no second audit is recorded ([record](../../docs/08-reviews/M9-operations.md))

## Notes
- **F9.5 was added on 2026-12-24:** the trial installation restored an older backup. The Auditor had every later record, named them as missing and held the ledger, but nothing could bring them back (G-04, G-05 ask for a restore from the Auditor's copy).
- **Fault to fix in F9.2:** `pg_dump` as `cms_backup` stops with "permission denied": no right on `sessions`, nor on the sequences of `audit_queue` and (very likely) `item_secrets`. Found by running it. F9.2 also covers the encrypted backup of the Auditor server.
- F9.4: the guide is written (`docs/07-product/installation-guide.md`), not yet followed on a clean machine. Check that the write-once storage allows a hard link to a file already made read-only (`storage.Put`).
- **F9.2, 2026-12-23:** nightly backups, file copy (systemd timers) and the restore drill are built; the earlier fault of `pg_dump` with the table `sessions` is gone. **For the module review:** nobody is told in the application when a nightly run fails; the units were never run by systemd; the drill checks blocks, receipts and case counts, not case rows or evidence files; blocks of no case are not compared with the Auditor; the weekly copy off site is carried by hand.
- **F9.1, for the module review:** tried with five network namespaces on one computer (`make test-gateway`, needs root and `sshd`; not part of `make test`). Never run: separate computers, a real firewall, the systemd units, the account commands of the guide. A session that root of the gateway does not record is not seen. The backup of the Auditor was not tried with the new table.
