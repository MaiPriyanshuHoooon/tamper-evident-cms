# Vision and scope

## Purpose
The Blockchain Integrated Case Management System records the full handling of digital evidence, from the registration of a case to the return of the items. Every custody and decision step is signed by the officer who takes it, and every recorded action is saved in a blockchain ledger. An independent Auditor server holds its own copy of every block, raises an alert within 60 seconds of an outside change, and checks the ledger every hour. The organisation can therefore show, for internal governance and in court, that each item of evidence was handled correctly and that no record was changed without being detected.

## Intended use
- **Who:** a police organisation, for its own digital forensic facility (modelled on a regional laboratory serving Chandigarh, Haryana and Punjab).
- **For:**
  - Internal governance of evidence handling and chain of custody.
  - Proof in court that digital evidence processed at the facility was handled properly.
- **Where:** on the organisation's own servers, with no outside network.
- In customer documents, describe the product only. **Don't name the intended organisation.**

## Users (about 120)
| Role | Main tasks |
|---|---|
| Investigating Officer (IO) | Registers cases, adds evidence items, receives reports and court packages |
| Lab Manager | Acceptance check, priority, final review and release; receives integrity alerts; confirms user changes and signs hold releases |
| Team Lead | Assigns each item to an analyst, does the technical review |
| Analyst | Receives and verifies items, examines them, writes the report, re-seals items |
| Auditor | Runs on a separate server; integrity checks, audit log, alerts; signs hold releases |
| Super Admin | Proposes changes to users, roles and certificates; system and database health; backup status. There is no separate Database Admin (ADR-014). **Sees no case content and has no rights over case records.** |

## Key features
1. **Chain of custody:** every handover recorded with who, when and why, from registration to the signed return of each item.
2. **Evidence integrity:** a SHA-256 fingerprint at entry, checked at every handover and again before release and every night.
3. **Tamper-evident record:** a hash-chained, add-only ledger with Merkle trees. It is the master copy; case tables are rebuilt from it.
4. **Signed by the officer:** every custody and decision step is signed with the officer's own DSC, and the signature and certificate are kept in the block. The PIN is typed once per sitting in the signing program, then each signature is one click after the content is shown. Only the report download and comments are session actions, marked "session".
5. **No single control:** not even the Super Admin can read or change a record, and a change to a user, role or certificate needs two people.
6. **Independent audit:** the Auditor, on a separate server, holds whole blocks, issues signed receipts, raises a live alert within 60 seconds, and checks the ledger every hour. It keeps the hold on a case.
7. **Recoverable:** a changed record is restored from the Auditor's copy. The hold is released only when the Auditor and the Lab Manager both sign.
8. **Court-ready (P2):** a court package with the full history and incidents, certificates under BSA Section 63 or Section 65B, and signatures that can be checked after the certificate has expired.
9. **Retention (P3):** a retention period for each case and erasure only on expiry or a court order.
10. **Own servers:** runs in the organisation's data centre, with no outside network.

## Phases
| Phase | Name |
|---|---|
| P1 | MVP |
| P2 | Court and pilot |
| P3 | Retention |

Details: [../05-delivery/build-phases.md](../05-delivery/build-phases.md).

## In scope
- **P1:**
  - Case and evidence intake, with legal fields, device condition and an encrypted lock PIN
  - The 12-step lab workflow, with each item assigned, no self-review, and return of items
  - DSC signing and two-person changes to users, roles and certificates
  - The ledger as master copy, with Merkle proofs
  - The Auditor server: receipts, live alert, hourly check, check on use, nightly file check, hold, incident release
  - The audit log; administrators with no case content
  - Dashboards for each role
- **P2:** the court package and offline verifier, certificates, the access gateway, acting officer, amended report, turnaround figures, backups, validation record and pilot.
- **P3:** retention period for each case, and erasure on expiry or court order, on two signatures.

## Out of scope
- Forensic analysis itself: imaging, parsing and password recovery stay in the lab's forensic tools.
- Storing full forensic images. Storage option A is the default; option B is a deployment choice (see `reference/CMS-Hardware-Requirement.pdf`).
- Public or third-party blockchains, cloud hosting and mobile apps.
- Evidence store-room integration, a custodian role, shelf tracking and barcodes.
- Live links to outside police systems. The FIR details are stored in separate fields, so data is ready if a link is approved later.
- Text-message alerts. Alerts appear in the application.

## Success means
- A case goes through all 12 steps with every custody step and decision signed, in the ledger and visible in the custody timeline.
- A change made outside the application is detected within 60 seconds, confirmed by the hourly check, pinpointed to the block and record, and the case is held.
- The original is restored from the Auditor's copy with the same root, and the hold is released by two signatures.
- Administrators cannot read cases, and one person alone cannot change a certificate.
- A court package verifies on a separate computer without access to the system (P2).
