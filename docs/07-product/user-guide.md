# User Guide

<!-- Maintainers: describe only what is shipped. A section stays "Planned" until its feature is built and approved; then replace the note with the real steps in the same commit. -->

## 1. Signing in
*Planned (M2).*
1. Insert your DSC token.
2. Enter your user ID and password, then the one-time password sent to your registered mobile.
3. Wait for "DSC token detected · Verified", then select **Sign in**.

Every sign-in, including a failed one, is recorded.

## 2. Investigating Officer
### 2.1 Register a case
*Planned (M3).* **New case** → fill in the case details → upload the request letter, seizure list and seal impression → **Next: evidence items**.

### 2.2 Add evidence items
*Planned (M3).*
1. Choose the item type and fill in the mark, seal number, seizure details and photographs → **Save item**.
2. Repeat for each item → **Next: review and sign** → sign with your DSC.

### 2.3 Receive the report
*Planned (M4, M8).* **Court packages** → download the package for the released case.

## 3. Lab Manager
*Planned (M4, M5).*
- **Incoming cases:** check seals and documents → accept with a priority, or reject with a reason.
- **Final review:** approve and release, or return with a reason.
- **Integrity alert:** shown at the top of the dashboard. The case is on hold until the Auditor clears it.

## 4. Team Lead
*Planned (M4).*
- **Assign analyst:** choose an analyst by open cases and experience, then sign with your DSC.
- **Technical review:** approve, or return with a reason.

## 5. Analyst
*Planned (M4).*
- **My queue:** cases sorted by priority.
- **Receive:** confirm the seals and record the image fingerprint. A mismatch stops the step.
- **Report:** upload the report and sign it with your DSC.

## 6. Auditor
*Planned (M6, M7).*
- **Integrity checks:** the hourly result for the whole ledger.
- **Blockchain ledger:** the latest blocks and their codes.
- **Alerts:** the changed block, the case affected and linked activity.
- **Audit log:** every action and attempt, read-only. You can export a signed copy.

## 7. Administrators
*Planned (M7, M9).* The Super Admin manages users, roles, system health and backups. Administrators can view cases but cannot change them. Database work is done only through the access gateway, which records every session.

## 8. Status words
| Shown | Means |
|---|---|
| ✓ Completed / Matches | Done, or the check passed |
| ◌ Examination / In review | Work in progress |
| 🕒 Awaiting | Waiting for the next person |
| **⊘ Refused** | The action was not allowed; it is recorded |
| **⚠ Mismatch** | The ledger check found a change |
| **⏸ On hold** | No work allowed until the alert is cleared |
