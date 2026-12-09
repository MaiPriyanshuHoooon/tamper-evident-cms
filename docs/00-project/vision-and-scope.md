# Vision and scope

## Purpose
The Blockchain Integrated Case Management System records the full handling of digital evidence, from the registration of a case to the release of the final report. Every action is signed by the officer who takes it and saved in a blockchain ledger. An independent Auditor checks the ledger every hour. The organisation can therefore show, for internal governance and in court, that each item of evidence was handled correctly and that no record was changed.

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
| Lab Manager | Acceptance check, priority, final review and release; receives integrity alerts |
| Team Lead | Assigns analysts by workload, does the technical review |
| Analyst | Receives and verifies items, examines them, writes the report |
| Auditor | Runs on a separate server; integrity checks, audit log, alerts |
| Super Admin | Users, roles, system health, backups. **No rights over case records.** |
| Database Admin | Database upkeep through the recorded access gateway only. **No rights over case records.** |

## Key features
1. **Chain of custody:** every handover recorded with who, when and why.
2. **Evidence integrity:** a SHA-256 fingerprint at entry, checked at every handover.
3. **Tamper-evident record:** a blockchain ledger (hash chain + Merkle trees); any change is detected within one hour.
4. **Signed by the officer:** every step is signed with the officer's own DSC.
5. **No single control:** not even the Super Admin can change a record.
6. **Independent audit:** the Auditor, on a separate server, checks the ledger.
7. **Court-ready:** a court package with the full history, supporting BSA Section 63.
8. **Own servers:** runs in the organisation's data centre, with no outside network.

## In scope
- Case and evidence intake
- The 10-step lab workflow with returns
- DSC signing
- The blockchain ledger with Merkle proofs
- The Auditor server and hourly checks
- Alerts and case hold
- The audit log and access gateway
- Dashboards for each role
- The court package and an offline verifier
- Backups

## Out of scope
- Forensic analysis itself: imaging, parsing and password recovery stay in the lab's forensic tools.
- Storing full forensic images. Storage option A is the default; option B is a deployment choice (see `reference/CMS-Hardware-Requirement.pdf`).
- Public or third-party blockchains, cloud hosting and mobile apps.

## Success means
- A case can go through all 10 steps with every step signed, in the ledger and visible in the custody timeline.
- Any change to a stored record is detected by the next hourly check, and the changed block is pinpointed.
- A court package verifies on a separate computer without access to the system.
