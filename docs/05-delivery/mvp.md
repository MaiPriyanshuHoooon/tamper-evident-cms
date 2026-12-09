# MVP: the smallest version worth piloting

## 1. Goal
Prove the core promise on real hardware: **every step is signed and on the ledger, and any change is caught and pinpointed within an hour.**

## 2. In the MVP
- Sign-in with password + OTP + DSC check, and the 7 roles.
- Case and evidence intake with fingerprints and write-once storage.
- The full 10-step workflow with returns and dashboards.
- Blockchain ledger: hash chain + ledger Merkle tree.
- Auditor server: block feed, hourly check, signed checkpoints, pinpointing, alerts and case on hold.
- Audit log with admin limits (Situations 1 and 2).
- Screens: every screen in `../04-ui/ui-spec.md` §4.

## 3. MVP acceptance scenario
1. An IO registers case 311/2026 with 3 items and signs it. Expected: 3 fingerprints and 1 block per action.
2. The Lab Manager accepts it as Urgent, the Team Lead assigns it, and the Analyst receives it, images it and reports. Expected: the reviews return the case once, then release it.
3. The custody timeline shows every step with its block number.
4. The Super Admin tries to edit item A. Expected: refused and logged.
5. The Super Admin opens their own log. Expected: refused and logged.
6. A test script edits one block directly in the database. Expected: within the hour, an alert appears, the block is pinpointed and the case is on hold.
7. Every MVP requirement in the SRS has a passing test.

## 4. After the MVP (R1)
- Case Merkle tree, court package and offline verifier.
- Recorded access gateway (Situation 3).
- SMS alerts and session timeout.
- Load test, backup and restore drill, pilot deployment.
