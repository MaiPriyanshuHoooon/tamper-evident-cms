# Architecture decision records

One file per decision: context, decision, consequences. A decision is changed by a **new** ADR that supersedes the old one; old ADRs are never edited.

| ADR | Decision | Status |
|---|---|---|
| [001](ADR-001-own-server-ledger.md) | Own-server hash-chained ledger; no external blockchain | Accepted 2026-12-09 |
| [002](ADR-002-merkle-trees.md) | Merkle trees over the ledger and per case | Accepted 2026-12-09; amended by 006 |
| [003](ADR-003-separate-auditor.md) | Separate Auditor server with hourly checks | Accepted 2026-12-09; amended by 006 |
| [004](ADR-004-tech-stack.md) | Go + PostgreSQL + React/TypeScript | Accepted 2026-12-09 |
| [005](ADR-005-access-gateway.md) | Recorded access gateway for all admin access | Accepted 2026-12-09; extended by 007 |
| [006](ADR-006-ledger-is-master-copy.md) | The ledger is the master copy, protected in four layers | Accepted 2026-12-11 |
| [007](ADR-007-admins-no-case-content.md) | Administrators see no case content; identity changes need two people | Accepted 2026-12-11 |
| [008](ADR-008-signatures-over-time.md) | Signatures that can be checked years later, with no outside network | Accepted 2026-12-11 |
| [009](ADR-009-incident-and-hold-release.md) | Incidents, and who may release a hold | Accepted 2026-12-11 |
| [010](ADR-010-twelve-steps-per-item.md) | Twelve steps, with the examination tracked per item | Accepted 2026-12-11 |
| [011](ADR-011-holes-found-in-design.md) | Holes found while writing the detailed design; amends 006, 007, 009, 010 | Accepted 2026-12-11 |
| [012](ADR-012-holes-found-by-attack.md) | Holes found by an independent attack; amends 006, 007, 009, 011 | Accepted 2026-12-11 |
| [013](ADR-013-second-attack-and-check.md) | Faults found by the second attack and the second check of the PDFs; amends 012 | Accepted 2026-12-12 |
| [014](ADR-014-verdicts-and-lighter-signing.md) | Verdicts on the review points, three phases, lighter signing, six roles; amends 008, 011, 012, 013 | Accepted 2026-12-12 |
| [015](ADR-015-build-and-test-dependencies.md) | Build and test dependencies: pgx driver, Vite toolchain, Vitest | Proposed 2026-12-15 |
| [016](ADR-016-password-hash.md) | Password hash: Argon2id from golang.org/x/crypto | Proposed 2026-12-15 |
| [017](ADR-017-signing-program.md) | Signing program on the officer's computer (own Go program over PKCS#11) | Accepted 2026-12-22, to be confirmed (Q1) |
| [018](ADR-018-rows-written-with-their-block.md) | Working-copy rows written in the same transaction as their block | Accepted 2026-12-15 |
| [019](ADR-019-pinned-certificates.md) | The main server and the Auditor pin each other's certificate | Accepted 2026-12-22 |
| [020](ADR-020-case-check-by-temporary-tables.md) | A case is checked by writing its rows again into temporary tables | Proposed 2026-12-22 |
| [021](ADR-021-signatures-collected-before-the-block.md) | Signatures are collected in an add-only table before the block is made | Proposed 2026-12-22 |
| [022](ADR-022-audit-entries-numbered-by-one-row.md) | Audit entries are numbered from one counter row | Proposed 2026-12-23 |
| [023](ADR-023-holds-are-kept-and-told-by-the-auditor.md) | A hold is kept on the Auditor and reaches the main server in its signed answers | Proposed 2026-12-23 |
| [024](ADR-024-encrypted-backup-and-health-role.md) | Backups are locked with HPKE; health figures come from one function | Proposed 2026-12-23 |
| [026](ADR-026-the-auditors-pages.md) | The Auditor's pages have their own accounts, their own address and a second web build | Proposed 2026-12-23 |
| [028](ADR-028-court-package.md) | The court package, the Auditor's case statement and the offline check | Proposed 2026-12-23 |
| [030](ADR-030-report-through-the-signing-program.md) | The report is checked and saved by the signing program, which asks the Auditor itself | Proposed 2026-12-23 |
| [032](ADR-032-nightly-runs-and-restore-drill.md) | Nightly runs are systemd timers; the restore drill checks a copy without the system's accounts | Proposed 2026-12-23 |
| [033](ADR-033-import-of-revocation-lists.md) | A list of cancelled certificates is imported by the Super Admin and a Lab Manager | Proposed 2026-12-23 |
| [034](ADR-034-blocks-sent-again-after-a-restore-of-the-auditor.md) | After a restore of the Auditor the lost blocks are sent again with their receipts | Proposed 2026-12-23 |
| [035](ADR-035-acting-officers.md) | An acting officer is appointed in the ledger and judged in every block | Proposed 2026-12-23 |
| [036](ADR-036-reopening-a-released-case.md) | A released case is reopened by one signed block, and nothing earlier changes | Proposed 2026-12-23 |
| [037](ADR-037-retention-and-erasure.md) | Files are erased by a separate command, after an order with two signatures | Proposed 2026-12-24 |
| [038](ADR-038-access-gateway-openssh-sudo.md) | The access gateway is OpenSSH and sudo, and the Auditor server keeps the recordings | Proposed 2026-12-24 |
| [039](ADR-039-validation-record.md) | The validation record is a printed document that people sign, not an action in the system | Proposed 2026-12-24 |
| [040](ADR-040-challenge-of-one-server-and-unreadable-records.md) | A sign-in names its server, and what cannot be read holds the ledger | Proposed 2026-12-24 |
| [041](ADR-041-maintenance-window-and-clock-comparison.md) | A maintenance window pauses only the comparison, and the monthly time comparison is a signed record | Proposed 2026-12-24 |
| [042](ADR-042-reset-of-sign-in.md) | A password or authenticator is reset by two persons, in the ledger, and set again with the DSC | Proposed 2026-12-24 |
| [043](ADR-043-records-lost-with-a-restore-of-the-main-server.md) | Records that a restored backup lacks are put back from the Auditor's copy | Proposed 2026-12-24 |
| [044](ADR-044-qr-code-library.md) | The QR code of the authenticator key is drawn in the page with the library qrcode-generator | Proposed 2026-12-25 |
| [045](ADR-045-a-hold-for-lost-records-ends-by-itself.md) | A hold for records lost at the end of the ledger ends by itself; the signatures follow | Proposed 2026-12-25 |
| [046](ADR-046-check-of-one-case.md) | The check of one case uses the running checks' rules and is not written down as a check | Proposed 2026-12-25 |
| [047](ADR-047-wording-of-the-certificate.md) | The certificate is in the words of the Act | Proposed 2026-12-26 |
| [048](ADR-048-demo-mode.md) | The demo is a separate program, with its own software tokens and its own copy of the pages | Proposed 2026-12-26 |
| [049](ADR-049-change-of-the-auditors-key.md) | The Auditor server's key is changed by a ledger block of two persons | Proposed 2026-12-26 |
| [050](ADR-050-upload-in-parts.md) | A large file is sent in parts to a temporary folder, and the store gets it only complete | Proposed 2026-12-26 |
| [051](ADR-051-broken-seal-waits-for-the-lab-manager.md) | A broken seal is recorded in the receipt and waits for the Lab Manager | Proposed 2026-12-25 |
| [052](ADR-052-uploaded-files-kept-by-the-release.md) | The release says which uploaded files it keeps | Proposed 2026-12-25 |
| [053](ADR-053-set-up-program-for-officers-computers.md) | Our own small program sets up the officers' Windows computers | Proposed 2026-12-26 |
| [054](ADR-054-end-date-of-a-dsc-from-the-ledger.md) | The end date of a DSC is kept at sign-in | Proposed 2026-12-26 |
| [055](ADR-055-screens-in-hindi.md) | The screens in Hindi as well as in English | Superseded by 058 |
| [056](ADR-056-add-only-protection-is-looked-at.md) | The programs look at the add-only protection | Proposed 2026-12-26 |
| [057](ADR-057-heads-of-the-auditors-log-on-the-main-server.md) | The main server keeps the heads of the Auditor's log and alerts | Proposed 2026-12-26 |
| [058](ADR-058-screens-in-english-only.md) | The screens in English only; supersedes 055 | Accepted 2026-12-28 |
| [059](ADR-059-two-themes-and-the-sangrah-look.md) | A light and a dark theme, after SANGRAH | Accepted 2026-12-28 |
| [060](ADR-060-one-frame-for-every-role.md) | One frame for every role: the bell, the search from anywhere, Settings, even cards | Accepted 2026-12-29 |
| [061](ADR-061-search-and-motion-as-in-sangrah.md) | Search and motion as in SANGRAH, no cross-fade, no border lines | Accepted 2026-12-29 |
| [062](ADR-062-trigram-index-for-the-search.md) | Trigram indexes for the search of cases | Accepted 2026-12-29 |
| [063](ADR-063-files-are-chosen-in-the-browser.md) | Files are chosen in the browser, and the page makes their fingerprint | Accepted 2026-12-30 |

Template: copy any ADR and keep the four headings.
