# Learn: one concept per file

Short explainers for the ideas the system is built on. Each file: an everyday analogy, the technical picture, and where it is used in our system. Add a file whenever a new concept is introduced.

| # | Concept | Used in |
|---|---|---|
| 01 | [SHA-256 fingerprints](01-sha256-fingerprints.md) | Intake, ledger, verifier |
| 02 | [Digital signatures and DSC](02-digital-signatures-dsc.md) | Every workflow step |
| 03 | [Hash-chain ledger](03-hash-chain-ledger.md) | Ledger |
| 04 | [Merkle trees and proofs](04-merkle-trees.md) | Ledger, Auditor, court package |
| 05 | [Auditor server and checkpoints](05-auditor-and-checkpoints.md) | Live alert, hourly check, hold |
| 06 | [Write-once storage](06-write-once-storage.md) | Evidence storage |
| 07 | [Access gateway](07-access-gateway.md) | Admin access |
| 08 | [Standby and backup](08-standby-and-backup.md) | Deployment |
| 09 | [Test-driven development with agents](09-tdd-with-agents.md) | How we build |
| 10 | [The ledger as master copy](10-ledger-as-master-copy.md) | Ledger, checks, restore |
| 11 | [Signed receipts](11-signed-receipts.md) | Auditor, release, export |
| 12 | [Signatures that outlive certificates](12-signatures-that-outlive-certificates.md) | Signature checks, court package |
| 13 | [The two-person rule](13-two-person-rule.md) | User changes, hold release |
| 14 | [Encrypting a single field](14-encrypting-a-single-field.md) | Device lock PIN |
| 15 | [Sign what you see](15-sign-what-you-see.md) | Signing |
| 16 | [Signing sittings and session actions](16-signing-sittings-and-session-actions.md) | Sign-in, every recorded action |
| 17 | [Comparing with an independent copy](17-comparing-with-an-independent-copy.md) | Auditor server, 30-second check |
| 18 | [Database migrations](18-database-migrations.md) | Database set-up, software updates |
| 19 | [Add-only tables and database accounts](19-add-only-tables.md) | Ledger, database set-up |
| 20 | [Proving that no outside connection is made](20-proving-no-outside-connection.md) | Network test (NFR-OPS-01) |
| 21 | [Checking a signature after its certificate has expired](21-checking-a-signature-later.md) | FR-SIG-01, FR-SIG-02 |
| 22 | [Two-person user changes and rebuilding the users table](22-two-person-user-changes.md) | FR-ADM-04, FR-LED-04 |
| 23 | [The write-once file store](23-write-once-file-store.md) | FR-ITEM-03, NFR-PERF-03 |
| 24 | [Workflow state worked out from the ledger](24-workflow-state-from-the-ledger.md) | FR-WF-01, FR-WF-09, FR-LED-04 |
| 25 | [Pinned certificates](25-pinned-certificates.md) | Block feed (NFR-SEC-02) |
| 26 | [Motion without slowing the page](26-motion-without-slowing-the-page.md) | Web screens (ui-spec §6) |
| 27 | [Limits on sign-in](27-limits-on-sign-in.md) | Sign-in |
| 28 | [Correcting a record that cannot be changed](28-correcting-an-add-only-record.md) | FR-LED-05 |
| 29 | [What a server tells the browser](29-what-a-server-tells-the-browser.md) | The server program |
| 30 | [The first password and authenticator](30-first-password-and-authenticator.md) | FR-AUTH-01 |
| 31 | [Checking a record by building it again](31-checking-a-record-by-building-it-again.md) | FR-AUD-05 |
| 32 | [Watching a log that must not go silent](32-watching-a-log.md) | FR-ALR-02 |
| 33 | [Several officers sign one record](33-several-officers-sign-one-record.md) | FR-WF-09, FR-WF-18 |
| 34 | [Asking with a number used once](34-asking-with-a-number-used-once.md) | FR-AUD-05 |
| 35 | [Numbering without gaps](35-numbering-without-gaps.md) | FR-LOG-01 |
| 37 | [Keeping a "no" when the judge cannot be reached](37-saying-no-when-the-judge-is-away.md) | FR-ALR-03 |
| 38 | [Locking a backup with one key, opening it with another](38-locking-with-one-key-opening-with-another.md) | FR-ADM-03 |
| 40 | [One sign-in program, two sets of accounts](40-one-sign-in-two-sets-of-keys.md) | FR-AUD-09 |
| 41 | [Hiding rows from an account that may read the table](41-hiding-rows-from-an-account.md) | FR-ADM-05 |
| 43 | [Proving one case without showing the ledger](43-proving-one-part-without-the-whole.md) | FR-MRK-03, FR-CRT-05 |
| 44 | [Checking a file from someone you need not trust](44-checking-without-trusting-the-sender.md) | FR-VER-01 |
| 46 | [Asking the keeper, not the carrier](46-asking-the-keeper-not-the-carrier.md) | FR-AUD-12 |
| 47 | [A form filled from the record says only what the record says](47-a-form-filled-from-the-record.md) | FR-CRT-02 |
| 48 | [The list that judges its own carriers](48-the-list-that-judges-its-carriers.md) | FR-SIG-03 |
| 49 | [Testing a backup by restoring it](49-testing-a-backup-by-restoring-it.md) | NFR-AVL-01 |
| 50 | [Rights that end by themselves](50-rights-that-end-by-themselves.md) | FR-AUTH-06 |
| 51 | [Figures counted from the record itself](51-figures-counted-from-the-record.md) | FR-DASH-04 |
| 52 | [Amending a record that cannot be changed](52-amending-without-changing.md) | FR-WF-16 |
| 53 | [One file, two readings](53-one-file-two-readings.md) | FR-VER-01 |
| 54 | [Is the shelf empty, or is this the wrong shelf?](54-is-the-shelf-empty-or-the-wrong-shelf.md) | FR-AUD-07 |
| 55 | [A list that covers only part](55-a-list-that-covers-only-part.md) | FR-SIG-03 |
| 56 | [Asking for your own receipt](56-asking-for-your-own-receipt.md) | FR-SIG-04 |
| 57 | [Recording a person who has great rights](57-recording-the-administrator.md) | FR-GW-01 |
| 58 | [Showing what was tested, and what was not](58-showing-what-was-tested.md) | FR-LAB-07 |
| 59 | [Erasing a file without forgetting it](59-erasing-without-forgetting.md) | FR-RET-02 |
| 60 | [A signature that says where it is for](60-a-signature-that-says-where-it-is-for.md) | FR-AUTH-01 |
| 61 | [Read once, and keep the file open](61-read-once-and-keep-it-open.md) | FR-SIG-04 |
| 62 | [Pausing a check without hiding a change](62-pausing-a-check-without-hiding-a-change.md) | FR-AUD-10 |
| 65 | [The QR code of a key](65-the-qr-code-of-a-key.md) | FR-AUTH-01 |
| 67 | [A long job that outlives its page](67-a-long-job-that-outlives-its-page.md) | FR-AUD-04 |
| 68 | [Finding the times without a check](68-finding-gaps-with-lag.md) | FR-AUD-09 |
| 69 | [Why a new password is a ledger block](69-why-a-new-password-is-a-ledger-block.md) | FR-AUTH-01 |
| 70 | [A date is not a start](70-a-date-is-not-a-start.md) | FR-AUTH-06 |
| 71 | [Keeping some old backups and not all](71-keeping-backups-by-age.md) | NFR-AVL-01 |
| 72 | [A form in the words of the law](72-a-form-in-the-words-of-the-law.md) | FR-CRT-02 |
| 75 | [A demo that cannot become the real system](75-a-demo-that-cannot-become-real.md) | D-80 |
| 76 | [One signature that says all it does](76-one-signature-that-says-all-it-does.md) | FR-WF-14 |
| 77 | [A change that undoes an approval](77-a-change-that-undoes-an-approval.md) | FR-LED-05 |
| 78 | [Asking the history, not the current row](78-asking-the-history-not-the-row.md) | FR-WF-11 |
| 79 | [A step that waits for a second person](79-a-step-that-waits-for-a-second-person.md) | FR-WF-05 |
| 80 | [A lock that opens itself, for one cause only](80-a-lock-that-opens-itself-for-one-cause-only.md) | FR-ALR-04 |
| 81 | [Searching only what you may see](81-searching-only-what-you-may-see.md) | FR-AUTH-03 |
| 82 | [One list in two places](82-one-list-two-places.md) | FR-DASH-01 |
| 83 | [Changing the key that signs](83-changing-a-signing-key.md) | FR-AUD-01 |
| 84 | [Which key counts for which record](84-which-key-for-which-record.md) | FR-AUD-01 |
| 85 | [Sending a large file in parts](85-sending-a-large-file-in-parts.md) | FR-ITEM-03 |
| 86 | [A name that comes from what it names](86-a-name-worked-out-from-the-content.md) | FR-AUTH-03 |
| 87 | [Reminders that are worked out when the page is read](87-reminders-worked-out-when-read.md) | FR-DASH-01 |
| 88 | [A chart that does not need colour](88-a-chart-that-does-not-need-colour.md) | FR-DASH-04 |
| 89 | [A paper that points to the record](89-a-paper-that-points-to-the-record.md) | F4.22 |
| 90 | [A set-up that can be run twice](90-a-set-up-that-can-be-run-twice.md) | F10.8 |
| 92 | [Look at the lock, not only at the room](92-looking-at-the-lock-not-only-the-room.md) | FR-LED-03 |
| 93 | [Keep a copy of the last line somewhere else](93-a-copy-of-the-last-line.md) | FR-AUD-13 |
| 94 | [A tree in a circle](94-a-tree-in-a-circle.md) | F5.22 |
| 95 | [Waiting that can be stopped](95-waiting-that-can-be-stopped.md) | F5.29 |
| 96 | [One picture until the next is ready](96-one-picture-until-the-next-is-ready.md) | F5.29 |
| 97 | [What an animation leaves behind](97-what-an-animation-leaves-behind.md) | F5.31 |
| 98 | [Growing a fingerprint](98-growing-a-fingerprint.md) | F5.33 |
| 99 | [Measure before you speed up](99-measure-before-you-speed-up.md) | F5.34 |
| 100 | [Trigram index](100-trigram-index.md) | F5.36 |
| 101 | [A fingerprint in pieces](101-a-fingerprint-in-pieces.md) | F5.38 |
