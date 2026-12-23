# M7 · Admin limits

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B4 Auditor and protection

## What it is
No single person controls the record. Administrators cannot read or change any case, cannot see their own activity log, and their database account sees health figures only.

## Where
- **Code:** `server/internal/auditlog/`, `server/internal/db/` (accounts and grants)
- **Read first:** SDS §2.5, §2.7, §12; ADR-007; `learn/07`, `learn/08`
- **Exit test:** MVP scenario steps 4–6.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F7.1 | Add-only audit log of every action and attempt, stored on the Auditor server | FR-LOG-01 | Every attempt is logged with user, role, IP, time, result | `feat(auditlog): every action and attempt is logged and kept on the Auditor` |
| ✅ | F7.2 | Super Admin cannot read, create, edit, approve, sign or delete case records; attempts logged | FR-ADM-01 | MVP scenario step 4 passes | `feat(auditlog): every action and attempt is logged and kept on the Auditor` |
| ✅ | F7.3 | Admins refused access to their own activity log | FR-ADM-02 | Refused and logged | `feat(auditlog): every action and attempt is logged and kept on the Auditor` |
| ✅ | F7.4 | Super Admin's database account sees health figures only; backups encrypted under a service account | FR-ADM-03 | MVP scenario step 6 passes | `feat(db): the admin account sees health figures only, and backups are encrypted` |
| ✅ | F7.5 | Auditor server has one named outside administrator, encrypted disk and backups | FR-ADM-05 | Documented and checked in the install guide | `feat(auditor): encrypted backup of the Auditor server by an account that only reads, and its restore drill` |
| ✅ | F7.6 | One named person for the main server and one for evidence storage | FR-ADM-06 | Documented in the install guide | `docs(install): installation guide with named administrators for each server` |
| ✅ | F7.7 | Evidence files copied every night to a second write-once store | NFR-AVL-02 | Copy job runs and is checked | `feat(storage): evidence files are copied every night to a second store` |

## Module review
- Code review: 2026-12-23, changes required, all fixed ([record](../../docs/08-reviews/M7-admin-limits.md))
- Security audit: under way

## Notes
- F7.5 is written in the installation guide, but the encrypted backup of the Auditor server is not built (F9.2). F7.6 is in the guide with a form of names.
- **F7.1 to F7.3, 2026-12-23.** For the module review: the pages that refresh by themselves (dashboard, waiting list, list of users, sign-in state) are not logged when they succeed, only when refused; the head of the audit log is not sent to the main server (SDS §2.5); a main server in wrong hands can leave out an entry before it gets a number.
- **F7.4 and F7.7, for the module review:** putting a lost file back (`filerestore`) writes no ledger record (Q16); `bootstrap` needs the superuser, whom the closed server refuses, so an existing installation must open that door for the update; a restore with the emergency account on a closed server and the systemd units are not tried; a missing second copy raises an alert and no hold.
- **F7.5, 2026-12-23:** the Auditor's encrypted backup is built. The encrypted disk and the named outside administrator are steps of the installation guide.
