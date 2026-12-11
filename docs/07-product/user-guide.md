# User Guide

<!-- Maintainers: describe only what is shipped. A section stays "Planned" until its feature is built and approved; then replace the note with the real steps in the same commit. Items marked P2, P3 or P4 are in later phases (see ../05-delivery/build-phases.md). -->

## 1. Signing in
*Planned (M2).*
1. Insert your DSC token.
2. Enter your user ID and password, then the one-time code shown by your authenticator device.
3. Wait for "DSC token detected · Verified", then select **Sign in**.

Every sign-in, including a failed one, is recorded. Your session ends if you leave it idle (P2).

## 2. Investigating Officer
### 2.1 Register a case
*Planned (M3).*
1. **New case** → fill in the case details: reference, unit, nature of offence, examination required, requested priority and reason.
2. Fill in the legal details: FIR, General Diary or court-order number and date (at least one), police station, sections of law, forwarding court, and whether the matter was pending before 1 July 2024.
3. Enter the legal due date and its reason (for example, accused in custody). The system does not work this date out.
4. Upload the request letter, seizure list and seal impression → **Next: evidence items**.

### 2.2 Add evidence items
*Planned (M3).*
1. Choose the item type and fill in the mark, seal number, seizure details, device details (make, model, colour, serial number and the identifiers that apply) and photographs.
2. Record the condition: power on or off, network isolation, battery level, visible damage, SIM and memory card. Add photographs.
3. For a device lock, enter the PIN, password or pattern. A pattern is drawn on a 3 × 3 grid, or typed. It is stored encrypted. Afterwards everyone sees "Held, hidden".
4. If you upload files from another source, such as bank CCTV clips, upload that source's signed Part A. The screen reminds you, and the Lab Manager sees when it is missing.
5. **Save item**. Repeat for each item → **Next: review and sign** → check the screen → sign once with your DSC. One signature covers the case and all items shown.

### 2.3 Receive the report and the items
*Planned (M4; court package in P2).*
1. **Court packages** → download the package for the released case. The system checks the case and its files first, and refuses if they do not match.
2. When the laboratory returns an item, check the seal and sign for it. The case closes when every item is signed for.

## 3. Lab Manager
*Planned (M4, M5).*
- **Incoming cases:** check seals, documents and condition, and who handed the items over → accept with a priority, or reject with a reason. Your priority is shown beside the one the IO asked for.
- **Final review:** approve and release, or return with a reason. You cannot do the final review if you did the technical review.
- **Integrity alert:** shown at the top of the dashboard. The case is on hold. It is released only when you and the Auditor have both signed the incident record.
- **Hold release:** read the incident record, then sign. The case stays on hold until the Auditor has signed too.
- **User changes:** the Super Admin proposes a change to a user, role or certificate. Check it and confirm with your DSC.
- **Turnaround figures** and **rejections by unit** (P2).

## 4. Team Lead
*Planned (M4).*
- **Assign analyst:** assign an analyst to each item. Items of one case can go to different analysts. The screen shows each analyst's open work. Sign with your DSC.
- **Technical review:** available when every item has a signed report. Approve, or return with a reason. You cannot review a report you wrote.

## 5. Analyst
*Planned (M4).*
- **My queue:** your items, sorted by priority and then by legal due date.
- **Receive:** confirm the seals and condition, and record the image fingerprint. A mismatch stops the step.
- **Lock PIN:** select **Reveal** on your own item only. The reveal is signed and recorded.
- **Report:** upload the report for each of your items, name the tool and version, and sign with your DSC.
- **Re-seal:** after release, re-seal each item and record the new seal number, condition and photograph.

## 6. Auditor
*Planned (M6, M7).* You sign in on the Auditor server, which works even if the main server is down.
- **Integrity checks:** the hourly result for the whole ledger, and immediate checks.
- **Blockchain ledger:** the latest blocks and their codes.
- **Alerts:** a live alert within 60 seconds of any database command that is not from a service account, with the changed block, the case affected and linked activity.
- **Incidents:** the record of what changed and how it was restored. Sign it to release a hold. The Lab Manager signs too.
- **Audit log:** every action and attempt, read-only. You can export a signed copy.

## 7. Administrators
*Planned (M2, M7; gateway in P2).*
- **Super Admin:** manages users, roles, system health and backup status. To change a user, role or certificate, **propose** the change; the Lab Manager must confirm it. You cannot open any case, and you cannot open your own activity log. Both are refused and recorded.
- **Database Admin:** database upkeep only. Your account cannot read or change case tables. Any such attempt is refused and raises an alert. Sessions go through the access gateway (P2), which records every command.
- Both need a DSC token.

## 8. Status words
| Shown | Means |
|---|---|
| ✓ Completed / Matches | Done, or the check passed |
| ◌ Examination / In review | Work in progress |
| 🕒 Awaiting | Waiting for the next person |
| **⊘ Refused** | The action was not allowed; it is recorded |
| **⚠ Mismatch** | A check found a change |
| **⏸ On hold** | No work allowed until the incident is released by the Auditor and the Lab Manager |
