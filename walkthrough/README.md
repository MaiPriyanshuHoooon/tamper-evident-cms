# Walkthrough index

One file per built feature: the algorithm, then where it lives in the code. Mirrors `phases/`. Rebuild this page with `python3 tools/walkthrough-index.py`.

## P1-mvp / M0-foundation

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F0.1 | Repository layout as in SDS §1: Go module, `cmd/cms-server`, `cmd/cms-auditor`, Vite React app | [F0.1-repository-layout.md](P1-mvp/M0-foundation/F0.1-repository-layout.md) |
| ✅ | F0.2 | PostgreSQL for tests (Docker, or a local install where Docker is missing) and a migrations runner | [F0.2-test-database-and-migrations.md](P1-mvp/M0-foundation/F0.2-test-database-and-migrations.md) |
| ✅ | F0.3 | `make test`: one command runs Go and web tests | [F0.3-make-test.md](P1-mvp/M0-foundation/F0.3-make-test.md) |
| ✅ | F0.4 | Add-only grants on ledger tables; no person can sign in as the table owner | [F0.4-add-only-ledger-tables.md](P1-mvp/M0-foundation/F0.4-add-only-ledger-tables.md) |
| ✅ | F0.5 | Test that no outside network connection is made at run time | [F0.5-no-outside-network.md](P1-mvp/M0-foundation/F0.5-no-outside-network.md) |

## P1-mvp / M1-ledger

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F1.1 | Canonical JSON and the block envelope: all fields, DSC signature and certificate, or the sign-in record number for a session action | [F1.1-canonical-json.md](P1-mvp/M1-ledger/F1.1-canonical-json.md) |
| ✅ | F1.2 | Block code = SHA-256 over the whole block and the previous code; algorithm name stored; times in UTC | [F1.2-block-code.md](P1-mvp/M1-ledger/F1.2-block-code.md) |
| ✅ | F1.3 | Append under an advisory lock, one-time signing ID, case block numbers 1, 2, 3… | [F1.3-append.md](P1-mvp/M1-ledger/F1.3-append.md) |
| ✅ | F1.4 | Merkle tree over block codes (RFC 6962 leaf and node hashing) | [F1.4-merkle-tree.md](P1-mvp/M1-ledger/F1.4-merkle-tree.md) |
| ✅ | F1.5 | Inclusion and consistency proofs | [F1.5-merkle-proofs.md](P1-mvp/M1-ledger/F1.5-merkle-proofs.md) |
| ✅ | F1.6 | Master copy: one `project(blocks) → rows` function rebuilds the case tables | [F1.6-project-rebuild.md](P1-mvp/M1-ledger/F1.6-project-rebuild.md) |
| ✅ | F1.7 | Correction only as a new block naming the earlier block and the reason | [F1.7-corrections.md](P1-mvp/M1-ledger/F1.7-corrections.md) |

## P1-mvp / M2-identity

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F2.1 | Users and the six roles: IO, Lab Manager, Team Lead, Analyst, Auditor, Super Admin | [F2.1-users-and-roles.md](P1-mvp/M2-identity/F2.1-users-and-roles.md) |
| ✅ | F2.2 | Sign-in: password (memory-hard hash) + authenticator code + DSC certificate check; no secrets in logs, URLs or errors | [F2.2-sign-in-factors.md](P1-mvp/M2-identity/F2.2-sign-in-factors.md) |
| ✅ | F2.3 | Deny-by-default role check on every endpoint; IO sees own cases, analyst own items | [F2.3-deny-by-default-routes.md](P1-mvp/M2-identity/F2.3-deny-by-default-routes.md) |
| ✅ | F2.4 | Every sign-in, including failures, in the audit log | [F2.4-sign-in-audit.md](P1-mvp/M2-identity/F2.4-sign-in-audit.md) |
| ✅ | F2.5 | Signing program (ADR first): shows what is signed, own file picker and fingerprints (taken out again by F5.38, ADR-063), PIN once per sitting, one click on “Sign” | [F2.5-signing-program.md](P1-mvp/M2-identity/F2.5-signing-program.md) |
| ✅ | F2.6 | Token locks after 30 minutes idle with the officer still signed in; sign-out or token removal ends the sign-in | [F2.6-idle-lock.md](P1-mvp/M2-identity/F2.6-idle-lock.md) |
| ✅ | F2.7 | Certificate chain and newest revocation list kept with each signature; signature checked as at the time of the Auditor's receipt | [F2.7-signatures-over-time.md](P1-mvp/M2-identity/F2.7-signatures-over-time.md) |
| ✅ | F2.8 | Two-person change of users, roles and certificates: Super Admin proposes, Lab Manager confirms | [F2.8-two-person-user-changes.md](P1-mvp/M2-identity/F2.8-two-person-user-changes.md) |
| ✅ | F2.9 | A forgotten password or a lost authenticator is replaced in two steps by two persons; the officer then sets new ones with the DSC | [F2.9-reset-of-sign-in.md](P1-mvp/M2-identity/F2.9-reset-of-sign-in.md) |
| ✅ | F2.10 | An officer sets a new password (with DSC and authenticator) or a new authenticator (with DSC and password) alone (D-75) | [F2.10-one-factor-alone.md](P1-mvp/M2-identity/F2.10-one-factor-alone.md) |

## P1-mvp / M3-intake

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F3.1 | Streamed SHA-256 hashing and write-once store, files named by fingerprint | [F3.1-streamed-store.md](P1-mvp/M3-intake/F3.1-streamed-store.md) |
| ✅ | F3.2 | Case form with the legal fields: FIR / GD / court order, police station, sections, court, pending before 1 July 2024 | [F3.2-case-form.md](P1-mvp/M3-intake/F3.2-case-form.md) |
| ✅ | F3.3 | Legal due date and reason, shown on every queue and sorted within priority | [F3.3-due-date-queue.md](P1-mvp/M3-intake/F3.3-due-date-queue.md) |
| ✅ | F3.4 | Case documents, each fingerprinted on upload | [F3.4-case-documents.md](P1-mvp/M3-intake/F3.4-case-documents.md) |
| ✅ | F3.5 | Part A prompt for uploaded files; shown at acceptance when missing | [F3.5-part-a-flag.md](P1-mvp/M3-intake/F3.5-part-a-flag.md) |
| ✅ | F3.6 | Evidence items of the 8 types, with mark, seal, seizure details and photographs | [F3.6-evidence-items.md](P1-mvp/M3-intake/F3.6-evidence-items.md) |
| ✅ | F3.7 | Device details for the s.63 Schedule: make, model, colour, serial, IMEI / UIN / UID / MAC / Cloud ID | [F3.7-device-details.md](P1-mvp/M3-intake/F3.7-device-details.md) |
| ✅ | F3.8 | Condition at seizure and at arrival | [F3.8-condition.md](P1-mvp/M3-intake/F3.8-condition.md) |
| ✅ | F3.9 | Lock PIN, password or pattern encrypted; only the assigned analyst reveals it, with a signed block | [F3.9-lock-pin.md](P1-mvp/M3-intake/F3.9-lock-pin.md) |
| ✅ | F3.10 | Submit with one DSC signature → one ledger block for the case and all its items | [F3.10-submit-one-block.md](P1-mvp/M3-intake/F3.10-submit-one-block.md) |

## P1-mvp / M4-workflow

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F4.1 | 12-step state machine; out-of-order actions refused; one block per action in the same transaction | [F4.1-state-machine.md](P1-mvp/M4-workflow/F4.1-state-machine.md) |
| ✅ | F4.2 | Lab Manager acceptance check (seals, documents, condition), handed over / received by, accept or reject with reason | [F4.2-acceptance-check.md](P1-mvp/M4-workflow/F4.2-acceptance-check.md) |
| ✅ | F4.3 | Priority Critical / Urgent / Routine, with the IO's request kept beside it | [F4.3-priority.md](P1-mvp/M4-workflow/F4.3-priority.md) |
| ✅ | F4.4 | Assign an analyst to each item; one click may cover items of several cases, one block per case | [F4.4-assign-analyst.md](P1-mvp/M4-workflow/F4.4-assign-analyst.md) |
| ✅ | F4.5 | Receipt, seal and fingerprint check in one signature; device image fingerprints in a second block | [F4.5-receipt-and-fingerprint-check.md](P1-mvp/M4-workflow/F4.5-receipt-and-fingerprint-check.md) |
| ✅ | F4.6 | Lab Manager signs an item “Not examined” after a fingerprint mismatch | [F4.6-not-examined.md](P1-mvp/M4-workflow/F4.6-not-examined.md) |
| ✅ | F4.7 | Report per item naming the tool and version, with the tool's log, DSC-signed | [F4.7-signed-report.md](P1-mvp/M4-workflow/F4.7-signed-report.md) |
| ✅ | F4.8 | Technical review only when every item is reported; no self-review; technical and final review with returns | [F4.8-technical-and-final-review.md](P1-mvp/M4-workflow/F4.8-technical-and-final-review.md) |
| ✅ | F4.9 | Release of all item reports to the IO as one case report | [F4.9-release-to-io.md](P1-mvp/M4-workflow/F4.9-release-to-io.md) |
| ✅ | F4.10 | A case on hold refuses every workflow action | [F4.10-held-case.md](P1-mvp/M4-workflow/F4.10-held-case.md) |
| ✅ | F4.11 | Step 11: re-seal each item with new seal number, impression, condition and photograph | [F4.11-reseal.md](P1-mvp/M4-workflow/F4.11-reseal.md) |
| ✅ | F4.12 | Step 12: IO signs for each returned item; case closes | [F4.12-return-and-close.md](P1-mvp/M4-workflow/F4.12-return-and-close.md) |
| ✅ | F4.13 | Change of IO; re-sealing given to another analyst when the first is absent | [F4.13-change-of-io-and-resealer.md](P1-mvp/M4-workflow/F4.13-change-of-io-and-resealer.md) |
| ✅ | F4.14 | A rejected case is corrected and submitted again by its IO, with the full registration data; the latest version counts | [F4.14-resubmission.md](P1-mvp/M4-workflow/F4.14-resubmission.md) |
| ✅ | F4.15 | Change of analyst: Team Lead alone before receipt; after it, both analysts sign too, or the reason for the absence is given | [F4.15-change-of-analyst.md](P1-mvp/M4-workflow/F4.15-change-of-analyst.md) |
| ✅ | F4.16 | Lock PIN shown only through a signed `secret.revealed` block, by the item's analyst | [F4.16-reveal-lock-pin.md](P1-mvp/M4-workflow/F4.16-reveal-lock-pin.md) |
| ✅ | F4.17 | Uploaded files count as kept with the release of the case (Q4, D-76) | [F4.17-uploaded-files-kept.md](P1-mvp/M4-workflow/F4.17-uploaded-files-kept.md) |
| ✅ | F4.18 | FIR number, dates, sections, court and police station can be corrected with the second signature of the Lab Manager (Q8, D-76) | [F4.18-correct-legal-details.md](P1-mvp/M4-workflow/F4.18-correct-legal-details.md) |
| ✅ | F4.19 | A correction of a device's identity or of the exam required after the technical review sends the case back to the Team Lead (Q10, D-77) | [F4.19-correction-sends-back.md](P1-mvp/M4-workflow/F4.19-correction-sends-back.md) |
| ✅ | F4.20 | Whoever was the analyst of an item before may not approve its report (Q11, D-77) | [F4.20-no-review-by-an-earlier-analyst.md](P1-mvp/M4-workflow/F4.20-no-review-by-an-earlier-analyst.md) |
| ✅ | F4.21 | The analyst records a broken seal with the right number, with a photograph and a note; the Lab Manager decides (Q17, D-77) | [F4.21-broken-seal.md](P1-mvp/M4-workflow/F4.21-broken-seal.md) |
| ✅ | F4.22 | Printed receipt with a QR code when an item is handed in and when it is returned (I4, D-80) | [F4.22-printed-receipt.md](P1-mvp/M4-workflow/F4.22-printed-receipt.md) |

## P1-mvp / M5-screens

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F5.1 | Layout, tokens and status style from ui-spec §1–3; sign-in screens | [F5.1-layout-and-sign-in.md](P1-mvp/M5-screens/F5.1-layout-and-sign-in.md) |
| ✅ | F5.2 | Role dashboards: IO, Lab Manager, Team Lead, Analyst, Super Admin | [F5.2-role-dashboards.md](P1-mvp/M5-screens/F5.2-role-dashboards.md) |
| ✅ | F5.3 | Intake screens (case form, items, Part A, PIN grid) and signing screens | [F5.3-intake-and-signing-screens.md](P1-mvp/M5-screens/F5.3-intake-and-signing-screens.md) |
| ✅ | F5.4 | Custody timeline: each step, officer, signature status, ledger block | [F5.4-custody-timeline.md](P1-mvp/M5-screens/F5.4-custody-timeline.md) |
| ✅ | F5.5 | `cms-server` runs as a service: configuration (key, storage and certificate paths), key files checked, one command for bootstrap, migrations, CCA root and revocation lists; release build | [F5.5-server-program.md](P1-mvp/M5-screens/F5.5-server-program.md) |
| ✅ | F5.6 | First-users ceremony, password and authenticator set-up for each officer | [F5.6-first-users-and-account-set-up.md](P1-mvp/M5-screens/F5.6-first-users-and-account-set-up.md) |
| ✅ | F5.7 | The endpoints behind the screens: sign-in, prepare and commit, upload, lists and timeline, each with its role and own-case check | [F5.7-endpoints-behind-the-screens.md](P1-mvp/M5-screens/F5.7-endpoints-behind-the-screens.md) |
| ✅ | F5.8 | Motion on the screens, after SANGRAH (ui-spec §6), with no animation library | [F5.8-motion.md](P1-mvp/M5-screens/F5.8-motion.md) |
| ✅ | F5.9 | Actions with two or three signers: each named officer sees the same content in his or her own session and signs it; saved with the last signature | [F5.9-several-signers.md](P1-mvp/M5-screens/F5.9-several-signers.md) |
| ✅ | F5.10 | The authenticator key is also shown as a QR code at account set-up and after a reset, on both servers (Q24) | [F5.10-qr-code-of-the-authenticator-key.md](P1-mvp/M5-screens/F5.10-qr-code-of-the-authenticator-key.md) |
| ✅ | F5.11 | Help: a page for each role in plain words, from the top bar and the menu | [F5.11-help-for-each-role.md](P1-mvp/M5-screens/F5.11-help-for-each-role.md) |
| ✅ | F5.12 | Roles: what each role may and may never do, for the Super Admin, read only | [F5.12-roles.md](P1-mvp/M5-screens/F5.12-roles.md) |
| ✅ | F5.13 | System health for the Super Admin: figures only, no case data | [F5.13-system-health.md](P1-mvp/M5-screens/F5.13-system-health.md) |
| ✅ | F5.14 | Backups for the Super Admin: when the last backup and nightly file copy ended, and whether one is missing | [F5.14-backups.md](P1-mvp/M5-screens/F5.14-backups.md) |
| ✅ | F5.15 | Search and filter of cases by FIR number, police station, item and officer; long lists in pages (I1, D-80) | [F5.15-search-and-filter.md](P1-mvp/M5-screens/F5.15-search-and-filter.md) |
| ✅ | F5.16 | Reminders: case overdue, signature waiting, DSC certificate about to expire (I5, D-80) | [F5.16-reminders.md](P1-mvp/M5-screens/F5.16-reminders.md) |
| ✅ | F5.17 | Charts on the Lab Manager's figures and a monthly report to print (I7, D-80) | [F5.17-charts-and-monthly-report.md](P1-mvp/M5-screens/F5.17-charts-and-monthly-report.md) |
| ✅ | F5.18 | Pages of their own for the priority queue, the items to collect and the analyst's open items (I10, D-80) | [F5.18-list-pages.md](P1-mvp/M5-screens/F5.18-list-pages.md) |
| ➖ | F5.19 | Screens in Hindi as well as in English: removed on 2026-12-28 at the wish of Priyanshu (ADR-058) | not built |
| ✅ | F5.20 | An upload goes on after the connection breaks (I8, D-80) | [F5.20-upload-goes-on-after-a-break.md](P1-mvp/M5-screens/F5.20-upload-goes-on-after-a-break.md) |
| ✅ | F5.21 | The light and the dark theme of SANGRAH, and five corrections of the layout (ADR-059) | [F5.21-themes.md](P1-mvp/M5-screens/F5.21-themes.md) |
| ✅ | F5.22 | The tree of the ledger behind the sign-in, and more motion | [F5.22-sign-in-tree.md](P1-mvp/M5-screens/F5.22-sign-in-tree.md) |
| ✅ | F5.23 | Pictures in Help, taken by the demo walk, with the numbers of the steps | [F5.23-pictures-in-help.md](P1-mvp/M5-screens/F5.23-pictures-in-help.md) |
| ✅ | F5.24 | The bell opens alerts, waiting signatures, reminders and changes of the own account (ADR-060) | [F5.24-the-frame-of-every-page.md](P1-mvp/M5-screens/F5.24-the-frame-of-every-page.md) |
| ✅ | F5.25 | Search from anywhere with Ctrl K or ⌘ K: pages, cases, Help | missing |
| ✅ | F5.26 | Settings: account, password and authenticator, theme, motion, keys (the size was taken out on 2026-12-29) | missing |
| ✅ | F5.27 | Filters in the shared table; Back and Forward; one layout for all roles | missing |
| ✅ | F5.28 | Help: a picture with an arrow under each step, of that role only, with previous and next, and a list of topics | missing |
| ✅ | F5.29 | No flicker between pages, a button that is free again after a closed signing window, and "Run check now" | [F5.29-no-flicker-and-a-free-button.md](P1-mvp/M5-screens/F5.29-no-flicker-and-a-free-button.md) |
| ✅ | F5.30 | Search as in SANGRAH: the box at the top answers while the officer types; Ctrl K finds the words on the open page and inside every page | [F5.30-search-in-everything.md](P1-mvp/M5-screens/F5.30-search-in-everything.md) |
| ✅ | F5.31 | No cross-fade: a page builds from the left and its numbers count up; no border lines | [F5.31-a-page-builds-from-the-left.md](P1-mvp/M5-screens/F5.31-a-page-builds-from-the-left.md) |
| ✅ | F5.32 | A filter in the heading of every column, instead of the drop-downs above the table | [F5.32-a-filter-in-every-heading.md](P1-mvp/M5-screens/F5.32-a-filter-in-every-heading.md) |
| ✅ | F5.33 | A fingerprint of points behind the sign-in, with a wave and the codes of its places | [F5.33-a-wave-through-a-fingerprint.md](P1-mvp/M5-screens/F5.33-a-wave-through-a-fingerprint.md) |
| ✅ | F5.34 | No line around a selected field, Settings at the bottom of the menu, and faster pages | [F5.34-faster-pages.md](P1-mvp/M5-screens/F5.34-faster-pages.md) |
| ✅ | F5.35 | New case refuses at each step what the signature would refuse; a red star at mandatory fields; full colour of a chosen button; Sign out as a button above Settings | [F5.35-checks-at-each-step.md](P1-mvp/M5-screens/F5.35-checks-at-each-step.md) |
| ✅ | F5.36 | Trigram indexes for the search of cases (ADR-062) | [F5.36-trigram-index.md](P1-mvp/M5-screens/F5.36-trigram-index.md) |
| ✅ | F5.37 | The server judges each step of New case; a wrong field says its format when it is left; Sign out like Settings; sliding blue; plain cursor in the search; times of SANGRAH | [F5.37-the-server-judges-each-step.md](P1-mvp/M5-screens/F5.37-the-server-judges-each-step.md) |
| ✅ | F5.38 | Attach opens the browser's own file window; the page makes the fingerprint, also of a disk image; the signing program no longer opens for a file | [F5.38-attach-in-the-browser.md](P1-mvp/M5-screens/F5.38-attach-in-the-browser.md) |

## P1-mvp / M6-auditor

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F6.1 | Separate `cms-auditor` with its own credentials; whole-block feed and signed receipts; TLS with both sides verified | [F6.1-block-feed.md](P1-mvp/M6-auditor/F6.1-block-feed.md) |
| ✅ | F6.2 | Auditor checks signer, action, state and time before storing a block | [F6.2-auditor-checks.md](P1-mvp/M6-auditor/F6.2-auditor-checks.md) |
| ✅ | F6.3 | Comparison every 30 seconds; no comparison for 60 seconds is an alert | [F6.3-comparison.md](P1-mvp/M6-auditor/F6.3-comparison.md) |
| ✅ | F6.4 | Hourly full check: chain, root, signatures, case tables, Auditor copy; signed checkpoint | [F6.4-full-check.md](P1-mvp/M6-auditor/F6.4-full-check.md) |
| ✅ | F6.5 | Pinpoint changed blocks by top-down Merkle comparison, and the changed records | [F6.5-pinpoint.md](P1-mvp/M6-auditor/F6.5-pinpoint.md) |
| ✅ | F6.6 | Live alert from the database's command log within 60 seconds | [F6.6-live-alert.md](P1-mvp/M6-auditor/F6.6-live-alert.md) |
| ✅ | F6.7 | Check on demand, and at once after a live alert | [F6.7-check-on-demand.md](P1-mvp/M6-auditor/F6.7-check-on-demand.md) |
| ✅ | F6.8 | Check a case on every open; recalculate file fingerprints before release or download | [F6.8-checks-before-release.md](P1-mvp/M6-auditor/F6.8-checks-before-release.md) |
| ✅ | F6.9 | No release or export until every block has a receipt; alert after 5 minutes | [F6.9-receipts-before-release.md](P1-mvp/M6-auditor/F6.9-receipts-before-release.md) |
| ✅ | F6.10 | Nightly file check, every file at least once in 30 days | [F6.10-nightly-file-check.md](P1-mvp/M6-auditor/F6.10-nightly-file-check.md) |
| ✅ | F6.11 | Hold on mismatch with alerts; the hold is kept on the Auditor | [F6.11-hold-on-mismatch.md](P1-mvp/M6-auditor/F6.11-hold-on-mismatch.md) |
| ✅ | F6.12 | Incident record and release by two signatures (Auditor and Lab Manager) | [F6.12-incident-record-and-release.md](P1-mvp/M6-auditor/F6.12-incident-record-and-release.md) |
| ✅ | F6.13 | Auditor is the clock for all servers; alert on more than 60 seconds' difference | [F6.13-clock.md](P1-mvp/M6-auditor/F6.13-clock.md) |
| ✅ | F6.14 | Auditor's own sign-in and screens, working when the main server is down | [F6.14-auditor-screens.md](P1-mvp/M6-auditor/F6.14-auditor-screens.md) |
| ✅ | F6.15 | Step 10: IO downloads the report only through the signing program, checked directly with the Auditor | [F6.15-report-through-the-signing-program.md](P1-mvp/M6-auditor/F6.15-report-through-the-signing-program.md) |
| ✅ | F6.16 | Whole-ledger hold after the Auditor's own check fails or it is restored | [F6.16-whole-ledger-hold.md](P1-mvp/M6-auditor/F6.16-whole-ledger-hold.md) |
| ✅ | F6.17 | Maintenance window: opened and closed by the Auditor and the Lab Manager; the comparison pauses only inside it and a full check follows | [F6.17-maintenance-window.md](P1-mvp/M6-auditor/F6.17-maintenance-window.md) |
| ✅ | F6.18 | Monthly comparison of the Auditor's clock with Indian Standard Time, recorded; a reminder when it is missing | [F6.18-monthly-time-comparison.md](P1-mvp/M6-auditor/F6.18-monthly-time-comparison.md) |
| ✅ | F6.19 | Verify a case: the Auditor starts the full check of one case and sees each result | [F6.19-verify-a-case.md](P1-mvp/M6-auditor/F6.19-verify-a-case.md) |
| ✅ | F6.20 | Audit reports: a printable report of a period: checks, alerts, holds, incidents, clock and maintenance | [F6.20-audit-reports.md](P1-mvp/M6-auditor/F6.20-audit-reports.md) |
| ✅ | F6.21 | Change of the Auditor server's key (I9, Q25, D-80) | [F6.21-change-of-the-auditors-key.md](P1-mvp/M6-auditor/F6.21-change-of-the-auditors-key.md) |

## P1-mvp / M7-admin-limits

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F7.1 | Add-only audit log of every action and attempt, stored on the Auditor server | [F7.1-audit-log.md](P1-mvp/M7-admin-limits/F7.1-audit-log.md) |
| ✅ | F7.2 | Super Admin cannot read, create, edit, approve, sign or delete case records; attempts logged | [F7.2-super-admin-and-case-records.md](P1-mvp/M7-admin-limits/F7.2-super-admin-and-case-records.md) |
| ✅ | F7.3 | Admins refused access to their own activity log | [F7.3-own-activity-log.md](P1-mvp/M7-admin-limits/F7.3-own-activity-log.md) |
| ✅ | F7.4 | Super Admin's database account sees health figures only; backups encrypted under a service account | [F7.4-admin-account-and-backup.md](P1-mvp/M7-admin-limits/F7.4-admin-account-and-backup.md) |
| ✅ | F7.5 | Auditor server has one named outside administrator, encrypted disk and backups | [F7.5-auditor-server-backup.md](P1-mvp/M7-admin-limits/F7.5-auditor-server-backup.md) |
| ✅ | F7.6 | One named person for the main server and one for evidence storage | missing |
| ✅ | F7.7 | Evidence files copied every night to a second write-once store | [F7.7-second-store.md](P1-mvp/M7-admin-limits/F7.7-second-store.md) |

## P2-court-and-pilot / M10-pilot-readiness

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F10.1 | Acting officer for fixed dates, confirmed by two people | [F10.1-acting-officer.md](P2-court-and-pilot/M10-pilot-readiness/F10.1-acting-officer.md) |
| ✅ | F10.2 | Reopen a released case for an amended report; the old one stays | [F10.2-amended-report.md](P2-court-and-pilot/M10-pilot-readiness/F10.2-amended-report.md) |
| ✅ | F10.3 | Lab Manager figures: turnaround, time per step, rejections by unit | [F10.3-lab-manager-figures.md](P2-court-and-pilot/M10-pilot-readiness/F10.3-lab-manager-figures.md) |
| 🟡 | F10.4 | Signed validation record of this system | [F10.4-validation-record.md](P2-court-and-pilot/M10-pilot-readiness/F10.4-validation-record.md) |
| ⬜ | F10.5 | Pilot with real cases (the organisation runs it) | not built |
| ✅ | F10.6 | Reopened case: the Team Lead names another analyst when the first has left, and the lock code can be shown again (Q26, D-77) | [F10.6-reopened-case-another-analyst.md](P2-court-and-pilot/M10-pilot-readiness/F10.6-reopened-case-another-analyst.md) |
| ✅ | F10.7 | An acting officer can start the same day, and the Lab Manager can correct an acceptance that an acting officer signed (Q28) | [F10.7-same-day-and-correction.md](P2-court-and-pilot/M10-pilot-readiness/F10.7-same-day-and-correction.md) |
| ✅ | F10.8 | One set-up program for the officers' Windows computers; the signing program starts by itself (I2, D-80) | [F10.8-set-up-program.md](P2-court-and-pilot/M10-pilot-readiness/F10.8-set-up-program.md) |
| ✅ | F10.9 | Demo mode: one command starts everything on one computer with made-up officers and cases (I3, D-80) | [F10.9-demo-mode.md](P2-court-and-pilot/M10-pilot-readiness/F10.9-demo-mode.md) |
| ✅ | F10.10 | A button in the demo that fills the open page with made-up details and files | [F10.10-fill-with-demo-details.md](P2-court-and-pilot/M10-pilot-readiness/F10.10-fill-with-demo-details.md) |

## P2-court-and-pilot / M8-court-package

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F8.1 | Case Merkle tree over each case's block codes | [F8.1-case-merkle-tree.md](P2-court-and-pilot/M8-court-package/F8.1-case-merkle-tree.md) |
| ✅ | F8.2 | Case block count signed by the Auditor, so a missing block is visible | [F8.2-signed-case-statement.md](P2-court-and-pilot/M8-court-package/F8.2-signed-case-statement.md) |
| ✅ | F8.3 | Court package export with every incident printed | [F8.3-court-package-export.md](P2-court-and-pilot/M8-court-package/F8.3-court-package-export.md) |
| ✅ | F8.4 | Certificate pre-filled: BSA s.63 Parts A and B, or s.65B for older matters | [F8.4-certificate.md](P2-court-and-pilot/M8-court-package/F8.4-certificate.md) |
| ✅ | F8.5 | Court wording: “hash-chained, add-only ledger with an independent auditor”, nothing more | [F8.5-court-wording.md](P2-court-and-pilot/M8-court-package/F8.5-court-wording.md) |
| ✅ | F8.6 | Revocation lists brought in on removable media as a two-person step | [F8.6-revocation-list-import.md](P2-court-and-pilot/M8-court-package/F8.6-revocation-list-import.md) |
| ✅ | F8.7 | `cms-verify`: offline verifier, one program file | [F8.7-offline-verifier.md](P2-court-and-pilot/M8-court-package/F8.7-offline-verifier.md) |
| ✅ | F8.8 | The certificate takes the wording of the Schedule of the Act (section 63, Parts A and B) and of section 65B (D-79) | [F8.8-certificate-words.md](P2-court-and-pilot/M8-court-package/F8.8-certificate-words.md) |
| ✅ | F8.9 | Lists of cancelled DSCs of the kinds that the rules for Indian authorities allow are taken; a list for one kind of certificate is never used for the other (Q31, D-79) | [F8.9-lists-of-one-kind.md](P2-court-and-pilot/M8-court-package/F8.9-lists-of-one-kind.md) |

## P2-court-and-pilot / M9-operations

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F9.1 | Access gateway: admin server and database access only through it, recordings copied to the Auditor | [F9.1-access-gateway.md](P2-court-and-pilot/M9-operations/F9.1-access-gateway.md) |
| ✅ | F9.2 | Nightly encrypted backup and a tested restore drill | [F9.2-nightly-backup-and-restore-drill.md](P2-court-and-pilot/M9-operations/F9.2-nightly-backup-and-restore-drill.md) |
| ✅ | F9.3 | Load test: 50 simultaneous users | missing |
| ✅ | F9.5 | Records that a restored backup of the main server lacks are put back from the Auditor's copy | [F9.5-records-lost-with-a-restore.md](P2-court-and-pilot/M9-operations/F9.5-records-lost-with-a-restore.md) |
| ✅ | F9.6 | After a restore, the hold ends by itself when all records are put back and the full check matches; the signatures follow (D-74) | [F9.6-a-hold-for-lost-records-ends-by-itself.md](P2-court-and-pilot/M9-operations/F9.6-a-hold-for-lost-records-ends-by-itself.md) |
| ✅ | F9.7 | Old backups are removed by the system: kept are 90 days and one of each month for a year (Q16, D-79) | [F9.7-removal-of-old-backups.md](P2-court-and-pilot/M9-operations/F9.7-removal-of-old-backups.md) |
| 🟡 | F9.4 | Hardware installation guide (Option 1, two servers) | not built |

## P3-retention / M11-retention

| Status | ID | Feature | Walkthrough |
|---|---|---|---|
| ✅ | F11.1 | Retention period kept for each case | [F11.1-retention-period.md](P3-retention/M11-retention/F11.1-retention-period.md) |
| ✅ | F11.2 | Erasure of files only after the period or on a court order, with two signatures (NIST SP 800-88) | [F11.2-erasure.md](P3-retention/M11-retention/F11.2-erasure.md) |
