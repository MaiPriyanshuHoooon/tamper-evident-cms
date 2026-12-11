# 13 The two-person rule

**Analogy:** a strong room that needs two keys held by two different people. One person alone cannot open it.

**Technical:**
- A sensitive change is made in two signed steps by two different people. Each step is a ledger block.
- Without this, an administrator could register their own certificate against an officer's account and sign as that officer. Every other protection depends on that link.

**In our system:**
- **Users, roles and certificates:** the Super Admin proposes, the Lab Manager confirms. The Auditor confirms changes to the Lab Manager's account.
- **Releasing a hold:** the Auditor and the Lab Manager both sign the incident record. One signature leaves the case on hold.
- **Opening the emergency account:** the Lab Manager and the Auditor together.
- **Erasing files (P4):** two signatures.
- The first accounts are registered together at installation and are the first blocks of the ledger (ADR-007, ADR-009).
