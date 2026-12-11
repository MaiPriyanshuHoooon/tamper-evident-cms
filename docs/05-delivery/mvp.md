# MVP (phase P1): the smallest version worth piloting

## 1. Goal
Prove the core promise on real hardware:
- Every step is signed and on the ledger.
- A change made outside the application is **detected within 60 seconds** by the live alert, and **confirmed by the hourly check**.
- The affected case is held, **restored from the Auditor's copy and released by two people**.

No software can refuse a person who controls the whole server. The MVP shows that such a change is detected, pinpointed and cannot leave the laboratory unnoticed.

## 2. In the MVP
- Sign-in with password, authenticator code and DSC check; the 7 roles; two-person changes to users, roles and certificates.
- Case and evidence intake: legal fields, legal due date, Schedule device fields, condition, locked PIN, Part A prompt, fingerprints and write-once storage.
- The full 12-step workflow: per-item assignment, no self-review, returns, re-seal and return to the IO.
- Ledger as master copy: whole blocks with signature and certificate, case block numbers, Merkle tree.
- Auditor server: whole blocks and signed receipts, comparison every 30 seconds, live alert, hourly check, check on open and before export, nightly file check, hold, incident record, release by two signatures, clock, own sign-in.
- Audit log and admin limits: no case content for administrators, Database Admin with no read or write on case tables.
- Screens: every P1 screen in `../04-ui/ui-spec.md` §4.

## 3. MVP acceptance scenario
Dates and names follow the example story in the other documents.
1. **Intake.** IO R. Sharma registers case 311/2026 with FIR, police station, sections of law, court, "pending before 1 July 2024: no" and a legal due date with reason. The IO adds 3 items with Schedule device fields and condition, enters item A's lock PIN on the 3 × 3 grid, and is asked for the source's Part A for the bank CCTV clips. One DSC signature submits the case. Expected: 1 ledger block for the case, 3 file fingerprints; every other role sees the PIN as "Held, hidden"; no block, log or export contains it.
2. **Per-item assignment.** Lab Manager S. Mehta accepts it as Urgent (the IO asked for Critical; both are shown). Team Lead A. Verma assigns A and B to A. Khan and C to P. Rao. Expected: one block each; each analyst sees only their own items; only A. Khan can reveal the PIN, and the reveal is a signed block.
3. **Self-review refused.** P. Rao, who wrote item C's report, is made a Team Lead (a two-person change) and opens that report's technical review. Expected: refused, and the technical review cannot start until every item has a signed report.
4. **Super Admin sees no case.** V. Kapoor tries to open case 311/2026 and then the activity log of the same account. Expected: both refused and logged.
5. **Two-person rule.** The Super Admin proposes a new certificate for an analyst and tries to confirm the same change. Expected: refused; the change takes effect only after the Lab Manager confirms, and both steps are blocks.
6. **Database Admin refused.** R. Batra, with the Database Admin account, runs SELECT and then UPDATE on the items table. Expected: both refused; the UPDATE raises a live alert.
7. **Full-control change.** A test script with full control of the server changes an item's seal number **and** block #48186, once with the database's master account and once as the application's own account. Expected, both times: a live alert within 60 seconds; the immediate check pinpoints the block and the record; the case is placed on hold.
8. **Hold cannot be lifted from the main database.** The hold flag is flipped by hand in the main database. Expected: the case stays on hold, and A. Khan's attempt to receive its items is refused.
9. **Restore.** The Lab Manager and the Auditor open the emergency account and restore the original from the Auditor's copy. Expected: the ledger root equals the Auditor's value exactly; the immediate check matches.
10. **Release by two.** The Auditor signs the incident record. Expected: the case is still on hold. The Lab Manager signs too. Expected: released, as one new block.
11. **Auditor unreachable.** The Auditor server is switched off and the Lab Manager tries to release the report. Expected: refused, with an alert after 5 minutes without a receipt. With the server back and receipts received, the release succeeds and the custody timeline shows every step with its block number.
12. **Return and close.** The analysts re-seal the items, and R. Sharma signs for each returned item. Expected: the case closes.
13. Every P1 requirement in the SRS has a passing test.

## 4. After the MVP
**P2: court and pilot (B5–B6)**
- Case Merkle tree, court package with certificates and incidents, and the offline verifier.
- Signatures checked as at signing time; revocation lists on removable media.
- Recorded access gateway, session timeout, acting officer, interim report.
- Turnaround and rejection figures, backup and restore drill, load test, validation record, pilot deployment.

**P3: laboratory quality, ISO/IEC 17025 (B7)**
- Tool register, analyst authorisations, bench notes, separate review checklists.
- Non-conforming work, court summonses, amended reports, workload by items and difficulty.

**P4: scale (B8)**
- Resumable upload and offline fingerprint lists.
- Lower-cost write-once storage for closed cases; retention period and erasure on two signatures.
