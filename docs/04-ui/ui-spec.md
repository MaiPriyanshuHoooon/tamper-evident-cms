# UI specification (finalised)

Finalised on 2026-12-09 and corrected on 2026-12-11. Build screens to match the mockups in [mockups/](mockups/); where a mockup and this text differ, this text wins. **Colours changed on 2026-12-28:** the two themes of SANGRAH replace the navy and white of the mockups ([ADR-059](../02-architecture/adr/ADR-059-two-themes-and-the-sangrah-look.md)).

- The mockups are drawn by `tools/pipeline-pdf/ui/screens.py`. Change that file, run it, and look at the result. Do not edit a picture by hand.
- Every mockup follows one story, dated 09 Dec 2026. The names, numbers and codes are examples.

## 1. Layout
- **Top bar:** 58 px high, in the colour of the page. The top bar and the menu stay in place; only the page moves (not on a narrow screen).
  - Left: an emblem (a circle with a gold ring) and "Tamper-Evident Case Management System", with the subtitle "Digital evidence and chain of custody".
  - Right: the button of the theme (sun or moon), also on the sign-in page. Left of it the search box (key /), which answers in Find cases while the officer types, and the button of the search in everything (Ctrl K, ⌘ K). Then the bell with its numbers, then user initials, name and role.
- **Left menu:** the panel colour, 228 px wide, items differ by role (§3). An entry is shown when its page is built (§4.12). Active item: a white (dark: lighter grey) field with a light shadow, accent text, semibold. Counts are right-aligned, in a red pill only for alerts. At the bottom stand **Sign out** and, under it, Settings, both looking like the other entries. While something is signed the page is locked, and Sign out stands in the signing bar.
- **Page:** Back beside the title on a page under another one, the page title (26 px, semibold), and the actions at the right of the same line. An answer of an action stands on the line below, so that its button does not move.
- **Cards:** 1 px border, radius 14, soft shadow in the light theme only.
- **Work pages:** what is only read stands on top over the whole width, in several columns. The form follows below. Small cards stand in two equal columns, and an odd last one takes the line (ADR-060).
- **A stopped case:** a case whose record does not pass its check shows "This case is stopped", why, and what happens now, not a general error.
- **Reminders:** more than two certificates of other officers are folded into one line.
- **Cards, inside:** Card header: title 15 px semibold, note 12.5 px grey on the right.

## 2. Tokens
| Token | Value |
|---|---|
| Font | `-apple-system, "SF Pro Text", system-ui, sans-serif`; mono `"SF Mono", ui-monospace, Menlo` for codes, times, IDs |
| Page, panel, card | light `#f2efe8`, `#e9e5dc`, `#fffdf9`; dark `#1c1c1e`, `#232325`, `#2c2c2e` |
| Text | light `#1a1c22` main, `#5b5a57` secondary; dark `#ededee`, `#b0b0b6` |
| Accent (primary button, links, active) | light `#2450c8` with white; dark `#d1d1d6` with `#1c1c1e`; radius 8 |
| Secondary button | colour of an input, thin border |
| Danger / alert | light `#c4281c`, dark `#ff5a50`: **only** for refused, mismatch, on hold and alert counts |
| Icons | Tabler icons, outline, 16–18 px |
| Inputs | light `#ffffff`, dark `#3a3a3c`; radius 8, 40 px min height |

## 3. Status style (decided)
Plain text with a small grey icon. No coloured pills.
- **Neutral states** (grey icon, normal text):
  - ✓ Completed / Matches / Released
  - ◌ In progress / Examination
  - 🕒 Awaiting
  - 👁 Review
- **Problem states** (red icon, bold text): ⊘ Refused, ⚠ Mismatch (also Detected and an open alert), ⏸ On hold.
- **Alert rows:** a thin red left edge (3 px inset).
- **Alert banners:** white card with a 4 px red left border and an icon. Title on the first line, plain explanation on the second.

## 4. Screens
Phases are those of [../01-requirements/SRS.md](../01-requirements/SRS.md).

### 4.1 Screens with a mockup
| Screen | Role | Phase | Mockup | Must show |
|---|---|---|---|---|
| Sign in | All | P1 | `login.png` | User ID, password, one-time code from the authenticator, DSC token status, "DSC token: PIN entered in the signing program, once per sitting; locks after 30 minutes idle". The DSC PIN is never typed into the web page, "every sign-in is recorded" |
| Dashboard | IO | P1 | `io-dash.png` | 4 counts, my cases with legal due date and status, items to collect, reports ready ("Download" opens the signing program, which checks the report against the Auditor before saving it). My cases are in the order of the queue, priority and then legal due date (FR-CASE-05), and the card says so; the mockup's "Latest activity first" is not followed |
| Case details (step 1 of 3) | IO | P1 | `intake-a.png` | Stepper, case form, priority requested with reason, legal details with due date, "pending before 1 July 2024", documents with fingerprints |
| Evidence items (step 2 of 3) | IO | P1 | `intake-b.png` | 8 type tiles, items table with the source's Part A, item form: device details, seizure, condition, photographs, lock PIN or pattern as "Held, hidden" |
| Return of items (steps 11 and 12) | IO | P1 | `item-return.png` | New seal number, condition and photographs from the laboratory, the IO's receipt, content shown, then one "Sign" button that closes the case |
| Dashboard | Lab Manager | P1 | `labmanager.png` | Integrity alert banner, 4 counts, cases with requested and approved priority, due date and analysts, open items for each analyst |
| Incident and release of hold | Lab Manager, Auditor | P1 | `incident.png` | What happened, what changed, cause, how it was restored, root matches, both signatures. The case is on hold automatically; out of hours the alert waits for the next sign-in |
| Custody timeline | Lab Manager, IO, Team Lead, Analyst | P1 | `case-timeline.png` | Each step, officer, case block number (1 of 5), ledger block, Auditor's receipt, remaining steps up to 12, blockchain check (the checks made on opening; the time of the last hourly check is not shown, because the main server is not told it), files. Signed rows show "DSC signed". A session action (only a report download or a comment) shows the name with "(session)", keeps the case's running number and is counted in "Case blocks: n, none missing" |
| Assign analyst | Team Lead | P1 | `tl-dash.png` | Analysts with their open items (name and user ID), one analyst selector for each item, "the reviewer is never the author", items of several cases may be listed, one "Sign" click, one signed block per case |
| My queue | Analyst | P1 | `an-dash.png` | Items (not cases) by priority and due date, next-step checklist, tool and version, "Reveal lock PIN · Sign" (a DSC click) |
| Integrity checks | Auditor | P1 | `checks.png` | Time, type (hourly or immediate), blocks, root calculated, Auditor's copy, result |
| Hash-chained ledger | Auditor | P1 | `ledger.png` | Latest blocks with previous code and block code, latest root, Auditor receipts |
| Ledger mismatch alert | Auditor | P1 | `alert.png` | Live alert and immediate check, the changed block pinpointed, the record that differs, linked activity. The hold is automatic; out of hours the alert is shown at the next sign-in |
| Audit log | Auditor | P1 | `audit-log.png`, `audit-db.png` | Filters, events with result, event details, read-only note |
| Users | Super Admin | P1 | `superadmin.png` | No case content. "Case records are not available to admin accounts", users, each proposed change that awaits its second person in its own row (the certificate is marked only when it changes), permissions list |
| My activity | Super Admin | P1 | `sa-log.png` | "Not available to admin accounts" |
| Court package | Lab Manager | P2 | `court-package.png` | Contents with the check before export, law that applies, Section 63 certificate Part A and Part B, "Draft wording, to be approved by the law officer" |
| Receive items, with the signing program's window | Analyst | P1 | `sp-sign.png` | Items with seal number, seal intact or not, who handed over; "Sign" on the web page opens the signing program's own window, which lists exactly what will be signed, says the token is unlocked for the sitting (no PIN), and has "Cancel" and "Sign" |
| Sign in with the DSC | All officers | P1 | `login-dsc.png` | After password and one-time code, the page waits ("Waiting for your DSC…") and says the signing program has opened its own window; that window asks for the token PIN. The page never has a PIN field |
| Signing program: unlock token | All officers | P1 | `sp-pin.png` | Drawn by the program on the officer's computer, not the web page. Token holder and certificate, what asked for the PIN (sign-in), PIN field, "the PIN goes only to the token", the idle lock (still signed in, PIN at the next signature) and that sign-out or token removal ends the sitting |
| Signing program: signed | All officers | P1 | `sp-done.png` | What was signed and when, sent to the Auditor ("Signed, awaiting Auditor"), the Auditor's receipt with its block number, the 5-minute warning |
| Signing program: report download (step 10) | IO | P1 | `sp-download.png` | Release block fetched from the Auditor server with its signature check, each report's fingerprint against the release block, where it was saved, "session action, without a DSC signature"

The recorded access gateway shown in `audit-db.png` and `alert.png` is P2; the refusals and the live alert are P1.

### 4.2 Screens with no mockup yet
Each is drawn in its build phase, in the same style, and approved by the user before it is built.

| Phase | Screens |
|---|---|
| P1 | Review and sign (step 3 of 3) · receive and verify an item (one signature) · verify a case · roles, system health and backups. The action screens built without a mockup are in 4.4 |
| P2 | Acting officer · turnaround time, time at each step, rejections by unit (built, see 4.7, 4.8 and 4.9). The system validation record has no screen (ADR-039) |
| P3 | Retention and court-ordered erasure |

While the Auditor server cannot be asked, the dashboards of the IO, the Team Lead and the analyst show the same note as the Lab Manager's: "Integrity alerts cannot be shown". They show no alert otherwise.

The Lab Manager's page "Alerts" shows, above the tick and "Sign with DSC and release the hold", the account, session, cause and restoration of the text that is signed.

Two officers on one computer: a sign-out loads every other tab anew at once. A tab that reads the signed-in officer again and finds another user or role is loaded anew too. Neither asks the question about unsaved text.

### 4.3 Actions waiting for your signature (F5.9)
No mockup. Built from the cards, tables and buttons of the approved screens. To be approved by the user.

| Where | Shows |
|---|---|
| Dashboard of each role that signs; "Integrity checks" for the Auditor | "Waiting for your signature": the action, the case, who started it, the time it ends (IST) and a link "Open". "Started by you": the officer who signs next and a "Withdraw" button. "User changes to confirm". A "Refresh" button. Nothing is shown when nothing waits |
| Page of one action | Every field that will be signed, the same as in the signing program's window; the signers in order, each "Signed" or "Awaiting"; "Sign" and "Refuse". "Refuse" asks first and is off while "Sign" is waiting. After either, both buttons are off |
| Alerts of the Lab Manager | A "Refresh" button. After a release is signed, the answer stays until it is selected |
| Incident, Maintenance and Time comparison pages; the maintenance signature card | A "Refresh" button. After a signature, the answer stays until it is selected |
| Page of one user change | User ID, name, role, certificate fingerprint and whether the account stays open; "Sign". There is no "Refuse": a proposal that nobody confirms changes nothing |
| Page of one reset of sign-in | What is reset in words, user ID, name, role and fingerprint (unchanged), reason, who proposed it, that the old one stops at once; "Confirm and sign" |
| User changes (menu of the Lab Manager) | The proposals to confirm, the same list as on the dashboard, and below it "Reset a sign-in" for the Super Admin's account |
| Reset a sign-in (on Users; on the Lab Manager's User changes) | User (the Lab Manager types the Super Admin's ID), Password / Authenticator device / Both, reason, a note not to write a password; "Sign" |

- The answer says whether the action was saved, with its block number, or whom it waits for and until when.
- An action that has ended shows that it is no longer waiting.

**Reminders (F5.16, no mockup).** In the bell on every page, with "Waiting for your signature", the alerts and the changes of the own account (F5.24, ADR-060). Each row: the case and the next step, or the broken seal, or the certificate and its date; a status "Overdue", "Due soon", "Ended" or "Ends soon" with its icon; a link "Open" where there is a page. Admin and Auditor accounts see certificates only. The card is not shown when there is nothing to tell. The waiting list also shows, to the Lab Manager, the release of a hold and a new list of cancelled certificates.

### 4.4 Action screens with no mockup (F5.3)
No mockup. Each is a plain page from the cards, tables, fields and buttons of the approved screens. To be approved by the user.

| Screen | Role | Reached from | Shows |
|---|---|---|---|
| Incoming cases; Acceptance | Lab Manager | Menu; dashboard row | The registration as signed; the three checks, notes, handed over by, received by; each item's condition at seizure and on arrival with photograph; requested and approved priority; "Sign". "Reject instead" with a reason |
| Examination | Analyst | Menu "Examinations" and "Reports"; queue | One card for each own item, by its state: imaging (two fingerprints), report (two files, tool, version), re-sealing (new seal, impression, condition) |
| Receive, additions | Analyst | Queue | A card for each uploaded file; "record the mismatch" when a seal number or fingerprint differs |
| Technical review | Team Lead | Menu | Every item with analyst, tool and the whole report fingerprint; "Approve"; "Return for changes" with a reason for each item |
| Final review | Lab Manager | Menu; dashboard row | The same, with "Release the report". The server's refusal is shown under the button |
| Items of a case | Lab Manager | Dashboard row | "Not examined" or "Keep" for an item, with a reason; correction of the acceptance; change of Investigating Officer |
| Team; Change of analyst | Team Lead | Menu | Cases whose items have an analyst; the new analyst for each item, and a reason when the present one cannot sign |
| My cases | IO | Menu | Saved drafts; own cases with "Correct and send again" or "Correct a record" |
| Correct and send again; opened draft | IO | My cases | The three steps of New case, filled in, with the files to attach again |
| Correct a record | IO, Lab Manager | My cases; Items | What to correct, old value, new value, reason; a Lab Manager for a value that identifies a device |
| Propose a change | Super Admin | Users | User, name, role, account, certificate file |

- A required field that is missing has its message at the field when "Sign" is selected. In "Add an item", the messages come with "Save item".
- While something is signed, the page under it cannot be used or left. A bar at the foot says: "Signing: the page is locked until the signing program has answered. To stop, select Cancel in the signing program."
- A page with typed text that is not saved asks "What you typed on this page is not saved and will be lost. Leave the page?" before it is left.
- A file picked for signing has "Remove".
- "Review and sign" lists the case in words, with dates written out, the documents by kind and item, and each item under "Item X as signed". After signing it has no "Back" and no "Save draft".
- An item that is not saved is replaced by another only after a question.
- A long fingerprint that is signed is shown in full.

### 4.5 Cancelled certificates (F8.6)
No mockup. Built from the cards, fields and buttons of the approved screens. To be approved by the user.

| Where | Shows |
|---|---|
| Menu "Cancelled certificates" of the Super Admin and the Lab Manager | "Lists in use": for each authority its name, the number of the list ("no number" when it has none), when it was issued, when the next is due (IST) and its fingerprint. A "Refresh" button |
| The same page, Super Admin | "Bring in a new list": the list file, the certificate file of the authority, "Sign". A waiting import shows "Waiting for a Lab Manager" with the end time |
| The same page, Lab Manager | "Confirm a new list", one card for each waiting import: who brought it, authority, number, dates, fingerprint, the end time, "Sign" |
| Top of every page of the Super Admin, Lab Manager and Auditor | When the newest list of an authority is more than 7 days old: "The list of cancelled certificates is old", with the authority's name |

### 4.6 Screens without a sign-in (F5.6)
No mockup. Built from the sign-in card, the step list and the table of the approved screens. To be approved by the user.

| Screen | Reached from | Shows |
|---|---|---|
| Sign-in page, additions | — | Link "First sign-in? Set your password and authenticator". On a system with no users, a link to installation (never on the Auditor server's pages) |
| Installation | Sign-in page | The six steps, the present one marked; beside them the form of that step (user ID and name, or a confirmation; at step 3 first "Read the Auditor's certificate"); below, every record with its whole fingerprint and the one-time ID of its proposal. A refusal in words above the form. After the end: that it is finished and the way to the first password; later only that it has ended |
| Set your password | Sign-in page; end of installation | User ID, what is set (first set-up or both; only the password; only the device), new password twice (device only: the present password), a code of the present device when only the password was reset, the rules and that two officers can reset it, before anything is sent. "Waiting for your DSC…" with "Cancel and start again" |
| Add your authenticator device | Set your password | The key in groups of four, the `otpauth` link, "shown only once", 10 minutes, five wrong codes, the code field, "Confirm", "Start again". No QR code |
| Set-up is finished | Add your authenticator device | Wait for the next code; "Go to sign-in" |

- The signing program's PIN window says "Requested by: sign-in or set-up on the Case Management System".

### 4.7 Figures (F10.3)
- **Lab Manager only**, from the menu entry **Figures**. No mockup exists: a plain page from the existing cards.
- A month field at the right of the heading. It starts with the present month of IST.
- Three cards: **Turnaround**, **Time at each step** (the eight case states), **Cases sent back** (by unit, each with case, reason and time).
- Times are written as "2 d 3 h", "3 h 30 min" or "40 min". A month with nothing says so in words, and shows no time of nought.
- **Charts (F5.17):** under the tables, horizontal bars drawn as SVG by the pages: the average time at each step, and the cases sent back by unit. Name and number are written above each bar, so no colour is needed to read it. The turnaround is one number and has no chart. The tables stay.
- **Monthly report:** "Print the monthly report" uses the browser's print. On paper: the heading "Monthly report for <month>", the time of printing (IST), that the page is not signed, and the cards. No menu, no form, no button.

### 4.8 Amended report (F10.2)
No mockup. Built from the existing cards and fields. To be approved by the user.

| Where | Shows |
|---|---|
| Items of a case, Lab Manager, released or closed and not on hold | Card "Reopen for an amended report": a tick box for each item with a report, the reason, "Sign" |
| Items of a case | A banner while reopened, with the items and the reason. Each item's released reports: version, time of release (IST), fingerprint and what changed |
| Examination | For a reopened item one more field, "What changed in this version" |
| Technical and final review | "What changed in item …" |
| Custody history | The reason at the reopening; what changed at the new report |
| IO dashboard | "Reopened for an amended report". The last released report stays |

### 4.10 Retention period (F11.1)
No mockup. Built from the existing cards and fields. To be approved by the user.

| Where | Shows |
|---|---|
| Items of a case, Lab Manager | Card "Retention period": the last day the files are kept and the reason, or "No retention period is set". While the case is accepted and not on hold: the day, the reason, "Sign with DSC" |
| Custody history | "Retention period set" with the reason |

### 4.11 Erasure (F11.2)
No mockup. Built from the existing cards and fields. To be approved by the user.

| Where | Shows |
|---|---|
| Items of a case, Lab Manager, closed and not on hold | Card "Order erasure of the files": the ground, for a court order its number and file, the reason, the method for the media, who does it, the Team Lead, "Sign with DSC". A note that the system deletes files and does not destroy a disk |
| Waiting for your signature, Team Lead | The order, with "Sign" |
| Items of an erased case | Card "The files of this case are ordered to be erased" while files remain, then "The files of this case are erased": ground, reason, method and by whom, and how many files are still in the storage |
| Status of the case | "Erasure ordered" |
| Lab Manager dashboard | The link of an erased case reads "Erasure" |
| Custody history | "Erasure of the files ordered" with the reason |

### 4.9 Acting officers (F10.1)
No mockup. Built from the cards, tables and fields of the approved screens. To be approved by the user.

| Where | Shows |
|---|---|
| Menu "Acting officers" of the Super Admin, Lab Manager and Auditor | "Appointments in force or to come": acting officer, for whom, role, days. Below it, only when something waits, "Waiting for confirmation": new appointment or early end, acting officer, for whom, role, days. The Super Admin also gets "End early" and the form "Appoint an acting officer" (officer who is away, acting officer, first day, last day) |
| First page of the officer who confirms | "Acting officer · <name> for <name>" or "End of an appointment", with "Open". The page shows both officers, the role, the days and the proposer, and "Confirm and sign" |
| Every page of the acting officer, during the dates | "Acting for <name> as <role>, until the end of <day>" |
| Menu of the acting officer, during the dates | A part "Acting as <role>" with the case pages of that role |
| Items page of the Lab Manager, after the dates | "Correct the acceptance" also for an acceptance that an acting Lab Manager signed |
| Custody history, waiting signatures and the signing window | "acting for" with the person |
| The Auditor server's own pages | A note that appointments are on the main system |

### 4.12 Maintenance window and time comparison (F6.17, F6.18), no mockup
| Screen | Who | What is on it |
|---|---|---|
| Top of every signed-in page of both servers, while a window is agreed, open or waits for its check | Everyone signed in | A banner: waits for the Lab Manager, announced, open, or ended and not yet matched; from and until (IST), who works, what for, versions; "No case action can be saved until it ends" while open. A note when this cannot be read |
| The same, main server | Lab Manager | Under the banner a card: a box to tick and "Sign with DSC", for the opening or the end. The tick is gone when the card shows another text |
| "Maintenance" | Auditor | The form of a new window, "Sign with DSC"; "Sign the end of the window with DSC" once both have signed; a note while a proposal waits; the list of windows: planned time, work, who, how it ended, when the full check matched, entries |
| "Time comparison" | Auditor | Source, time read there (IST), "Note the server time now", "Sign with DSC and record"; the comparisons with the difference, a red mark above 60 seconds |
| "Integrity checks" and "Time comparison", 1st to 7th | Auditor | A banner when last month has no comparison |

**Help (F5.11, no mockup).** Every role, on both servers: the icon in the top bar and the last menu entry, under "Support". One card per task with numbered steps, of the signed-in role only, then signing and signing in. The words are those of the user guide and are part of the pages. Beside the steps stand pictures of the pages (F5.23): a number on a picture is the number of the step, and a picture opens large when selected.

**Roles (F5.12, the menu entry of `superadmin.png`, no mockup of the page).** Super Admin only, read only. First the card "Needs two persons": the action, who signs first, who then. Then one card for each role with "May" (tick) and "May never" (ban mark, in words too). The server works the lists out from the roles of its endpoints and its rules of who signs (`GET /api/roles`).

**System health (F5.13, the menu entry of `superadmin.png`, no mockup of the page).** Super Admin only, figures only. Three cards: database and storage (reachable, size, free disk space, version), the Auditor server (last answer, clock difference, records waiting for a receipt), and the newest list of cancelled certificates of each authority with its age. A figure that is not known says "Not known". A problem is shown in red with an icon: database unreachable, no answer of the Auditor for 5 minutes, clocks more than 60 seconds apart, a list more than 7 days old or past its next date.

**Backups (F5.14, the menu entry of `superadmin.png`, no mockup of the page).** Super Admin only. One card for the database backup and one for the nightly copy of the evidence files of the main server: when it last ended and the result (Succeeded, Failed, No run in the last 26 hours, No record of a run, The record cannot be read). A banner is shown when any of the two is not Succeeded. The page says that the Auditor server's backup is not seen from here.

### 4.14 Verify a case (F6.19), no mockup
Built from the cards, fields and rows of the approved screens. To be approved by the user.

| Where | Shows |
|---|---|
| Menu "Verify a case" of the Auditor, on the Auditor server | A field for the case reference and "Check this case", off while a check runs. "No case has been checked since the Auditor server was started" |
| The same page, after a case is asked for | One sentence that sums up, then five rows: blocks of the case, signatures and receipts, proof against the last checkpoint, case tables of the main server, files of the case. Each with Waiting, Checking, Match, Mismatch or Not checked, its time and what was not checked. The files show how many are read |
| The same page, when something differs | "What differs", the table of the alert page, and a link "Alerts and holds" |

- "No difference was found, but not every part was checked" whenever a part was not checked.
- No file is shown or downloaded from this page.

### 4.15 Audit reports (F6.20), no mockup
Built from the cards, fields and tables of the approved screens. To be approved by the user.

| Where | Shows |
|---|---|
| Menu "Audit reports" of the Auditor, on the Auditor server | "First day" and "Last day", set to this month so far, and "Show the report" |
| The same page, after the report is shown | "Print this report", then the report: its period, time, maker and program version and that it is not signed; checks and gaps; alerts by kind; holds; incidents; comparisons of the clock; maintenance windows; checks of stored files; checkpoints |

- A part without data says so in words.
- On paper only the report is printed, in black on white, without the top bar, the menu and the form.

**Find cases (F5.15, no mockup).** IO, Lab Manager, Team Lead and Analyst: the menu entry "Find cases", under "Records", opens a page of its own. One field for the words, a status list, "On hold only", "Overdue only" and "Search". Under it the table of cases found: case, title, FIR number, police station, IO, priority, legal due date ("Overdue" in words, not red) and status, with the number of cases, and "Previous" and "Next" when there is more than one page of 50.

**Pages for three lists of the dashboards (F5.18, no mockup of the pages).** Each draws the card of its dashboard, from the same answer of the server, so the rows and rules are the same.

| Page | Role | How it is opened |
|---|---|---|
| Priority queue: the cases by approved priority, then legal due date | Lab Manager, also an acting one | Menu |
| Analysts' open items: each active analyst with the number of open items | Lab Manager | Menu |
| Items to collect: the re-sealed items, each a link to sign for receipt | IO | Menu |

### 4.13 In this document or a mockup, not built
None of these has a page. None has a menu entry, unless the table says so.

| Entry | Role | State |
|---|---|---|
| Integrity checks, ledger, maintenance, time comparison and audit log on the main server | Auditor | Not built. These pages are on the Auditor server |

## 5. Writing rules for screen text
- Plain official English and sentence case.
- Say what happened and what to do next.
- Show times as `09 Dec 2026 11:47:12` in IST.
- Show hashes shortened as `a3f9…02be`; the full value appears on hover or copy.
- Never use "tamper-proof". On court documents, say "hash-chained, add-only ledger with an independent auditor".
- Show a lock PIN or pattern only as "Held, hidden".

## 6. Motion
Asked for by the project owner on 2026-12-22, after the motion of the SANGRAH app. It uses the browser's own features (CSS, the View Transitions API), with no animation library.
- **Used for:** a page or list appearing, the menu highlight moving, numbers counting up, bars growing, loading placeholders, button states, dialogs and messages opening and closing, the custody timeline drawing in order, and the change from one page to the next.
- **Speed:** only position, scale and opacity move. Normal actions take 120 to 350 ms. No control waits for an animation to end.
- **Long tables:** the first 50 rows are drawn, with *Show more* and *Show all*. Every row on hold or with a problem is always drawn. So is a case returned to the IO, and a custody timeline step without the Auditor's receipt. The custody timeline states its number of steps.
- **Less motion:** if the officer's computer asks for reduced motion, everything appears at once.
- **Motion never misleads.** A tick is drawn only after the server has answered. Hashes, times, seal numbers and legal text are never counted up or scrambled; a row that holds them may appear once, within a second. Alerts, holds and mismatches appear at once and never blink.
- **Added on 2026-12-28 (F5.22):** the change of theme opens as a circle from its button; behind the sign-in card stands the tree of the ledger, with a sweep that lights its leaves and pulses that run to the root; the steps of New case slide in the direction taken; a confirmed action sends one ring out of its button; the bell swings once when there are alerts; found words are marked in Find cases; a password can be shown while it is typed.
- **Changed on 2026-12-29 (F5.31):** a change of page has no cross-fade. The old page goes at once. The parts of the new page come in from the left, one after the other (420 ms each, 35 ms apart, the times of SANGRAH, F5.37), and its numbers count up in 900 ms. The thirteenth part and those after it come together. Alerts, holds and mismatches slide without fading. A list that is read again does not move.
- **No border lines (F5.31):** boxes, fields, buttons and choices have no line around them; a colour of their own sets them apart. Lines between rows, and the red edge of an alert stay. A selected field has no line either: the cursor shows it. For officers who work with the keys, a link or a button that is reached with Tab gets a soft tint (F5.34). Where the computer uses its own strong colours, a line is shown.
- **Forms (F5.35):** a red star stands at every mandatory field, and "Fields marked * are mandatory." under the steps. **Next** refuses what the signature would refuse, with the message at the field. A wrong value has its message, with the right format, as soon as the officer leaves the field; the server judges the step again before it goes on (F5.37). A chosen button has the colour of the main button. The colour slides from the old choice to the new one, over the grey and under the words. A choice grows by 4 % under the pointer. The search box lights up when it is selected, and its cursor has the colour of the text. **Attach** shows nothing under it while the file is picked, so that the page does not move; only a file over 8 MB shows how far it is, with a button to stop.
- **Filter of a column (F5.32):** a funnel in the heading opens a panel over the page, beside the funnel and never outside the window. The fields follow from what the cells show: from and to for dates, times and numbers; "Contains" for text; boxes to tick for two to twelve words that come back. A column of buttons has no funnel. The funnel is blue while its filter is in use. The line above the table gives the number of rows shown and tells of a hidden row on hold or with a problem.
- **Behind the sign-in card (F5.33, in place of the tree of F5.22):** it starts when the form stands. a made-up fingerprint of 110,000 points. Six places beside the card show their code, the SHA-256 of the ridges there. After 6.5 seconds a wave goes from left to right in 13.5 seconds. It lifts the old ridges off and lays the next print; each place then gets its new code. With less motion, or on a slow computer, the print stands still. A computer without WebGL 2 shows the page without a picture. In a window under 720 px wide there are no codes.
