# REVIEW.md — what to review, check and debug

Claude builds this project on its own while Priyanshu is away. Every feature, decision and problem is logged here. Priyanshu reads this file to review, learn and debug.

- **Agents:** update this file with every commit (CLAUDE.md §3). Add new entries at the top of each section.
- **Priyanshu:** start with *Where we are*, answer the *Critical questions*, then work down the *Review queue*. Tick `[x]` when you have reviewed an entry. Overall progress, phase by phase: [`phases/README.md`](phases/README.md).

---

## Where we are (resume point)
> Agents: keep this current before every commit. A new or compacted session must be able to continue from this section alone.

- **Phase / module:** end phase. Everything that can be built and checked here is done: all modules reviewed and audited, the acceptance run, the load test and the 10 GB file passed (2026-12-26)
- **Last feature done:** M2 F2.9 (all of M2 built); M9 F9.5; M6 F6.17 and F6.18 (all of M6 built); M5 F5.5 (all of M5 built); M11 F11.1 and F11.2; M10 F10.1, F10.2 and F10.3; M5 F5.6; M8 F8.3 to F8.6 (all of M8 built); M6 F6.14, F6.11, F6.12 (all of M6 built); M6 F6.15 and M5 F5.3; M8 F8.1, F8.2, F8.7 and the server part of F8.3; M9 F9.2 and M7 F7.5; M7 F7.4 and F7.7; M6 F6.16; M7 F7.1 to F7.3; M6 F6.7, F6.10, F6.13, F6.8, F6.9; M5 F5.9; M6 F6.6; M5 F5.7 (with F5.1, F5.2, F5.4, F5.8); M6 F6.3, F6.4, F6.5; M1 F1.7; M5 F5.5 (all but the full trial installation); M6 F6.2; M4 F4.14, F4.15, F4.16; part of the screens (M5 F5.3)
- **Newest:** Priyanshu went through every role in the demo. The bell, search with Ctrl K, Settings, filters, even cards and new Help are built (F5.24 to F5.29, 2026-12-29, ADR-060). The sign-in animation is chosen: the wave through a fingerprint of points (F5.33). F5.34: no line around a selected field, Settings at the bottom, faster pages. F5.30 and F5.31 (2026-12-29, ADR-061): search as in SANGRAH, no cross-fade, no border lines. F5.32: a filter in the heading of every column. F5.35: the seven points of his round as IO. F5.21 to F5.33 are reviewed and audited (2026-12-29); F5.34 to F5.37 are not yet. F5.36: trigram indexes for the search (ADR-062). F5.37: the server judges each step of New case, and the motion has the times of SANGRAH.
- **Next:** nothing to build. The validation record is not made yet for the last commit: `make validation-record`, about 45 minutes. The pictures of the MVP run are in `docs/09-mvp-run/`. Left, and only for Priyanshu or the organisation: F9.4 installation on clean machines, a real DSC token and a Windows computer, the validation record signed on paper (F10.4), F10.5 the trial, E.6 version 1.0, E.7 the review of this file.
- **Blocked on:** nothing. D-8 (signing program) was accepted under the general approval of 2026-12-22; F2.5 has started with the token layer, `server/internal/token`.
- **Environment:** Docker client is installed but no Docker daemon runs here; PostgreSQL 16 is installed locally (`/usr/lib/postgresql/16/bin`) and is used for tests.
- **Branch:** everything is on `main` since 2026-12-26, merged on Priyanshu's word. The branch `claude/pensive-albattani-ye89ix` has nothing more.
- **Models:** Opus 5.6 for the orchestrator, code review and security audit (CLAUDE.md §2).
- **Demo:** the button **Fill with demo details** fills the page that is open (F10.10, 2026-12-30).
- **Files:** Attach opens the browser's own file window, and the page makes the fingerprint (F5.38, ADR-063, 2026-12-30). F5.34 to F5.38 and F10.10 are reviewed and audited (2026-12-31).
- **Last updated:** 2026-12-30

---

## Critical questions for Priyanshu
> Only questions that are hard to undo, or that only you or the laboratory can answer. Work goes on with the choice shown. Everything smaller is in *Decisions to confirm*. Agents: add new ones here, newest first, and keep each one short.

- [x] **Q1 · Signing program (D-8, ADR-017).** Is our own small program, `cms-signer`, right for the officers' computers? *Going on with:* yes, under your general approval of 2026-12-22. *Answer before:* any officer installs it. Also needed: which DSC token models the officers use, because the tests use a software token only. The officers' Chrome or Edge also needs one policy setting, made by the IT staff (installation guide, section 12). **Answer (2026-12-25): yes, our own program. The model: ProxKey. It is still to be tried with a real token.**
- [x] **Q2 · Broken block in the ledger (D-15).** Who investigates, and is the ledger restored from the Auditor's copy or from a backup? *Going on with:* the system stops and changes nothing by itself. *Answer before:* the pilot. **Answer (2026-12-25): the Lab Manager and the Auditor together; the record is restored from the Auditor's copy.**
- [x] **Q3 · Items "Not examined" (D-29).** Must they also be re-sealed and signed for by the IO, or kept with a reason? *Going on with:* yes, as FR-WF-14 says every item is returned or kept. *Answer before:* the pilot; please ask the laboratory. **Answer (2026-12-25): yes, they are re-sealed and signed for as well.**
- [x] **Q4 · Uploaded files at release (D-26).** Should they become "Kept" by themselves, as the SDS says? *Now:* the Lab Manager signs "kept" for each one. *Answer before:* the pilot. **Answer (2026-12-25): yes, uploaded files count as kept at release (M4 F4.17).**
- [x] **Q6 · Installation gaps (installation guide).** Who issues and renews the server certificates and keeps the CA key? Who keeps the disk passphrases? How long must files stay on the write-once storage? May one person look after both the main server and the storage? *Going on with:* blanks to fill in the guide. *Answer before:* installation. **Answer (2026-12-25): two named persons with a sealed copy in a safe; not one person for both the main server and the storage. The lock time of the storage comes with the periods of Q34.**
- [x] **Q12 · Forgotten password or lost phone (D-44).** The documents name no way to set a new password or authenticator. Who may allow it, and with how many signatures? *Going on with:* not possible yet; nobody can replace a password that is set. *Answer before:* pilot. **Answer (2026-12-25): settled by F2.9 (reset by two persons); what is left is in Q39.**
- [x] **Q13 · Time for the second officer (F5.9).** When two or three officers must sign one action, is 10 minutes enough for the next officer to sign at another computer? *Going on with:* 10 minutes; after that the officers start again. **Answer (2026-12-25): 10 minutes stay.**
- [x] **Q14 · Audit log, storage and time (D-53).** (a) How long must the audit log be kept? (b) How will the Auditor server get read-only access to the evidence storage, and at what hours may it read? (c) Who compares the clock with Indian Standard Time each month, against what source, and where is it written down? *Going on with:* nothing is deleted; files are read at night; the monthly comparison is not built. **Answer (2026-12-25): (a) for ever; (b) read only, at night; (c) the Auditor, every month (F6.18).**
- [x] **Q15 · Holds (D-54).** (a) If the Auditor refuses a record of the main server, must the whole system stop, as the SDS says, or is an alert enough? A fault in the program could then stop all work. (b) Who acts when the only Auditor or Lab Manager is away? (c) How is a hold closed when nothing had to be restored, for example after a mistake of the program? *Going on with:* (a) an alert; (b) nobody else; (c) with the same two signatures and a written cause. (d) If a changed record **cannot** be restored, may the case still be released with both signatures? The SRS seems to allow it (FR-ALR-04). Now such a case stays on hold. **Correction of 2026-12-23:** a refused record does hold the whole ledger, within 30 seconds, because the comparison then finds a record that the Auditor does not have. This is what the SDS asks. It ends only when the record is taken out with the emergency account and both officers sign. **Answer (2026-12-25): two Auditors, so that one is always there. The other points stay as built.**
- [x] **Q16 · Backup and second store (D-55).** (a) Who keeps the key that opens the backups, and where is its second copy? (b) On which machine is the second evidence store, and does it allow a file to be written once only? (c) How long are backups kept? (d) Are four health figures enough for the Super Admin? *Going on with:* the installation guide leaves the names open; nothing is deleted; four figures. (e) Must putting a lost evidence file back from the second store be a signed record in the ledger? Now it is only written in the incident record. (f) Who must hear of a failed or missed backup, and how soon? Now it is only seen on the server itself. (g) On which computer is the restore drill done, how often, and who brings the key? (h) Where do the backups of the Auditor server go, and who keeps their key? **Answer (2026-12-25): the key with two persons and a sealed copy in another building; backups for 90 days and one of each month for a year, removed by hand; a restore drill every 3 months on a spare computer; the Super Admin sees a failed backup the same day. (b) The machine of the second store is still to be chosen.**
- [x] **Q17 · Broken seal at receipt (F5.3).** The seal number is right but the seal is broken. The server can record this, the present screen refuses it and sends the Analyst to the Lab Manager. Should the Analyst be able to record it and go on? **Answer (2026-12-25): yes. The analyst records a broken seal with a photograph and a note, and the Lab Manager decides whether the work goes on (M4 F4.21).**
- [x] **Q18 · The Auditor's own server (D-56).** (a) Who sets up the Auditor's account there, and in whose presence? (b) Who keeps its key for the sign-in codes, and where is the copy? (c) From which computers may its pages be opened? (d) Must the Lab Manager also be able to sign in there when the main server is down? **Answer (2026-12-25): the person for the Auditor server sets the account up with the Lab Manager watching; one fixed computer; the Lab Manager has no sign-in there.**
- [x] **Q19 · Court package (D-57), also for a law officer.** (a) May the IO export it, or only the Lab Manager? (b) Must alerts that placed no hold but name the case be printed too? (c) Must tool logs, seizure documents and photographs be in it? (d) How does the court get the two fingerprints on paper and the program itself? (e) The written cause of an incident could name another case: is a rule for the writer enough? **Decided for the MVP (2026-12-25, D-79): as built (D-57). To be looked at by a law officer later.**
- [x] **Q20 · The IO's report download (F6.15).** (a) Do the officers' DSC tokens hold RSA or ECDSA keys? (b) May the officers' computers reach the Auditor server through the firewall, and on which port? (c) In which folder are checked reports saved? **Decided for the MVP (2026-12-25, D-79): RSA and ECDSA both work; the port of the example configuration; reports in the folder "CMS Reports" of the officer's documents.**
- [x] **Q21 · Certificate for the court (F8.4), for the law officer.** (a) The exact approved wording, layout and fields of Parts A and B under BSA section 63. (b) The same for section 65B of the Evidence Act: does it have parts, and who signs? (c) Who signs Part A for the system's own records, and who is the expert for Part B of them? (d) Who is "the party" for an item without a signed Part A? (e) Which fingerprint goes on the certificate for a device: that of the image, of the report, or both? Until this is answered the certificate is a draft with marked blanks. **Decided for the MVP (2026-12-25, D-79): the certificate takes the wording of the Schedule of the Act itself (M8 F8.8). It keeps the words "draft, to be looked at by a law officer".**
- [x] **Q22 · Lists of cancelled DSCs (F8.6).** (a) Which two officers bring in a new list? Taken for now: the Super Admin brings it, a Lab Manager confirms it. (b) Who carries the media, and how often? (c) May the way through a folder on the server, which leaves no record in the ledger, stay after installation? It is needed when nobody can sign in. **Answer (2026-12-25): the Super Admin loads the list and the Lab Manager confirms it; every week; the way through the folder stays for the case that nobody can sign in.**
- [x] **Q23 · A DSC withdrawn with an earlier date (D-62).** The authority may say that a DSC was already bad on a past day. Records signed after that day are genuine but doubtful. What must happen with them? *Going on with:* an alert that names the records, no hold, because nothing can be restored and the hold could never end. The Lab Manager decides with the law officer. **Decided for the MVP (2026-12-25, D-79): an alert that names the records; no hold.**
- [x] **Q24 · Authenticator key (F5.6).** The officer types the key into the phone by hand. Is that acceptable, or is a QR code wanted? A QR code needs a new library or our own program part. **Answer (2026-12-25): yes, add a QR code (M5 F5.10).**
- [x] **Q25 · Replacing the Auditor server's key.** There is no way to do it yet: old receipts and court packages would then fail. Must the key be replaceable from the start, for example every few years or after a loss? *Going on with:* one key for the life of the system, with a sealed copy, as the installation guide says. **Answer (2026-12-25): one key for the pilot, with a sealed copy. Changing the key is added before long-term use.**
- [x] **Q26 · Amended reports (F10.2).** (a) Must returned evidence be received again before an amended report? (b) Who amends when the analyst has left? *Today nobody can.* (c) May the IO download earlier versions after the new release? (d) May the lock code of a device be shown again? *Going on with:* (a) no, the image is used; (c) no, only the latest, but the court package holds all; (d) no. **Answer (2026-12-25): (a) no; (b) the Team Lead names another analyst, who signs in his or her own name; (c) only the latest; (d) yes, the lock code may be shown again (M10 F10.6).**
- [x] **Q27 · Figures (F10.3).** Turnaround runs from the submission that was accepted to the first release, with the time on hold. Is this the wanted definition? **Answer (2026-12-25): yes, this definition stays.**
- [x] **Q28 · Acting officers (F10.1).** (a) Must an absence be able to start the same day, for example for sudden sick leave? Now tomorrow is the earliest. (b) Is it right that only a Team Lead acts for the Lab Manager, and only an Analyst for a Team Lead? (c) Should an acting Lab Manager also release holds, confirm user changes, bring in lists of cancelled DSCs, export court packages and see the figures? Now none of these. (d) Who corrects an acceptance that an acting officer signed, after the dates? Now nobody can. (e) Should the officer who is away lose the rights during the dates? Now they stay. **Answer (2026-12-25): (a) an absence may start the same day; (b), (c) and (e) stay as they are; (d) the Lab Manager can correct an acceptance that an acting officer signed (M10 F10.7).**
- [x] **Q29 · What a court package shows (M8 audit).** It holds the names and DSC certificates of the officers who signed and all internal comments of the case. May every party see them? *Going on with:* yes, because a record left out would make the package fail. The law officer should confirm. **Decided for the MVP (2026-12-25, D-79): yes, every party sees the whole package.**
- [x] **Q30 · Court package of a case with a doubtful signature.** When a DSC is withdrawn with a date before a signature, `cms-verify` fails the package of that case, also when the list came only later. Is this right, or must it pass with a clear note? *Going on with:* it fails, because the court must not overlook it. **Decided for the MVP (2026-12-25, D-79): the check fails, so that the court does not overlook it.**
- [x] **Q31 · Lists of the real authority.** Please get one current list of cancelled certificates (CRL) from the authority that issues the officers' DSCs, and one from the root (CCA). *Going on with:* a list marked as covering only some certificates is refused. If the real one is marked so, the rule must be changed before the pilot, or nobody could sign. **Decided for the MVP (2026-12-25, D-79): the program is made to take the kinds of list that the published rules for Indian certifying authorities allow (M8 F8.9). A real list is still to be tried before the pilot.**
- [x] **Q32 · Access gateway.** (a) Is it a computer of its own, or part of Server 1? On Server 1 the administrator of Server 1 also controls the recording. (b) Who looks after it, and who may read the recordings? They can show case data. (c) How long are they kept? (d) Is an SSH key enough to sign in to it, or must it be the DSC token? *Going on with:* a computer of its own, only the Auditor reads, kept for ever, SSH keys. **Also:** can the storage encrypt its traffic (NFS with TLS or Kerberos privacy)? Without it the evidence files cross the network unencrypted. **Answer (2026-12-25): a computer of its own; only the Auditor reads the recordings; kept for ever; SSH keys. The traffic to the storage is to be encrypted: ask the supplier of the storage.**
- [x] **Q40 · Who lets an Auditor in (M2 audit S1).** Today the Super Admin and the Lab Manager together can take over the Auditor's account. The proposed fix: the administrator of the Auditor server releases each new set-up of an Auditor on that machine. This adds a manual step. Who is that third person in your organisation, and is the step acceptable? *Answer before:* the pilot. *Going on with:* yes, when work goes on. **Answer (2026-12-25): an alert is enough; no release by a third person is built. What stays open: whoever has taken over the account can read that alert too, and FR-ADM-05 still asks for the third person.**
- [x] **Q39 · Forgotten password (F2.9).** (a) If two of the only Super Admin, only Lab Manager and only Auditor are locked out, nobody can reset. Must the organisation have a second person for one of these roles? (b) While the whole ledger is on hold, no reset is possible. Should the Lab Manager and the Auditor be excepted? (c) Is 24 hours right for setting the new password? *Going on with:* (a) the guide names the case; (b) no; (c) yes. **Answer (2026-12-25): officers shall be able to reset by themselves (D-75, M2 F2.10). The reset by two persons stays for an officer who has lost both the password and the authenticator.**
- [x] **Q38 · After a restore from a backup (F9.5).** (a) A file that a record names and that neither store holds is entered with size 0, and this row can never be corrected. Is that acceptable? (b) A lock code entered after the backup is lost, and the system cannot take it again. Is a written procedure of the laboratory enough? *Going on with:* yes to both. The other choice for (a) would block all the records. **Answer (2026-12-25): yes to both.**
- [x] **Q37 · Updates and the monthly clock check (F6.17, F6.18).** (a) An update needs the database superuser `postgres`, and its commands raise alerts even inside a maintenance window. Is that wanted? (b) Is the signature of the Auditor alone enough for the monthly clock comparison, and against which source of time? *Going on with:* (a) yes, the alerts are explained in the guide; (b) yes, and the Auditor writes the source down. **Answer (2026-12-25): yes to both.**
- [x] **Q36 · Main server restored from a backup (F9.5).** Records saved after the backup exist only on the Auditor server. Who may bring them back, and must both the Auditor and the Lab Manager be present? *Going on with:* a command run by the person for the main server puts them back unchanged, with their first signatures and receipts; the hold ends only with the two signatures as always. *Answer before:* the pilot. **Answer (2026-12-25): a crash must not stop the work for long. After the records are put back and everything matches, the hold ends by itself and the two signatures follow later (D-74, M9 F9.6).**
- [x] **Q34 · Keeping and erasing files (F11.1, F11.2), for the laboratory and the law officer.** (a) How long are files kept for each kind of case, and from which day does the period run? (b) Are the Lab Manager and then a Team Lead the right two signers? (c) Must signed reports be kept longer than the evidence files? (d) A court orders erasure while the case is still open: today that cannot be done. (e) The sealed lock code of a device, the backups and copies already handed out are not erased: who deals with them? (f) What if a wrong day, far in the future, was signed? It cannot be moved back. (g) Write-once storage cannot delete a file before its own lock ends: how long is that lock? *Going on with:* no period unless the Lab Manager signs one, and no erasure without a period that is over or a court order. *Answer before:* the first erasure. **Answer (2026-12-25): two signatures as built, and nothing is erased until a law officer has named the periods. The periods themselves, (c), (d), (e) and (g) are still to be asked before the first erasure.**
- [x] **Q35 · One exception in CLAUDE.md §6.** The rule says that evidence files are never changed. Erasure after a signed order is an exception. Proposed line: "One exception: after an erasure order signed by two officers (FR-RET-02), `cms-server erase` deletes the files of the case; the ledger, the receipts and the fingerprints stay (ADR-037)." *Now:* CLAUDE.md is not changed; only you change it. **Answer (2026-12-25): yes. The line is in CLAUDE.md section 6.**
- [x] **Q33 · Validation record (F10.4, ADR-039).** Who in the laboratory signs it before the first real case, and is a signature on paper enough? *Going on with:* paper: who ran the tests, who checked them, and the Lab Manager who approves. **Answer (2026-12-25): on paper: who ran the tests, a second person who checked, and the Lab Manager who approves.**
- [x] **Q11 · A Team Lead who was the analyst before.** Someone who examined an item and then became Team Lead can hand that item to a new analyst and later approve that analyst's report. The rule bars only the author of the report. Should it also bar the earlier analyst? *Going on with:* allowed, as FR-WF-11 says. *Answer before:* pilot. **Answer (2026-12-25): yes, who examined the item before may not approve its report (M4 F4.20).**
- [x] **Q10 · Corrections after the technical review (D-43).** Between the Team Lead's approval and the release, the IO can still correct, for example, the exam required, or an IMEI with the Lab Manager's signature. Should such a correction send the case back to the Team Lead? *Going on with:* allowed without a new review, as SDS §3.5 says; the screens will show the old and the new value. *Answer before:* pilot. **Answer (2026-12-25): yes. A correction of what identifies a device, or of the exam required, sends the case back to the Team Lead; other corrections do not (M4 F4.19).**
- [x] **Q9 · Lists of cancelled DSCs (D-38).** The certifying authorities publish a new list regularly. The system has no internet, so the IT staff must bring each new list to both servers. If the newest list is out of date, nobody can sign in or sign. Who brings the lists, and how often? *Going on with:* strict, with a warning in the log. *Answer before:* installation. **Answer (2026-12-25): one person of the IT staff brings the lists every week.**
- [x] **Q8 · What may be corrected (D-37).** After acceptance only free text (offence, exam required, reasons, colour, place of seizure, damage, notes) and, with the Lab Manager's signature, what identifies a device (make, model, serial number, IMEI and similar). A wrong FIR number, date, section, court or police station cannot be corrected. Is that right for the laboratory? *Going on with:* yes, the strict list. *Answer before:* the pilot. **Answer (2026-12-25): no longer strict: FIR number, dates, sections, court and police station can be corrected with the signature of the Lab Manager; the old value stays visible (M4 F4.18).**
- [x] **Q7 · Sign-in time limit (D-11, ADR-014).** An officer is signed out after 2 hours without activity, and after 12 hours in any case. ADR-014 says an analyst back from a long imaging run should not have to sign in again. Is 2 hours right? *Going on with:* 2 and 12 hours. *Answer before:* the pilot. **Answer (2026-12-25): yes, 2 and 12 hours stay.**
- [x] **Q5 · Merge to `main`.** The cloud session's work is on `claude/pensive-albattani-ye89ix`. Please merge it, or tell the session to push to `main`. **Answer (2026-12-25): Priyanshu merges to main later.**

---

## Ideas beyond the plan (2026-12-26)
Priyanshu approved all ten on 2026-12-26 (D-80). They have rows in `phases/`; the plan has 136 features.
- **I1** Search and filter cases by FIR number, police station, item or officer, only within what the officer may see; long lists in pages.
- **I2** One set-up program for the officers' Windows computers, and the signing program starts by itself.
- **I3** Demo mode: one command starts everything on one computer with sample officers and cases, marked as a demo.
- **I4** Printed receipt with a QR code when items are handed in and returned.
- **I5** Reminders: case overdue, signature waiting, DSC certificate about to expire.
- **I6** Screens in Hindi as well as in English.
- **I7** Charts on the Lab Manager's figures, and a monthly report to print.
- **I8** Upload that goes on after the connection breaks.
- **I9** Change of the Auditor server's key (Q25; before long-term use).
- **I10** A page of its own for the priority queue, the items to collect and the analysts' open items (mockup entries, ui-spec 4.13).

## Review queue
<!-- One entry per feature, newest first. Template:

### [ ] <module> · <feature> — `<one-line commit message>`
- **Built:** one or two lines. SRS IDs: …
- **Read first:** the 1–3 files that hold the core logic (path:line)
- **Try it:** one command or screen
- **Tests:** command + result (e.g. `make test` → 42 passed, 0 failed)
- **Check this:** the one or two things most likely to be wrong
- **Not done / uncertain:** …
-->

### [ ] M5 · F5.38 — `feat(web): Attach opens the browser's own file window, and the page makes the fingerprint`
- **Built:** on Priyanshu's word of 2026-12-30 ("Normal browser Attach"), a click on Attach opens Finder or Explorer. The signing program has no file list any more and opens only to sign. SRS IDs: FR-SIG-04 (its text is changed), FR-ITEM-03
- **Read first:** ADR-063, `web/src/sha256.ts`, `web/src/files.tsx` (`PickFile`, `attachFile`), `server/internal/signer/content.go` (`namesFiles`)
- **Try it:** `make demo-stop`, `make demo`, sign in as `demo-io`, New case, **Attach**
- **Tests:** pages 645 passed. Go: only the 9 tests that need Linux fail, as before; `internal/demo` passed on other ports, because a running demo holds its own. `make acceptance` in the same way: passed. In a hidden browser one case went from registration to return with the file window of the browser, and one with the fill button
- **Changed tests:** the tests of the program's file list and of its refusal of a file that was not picked are gone with that code. The test "never has a file input" now allows the field behind Attach only. The rule changed, not the check of it
- **Check this:** what is lost (ADR-063). Gap S-24 is now "Fixed differently". The pages and the signing program must be updated together
- **Not done / uncertain:** a draft or a returned case still asks for every file again, although the program no longer needs it. The PDFs in `docs/reference/` still describe the program's own file list. No code review or security audit yet

### [ ] M10 · F10.10 — `feat(demo): the button "Fill with demo details" fills the page that is open and attaches made-up files`
- **Built:** the button **Fill with demo details** in the yellow band of the demo. SRS IDs: none (ADR-048)
- **Read first:** `server/internal/demo/fill.js` (attaching changed with F5.38)
- **Try it:** `make demo`, sign in as `demo-io`, New case, press the button
- **Tests:** one case was taken through every role with it, in a hidden browser
- **Check this:** only the demo's copy of the pages has the button; the built pages, the servers and `cms-signer` are not changed
- **Not done / uncertain:** it signs nothing. There is one officer for each role, so "New analyst" and "New Investigating Officer" have nobody to choose. The made-up new officer has no token on the desk and cannot sign in

### [ ] M5 · F5.37 — `feat(intake): the server judges each step of New case by the rules of the signature, and a wrong field says its format at once`, `feat(web): Sign out looks like Settings, the blue slides to the chosen button, the search has the plain black cursor, and the motion has the times of SANGRAH`, `fix(web): a theme or motion chosen in Settings is kept at once, so leaving the page asks nothing`, `fix(web): Attach shows no text under it, so the page does not move; a large file still says how far it is`
- **Built:** Priyanshu's points of 2026-12-30. SRS IDs: FR-CASE-01, NFR-USE-01
- **Read first:** `server/internal/api/actions.go` (`checkForm`, `mayUseRef`), `web/src/intake.tsx` (`goOn`, `useLeft`), `web/src/styles.css` (`.choice label::before`)
- **Try it:** New case with a case number that exists; choose another theme in Settings and go to another page
- **Tests:** `cd web && npx vitest run` → 642 passed, 0 failed; all Go tests: 10 failed, the 9 that need Linux and the start of the demo, whose port a running demo held (it passed on other ports). Tried in a hidden browser
- **Check this:** the motion is about twice as long as after F5.34, on his word. The last part of a full page stands after about 0.84 seconds. The two tests of the draft lock now wait for the server's answer to **Next**
- **Not done / uncertain:** two officers can still take the same new number in the same minutes; the second is refused at the signature. No code review or security audit yet

### [ ] M5 · F5.36 — `feat(search): trigram indexes, so that a search does not read every case`
- **Built:** two indexes of groups of three characters, so that a search does not read every case (ADR-062). SRS IDs: FR-DASH-01, FR-AUTH-03
- **Read first:** `server/internal/api/search.go` (`searchFor`), `server/internal/db/migrations/0399_search_trigrams.sql`, `server/internal/db/protect.go`
- **Try it:** `make demo`, then search a part of an FIR number
- **Tests:** full Go suite on the Mac: 10 tests failed, the 9 that need Linux (*Debug notes*) and the test of the demo, whose port the running demo held. Measured with 20,000 cases and 60,000 items: 0.6 to 0.9 seconds before, about 10 ms now, the same number of hits
- **Check this:** the check of the database at start now lets in one extension. It allows it only in the schema `trgm` and only PostgreSQL's own functions. Three new test rows try to get around it
- **Not done / uncertain:** no code review or security audit yet. Not tried on the Linux servers

### [ ] M5 · F5.35 — `fix(intake): each step refuses what the signature would refuse, so that "-" does not come up at the end`, `feat(web): a red star at every mandatory field, in all forms`, `feat(web): a chosen button has the full colour of the main button and comes closer under the pointer`, `feat(web): Sign out is a button above Settings in the left panel`, `fix(web): the two buttons for password and authenticator have one size`, `fix(web): the text cursor in the search box can be seen`, `fix(demo): the yellow band covers no entry of the menu`
- **Built:** Priyanshu's seven points from his round as Investigating Officer. SRS IDs: FR-CASE-01, NFR-USE-01
- **Read first:** `web/src/intakeData.ts` (`textProblem`, `detailsFieldProblems`, `itemFieldProblems`), `web/src/intake.tsx` (`fileProblems`), `web/src/ui.tsx` (`Menu`)
- **Try it:** New case, type "-" in a field and select **Next: evidence items**
- **Tests:** `cd web && npx vitest run` → 642 passed, 0 failed. Page and server are tested with the same examples, `rules.json`. Tried in a hidden browser
- **Check this:** the page now has a copy of the server's rule for texts. The shared examples fail if one side changes alone
- **Not done / uncertain:** a case reference that is already used was refused only at the signature; see F5.37. No code review or security audit yet

### [ ] M5 · F5.34 — `perf(web): pages settle in under half the time, filters are read once for a list, and the sign-in picture waits for the form`, `feat(web): no line around what is selected, and Settings at the bottom of the menu`
- **Built:** on Priyanshu's word: no border on a selected field or button, Settings at the bottom of the left panel, and less waiting after a click. SRS IDs: NFR-USE-01
- **Read first:** `web/src/ui.tsx` (`Table`), `web/src/styles.css` (`.arriving`, `:focus-visible`), `web/src/motion.tsx`
- **Try it:** click through the menu; select a field; sign out
- **Tests:** `cd web && npx vitest run` → 635 passed, 0 failed. Measured in a hidden browser: a page stood after 0.48 to 0.96 seconds before, 0.37 to 0.42 now; no line on any control of six pages
- **Check this:** in a field only the cursor shows the place of the keyboard. An officer who sees badly may want the line back
- **Uncertain:** on a nearly empty battery Brave drew every page at 30 pictures a second, also an empty one; on mains power 60. Not tried on a computer of the laboratory

### [ ] M5 · F5.33 — `feat(web): a fingerprint of points with a wave behind the sign-in`
- **Built:** Priyanshu's choice for the picture behind the sign-in card, on both servers. The codes are the real SHA-256 of the ridges at six places. It replaces the tree of the ledger. SRS IDs: none (ui-spec §6)
- **Read first:** `web/src/backdrop.tsx`, `web/src/print.ts`, `web/src/print.worker.ts`
- **Try it:** sign out and watch the page for 20 seconds; change the theme while the wave runs
- **Tests:** `cd web && npx vitest run` → 627 passed, 0 failed. The test of the tree went with the tree; two tests of the print and of the codes stand in its place. No script error in the browser
- **Check this:** the speed on a computer of the laboratory. On the Mac, on battery, 33 ms for each picture. After about 25 slow pictures in a row the print stands still; that rule was not tried on a slow computer

### [ ] M5 · F5.32 — `feat(web): a filter in the heading of every column`
- **Built:** a funnel beside the name of each column; from and to for dates, times and numbers, "Contains" and boxes to tick for text. It replaces the drop-downs above the tables. SRS IDs: FR-DASH-01, NFR-USE-01
- **Read first:** `web/src/colfilter.tsx`, `web/src/ui.tsx` (`Table`)
- **Try it:** as the Auditor open Hash-chained ledger and select the funnel beside "Time"
- **Tests:** `cd web && npx vitest run` → 626 passed, 0 failed. `make test` on the Mac: 10 Go tests failed, the 9 that need Linux (*Debug notes*) and the test of the demo, whose ports the running demo held. The two old tests of the drop-downs were replaced by four of the new filter; the test of the headings of the timeline now reads a heading that also holds a button
- **Check this:** in lists that load in parts the filter sees only the loaded rows, and says so; the audit log keeps its four fields above the table, because those ask the server for every entry
- **Not done:** the pictures of tables in Help still show no funnels

### [ ] M5 · F5.30 and F5.31 — `feat(web): search as in SANGRAH, pages that build from the left, and no border lines (ADR-061)`
- **Built:** the box at the top answers while you type; Ctrl K finds words on the open page and inside every page; the cause of the flicker is taken out; pages build from the left and numbers count up; no border lines; no size of the page in Settings. SRS IDs: NFR-USE-01, FR-DASH-01
- **Read first:** ADR-061, `web/src/palette.tsx`, `web/src/motion.tsx` (`arrive`), `web/src/ui.tsx` (`useLoad`)
- **Try it:** on the Dashboard press ⌘ K and type "acceptance"; then type the same in the box at the top
- **Tests:** `cd web && npx vitest run` → 624 passed, 0 failed. The four tests of the cross-fade went with it; three tests of the new change of page stand in their place
- **Check this:** after an action the old rows stay locked until the new ones are read; before, grey boxes showed there

### [ ] M5 · F5.24 to F5.29 — `feat(web): the frame of every page: the bell, search with Ctrl K, Settings, filters and even cards (ADR-060)`
- **Built:** Priyanshu's list of 2026-12-29 for all six roles, and the fixes of the flicker, the turning button and "Run check now". SRS IDs: FR-DASH-01, FR-AUTH-03, NFR-USE-01
- **Read first:** `web/src/notices.tsx`, `web/src/palette.tsx`, `web/src/ui.tsx` (`Table`, `PageHead`), `web/src/signer.ts` (`until`)
- **Try it:** `make demo`, then ⌘ K, the bell, Settings, and Help of any role
- **Tests:** `cd web && npx vitest run` → 623 passed, 0 failed. Every page of the six roles was opened in a second demo; no script error, no page wider than the window
- **Check this:** a filter narrows only the rows that the page has; the time of the clock comparison is filled in, so the new tick is what makes it a reading

### [ ] M5 · F5.21 to F5.23 — new look, motion, pictures in Help (2026-12-28)
- **What:** the two themes of SANGRAH, the tree of the ledger behind the sign-in, more motion, pictures with numbers in Help, English only (ADR-058, ADR-059), and the five faults of the layout that the demo video showed.
- **How to look:** `make demo`, then the moon in the top bar. Help is the question mark beside it.
- **The pictures of Help** are taken by `tools/demo-walk.js` with `HELP_OUT=web/src/help`. Take them again when a page changes.
- **For the review:** the pictures of the MVP run in `docs/09-mvp-run/` show the old look.

### [ ] End phase · the whole case run with the real programs — `test(acceptance): run the MVP scenario against the built programs with make acceptance`
- **Built:** `make acceptance` runs one case from registration to its closing, with two tampering tests; `tools/demo-walk.js` walks a case through the pages in a browser and takes pictures; `make load-test` measures the pages with 50 officers.
- **Result, 2026-12-26, on the finished code:** every line of the acceptance run passed (commit a0a796c); both changes in the database were alerted after 2 seconds and held. All 14 steps of the browser walk passed. Load test with 50 officers and 1,000 cases (commit 132def3): the slowest page took 173 ms, the limit is 2 seconds. A 10 GB file was stored with the right fingerprint without being held in memory. Figures: `docs/08-reviews/traceability.md`.
- **Not done:** on real servers and with real tokens.
- **Found by the browser run and fixed:** the examination page did not go on after the imaging was signed; a case on hold was offered for assignment; a sign-in asked just after a change of token was lost (`server/internal/signer/api.go`); some refusals had no Hindi; cards without space between them.
- **Read first:** `server/internal/demo/acceptance_test.go`, `docs/05-delivery/mvp.md` §3
- **Check this:** in Hindi, the names of the steps and of files stay English, as in the signed record (ADR-055).

### [ ] M2 · F2.9 — `feat(auth): a password or authenticator is reset by two persons and set again with the DSC (F2.9, FR-ADM-04, FR-AUTH-01, ADR-042)`
- **Built:** two persons reset a forgotten password or a lost authenticator, with a reason; both sign. The old one stops at once and every open session ends. The officer sets the new one with the own DSC within 24 hours. A reset of one factor asks for the other as proof. The Super Admin's own reset is proposed by the Lab Manager and confirmed by the Auditor. The menu item **User changes** now works.
- **Tried** with the built programs in a browser, from an empty system.
- **Read first:** ADR-042, `server/internal/auth/reset.go`, `learn/63`
- **Tests:** those of the packages touched pass; the full set runs on the merged result.
- **Check this:** Q39. The main server and the Auditor must be updated together, because an older one refuses the new record.

### [ ] M9 · F9.5 — `feat(backup): put back from the Auditor's copy the records that a restored backup of the main server lacks (F9.5, NFR-AVL-01)`
- **Built:** after a restore from an older backup, `cms-auditor copy-out` writes the Auditor's signed copy to a file, and `cms-server put-back` adds the records that the backup lacks. It is run by hand with the server stopped. The database must be an exact beginning of the copy, every signature is checked again, and everything is added or nothing. It names lost lock codes, missing files and officers who must set up their sign-in again.
- **Tried** with the built programs: four records, their receipts and a new officer were lost with a restore and put back; the full check matched. Not tried on two real machines.
- **Read first:** ADR-043, `server/internal/workflow/putback.go`, `learn/64`
- **Tests:** those of the packages touched pass; the full set runs on the merged result.
- **Check this:** Q38.

### [ ] M6 · F6.17 and F6.18 — `feat(auditor): a maintenance window signed by the Auditor and the Lab Manager pauses only the comparison (F6.17)`, `feat(auditor): the Auditor records and signs the monthly comparison of the clock (F6.18)`
- **Built:** the Auditor and then the Lab Manager sign a window of at most 4 hours for an update or a restore. Inside it only the comparison pauses, and no case action is saved. It ends with two signatures or by itself; a full check follows at once, and only a match closes it. The Auditor also records each month the comparison of the clock with Indian Standard Time, with a reminder when it is missing.
- **Tried** with the built programs: an update inside a window; a seal number changed inside a window was found after it and held.
- **Read first:** ADR-041, `server/internal/auditor/window.go`, `clockrecord.go`, `learn/62`
- **Tests:** all pass.
- **Check this:** Q37. A value that is changed and changed back inside a window is not seen by the comparison, only the commands are kept.

### [ ] M5 · F5.5, last part — `feat(deploy): units for cms-server, cms-dblog and cms-auditor, and example firewall rules of both servers`
- **Built:** the installation guide was followed with the released programs on an empty stand-in, from the time service to the checks after installation, with real systemd services. Many commands were corrected. New: units for the three services, example firewall rules, a section on updates and one on starting again after a power cut.
- **Fault fixed:** a certificate file without its issuing authority was refused with misleading words.
- **Read first:** installation guide 0.2 (what was tried), 6.4, 13
- **Check this:** the corrected commands of 10.2 to 10.5 and 6.4 were not repeated word for word on a second empty system. Records saved after a backup cannot be brought back yet: new row F9.5, Q36.
- **Not done:** real machines, disk encryption, write-once storage, Windows, real tokens (F9.4).

### [ ] M6 · F6.21 — `feat(auditor): change the Auditor server's key by a ledger block of two persons (F6.21, FR-AUD-01, ADR-049)`
- **What:** the Auditor server gets a new key by a ledger block that the Auditor and the Lab Manager both sign. Reasons: planned, lost or stolen. Old receipts stay valid under the old key.
- **After a planned change** the officers' computers need nothing. **After a loss or theft** every signing program needs the new key, and until the change is signed records are saved without receipts.
- **Known (ADR-049):** whoever stole the old key can still sign for records and dates before the change. The Auditor's own copy finds the difference. The paper with the fingerprints must say from which date the old key is no longer trusted.
- **Not tried:** a whole change of key with the running programs.
- **To decide by the organisation:** how often a planned change is made. The guide leaves it blank.

### [ ] M5 · F5.19 — `feat(web): screens in Hindi as well as in English (F5.19)`
- **Removed on 2026-12-28** at the wish of Priyanshu (ADR-058): the screens are in English only. Nothing to review.

### [ ] M5 · F5.20 — `feat(files): an upload of a large file goes on after the connection breaks (F5.20)`
- **What:** a file larger than 8 MiB is sent in parts and goes on where it stopped, also after the page is opened again. The parts wait in a folder that is not evidence (`upload_folder`). The write-once store gets the file only when it is complete and its fingerprint matches.
- **Limits (ADR-050):** 5 unfinished uploads for an officer, 100 GiB for all together, removed 24 hours after the last part.
- **Seen to work:** a file of 300 MB in Chromium, with the connection cut once and the page loaded again once.
- **Audit log:** every part gives an entry (FR-LOG-01), about 130 for each GiB. It was left out at first; an existing test found it.
- **For the review:** parts of an erased case stay until they are a day old.
- **At an update of a site:** the new `cms-server.service` must be copied, or large uploads fail (installation guide).

### [ ] M5 · F5.16 and F5.17 — `feat(reminders): tell each officer on the first page what waits and can be acted on`, `feat(figures): charts on the figures of a month and a monthly report to print`
- **F5.16:** a Reminders card on the first page: cases overdue or due within 7 days, a broken seal that waits, and a DSC certificate that ends within 30 days. Signatures that wait stay in their own list, which now also shows a release of a hold and a new list of cancelled DSCs.
- **F5.17:** charts under the tables of the figures, and a monthly report to print.
- **Known (ADR-054):** the end date of a certificate is read from the newest block the officer signed. An officer who has signed nothing with the current certificate gets no reminder, and the Super Admin does not see that officer either.
- **Known:** an overdue case that is on hold is not in the card, because nothing can be done on it. "Find cases" shows it.

### [ ] M5 · F5.15 and F5.18 — `feat(search): the officers find and filter the cases they may open, in pages (F5.15)`, `feat(web): pages of their own for the priority queue, the items to collect and the analysts' open items (F5.18)`
- **What:** the page **Find cases** for the four officer roles, and pages of their own for the priority queue, the items to collect and the analysts' open items.
- **Check this:** an officer finds only cases that he or she may open, and no number tells of others.
- **Known:** with 20,000 cases a search by the Lab Manager takes about 1 second. The dashboards still show the whole list, not pages.
- **Changed tests (D-81):** the analyst's menu now has "Find cases", and the IO's menu "Items to collect".

### [ ] M4 · F4.22 and M10 · F10.8 — `feat(custody): printed receipt with a QR code for items handed in and returned (F4.22)`, `feat(signer): one set-up program for the officers' Windows computers (F10.8, ADR-053)`
- **F4.22:** a receipt to print for items handed in and returned, with a QR code that holds the case number, block number and block code. The paper is not signed; the ledger is the record.
- **F10.8:** `cms-setup.exe` sets up, checks and removes the signing program on an officer's computer. `make release-windows` builds it.
- **Never run on Windows.** Both programs were only built here, and Windows' own tools were stand-ins in the tests. Try them on one computer with a real token, Chrome and Edge before the pilot.
- **Known:** the programs carry no Windows code signature. The list of fingerprints finds a damaged copy, not somebody who replaces the program and the list together.

### [ ] M9 · F9.6 — `feat(auditor): a hold for records lost at the end of the ledger ends by itself once they are back`, `feat(court): tell a hold that ended by itself apart from a release by two officers`, `feat(web): show work goes on, signatures missing after a hold ends by itself`
- **What:** after a crash and a restore, a hold for records lost at the end of the ledger ends by itself once every record and receipt is back and a full check passes. The Auditor server signs this end. The incident stays open until the Auditor and the Lab Manager have both signed. Any other difference keeps the hold as before.
- **Know this (D-74):** someone with full control of the main server who deletes the newest records and puts the same ones back gets the hold ended too. The alert and the open incident stay. Records that never reached the Auditor stay lost.
- **Not tried:** the changed restore steps in the installation guide, section 13, on real servers.

### [ ] M4 · F4.17 to F4.19 — `feat(workflow): uploaded files are kept with the release of the case, under the Lab Manager's release signature (F4.17, D-76)`, `feat(workflow): the legal details of a case are corrected with the Lab Manager's second signature (F4.18, D-76)`, `feat(workflow): a correction of a device's identity or of the examination asked sends the case back to the Team Lead (F4.19, D-77)`
- **F4.17:** uploaded files are recorded as kept by the signature of the release. **F4.18:** nine legal details can be corrected by the IO with the Lab Manager's second signature. **F4.19:** a corrected device identity or examination in the final review sends the case back to the Team Lead.
- **Changed test (D-76):** police station and court were removed from the list of fields that can never be corrected.
- **For the review:** a release that does not mark an uploaded file as kept is refused by the main server only before signing; the Auditor would accept it. An FIR number that was never recorded cannot be added by a correction.

### [ ] M4 · F4.20 and F4.21, M10 · F10.6 — `feat(workflow): whoever was the analyst of an item does not review its case (F4.20)`, `feat(workflow): a broken seal at receipt waits for the Lab Manager (F4.21)`, `feat(workflow): another analyst can amend a reopened case and see its lock code again (F10.6)`
- **F4.20:** whoever was the analyst of an item cannot review its case, on both servers. If the only Team Lead or Lab Manager is barred, a stand-in is appointed.
- **F4.21:** a broken seal is recorded with a note and a photograph and waits for the Lab Manager, who lets the work go on or sends the item back.
- **F10.6:** in a reopened case another analyst can take an item over, works from the stored image, and can be shown the lock code again.
- **Changed tests (D-77):** the receipt with a broken seal now waits and is no longer "received"; in `reopen_test.go` two expectations that said the opposite of Q26 were removed and are replaced in `reopenanalyst_test.go`.
- **Open:** the Lab Manager's dashboard does not tell of a waiting broken seal; this comes with the reminders (F5.16). In a reopened case a device that was not re-sealed yet becomes the new analyst's to re-seal: for the review to look at.
- **Seen once:** the Auditor's test `TestVerifyPage_OneCheckAtATime…F6_19` failed once under load and passed after it.

### [ ] M10 · F10.9 — `feat(demo): start the whole system on one computer with made-up officers and cases (F10.9)`
- **What:** `make demo` starts the whole system on one computer with made-up officers and four cases, one of them changed in the database so that the alert and the hold can be seen. `make demo-stop` ends it. Guide: `docs/07-product/try-the-demo.md`.
- **Check this:** the demo is a separate program (`server/internal/demo`) that `make release` does not build. The installed programs did not change. Every page has a yellow band.
- **Known:** its page shows the made-up passwords to anyone on the same computer. Not tried on macOS. Its test needs fixed ports, so it fails while a demo is running.

### [ ] M8 · F8.8 — `feat(courtpkg): the certificate is in the words of the Schedule of the Act and of section 65B (F8.8)`, `fix(revocation): take a list without a CRL number and judge it by its time of issue (FR-SIG-03)`
- **What:** the certificate has the words of the Schedule (section 63) and of section 65B, copied from the Gazette (sources in ADR-047). It is still marked as a draft to be looked at by a law officer. Section 65B is the text of 2000; later changes were not checked.
- **Also:** the rules for Indian authorities make the number of a list optional. A list without one was refused; it is taken now and judged by its time of issue.
- **Changed tests:** only the expected words of the certificate (D-79).
- **Known:** a list whose authority writes its own name in another text form than in its certificate is refused. A court package made before this change no longer passes `cms-verify`; none has left the system.

### [ ] M9 · F9.7 and M8 · F8.9 — `feat(backup): the nightly job removes old backups and keeps 90 days and one of each month for a year (F9.7)`, `feat(revocation): a list for user certificates or authority certificates only is taken and used for its own kind (F8.9)`
- **F9.7:** after a good backup the job removes old ones. Kept are 90 days, one of each month for a year, and always the 90 newest files. A failed removal is told in the job's log, not on the Backups page.
- **F8.9:** a list for officers' certificates only, or for authorities only, is taken and used only for its own kind. If only the wrong kind is held, the check refuses.
- **Changed test:** in `revocation_scope_test.go` the kinds that are taken now were removed from the refused ones, and one sample list became another kind that is still refused (D-79).
- **Not seen:** the rules for Indian authorities and RFC 5280 could not be opened from here. No list of a real authority was tried.

### [ ] M10 · F10.7 — `feat(acting): an absence may start the same day, and the rights begin when the second person confirms`, `feat(acting): the Lab Manager corrects an acceptance that an acting officer signed, after the dates`
- **What:** a stand-in can begin the same day; the rights start when the second person confirms, never earlier. After the dates the Lab Manager can correct an acceptance that the stand-in signed, with a reason and the old value visible.
- **Changed test:** in `TestActing_ABrokenAppointmentIsRefusedAtPrepare` the refused start is now yesterday, because today is allowed (Q28).
- **Known:** the signing window shows 00:00 of today as the start of a same-day appointment; the page and the guide say when the rights start. A second Auditor was not tried in a running system.

### [ ] M2 · F2.10 — `feat(auth): an officer sets a new password or authenticator alone with the two other factors (F2.10, FR-AUTH-01, D-75)`
- **What:** "Forgot password or lost phone?" on the sign-in page. One lost factor is replaced with the two others; on the main server it is a signed ledger block. With both lost, two persons are needed as before.
- **Check this:** while the whole ledger is on hold it is refused on the main server. After a restore from an older backup, an officer who had changed a factor since then needs the reset by two persons.

### [ ] M5 · F5.10 to F5.14 — QR code, Help, Roles, System health and Backups (five commits)
- **What:** the QR code at account set-up on both servers, a Help page for each role, and three read-only pages for the Super Admin without any case data.
- **Check this:** a new library, `qrcode-generator` (MIT, no dependencies of its own), as you allowed under Q24 (ADR-044). None of these pages had an approved mockup. The Auditor server's own backup is not shown on Backups; the page says so.
- **Seen:** in Chromium at desktop and phone width with sample answers; the QR code was read back by an independent decoder. Not tried against a running server or under systemd. Review and audit follow with the other new screens.

### [ ] M6 · F6.19 and F6.20 — `feat(auditor): the Auditor checks one case on demand and sees each result (F6.19)`, `feat(auditor): the Auditor gets a printable report of a chosen period (F6.20)`
- **What:** two pages on the Auditor server: "Verify a case" and "Audit reports" (at most one year, printable, not signed).
- **Check this:** neither page had an approved mockup. The result of a case check is lost when the server restarts; its alerts and holds stay. During it the hourly check waits (ADR-046).
- **Seen:** both pages in Chromium at desktop and phone width with test data. Not tried: paper, a real pair of servers. Review and audit follow with the other new screens.

### [ ] M11 · F11.1 and F11.2 — `feat(cases): files of a case are erased only on an order with two signatures, and only when every case that names them is erased (FR-RET-02)`
- **Built:** the Lab Manager signs until which day the files of a case are kept; the day can only be moved later. After that day, or on a court order, the Lab Manager and then a Team Lead sign the erasure of a closed case. A command on the main server then removes the files from both stores. The ledger, the receipts and the fingerprints stay.
- **What it does not remove:** a file that another case still names, and the court order itself.
- **Read first:** ADR-037, `server/internal/workflow/erasure.go`, `erase.go`, `server/internal/auditor/filecheck.go`, `learn/59`
- **Tried** with the built programs: refused before the day, with one signature and with a shorter period; then 6 files removed and 5 kept that a second case names. A file removed by hand raised one alert. The real run came before the last three fixes.
- **Tests:** all pass. Two expectations of the new tests were corrected: the code of a refusal is `not_allowed`, and the timeline shows plain words (`test(cases): a refusal of the role is not_allowed…`).
- **Check this:** Q34, Q35, D-67. The two new cards have no mockup.

### [ ] M9 · F9.1 — `feat(gateway): the gateway's recordings are copied to the Auditor, add-only, and a direct way in is checked`
- **Built:** administrators reach the servers and the database only through one gateway. It records every session on the screen, and each recording goes to the Auditor within about a second. The Auditor keeps it and alerts when one is changed, missing or unfinished, or when the gateway is silent. A check command fails if a direct way in is open. SRS: FR-GW-01.
- **No new dependency:** OpenSSH, `sudo`, `nftables` and the PostgreSQL client of the distribution.
- **Tried** with real `sshd`, `sudo` and firewall rules between five separate networks on one computer: direct ways in are refused, a session is recorded and can be replayed from the copy of the Auditor, changes and silence raise alerts.
- **Read first:** installation guide section 15, ADR-038, `deploy/gateway/`, `server/internal/auditor/gateway.go`
- **Check this:** Q32. Who controls the gateway as root, or sits at the console of a server, is not recorded.
- **Not done / uncertain:** separate computers, a real firewall, the systemd units.

### [ ] M2 · F2.5 and F2.6, last part — `feat(signer): ask the Auditor for the receipt of each signed record, check it and warn after 5 minutes (FR-SIG-04)`, `fix(signer): a left page leaves nothing to unlock, and token removal ends the web sign-in (FR-AUTH-05)`
- **Built:** the signing program asks the Auditor itself for the receipt of everything the officer signed, checks it against the exact bytes signed, and warns after 5 minutes without one. Taking the token out signs the officer out of the web page. A PIN window whose page was closed no longer takes the PIN. A token put in while the program runs is seen. SRS: FR-SIG-04, FR-SIG-05, FR-AUTH-05.
- **Tried by hand** with the built programs, software tokens and a browser: receipt shown; Auditor stopped, warning after 5 minutes, gone when the Auditor is back; token folder taken away and put back; PIN asked again after 31 minutes idle.
- **Read first:** user guide (signing), `walkthrough/` F2.5 and F2.6, `server/internal/signer/receipts.go`
- **Check this:** every officer who signs, not only the IO, now needs the Auditor's address in the settings of the signing program and a way to it in the network. An officer can put a warning aside with "I have read this".
- **Not done / uncertain:** a real USB token; a warning during the first installation; work in the web page does not count as use for the idle lock (D-31).

### [ ] M10 · F10.1 — `feat(auth): an acting officer for fixed dates, appointed by two persons and judged in every block (FR-AUTH-06)`
- **Built:** an officer acts for the Lab Manager or a Team Lead on fixed dates. Two persons appoint, and two end it early. It ends by itself. Every action shows "acting for". SRS: FR-AUTH-06.
- **Tried by hand** with the built programs, software tokens and a browser: appoint, confirm, act on a case, see "acting for" in the custody history and the signing window, end early, refused afterwards.
- **Read first:** user guide (acting officers), ADR-035, `server/internal/users/acting.go`, `server/internal/workflow/acting.go`
- **Check this:** D-65, Q28; the page has no mockup.
- **Not done / uncertain:** see the notes in the phase file.

### [ ] M10 · F10.2 and F10.3 — `feat(reopen): the Lab Manager reopens a released case for an amended report that states what changed, and every released version stays`, `feat(figures): the Lab Manager sees turnaround, time at each step and rejections by unit for a month, counted from the blocks`
- **Built:** the Lab Manager reopens a released case with a reason. The report, the review and the release are done again, and each new report must say what changed. The old report stays, and the court package holds every released version. The Lab Manager also sees monthly figures counted from the records. SRS: FR-WF-16, FR-DASH-04.
- **Tried by hand** with the built programs, software tokens and a browser, from release to the second release. `cms-verify` passed the packages before, during and after, and failed one without the first report.
- **One old test was narrowed:** it said that nothing can be done on a closed case. Now it says so for everybody except the Lab Manager who reopens it.
- **Read first:** user guide (amended report, figures), ADR-036, `server/internal/workflow/reopen.go`
- **Check this:** D-64, Q26; both screens have no mockup.
- **Not done / uncertain:** if the analyst of a reopened case can no longer sign, the case is stuck (Q26).

### [ ] M5 · F5.6 (rest) — `feat(web): screens for installation and for each officer's first password and authenticator`
- **Built:** one page leads the first Super Admin, Lab Manager and Auditor through the six signatures of the installation. Another page sets each officer's password and authenticator, on both servers. SRS: FR-ADM-04, FR-AUTH-01, FR-AUD-09.
- **Tried by hand** on an empty system with the built programs, software tokens and a browser. Wrong token, wrong code, an expired set-up and a page loaded again in the middle all behaved as they should. No password, PIN or key was found in the logs or in the browser's storage.
- **The installation guide was followed step by step** (sections 5 to 11.3) and corrected where it did not work: file rights of certificates and lists, and an account that was made too late.
- **Read first:** installation guide section 11, user guide section 1.0, `web/src/installation.tsx`, `web/src/firstPassword.tsx`
- **Check this:** Q12 (a forgotten password has no remedy yet), Q18, Q24; the two pages have no mockup.
- **Not done / uncertain:** a real token, Windows, two computers and the systemd units were not tried. A signing window that still waits when its page is closed stays open.

### [ ] M6 · F6.14, F6.11, F6.12 — `feat(web): the Auditor's pages as a second build of the web`, `feat(auditor): hold the cases of a bad evidence file and put what changed in the signed release`, `feat(api): the Lab Manager sees holds and alerts and signs the release`
- **Built:** the Auditor signs in on the Auditor server itself and sees checks, ledger, alerts, incidents and the audit log, also when the main server is off. The Lab Manager sees holds and alerts on the main server and signs the release second. A changed or missing evidence file now holds its case. SRS: FR-AUD-09, FR-DASH-03, FR-ALR-01, FR-ALR-03, FR-ALR-04.
- **Tried by hand** with the built programs, a browser and software tokens: MVP scenario steps 8 to 10, once with a changed row and once with a changed file.
- **Tests:** all Go packages and 227 web tests passed. I corrected three tests that could not pass with any code: a release by "nobody" was signed by nobody; the list of checks left out the full check that a new difference starts; the rows of the role table each started an empty Auditor for one shared main server.
- **Read first:** user guide (alerts and holds), ADR-026, `server/internal/auditor/screens.go`, `server/internal/auditor/accounts.go`
- **Check this:** D-56, Q18.
- **Not done / uncertain:** no screen for the first password on either server (F5.6). After a restore of the Auditor from an older backup the main server does not send the missing blocks again; being fixed. Not tried: two computers, a real token, Windows.

### [ ] M6 F6.15 and the rest of M5 F5.3 — `feat(signer): the IO's report only through the signing program, checked with the Auditor server (F6.15)`, `feat(screens): report files on the review pages, naming an analyst for re-sealing and removing an item (F5.3)`
- **Built:** the IO gets a report only through the signing program, which asks the Auditor server itself what was released. A report that differs is not saved and the Auditor gets an alert. The Team Lead and the Lab Manager can open reports and tool logs at their own step. Naming an analyst for re-sealing, and removing an item before a case is sent again. SRS: FR-AUD-12, FR-WF-07, FR-WF-10, FR-WF-18.
- **Tried by hand** with the built programs, a browser and software tokens: two reports saved and their fingerprints matched. A report changed on the way, a changed stored file, a held case and a stopped Auditor were each refused with nothing saved.
- **Found while trying it and fixed:** reports opened as `.bin` files; a removed item's lock code could go to a new item with the same mark in a draft; a message squeezed the text of the report card.
- **Tests:** all Go packages and 203 web tests passed after merging. One old web test changed: it expected the words "Downloading is not available yet".
- **Read first:** ADR-030, `server/internal/signer/report.go`, `server/internal/auditor/officers.go`
- **Check this:** D-60, Q20.
- **Not done / uncertain:** no real DSC token and no Windows computer were used.

### [ ] M8 · F8.3, F8.4, F8.5, F8.6 — `feat(api): download of the court package and the printable certificate, with the court package page`, `feat(courtpkg): certificate of the court package, filled in from the signed records and compared by cms-verify`, `feat(tools): check_gaps refuses a court text that claims more than a hash-chained, add-only ledger, run by make test`, `feat(revocation): a new list of cancelled certificates is imported by two officers, and an old list is warned of`
- **Built:** the Lab Manager and the IO of a released case download the court package and print the certificate from a page. The certificate is filled in from the signed records, for Section 63 or Section 65B. The wording check runs with every `make test`. Two officers bring in a new list of cancelled DSCs, and a list older than 7 days is warned of. SRS: FR-CRT-01, FR-CRT-02, FR-CRT-04, FR-SIG-03.
- **Tried by hand** with the built programs, software tokens and a browser: a fictional case from registration to release, its package checked by `cms-verify` without a network, and failed after one box of the certificate was ticked. An officer cancelled in a new list could no longer sign in.
- **Fault found and repaired at the merge:** a partial ("delta") list would have been taken as the newest full list, and every DSC cancelled before would have been good again. It is now refused everywhere, with a test that failed before.
- **Read first:** user guide (court package, lists of cancelled DSCs), ADR-033, `server/internal/courtpkg/certificate.go`, `server/internal/auth/import.go`
- **Check this:** D-61, Q19, Q21, Q22.
- **Not done / uncertain:** the legal wording of the certificate is blank. Not tried: a 65B case in the browser, printing on paper, Windows, a list past its next update.

### [ ] M8 · F8.1, F8.2, F8.7 and the server part of F8.3 — `feat(courtpkg): case Merkle tree and audit paths that reuse subtree hashes`, `feat(auditor): signed statement of a case with its checkpoint and audit paths`, `feat(courtpkg): export of the court package for a released case`, `feat(verify): offline verifier cms-verify for court packages`
- **Built:** one ZIP file for a released case with everything a court needs to check it, and one small program that checks it without a network. SRS: FR-MRK-03, FR-CRT-01 (part), FR-CRT-05, FR-ALR-05, FR-VER-01.
- **Tried by hand** on fictional data in an empty folder without a network: a good package passed; one record removed, one byte of a report changed and a wrong fingerprint of the Auditor each failed with the file named. A case of 400 records: 0.3 seconds to make, 0.3 seconds to check.
- **Read first:** user guide section 8 (for courts), ADR-028, `server/cmd/cms-verify/check.go`
- **Tests:** all Go packages passed. One test was added after the build: a comment by an officer who signed nothing had made a good package fail.
- **Check this:** D-57, Q19.
- **Not done / uncertain:** no button for the export yet; certificate (F8.4), wording check (F8.5) and revocation lists on removable media (F8.6) are open. The Windows program was never run.

### [ ] M9 and M7 · F9.2, F7.5 — `feat(auditor): encrypted backup of the Auditor server by an account that only reads, and its restore drill`, `feat(backup): restore drill of the main server's backup, compared with the running Auditor`, `feat(ops): nightly backup and file copy as systemd timers carried in the release`
- **Built:** both servers make an encrypted backup every night. One command tries a backup on a spare, empty database: it opens and restores it, checks every record and receipt, compares the cases with the Auditor and writes a short report. SRS: NFR-AVL-01, FR-ADM-05.
- **Tried by hand:** backups of 232 and 334 MB in 4 and 7 seconds; both drills passed in 5 seconds or less; a changed file, a cut file, a wrong key and a database that is not empty were refused; the Auditor restored for real and everything on hold after it.
- **Read first:** installation guide 13.1 (the drill with its form), `server/internal/backup/drill.go`, ADR-032
- **Tests:** all Go packages passed.
- **Check this:** D-58, Q16.
- **Not done / uncertain:** nobody is told in the application when a nightly run fails. The timers were not yet run by a real system.

### [ ] M5 · F5.3, the screens of the other steps — `feat(web): the Lab Manager accepts or rejects a case from its row, and the server gives each officer the checked record of a case` and the ten commits after it
- **Built:** a page for every step that had none: accept or reject, imaging, fingerprint mismatch, uploaded files, report, both reviews, "Not examined", re-sealing, keeping, sending again, corrections, change of analyst and of IO, user changes. Field names in plain words, also in the signing program.
- **Tried by hand:** a whole case and its side paths by clicking, with both servers running (61 records). The run stopped once at a mistake in its own script and was continued on the same installation.
- **Read first:** `docs/04-ui/ui-spec.md` 4.4, `web/src/accept.tsx`, `web/src/review.tsx`, `server/internal/api/record.go`
- **Tests:** 178 web tests and all Go packages passed on the merged code.
- **Check this:** none of these screens has an approved picture. Please look at them (ui-spec 4.4). Q17.
- **Not done / uncertain:** reviewers cannot open the report files yet, only see their fingerprints; no page to name an analyst for re-sealing; an item cannot be removed when a case is sent again. F5.3 is not ticked until then.

### [ ] M7 · F7.4, F7.7 — `feat(db): the admin account sees health figures only, and backups are encrypted`, `feat(storage): evidence files are copied every night to a second store`
- **Built:** the Super Admin's database account sees four figures and nothing else. The backup is encrypted for a key that is not on the server. Each evidence file is copied every night to a second store and read back; a lost file can be put back from there. The Auditor checks both stores. SRS: FR-ADM-03, NFR-AVL-02.
- **Tried by hand:** backup during work, restore on a second new server, the Auditor's full check of the restored database without a difference; a changed and a removed file were named and the removed one put back.
- **Read first:** `server/internal/backup/backup.go`, `server/internal/storage/copy.go`, ADR-024
- **Tests:** all Go packages passed. One new test read the number of sessions before it had opened its second one; it now opens it first.
- **Check this:** D-55, Q16.
- **Not done / uncertain:** the nightly timers, the off-site copy and the restore drill are F9.2.

### [ ] M6 · F6.16, and the servers' part of F6.11 and F6.12 — `feat(auditor): a mismatch holds the case and the hold is kept on the Auditor`, `feat(auditor): an incident record, and a release by the Auditor and the Lab Manager`, `feat(auditor): the whole ledger is held after the Auditor's own check fails or it is restored`
- **Built:** a changed record puts its case on hold; a changed user, the newest record or a fault of the Auditor's own copy puts everything on hold. The hold is kept on the Auditor. It ends only when the difference is gone, the incident record is written and the Auditor and the Lab Manager have signed. SRS: FR-ALR-01 (part), FR-ALR-03, FR-ALR-04, FR-AUD-13, FR-WF-10.
- **Tried by hand** with both real programs: two cases on hold 30 seconds after a change; comment, release and reveal refused; restored from the Auditor's copy; free again 2 to 6 seconds after the second signature. Newest record changed: everything on hold after 3 seconds. Three ways to lift the hold from the main server failed.
- **Read first:** `server/internal/auditor/holds.go`, `incident.go`, `server/internal/workflow/holdlist.go`, ADR-023
- **Tests:** all Go packages passed. One helper in the new tests left out the sign-in of the officer and was corrected.
- **Check this:** D-54, Q15.
- **Not done / uncertain:** no pages yet for the alert, the incident record and the signatures (F6.14), so F6.11 and F6.12 are not ticked. A changed evidence file does not yet place a hold. `hold.placed` is signed with the key of the Auditor server, not by an officer.

### [ ] M7 and M6 · F7.1, F7.2, F7.3, F6.13, F6.10 — `feat(auditlog): every action and attempt is logged and kept on the Auditor`, `feat(auditor): a clock that is off by more than 60 seconds raises an alert`, `feat(auditor): every evidence file is read again within 30 days`
- **Built:** every action and every refused attempt gets one numbered entry on the Auditor server. A missing number raises an alert. The Super Admin's attempts on case records are refused and logged. Nobody can read the log on the main server. The clocks are compared every minute. The Auditor reads the evidence files again every night. SRS: FR-LOG-01, FR-ADM-01, FR-ADM-02, FR-AUD-08, FR-AUD-07.
- **Tried by hand** with both real programs: entries reached the Auditor after about 1 second; an entry removed by hand, a changed file and a clock 90 seconds ahead each raised an alert; with the Auditor off, the main server raised an alert after 310 seconds.
- **Read first:** `server/internal/api/audit.go`, `server/internal/auditor/auditlog.go`, `filecheck.go`, ADR-022
- **Tests:** all Go packages passed. One fault found at the merge and fixed: the audit log would have waited for each full check.
- **Check this:** D-53, Q14. The test installation of the Auditor got the new setting `storage`.
- **Not done / uncertain:** a change of a file is found at its turn, within 30 days. The page that shows the log comes with F6.14. Pages that refresh by themselves are logged only when refused.

### [ ] M6 · F6.7 and the rule of D-50 — `feat(auditor): a change of data without a ledger record raises an alert`, `feat(auditor): a full check runs on demand and at once after an alert`
- **Built:** every new alert starts a full check at once, and the main server can ask for one. A change of case or user data without a ledger record in the same step raises an alert, also when the tool has another name and the change is put back. SRS: FR-AUD-04, FR-ALR-02.
- **Tried by hand** with both real programs, before the last merge: ordinary work gave no alert; a change that was put back gave one within 1 second; one kept open gave one after 51 seconds.
- **Read first:** `server/internal/auditor/writes.go`, `commandlog.go`
- **Tests:** all Go packages passed.
- **Check this:** D-50.
- **Not done / uncertain:** no button yet (F6.14). One way around the rule was found, by a special sign-in setting, and closed (`fix(auditor): a search path given at sign-in cannot hide a change`). The alert for a stopped log came after 59.7 seconds; the limit is 60.

### [ ] M4 and M6 · Audit findings N1, N2, N3, S13, T7 — four `fix(…)` commits, 2026-12-23
- **N1:** when a new list of cancelled DSCs arrives, the Auditor checks every old signature again. **N2:** a late record raises an alert. **N3:** a text with an invisible character is refused.
- **S13, T7:** before each action is saved, the rows of the case and of the officers involved are compared with the ledger. If one was changed by hand, the action is refused and the Auditor is told.
- **Time:** one action takes about 0.03 to 0.06 seconds with 100 records in the case, and up to 0.18 with 400 records and many corrections. Before: up to 0.03 and 0.07. Actions are saved one after the other, so this matters for the load test (F9.3).
- **Read first:** `server/internal/workflow/rows.go`, `server/internal/auditor/fullcheck.go`, `late.go`
- **Tests:** all Go packages passed.
- **Check this:** D-48, D-51.
- **Not done / uncertain:** a change of a user does not yet compare the row that it replaces. Names of officers are not checked for invisible characters. Both go to the M6 review.

### [ ] M6 · F6.8 and F6.9 — `feat(auditor): a case is checked on opening and its files before a release`, `feat(feed): no release until the Auditor has every record; an alert after 5 minutes`
- **Built:** when a case is opened, the server also asks the Auditor how many records it holds, with a signed answer. So a record removed from the end is found too. A report is released or downloaded only after every file is read again and the Auditor has confirmed every record. Closes S12 and T9. SRS: FR-AUD-05, FR-AUD-06.
- **Tried by hand** with a real Auditor program: changed file, missing file, 2 GB file, Auditor switched off, one record not confirmed: all refused. Then a good release: saved.
- **Read first:** `server/internal/workflow/guard.go`, `open.go`, `server/internal/feed/ask.go`
- **Tests:** `cd server && go test ./...` → all packages passed.
- **Check this:** D-52.
- **Not done / uncertain:** the export of a court package does not exist yet and will need the same checks. The officer learns of a refusal only after signing.

### [ ] M5 · F5.9 — `feat(api): each named officer signs in his or her own session and the last signature saves the block`, `feat(users): …`, `feat(web): actions that wait for your signature`
- **Built:** an action that needs two or three officers waits until each has signed the same content at his or her own computer. The next officer sees it under "Waiting for your signature". The last signature saves it; before that nothing is in the ledger. The same page confirms new and closed accounts. SRS: FR-WF-09, FR-WF-04, FR-WF-18, FR-LED-05, FR-ADM-04.
- **Tried by hand** in two browser sessions with software tokens: eight situations, all as expected.
- **Read first:** `server/internal/api/cosign.go`, `userchange.go`, `web/src/waiting.tsx`
- **Tests:** `cd server && go test ./...` → all packages passed; `cd web && npm test` → all passed.
- **Check this:** D-46, D-49, Q13, ADR-021 (Proposed). One new test was corrected before the merge: it signed an officer in after the account was closed.
- **Not done / uncertain:** no screen starts these actions yet (F5.3). Not tried on two separate computers.

### [ ] M6 · F6.6 — `feat(auditor): a command run by hand on the main database raises an alert`, `feat(auditor): the Auditor loads its own revocation lists`
- **Built:** a small separate program on the main server sends the database's command log to the Auditor. The Auditor alerts on every sign-in or command that is not normal work, and when the log stops. No password and no value of a command is kept. SRS: FR-ALR-02. The Auditor also loads its own lists of cancelled DSCs from a folder.
- **Tried by hand** with the real programs: change, change and change back, change of role, disabling a trigger: alerts after 0.5 to 2 seconds. Log stopped or removed, sender stopped: alerts after 2 to 62 seconds.
- **Read first:** `server/internal/auditor/judge.go`, `commandlog.go`, `server/internal/dblog/dblog.go`
- **Tests:** `cd server && go test ./...` → all packages passed.
- **Check this:** D-50.
- **Not done / uncertain:** not installed from the guide as a service yet; a stopped log took up to 62 seconds against a limit of 60 before the last change, to be measured again; no screen for alerts (F6.14).

### [ ] M5 · F5.7 (finishes F5.1, F5.2, F5.4, F5.8) — `feat(api): …` (three commits), `feat(web): the screens show real data`
- **Built:** the addresses behind the screens: prepare, sign and save; upload; drafts; dashboards; the history of a case. Every address is tested with every role and with another officer's case. A case is checked against the ledger before it is shown. SRS: FR-AUD-05 (in part), FR-DASH-01, FR-DASH-02.
- **Run for real:** a case went from registration to the analyst in a browser, with the real server and signing program. This found one fault that the tests had missed: the first real signature was refused, because the signing program sends the officer's certificate alone. Fixed, with a test.
- **Read first:** `server/internal/api/actions.go`, `server/internal/workflow/open.go`
- **Tests:** `cd server && go test ./...` → all packages passed; `cd web && npm test` → 117 passed.
- **Check this:** D-47; the page "Review and sign", which has no approved mockup.
- **Not done / uncertain:** no real DSC token and no Edge browser yet. The Lab Manager has no screen to accept a case, so this step was sent without one. The timeline says "Some checks have not run yet" until F6.8.

### [ ] M6 · F6.3 to F6.5 — `feat(auditor): the main database is compared every 30 seconds`, `feat(auditor): an hourly full check with a signed checkpoint`, `feat(auditor): the changed block and record are named`
- **Built:** the Auditor reads the main database itself, every 30 seconds, and compares it with what its own copy says. Every hour it checks everything again from the start and signs the result. An alert names the exact record, field, right value and value found. No comparison for 60 seconds is an alert too. SRS: FR-AUD-02, FR-AUD-03, FR-AUD-10, NFR-PERF-02.
- **Attacked by hand** as an administrator with full control of the main database, in about 20 ways. All were found but one: a value changed and changed back between two comparisons. The live alert (F6.6) is for that.
- **Speed:** 100,000 records in 1 minute 14 seconds (limit: 5 minutes).
- **Read first:** `server/internal/auditor/compare.go`, `fullcheck.go`, `watch.go`
- **Tests:** `cd server && go test ./...` → all packages passed.
- **Check this:** D-39. Expected values are kept in the Auditor's own database; if the Auditor's own copy is damaged, it says so and signs nothing.
- **Not done / uncertain:** no hold (F6.11) and no screen (F6.14) yet; the two programs were not run together on two machines.

### [ ] M5 · F5.6 — `feat(users): the first users and each officer's password and authenticator are set up` (server side)
- **Built:** the first three users of an empty system are made in six signed steps, and this can never be opened again. Each officer sets the password and authenticator alone, after proving who he or she is with the DSC.
- **Tried for real once:** three software tokens, six steps, three passwords and three sign-ins. All worked. The trial found one fault that the tests had missed (every step was refused with a real clock); it is fixed and has a test now.
- **Read first:** `server/internal/api/setup.go`
- **Check this:** Q12, D-44, D-46.
- **Not done / uncertain:** the screens. **Try changing tokens while the signing program runs, with real tokens, before the pilot:** with software tokens the program had to be started again each time.

### [ ] M5 · F5.5 — `feat(server): cms-server runs as a service with a checked configuration` (partly done)
- **Built:** the main server program: set-up, upgrade, check and run commands; one checked configuration file; secure connections; the web pages with security limits; loading of new lists of cancelled DSCs without a restart; sending of blocks to the Auditor; a clean stop. `make release` builds everything without any outside service.
- **Tried for real once:** sign-in page in Chromium, software DSC token, PIN in the signing program's window, sign-in, sign-out. All worked.
- **Read first:** `server/cmd/cms-server/serve.go`, `server/internal/config/config.go`
- **Tests:** `cd server && go test ./...` → all packages passed. `cd web && npm test` → 111 passed.
- **Check this:** Q9, D-38. **The browser blocks the signing program unless the IT staff set one browser policy on each officer's computer** (installation guide §12).
- **Not done / uncertain:** a full installation from the guide on an empty computer; Windows and Edge; a real DSC token. The dashboard is empty until F5.7.

### [ ] M1 · F1.7 — `feat(workflow): corrections as signed blocks that name the earlier block and the reason`
- **Built:** after acceptance, a typing mistake is put right by a new signed record that names the earlier one and gives the reason. The old record never changes; the case then shows the new value. Changing what identifies a device also needs the Lab Manager's signature. SRS: FR-LED-05.
- **Read first:** `server/internal/cases/correct.go`, `server/internal/workflow/correct.go`
- **Tests:** `cd server && go test ./...` → all packages passed.
- **Check this:** Q8 and D-37.
- **Not done / uncertain:** no screen or web address yet. When the screen is built, the signing program should show the old value next to the new one; today it shows only the new one.

### [ ] M6 · F6.2 — `feat(auditor): the Auditor checks signer, action, state and time of each block by itself`
- **Built:** the Auditor decides by itself, from its own copy, its own root certificates and its own revocation lists: is the signer allowed, is the signature good, does the action fit the state of the case, are the clocks right. A bad block is refused; a late one is stored and marked. A signed action that was already used is refused (`fix(auditor): …`). SRS: FR-AUD-11, FR-LED-06.
- **Read first:** `server/internal/auditor/checks.go` (`judge`), `auditor.go` (`Receive`)
- **Tests:** `cd server && go test ./...` → all packages passed.
- **Check this:** D-34.
- **Not done / uncertain:** after a refusal there is no hold or alert yet (F6.4, F6.11, F6.16). No command loads revocation lists yet (F5.5). The running program with its root certificates file was not tried.

### [ ] M5 · fixes to the first screens — `fix(web): …` (nine commits)
- **Built:** several cases are signed together, all or none. The lock PIN is shown once and hidden after 60 seconds. Required fields are checked before step 2 of New case. An ended sign-in goes back to the sign-in page. The custody timeline is a table with headings, drawn in parts when long.
- **Read first:** `web/src/sign.tsx`, `web/src/reveal.tsx`, `web/src/timeline.tsx`
- **Tests:** `cd web && npm test` → 111 passed. The screens were looked at in a browser with sample answers.
- **Check this:** tests changed: three said that a "not found" answer means "the server could not be reached", which was wrong; the signing tests follow the new call; one follows the shorter wording in the timeline ("#48190", "Received").
- **Not done / uncertain:** not run against a real server. At about 800 pixels the timeline scrolls sideways.

### [ ] M2 · sign-in endpoints (parts of F2.2–F2.5) — `feat(auth): sign-in endpoints with limits and a permanent sign-in record`
- **Built:** challenge, sign-in, sign-out and "who am I"; limits on wrong attempts; a permanent number for each sign-in, which a download or comment must carry (S6). SRS: FR-AUTH-01, 03, 04, 05 (sign-out), NFR-SEC-01.
- **Read first:** `server/internal/api/signin.go` (`signIn`), `limits.go`, `server/internal/auth/signin.go` (`possession`)
- **Tests:** `cd server && go test ./...` → all packages passed. The real signing program also signed in with a software token; the same signature used again was refused.
- **Check this:** D-35, Q7.
- **Not done / uncertain:** the server program does not serve these yet (F5.5). Sign-out is not recorded yet. The newest revocation list is not checked at sign-in yet.

### [ ] M4 · F4.14, F4.15, F4.16 — `feat(workflow): resubmit a rejected case, change the analyst, show a lock PIN only through a signed block`
- **Built:** a rejected case is corrected and sent again by its IO; the Team Lead changes the analyst of an item; a lock PIN is shown only after a signed block is saved. SRS: FR-WF-02, FR-WF-04, FR-ITEM-05.
- **Read first:** `server/internal/workflow/reveal.go` (`RevealSecret`), `reassign.go` (`reassignSigners`), `resubmit.go`
- **Tests:** `cd server && go test ./...` → all packages passed.
- **Check this:** D-33 and D-36.
- **Not done / uncertain:** no endpoint calls these yet (F5.7). If a document is listed again with another item number, the working table keeps the first number; the checks read the ledger and are not affected.

### [ ] M5 · F5.1, F5.2, F5.4, F5.8 and part of F5.3 — `feat(web): …` (seven commits)
- **Built:** sign-in, five dashboards, custody timeline, new case, items, receipt, return and signing screens, with motion after SANGRAH and no animation library.
- **Try it:** `cd web && npm run dev`. Without the server the screens say that it could not be reached.
- **Tests:** `cd web && npm test` → 71 passed. The screens were looked at with sample answers only, not with a real server.
- **Speed:** 200 rows, processor slowed four times, middle value of 9 runs. Coming back to the long page: 32 frames a second before, 50 now with motion and 53 without. The cost was drawing 200 rows at once, not the motion, so a long table now draws 50 rows first.
- **Check this:** the heading "Blockchain check" on the timeline comes from the mockup; "Ledger check" would be more exact. "Sign out" was added to the top bar.
- **Not done / uncertain:** see the notes in `phases/P1-mvp/M5-screens.md`.

### [ ] M6 · F6.1 — `feat(auditor): Auditor server keeps every block and answers with a signed receipt`
- **Built:** `cms-auditor` runs with its own database, account and signing key. It checks that a block follows its own copy, stores it and signs a receipt in one step. `feed` sends the blocks that have no receipt, in order. SRS: FR-AUD-01, NFR-SEC-02.
- **Read first:** `server/internal/auditor/auditor.go` (`Receive`), `server/internal/feed/feed.go` (`Send`), ADR-019
- **Tests:** `cd server && go test ./internal/auditor ./internal/feed` → ok. The program was also run once with test certificates; `openssl` confirmed the receipt's signature, and another certificate was refused.
- **Check this:** D-32.
- **Not done / uncertain:** nothing calls the sender until F5.5. A session block changed in the main database before it is sent is stored by the Auditor as changed; the main server then refuses the receipt and stops.

### [ ] M2 · F2.5 and F2.6, second part — `feat(signer): signing program shows the content, asks for the PIN once and signs per click`
- **Built:** `cms-signer`, the program on the officer's computer: its window, file picker, content check, one click per signature, idle lock. SRS: parts of FR-SIG-04, FR-SIG-05, FR-AUTH-05.
- **Read first:** `server/internal/signer/window.go` (`confirmSign`), `content.go`, `files.go`
- **Tests:** `cd server && go test ./internal/signer` → ok. The real program was also tried in Chromium with a software token: sign-in, wrong PIN, picking a file, signing, sign-out.
- **Check this:** D-31, and the window's look against `sp-pin.png` and `sp-sign.png`. It shows field names, not a case title, because the signed content does not hold one.
- **Not done / uncertain:** receipts, the 5-minute warning and the step 10 check (M6). It builds for Windows but was not run there. No real token was tried. The browser needs a policy setting.

### [ ] M4 · fixes of the review and audit — `fix(workflow): one set of checks for saving and rebuilding; close the M4 review findings`
- **Built:** saving an action and rebuilding the tables from the ledger now use the same checks (`checkBlock`): state, signers, role, data, signed time, signatures. An item can be assigned until release. An approval names each report. A seal number is used once in a case. An action not built yet is refused.
- **Read first:** `server/internal/workflow/apply.go` (`checkBlock`), `server/internal/workflow/review.go`
- **Tests:** `make test` → all Go packages and the web test passed.
- **Check this:** D-29 and Q3, the stricter rules. A signature must be saved within 11 minutes of signing.
- **Not done / uncertain:** a rejected case cannot be sent again until F4.14. S6, S12 and S13 are open (`docs/08-reviews/M4-workflow.md`). The walkthrough pages of M4 are being brought up to date in a separate change.

### [ ] M7 · F7.6 (and parts of F7.5, F9.4) — `docs(install): installation guide with named administrators for each server`
- **Built:** `docs/07-product/installation-guide.md`. SRS: FR-ADM-06, part of FR-ADM-05.
- **Tests:** the database, sign-in rule and certificate commands were run on a throwaway PostgreSQL 16 by the agent that wrote it. Not tried: two machines, disk encryption, storage, firewall.
- **Check this:** the form of names (section 1.2) and the sealed halves (section 7).
- **Not done / uncertain:** the system cannot be installed yet; every missing step names its feature. New rows F5.5–F5.7 were added for work the plan had missed. ADR-003, 005 and 007 still describe older choices (SMS, a Database Admin) that later decisions removed.

### [ ] M2 · F2.5, first part — `feat(token): sign with the officer's DSC token through its PKCS#11 driver`
- **Built:** package `token`, used only by the coming `cms-signer`: finds the token, unlocks it once with the PIN, gives the certificate chain, signs, locks. Each signature is checked against the certificate before it is returned. New dependency `github.com/miekg/pkcs11` (ADR-017). SRS: part of FR-SIG-04, FR-SIG-05, FR-AUTH-05.
- **Read first:** `server/internal/token/token.go` (`Unlock`, `Sign`, `check`)
- **Tests:** `cd server && go test -race ./internal/token` → ok, against a software token (SoftHSM 2) with a real driver. Needs the `softhsm2` and `opensc` packages.
- **Check this:** which certificate is chosen when a token holds several: the newest one valid today.
- **Not done / uncertain:** not tried on a real token. Not tested: a PIN blocked after too many tries (the software token never blocks), and that a token put back must be unlocked again. Not supported: a PIN typed on the token's own keypad, a token that asks for the PIN at every signature, a token without a public key object.

### [ ] Process · Opus 5.6 and repository tidy-up — `docs(process): use Opus 5.6 for the orchestrator and reviews; bring README and workflow up to date`
- **Built:** the model is set by its full ID in `.claude/settings.json` and the two Opus agents, and named in the documents. Past review records still say "Opus": they record what was used then. `README.md` no longer says "no code yet" and lists `phases/`, `walkthrough/` and `REVIEW.md`. `docs/06-process/workflow.md` now shows the autonomous mode instead of two STOP boxes that no longer apply. Compaction starts at about 400,000 tokens (CLAUDE.md §3).
- **Tests:** `test(workflow): run the database tests side by side` — the helper marks each test parallel; no check was changed. 98 s → 43 s; also passes with the race detector.
- **Check this:** when a newer Opus is released, the fixed ID must be changed by hand (CLAUDE.md §2 says where).

### [ ] M4 · F4.13 — `feat(workflow): Lab Manager and new IO jointly sign a change of IO; Team Lead names another analyst for re-sealing`
- **Built:** `workflow/iochange.go`. `item.reseal_assigned` (Team Lead; one active analyst per block; a reason per item; no change of state). `case.io_changed` (one block, two signatures over the same bytes: the Lab Manager, then the new IO; not on a closed case; sets `cases.io`). The analyst lookup (`receipt.go` `assignedAnalysts`) and the IO lookup (`return.go` `checkIO`) read these blocks from the ledger. `apply.go` `checkSignatures` is now the one signature check for Apply and Rebuild, for one or two signers. SRS: FR-WF-18.
- **Read first:** `server/internal/workflow/iochange.go`, `apply.go` (`checkSignerCount`, `checkSignatures`), D-28
- **Tests:** `make test` → all packages ok
- **Check this:** D-28. The exact count of two signatures is checked under the lock, after the hold and state checks, so a held case still says "on hold".
- **Not done / uncertain:** the `rules` row for `case.io_changed` still lists the IO role (pinned by `roles_test.go`), but the content check allows only the Lab Manager as first signer; reconcile in the module review. `item.reassigned` is still not read by the analyst lookup.

### [ ] M4 · F4.12 — `feat(workflow): IO signs for each returned item against its new seal; case closes when every item is back or kept`
- **Built:** `workflow/return.go`: `items.returned` (strict; `handed_over_by`; one seal number per item). Only the IO, the signer of `case.registered` read from the ledger, may sign (`ErrNotIO`). Each seal number must match the latest re-seal in the ledger (`ErrMismatch`). `deriveRelease` in `state.go` closes the case as soon as every item is returned, kept or not examined. Rebuild now runs the state check before the content check, as Apply does. SRS: FR-WF-14.
- **Read first:** `server/internal/workflow/return.go`, `state.go` (`deriveRelease`), D-27
- **Tests:** `make test` → all packages ok
- **Check this:** D-27: a case whose items are all kept now closes without a return block; one test expectation in `next_test.go` was changed for this.
- **Not done / uncertain:** a released case whose items are all "not examined" (none kept) still cannot close (D-27).

### [ ] M4 · F4.11 — `feat(workflow): re-seal each item with a new seal, impression and condition; Lab Manager may keep an item with a reason`
- **Built:** `workflow/reseal.go`: `items.resealed` (strict; assigned analyst from the ledger; new seal differs from the registered one; not for uploaded files; impression and photographs stored) and `item.kept` (reasons parser). Rows: `new_seal_no`, `condition_resealed`, `kept_reason`, status. Rebuild repeats every check. SRS: FR-WF-13.
- **Read first:** `server/internal/workflow/reseal.go`, D-26
- **Tests:** `make test` → all packages ok
- **Check this:** D-26, especially uploaded files at release.
- **Not done / uncertain:** `report.go` turns a database error from the stored-file check into "invalid data"; `reseal.go` and acceptance pass database errors through. Left for the module review.

### [ ] M4 · F4.10 — `feat(workflow): a held case refuses every workflow action until a two-signature release`
- **Built:** `workflow.ErrHeld`, `State.Held`, `Actions()`; `Next` refuses every action on a held state before any other check; one `holdStep` read by `StateOf` and `Rebuild`; Rebuild refuses an action block after an unreleased hold. SRS: FR-WF-10, FR-LED-04.
- **Read first:** `server/internal/workflow/project.go` (`holdStep`), D-25
- **Tests:** `make test` → all packages ok (table over every action, both kinds; hold vs. actions race)
- **Check this:** D-25 and its M6 limit.
- **Not done / uncertain:** hold placement and the full release check are M6.

### [ ] M4 · F4.9 — `feat(workflow): one signed release of the latest report of every item to the IO`
- **Built:** `checkReleased` in `workflow/review.go`: every item once, each reported item's latest signed report fingerprint read from the ledger, not-examined items marked; self-review as F4.8. Case row becomes released. The IO's download is a session block after release. Rebuild repeats every check. SRS: FR-WF-08, FR-LED-04.
- **Read first:** `server/internal/workflow/review.go` (`checkReleased`), D-24
- **Tests:** `make test` → all packages ok
- **Check this:** D-24 (no combined case-report file).
- **Not done / uncertain:** the download block's data is not fixed yet (SDS 5.2 says it records the fingerprints the signing program computed).

### [ ] M4 · F4.8 — `feat(workflow): technical and final review with returns; no one reviews their own work`
- **Built:** `workflow/review.go`: `ErrSelfReview`, one self-review check keyed by action (reads the case's earlier blocks), `review.approved` (`{}`), returns reuse the reasons parser (`checkReasons`, renamed from the not-examined parser). Rows: approve moves the case to final review; a return sends the named items back to verified and the case to examination. Rebuild repeats every check. MVP step 3 has its own test. SRS: FR-WF-07, FR-WF-11, FR-WF-12.
- **Read first:** `server/internal/workflow/review.go`, D-23
- **Tests:** `make test` → all packages ok
- **Check this:** D-23. Orchestrator correction: one test case expected `ErrInvalid` for a return block with no `items` key, unlike the same case for not-examined and reports (`ErrUnknownItem`, the state machine sees no item first). The executor had added a special rule for the two return actions to satisfy it; I removed that rule and aligned the test entry with the others (the block is still refused, with no block saved).
- **Not done / uncertain:** `report.released` gets only the self-review check now; its data and rows are F4.9.

### [ ] M4 · F4.7 — `feat(workflow): signed report per item naming tool and version, with the tool's log`
- **Built:** `workflow/report.go`: strict parser; only the analyst assigned in the ledger may sign; report and log must be stored files; item becomes reported. Re-checked in Rebuild. SRS: FR-WF-06, FR-LED-04.
- **Read first:** `server/internal/workflow/report.go`, D-22
- **Tests:** `make test` → all packages ok
- **Check this:** D-22 (one tool per item; no reports table).
- **Not done / uncertain:** nothing checks that the report and the log are different files or their media type.

### [ ] M4 · F4.6 — `feat(workflow): Lab Manager signs items "Not examined" after a mismatch, with a reason each`
- **Built:** `workflow/notexamined.go` (strict parser); wired into the one content check, write hook and Rebuild (`hasContentCheck` now lists every action with a content check in one place). SRS: FR-WF-17, FR-WF-12, FR-LED-04.
- **Read first:** `server/internal/workflow/notexamined.go`, D-21
- **Tests:** `make test` → all packages ok
- **Check this:** D-21.
- **Not done / uncertain:** the "done when" test marks the other item reported through the ledger state only; F4.7 (reports) must update `m1Reported` in `notexamined_test.go` when reports write rows.

### [ ] M4 · F4.5 — `feat(workflow): receipt with seal and fingerprint check, imaging fingerprints, signed mismatch record`
- **Built:** `workflow/receipt.go`: strict parsers for `items.received`, `item.imaged`, `item.mismatch`; `checkStep` (shape → assigned analyst from the ledger → registered values from the registration block → comparison) shared by Apply and Rebuild; `ErrMismatch`, `ErrNotAssigned`; rows written through the one write hook. `cases.ReadHash` exported (one `{alg, sha256}` reader). SRS: FR-WF-05, FR-WF-09, FR-LED-04.
- **Read first:** `server/internal/workflow/receipt.go`, D-20
- **Tests:** `make test` → all packages ok
- **Check this:** D-20, especially where an uploaded file's registered fingerprint comes from.
- **Not done / uncertain:** reassignment (F4.13) must extend the assigned-analyst lookup (`limit:` comment). The workflow tests take about 30 s now (a new database per data-table case).

### [ ] M4 · F4.4 — `feat(workflow): assign an analyst to each item; one click covers several cases, one block per case, all or nothing`
- **Built:** `workflow.ParseAssignment`, `ApplyAll`; `ledger.AppendAllChecked` (several checked blocks in one transaction under the one lock; `AppendChecked` is now its one-block case). Apply split into `precheck` + `blockCheck`, shared by Apply and ApplyAll. Rebuild re-checks each assignment with the analyst's role and status at that block. SRS: FR-WF-04, FR-LED-04.
- **Read first:** `server/internal/workflow/assign.go`, `server/internal/ledger/append.go`, D-19
- **Tests:** `make test` → all packages ok
- **Check this:** D-19. Orchestrator test correction (assertion kept): `TestApplyAll_EmptyClickAndOtherActionsRefused` expected the case row status `submitted`; the row word for a new case is `registered` (the state-machine word is `submitted`, see D-18), so it now expects `registered`.
- **Not done / uncertain:** reassignment is F4.13.

### [ ] M4 · F4.3 — `feat(workflow): approved priority and arrival condition written from the acceptance block; workflow rebuild`
- **Built:** `workflow.writeDecision` (one write used by Apply and Rebuild): accept sets status, `priority_approved`, item `condition_arrived`; reject sets status. `workflow.Rebuild` rebuilds registrations (`cases.BeginRebuild` + `cases.RebuildRegistrations`, split out of `cases.Rebuild`) and then every decision, re-checking role, content and signature at each block; one transaction. `cases.ConditionJSON` exported. SRS: FR-WF-03, FR-ITEM-06, FR-LED-04.
- **Read first:** `server/internal/workflow/priority.go`, D-18
- **Tests:** `make test` → all packages ok (rebuild gives the same `cases`/`items` rows as the live writes)
- **Check this:** D-18; Rebuild now replays every case block through `Next`, so one stored out-of-order block stops the whole rebuild (same as `StateOf`).
- **Not done / uncertain:** later workflow actions need their own write and the same Rebuild hook (`limit:` comment).

### [ ] M4 · F4.2 — `feat(workflow): Lab Manager acceptance check with arrival condition, reject with reason; roles per action`
- **Built:** `workflow.CheckRole` (one roles column in the rules table, SDS 10.3); `ParseAcceptance` / `ParseRejection` (strict, reuse the cases readers, now exported); Apply checks state → user → role → content (accept: the case's items exactly, photographs stored) → signature. F4.1 fix: `data.items` is read as marks only for item actions and registration. SRS: FR-WF-02, FR-ITEM-06, FR-AUTH-03.
- **Read first:** `server/internal/workflow/accept.go`, `server/internal/workflow/state.go` (roles), D-17
- **Tests:** `make test` → all packages ok
- **Check this:** D-17 field choices. Orchestrator test corrections (assertions kept): `TestApply_GoodAcceptSavesOneBlockAndCaseIsAccepted` now accepts both registered items `M-1`, `M-2` (it sent only `M-1`, against the exact-items rule); the "null reason" Apply subtest now checks that the ledger refuses to build such content (null cannot be signed, D-14) instead of calling Apply.
- **Not done / uncertain:** arrival condition written to `items.condition_arrived` in F4.3.

### [ ] M4 · F4.1 — `feat(workflow): 12-step state machine worked out from the ledger, one block per action`
- **Built:** package `workflow`: `Next` (one rules table, SDS §10), `StateOf` (replays a case's blocks), `Apply` (kind check, then under the ledger lock: state from the case's blocks, `Next`, active user with matching role, DSC signature checked as `Register` does; one block or none). `ledger.CaseBlocks` reads one case in order; `users.ActiveCert` is now shared by `cases.Register` and `Apply`. Plain `ledger.Append` now refuses every workflow action prefix (user., case., items., item., report., review., final., secret., record., comment.). SRS: FR-WF-01, FR-WF-09, FR-LED-04.
- **Read first:** `server/internal/workflow/state.go` (rules table), `server/internal/workflow/apply.go`, D-16
- **Tests:** `make test` → all packages ok (workflow: transition table over 17 states × 24 actions, replay, concurrency: exactly one of many conflicting actions saved)
- **Check this:** D-16 transitions; the "Not examined counts as done" choice for closing a case.
- **Not done / uncertain:** roles per action (F4.2 on); session actions do not yet check the sign-in record exists; `ActiveCert` reads the `users` working table (M3 audit S8). The workflow test PKI is a third copy (N10).

### [ ] M3 · F3.10 — `feat(cases): submit a case and all items as one signed block; case tables rebuilt from blocks`
- **Built:** `cases.Register` saves a `case.registered` block signed by the IO: the case details, documents and items are checked (F3.2–F3.8), the IO must be an active IO user whose registered certificate made the signature, the case reference (D-13) must be new, and every document and photograph must be in the write-once store. The block and the case, document and item rows are saved in one transaction (ADR-018). `cases.Project` builds the same rows from the blocks, and `cases.Rebuild` refills empty case tables from the ledger after checking every signature. SRS: FR-CASE-03, FR-LED-04 (case tables). MVP scenario step 1 passes as a test.
- **Read first:** `server/internal/cases/register.go`, `docs/05-delivery/mvp.md` §3 step 1
- **Try it:** `make test`
- **Tests:** `make test` → all ok. MVP step 1 (case 311/2026, 3 items, 1 block, rows and queue checked); 25+ refusals each leave no block and no rows; drop and rebuild gives identical tables; a forged block or a block signed with the wrong certificate makes Rebuild refuse and write nothing.
- **Check this:** Rebuild's cost grows with users × cases (`limit:`); the lock PIN is sealed separately (`secrets.Seal`), not yet called from Register.
- **Not done / uncertain:** HTTP endpoint and intake screens (M5); `case.resubmitted` after a rejection (M4).

### [ ] M3 · F3.9 — `feat(secrets): lock PIN sealed with AES-256-GCM; only the assigned analyst can reveal it`
- **Built:** package `secrets`: `LoadKey` reads the 32-byte key from a file that only its owner can read (0400 or 0600; no symlink); the key prints only its short ID. `Seal` encrypts an item's lock PIN, password or pattern with AES-256-GCM, a fresh nonce, and the case and mark bound in, into `item_secrets` (migration 0011), once per item. `Reveal` gives the value only to an analyst who is the item's assigned analyst; everyone else is refused before anything is decrypted. `Display` shows "Held, hidden". The Auditor's database account has no access to the table. SRS: FR-ITEM-05.
- **Read first:** `server/internal/secrets/secrets.go`, `learn/14-encrypting-a-single-field.md`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. Round trip for the assigned analyst; every other role and person refused; ciphertext moved to another item fails; wrong key fails; key file rules; printing the key leaks nothing; the PIN is in no row text.
- **Check this:** the signed `secret.revealed` block is not yet written (M4 pipeline); Go cannot guarantee wiping memory (`limit:`).
- **Not done / uncertain:** the pattern grid and keyboard alternative (M5 screen).

### [ ] M3 · F3.5 — `feat(cases): flag digital files without the source's Part A`
- **Built:** `cases.MissingPartA` lists the uploaded-file items (type `digital_files`) that have no Part A from the source; `cases.CheckDocumentMarks` refuses a document that names an item not in the case. A missing Part A does not stop the IO from submitting; it is shown at acceptance. SRS: FR-CRT-03.
- **Read first:** `server/internal/cases/parta.go`
- **Try it:** `make test`
- **Tests:** `make test` → all ok.
- **Check this:** only `digital_files` items are flagged (my reading of "files the IO uploads, such as bank CCTV clips"); a CCTV recorder seized as a device is not.
- **Not done / uncertain:** the prompt on the upload screen (M5) and the flag on the acceptance screen (M4/M5).

### [ ] M3 · F3.6 + F3.7 + F3.8 — `feat(cases): evidence items of 8 types with device details and condition at seizure; items table`
- **Built:** `cases.ParseItems` reads the case's evidence items: one of the 8 types, mark (unique in the case, even ignoring capitals), seal number, seizure time (with time zone, kept in UTC), place and officer, device details for the s.63 Schedule (make, model, colour, serial, IMEI with check digit, UIN, UID, MAC, Cloud ID), per-type fields, condition at seizure (power, network isolation, battery, damage, SIM and card present, at least one photograph) and "lock held: yes/no". Any field named like a PIN, password or pattern is refused, so the code itself can never reach a block. `ParseCondition` is reused for the condition on arrival. Migration 0010 `items` per SDS §2.3. SRS: FR-ITEM-01, FR-ITEM-02, FR-ITEM-04, FR-ITEM-06 (seizure half).
- **Read first:** `server/internal/cases/items.go`, `server/internal/db/migrations/0010_items.sql`, D-12
- **Try it:** `make test`
- **Tests:** `make test` → all ok. All 8 types; IMEI check digit; MAC form; mark rules; PIN-like keys refused; condition rules; table checks and rights.
- **Check this:** D-12 choices (type codes, mark format, required device fields). I (orchestrator) fixed one test line: a duplicate-key case in `type_fields` passed a bare item object where a list is required, so it was refused for the wrong reason; it is now wrapped in `[ ]` and still asserts the refusal names the repeated key.
- **Not done / uncertain:** photographs are not yet checked against the file store (F3.10 does that with `CheckStored`); condition on arrival is recorded at acceptance (M4).

### [ ] M3 · F3.4 — `feat(cases): case documents with fingerprint and algorithm; case_files table`
- **Built:** `cases.ParseDocuments` reads the case's document list (request letter, seizure list, seal impression, source's Part A, other): each with its SHA-256 (lowercase hex) and the algorithm name `SHA-256`, exact keys, no repeated file; a Part A must name the item it belongs to. `cases.CheckStored` checks in one query that every document is in the write-once store. Migration 0009 `case_files` (foreign keys to `cases` and `files`, add-only for the app and by trigger). SRS: FR-CASE-02.
- **Read first:** `server/internal/cases/documents.go`, `server/internal/db/migrations/0009_case_files.sql`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. FIPS 180-2 vectors through the real store; every key rule; table checks, keys and rights.
- **Check this:** I (orchestrator) changed one line in `storage_test.go`: the superuser `TRUNCATE files` became `TRUNCATE files CASCADE`. The new foreign key from `case_files` made plain TRUNCATE fail on the key before the add-only trigger, so the test no longer proved the trigger exists; with CASCADE only the trigger can refuse it, and the test still asserts the trigger's own message. Stricter, not looser.
- **Not done / uncertain:** saving the document rows from the signed block (F3.10).

### [ ] M3 · F3.3 — `feat(cases): queues sorted by legal due date within priority`
- **Built:** `cases.Queue(statuses)` returns the cases in the given states with their legal due date and reason, ordered by priority (the Lab Manager's if set, else the one asked for), then due date (cases with none last), then registration date, then case reference. One query; an empty state list is refused, never read as "all". The due date is only ever what the officer entered. SRS: FR-CASE-05, FR-WF-03.
- **Read first:** `server/internal/cases/queue.go`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. Mixed priorities and dates, approved priority overriding the request, ties, missing due dates, status filter.
- **Check this:** no index yet (`limit:` comment names the upgrade).
- **Not done / uncertain:** the queue screens (M5) and their endpoints.

### [ ] M3 · F3.2 — `feat(cases): case details with legal fields read with exact keys; cases table`
- **Built:** `cases.ParseDetails` checks the case form (`data.case` of a `case.registered` block): registration date, unit, offence, examination required, FIR / GD / court order (at least one, each number with its date), police station, sections of law, court, "pending before 1 July 2024" (a yes/no answer, never worked out from a date), legal due date with reason (both or neither), priority requested with reason. Keys are read exactly (no case folding, no repeats, no extra keys); text is checked for length, control characters and valid UTF-8; dates are exact `YYYY-MM-DD` and checked against today in IST. Migration 0008 creates `cases` per SDS §2.3 with CHECK rules and no defaults. SRS: FR-CASE-01, FR-CASE-04 (and the fields of FR-CASE-05, FR-WF-03).
- **Read first:** `server/internal/cases/details.go`, `server/internal/db/migrations/0008_cases.sql`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. Each missing, unknown, repeated or folded key refused; half legal pairs and half due pairs refused; IST date boundary tested; table CHECKs hold even for the superuser; `cms_app` cannot delete.
- **Check this:** text limit of 500 characters per field (my choice; the docs give none); a due date before the registration date is allowed (the docs are silent).
- **Not done / uncertain:** saving the case (F3.10), the case reference format (F3.10), the form screen (M5).

### [ ] M3 · F3.1 — `feat(storage): streamed SHA-256 and write-once file store named by fingerprint`
- **Built:** package `storage`: `Put` streams an upload into a temporary file while hashing, refuses too-large files and types not allowed, makes it read-only and links it to its fingerprint name without ever replacing a file; a file already there is re-hashed (same → reused, different → `ErrMismatch`). `Open`, `Verify`. Add-only table `files` (migration 0007). SRS: FR-ITEM-03, NFR-PERF-03.
- **Read first:** `server/internal/storage/storage.go`, `learn/23-write-once-file-store.md`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. FIPS 180-2 "abc" vector; 256 MiB stream allocates under 16 MiB; a planted file with other content is never overwritten; files table refuses UPDATE/DELETE/TRUNCATE for every role.
- **Check this:** the allowed type list (`AllowedTypes`: PDF, JPEG, PNG, octet-stream) and the size limit are set by the caller — the upload endpoint will fix the values. A failed database insert after the file is linked leaves the file without a row until the same bytes are sent again.
- **Not done / uncertain:** the 10 GB test from the SRS (run by hand before release); the nightly copy to the second store (ADR-012) is deployment.

### [ ] M2 · F2.8 + M1 F1.6 — `feat(users): two-person user changes as ledger blocks; users table rebuilt from blocks`
- **Built:** `ledger.AppendChecked` runs a check inside the append transaction, under the ledger lock (ADR-018). Package `users`: `Project(blocks)` builds the users table from `user.proposed` / `user.confirmed` blocks (pure function); `Save` refuses a user change that breaks the rules and writes the changed row with its block; `Rebuild` fills an empty users table from the ledger. Migration `0006` makes `users.last_block` checked at commit. SRS: FR-ADM-04, FR-LED-04 (users table only).
- **Rules:** Super Admin proposes, Lab Manager confirms; the Auditor confirms changes to a Lab Manager; a Super Admin's record is proposed by the Lab Manager and confirmed by the Auditor; the two must be different people; a proposal is confirmed once; a proposal overtaken by another change is refused; both steps must carry a DSC signature; actors must be active users with the role they claim, except during installation (D-9).
- **Read first:** `server/internal/users/project.go`, `server/internal/users/users.go`, `server/internal/ledger/append.go`, `docs/02-architecture/adr/ADR-018-rows-written-with-their-block.md`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. Exit tests: one person alone refused, both steps are blocks; a varied history saved, users table emptied, rebuilt → identical rows.
- **Check this:** D-9 (installation actors are not in the users table); the signatures are only checked to be present here — checking them against the registered certificate at saving is part of the M3 save pipeline. Telling the officer and the Auditor of a change (FR-ADM-04) comes with notifications.
- **Not done / uncertain:** no HTTP endpoint or screen for user changes yet.

### [ ] M2 · F2.7 — `feat(auth): keep chain and revocation list with each signature; check as at receipt`
- **Built:** `auth.RevocationLists` stores revocation lists (add-only, keyed by SHA-256), finds the newest one signed by an issuer, and reads one by hash. `CheckNotRevoked` checks the list's signature and the serial at a given time. `CheckSignature` checks a stored `ledger.Signature` as at the Auditor's receipt time: chain to the root, registered certificate, a named list from the signer's issuer, not withdrawn by then, signature matches. SRS: FR-SIG-01, FR-SIG-02.
- **Read first:** `server/internal/auth/revocation.go`, `learn/21-checking-a-signature-later.md`
- **Try it:** `make test`
- **Tests:** `make test` → all ok (incl. `go vet`). Exit test: a certificate that has expired today still checks with a receipt time inside its validity; a receipt time after expiry is refused; forged lists (same issuer name, other key) are never used.
- **Check this:** I (orchestrator) fixed a test-setup bug in `revocation_test.go`: `newLists` did not run the migrations, so `revocation_lists` did not exist. No assertion changed. A one-certificate chain (signer signed directly by the root, no issuer cert sent) is refused — the issuer certificate is needed to check the list.
- **Not done / uncertain:** the receipt itself (M6) is what will supply the receipt time; loading lists from removable media with two people is P2 (FR-SIG-03).

### [ ] M2 · F2.4 — `feat(auth): record every sign-in in the audit queue; encrypted TOTP secrets`
- **Built:** `auditlog.Queue` writes an event (time UTC, user, role, IP, action, target, result) as canonical JSON to `audit_queue`, waiting for the Auditor (FR-LOG-01). `auth.Secrets.SetCredentials` stores the Argon2id hash and the TOTP secret encrypted with AES-256-GCM (user ID bound in as extra data) in `user_secrets`. `Authenticate` runs the sign-in and, in one transaction, stores the TOTP step, opens the session and queues `signin ok`; a refusal queues `signin refused:<reason>` and opens nothing. Migration `0005`. SRS: FR-AUTH-04, NFR-SEC-01.
- **Read first:** `server/internal/auth/secrets.go`, `server/internal/auditlog/auditlog.go`, `server/internal/db/migrations/0005_user_secrets_audit_queue.sql`
- **Try it:** `make test`
- **Tests:** `make test` → all ok. Every refusal reason gives exactly one queued event and no session; events and stored rows are checked to hold no password, code or TOTP secret; a code race gives one session only.
- **Check this:** the timing difference between an unknown user and a wrong password (M2 Notes); the encryption key is a parameter for now (`limit:` — load from a 0600 file at start).
- **Not done / uncertain:** sign-in HTTP endpoint and cookie (with F2.5, which fixes how the challenge is signed); brute-force limits.

### [ ] M2 · F2.3 — `feat(api): deny-by-default routes with role lists, database sessions and CSRF check`
- **Built:** `api.New` builds the web API from a route list; each route must name its roles (or be marked public), else it is refused at start. Unknown → 404, no session → 401, role not listed → 403, a write without the right `X-CSRF-Token` → 403. `auth.Sessions` keeps sessions in the database (migration `0004_sessions.sql`), storing only the SHA-256 of the token; the role is read from `users` at every request. First route: `GET /api/me`. SRS: FR-AUTH-03.
- **Read first:** `server/internal/api/api.go`, `server/internal/auth/session.go`, `server/internal/api/api_test.go`
- **Try it:** `make test`
- **Tests:** `make test` → api, auth, db, ledger, merkle, netcheck ok; web 1 passed. The role matrix iterates `api.Routes()`, so every route added later is tested with every role automatically.
- **Check this:** that `cms_auditor_ro` and `cms_backup` have no rights on `sessions` (session hashes are not theirs to read).
- **Not done / uncertain:** own-case/own-item checks (M3, M4); setting the cookie with HttpOnly, Secure, SameSite=Strict comes with the sign-in endpoint; no idle expiry yet.

### [ ] M2 · F2.2 — `feat(auth): sign-in factor checks: Argon2id password, TOTP, DSC certificate and challenge`
- **Built:** `HashPassword`/`CheckPassword` (Argon2id, m=64 MiB, t=3, p=2, PHC text; ADR-016, D-7); `TOTPCode`/`CheckTOTP` (RFC 6238, ±1 step, replay refused); `CheckCertificate` (registered fingerprint, dates, chain to the CA roots) and `VerifySignature` (RSA or ECDSA with SHA-256); `SignIn` runs all of them and gives one error, "sign-in refused", for every failure, with the reason kept for the audit log only. SRS: FR-AUTH-01, NFR-SEC-01.
- **Read first:** `server/internal/auth/signin.go`, `server/internal/auth/password.go`, `server/internal/auth/totp.go`, `server/internal/auth/dsc.go`
- **Try it:** `cd server && go test -v ./internal/auth/`
- **Tests:** `make test` → all ok. RFC 6238 vectors recomputed independently in Python; test CA and officer certificates (RSA and ECDSA) made at test time; every single-factor failure tested; error text checked to hold no password, code or secret.
- **Check this:** D-7 — new dependency `golang.org/x/crypto` (only `argon2`). Its current release needs **Go 1.26**, so `go.mod` moved from 1.25 to 1.26 (an older x/crypto, v0.55, would keep 1.25). Revocation lists are not yet checked (F2.7).
- **Not done / uncertain:** storage, endpoint, session, audit event and brute-force limits — listed in the M2 Notes.

### [ ] M2 · F2.1 — `feat(auth): six roles and the users working-copy table`
- **Built:** `auth.Role` with exactly six roles (`io`, `lab_manager`, `team_lead`, `analyst`, `auditor`, `super_admin`) and `ParseRole` (exact match only). Migration `0003_users.sql`: working-copy table `users` (SDS §2.3) — one row per user, so one role; CHECK on the six roles, 32-byte certificate fingerprint with `cert_alg` = SHA-256, `last_block` must be a real block, no defaults. `cms_app` may read, insert and update; Auditor and backup read only. SRS: FR-AUTH-02.
- **Read first:** `server/internal/auth/role.go`, `server/internal/db/migrations/0003_users.sql`, `server/internal/db/users_test.go`
- **Try it:** `make test`
- **Tests:** `make test` → auth, db, ledger, merkle, netcheck ok; web 1 passed.
- **Check this:** the role names used inside blocks (`lab_manager` etc.); SDS §2.3 now lists `cert_alg` (added to match "algorithm beside every hash").
- **Not done / uncertain:** rows are written only by `project` from user blocks — built with F2.8 (D-6). The tech-spec clause (§1.4) also covers deny-by-default (FR-AUTH-03), so it stays *planned*.

### [ ] M1 · F1.5 — `feat(merkle): inclusion and consistency proofs with RFC 9162 verification`
- **Built:** `InclusionProof`/`ConsistencyProof` (RFC 6962 §2.1.1–2.1.2) and `VerifyInclusion`/`VerifyConsistency` (RFC 9162 §2.1.3.2, §2.1.4.2). Errors, never panics, on bad sizes. SRS: FR-MRK-02.
- **Read first:** `server/internal/merkle/proof.go`, `server/internal/merkle/proof_test.go`
- **Try it:** `cd server && go test -v -run Proof ./internal/merkle/`
- **Tests:** `make test` → all ok. Vectors computed independently in Python (hashlib); every proof for sizes 1–40 verifies; tampered leaf, proof element, index, root and history each fail. Removing the verifier's final size check → 48 test failures.
- **Check this:** D-5 — the orchestrator narrowed two test cases ("wrong size") that no RFC verifier can meet.
- **Not done / uncertain:** —

### [ ] M1 · F1.4 — `feat(merkle): RFC 6962 Merkle tree root over block codes`
- **Built:** `merkle.LeafHash` = SHA-256(0x00 ‖ code), `NodeHash` = SHA-256(0x01 ‖ left ‖ right), `Root` splits at the largest power of two below n (RFC 6962 §2.1). No database access; recalculated, never stored (SDS §4). SRS: FR-MRK-01.
- **Read first:** `server/internal/merkle/merkle.go`, `server/internal/merkle/merkle_test.go`
- **Try it:** `cd server && go test -v ./internal/merkle/`
- **Tests:** `make test` → all Go packages ok, web 1 passed. Vectors: the Certificate Transparency reference roots for 1–8 leaves, recomputed independently in Python (hashlib) by the test-writer — all matched.
- **Check this:** —
- **Not done / uncertain:** pinpointing a changed block (compare two trees) is in the checks (M6).

### [ ] M1 · F1.3 — `feat(ledger): append blocks under one advisory lock with one-time IDs`
- **Built:** `ledger.Append` saves one block in one `READ COMMITTED` transaction: `pg_advisory_xact_lock(1)` as its own statement, then reads the head, refuses a used one-time ID (`ErrIDUsed`, also from the unique index), sets `n` = head + 1, `prev` = head's code (zeros for block 1), `case_seq` = the case's last + 1, inserts. Never updates or deletes. SRS: FR-LED-06, FR-LED-03 (code half: a test scans the package for UPDATE/DELETE/TRUNCATE on ledger tables).
- **Read first:** `server/internal/ledger/append.go`, `server/internal/ledger/append_test.go`
- **Try it:** `make test`, or `go test -run Concurrent -count=5 ./internal/ledger/` with `CMS_TEST_DB_URL` set
- **Tests:** `make test` 6 runs in a row → all green. 50 goroutines as the real `cms_app` account: all saved, `n` 1..50, chain links checked, `case_seq` without gaps.
- **Check this:** only SDS §3.3 steps 2, 3, 5 and the insert are built; the rest is listed in the M1 module notes. A failure while running `make test` in parallel packages was found and fixed (Debug notes).
- **Not done / uncertain:** signature checks, re-checks under the lock and the projected rows come later.

### [ ] M1 · F1.2 — `feat(ledger): block code is SHA-256 of the envelope, block row from envelope`
- **Built:** `ledger.Code` = SHA-256 of the exact envelope bytes; the envelope holds `prev`, the signatures or sign-in number, so the code covers them (FR-LED-02). `Block` is one `ledger_blocks` row; `NewBlock` builds it, copying `n`, case, `case_seq` and the one-time ID out of the envelope for search; `FromEnvelope` rebuilds it from stored bytes. `Alg` = "SHA-256" is stored with every code (NFR-INT-01); times are UTC with "Z" (NFR-INT-02).
- **Read first:** `server/internal/ledger/block.go`, `server/internal/ledger/block_test.go`
- **Try it:** `cd server && go test -v -run 'Code|Block' ./internal/ledger/`
- **Tests:** `make test` → all Go packages ok, web 1 passed. Vectors: FIPS 180-2 "abc"; a fixed envelope hashed with `sha256sum` in the shell; 17 one-field changes each change the code.
- **Check this:** that the copied columns can never disagree with the envelope — the checks (M6) must compare them, as SDS §2.2 says.
- **Not done / uncertain:** —

### [ ] M1 · F1.1 — `feat(ledger): canonical JSON, signed content and block envelope`
- **Built:** `ledger.Canonical` (RFC 8785 subset: objects, arrays, text, yes/no, whole numbers within ±(2^53−1); refuses null, fractions, duplicate keys, bad UTF-8). `Content` = what the officer signs (SDS §3.1), with a 16-byte one-time ID from `NewID`. `Envelope` = the block (SDS §3.2): signed content embedded byte for byte, `prev`, `n`, `case_seq`, `saved_at` (UTC, whole seconds), and either signatures (signer, certificate chain, revocation-list fingerprints) or a session sign-in record number. `ParseEnvelope` refuses any byte that is not the canonical form. SRS: FR-LED-01. Tests written by the test-writer agent, code by the executor agent.
- **Read first:** `server/internal/ledger/envelope.go`, `server/internal/ledger/canonical.go`, `server/internal/ledger/envelope_test.go`
- **Try it:** `cd server && go test -v -run Envelope ./internal/ledger/`
- **Tests:** `make test` → db, ledger (21 tests, many table subtests), netcheck ok; web 1 passed. Expected bytes are written out by hand in the tests; the key-sort vector is from RFC 8785 §3.2.3.
- **Check this:** the `"kind":"dsc"|"session"` key (D-4); that the content is never re-encoded (`Envelope.Bytes` appends the raw bytes).
- **Not done / uncertain:** a lone UTF-16 surrogate escape (`\ud800`) is turned into U+FFFD by Go's JSON reader instead of being refused (`limit:` in `canonical.go`); `ParseEnvelope` still refuses such stored bytes, since they would not match their canonical form. Sign-in record number 0 cannot be used (0 means "not a session action"). Storing blocks is F1.3, so the tech-spec clause stays *planned*.

### [ ] M0 · F0.5 — `test(netcheck): trace every program and fail on any outside connection`
- **Built:** `netcheck.Trace` runs a program under `strace -f` and returns every `connect`/`sendto`/`sendmsg` address that is not internal (loopback, RFC 1918, IPv6 ULA; link-local is *not* internal). `TestPrograms_NoOutsideConnection_NFR_OPS_01` builds every program in `server/cmd/` and traces it. SRS: NFR-OPS-01.
- **Read first:** `server/internal/netcheck/netcheck.go`, `server/internal/netcheck/netcheck_test.go`
- **Try it:** `cd server && go test -v ./internal/netcheck/`
- **Tests:** `make test` → Go ok (db, netcheck: 4 tests), web 1 passed. Check of the checker: a test program's UDP connect to 8.8.8.8 is caught (no packet is sent); adding a dial to 9.9.9.9 in `cms-server` made the program test fail.
- **Check this:** the list of internal ranges in `Internal`; that the programs are traced for long enough once they run as services (now they exit at once).
- **Not done / uncertain:** the programs have no features yet, so this proves little today (`limit:` comment in the test). Linux only (needs `strace`). The web app is not traced; it makes no requests yet, and once it does, the browser can reach only the server.

### [ ] M0 · F0.4 — `feat(db): database accounts, add-only rights and triggers on ledger tables`
- **Built:** `db.Bootstrap` (run once at installation as the superuser) creates `cms_owner` (NOLOGIN), `cms_app`, `cms_auditor_ro`, `cms_backup`, `cms_emergency` (member of `cms_owner` with `INHERIT FALSE`, so it must `SET ROLE`), hands the database and schema `public` to `cms_owner` and takes rights away from `PUBLIC`. `db.Migrate` now runs every migration as `cms_owner`. Migration `0002`: `cms_app` gets SELECT + INSERT only, Auditor and backup SELECT only; a trigger refuses UPDATE, DELETE and TRUNCATE on `ledger_blocks`, `receipts`, `revocation_lists`, `schema_migrations`. SRS: FR-LED-03.
- **Read first:** `server/internal/db/bootstrap.go`, `server/internal/db/migrations/0002_add_only_rights.sql`, `server/internal/db/addonly_test.go`
- **Try it:** `make test`, or `go test -run FR_LED_03 ./internal/db/` with `CMS_TEST_DB_URL` set
- **Tests:** `make test` → Go ok (10 tests), web 1 passed. Mutation checks: removing the row trigger → 15 refused-change assertions fail; adding UPDATE to `cms_app`'s grant → rights test fails.
- **Check this:** that no account other than `cms_emergency` can act as `cms_owner`; that the test-only Super Admin account (`cms_admin_test`, made by the test) is refused even a connection (D-3).
- **Not done / uncertain:** the "in code" half of FR-LED-03 (the app never issues UPDATE/DELETE on the ledger) comes with the ledger module M1, so the tech-spec clause stays *planned*. No command yet calls `Bootstrap`/`Migrate` outside tests; an install command comes with the server. Account passwords and `pg_hba.conf` (no `postgres` sign-in, TLS certificate for the Auditor) are deployment steps, not yet written.

### [ ] M0 · F0.3 — `feat(build): make test runs Go and web tests against the test database`
- **Built:** root `Makefile`: `make test` = `go vet` + `go test ./...` against the test database, then `vitest run`. `make build`, `make test-db-stop`. One web smoke test renders `<App/>` with `react-dom/server` (no DOM library needed) and checks it never says "tamper-proof".
- **Read first:** `Makefile`, `web/src/App.test.tsx`
- **Try it:** `make test`
- **Tests:** `make test` → Go ok (7 tests), web 1 passed; exit 0. Broke the web test on purpose → exit 2; broke the database start (bad `PG_BIN`) → exit 2.
- **Check this:** the database URL is taken with `url=$(…) &&` in the recipe, so a failed database start stops the run (an `export X=$(…)` would hide it).
- **Not done / uncertain:** —

### [ ] M0 · F0.2 — `feat(db): test PostgreSQL script, migrations runner, ledger tables`
- **Built:** `tools/test-db.sh start|stop` starts a throwaway PostgreSQL 16 (Docker if a daemon answers, else a local `initdb` cluster on a Unix socket, no TCP port) and prints its URL. `db.Migrate` applies `NNNN_name.sql` files in order, one transaction each, records each file's SHA-256 in `schema_migrations`, and refuses to run if an applied file was changed or removed. First migration: `ledger_blocks`, `receipts`, `revocation_lists` (SDS §2.2). `dbtest.New` gives each test its own empty database and fails (never skips) when `CMS_TEST_DB_URL` is unset.
- **Read first:** `server/internal/db/migrate.go`, `server/internal/db/migrations/0001_ledger_tables.sql`, `server/internal/db/dbtest/dbtest.go`
- **Try it:** `export CMS_TEST_DB_URL=$(tools/test-db.sh start); cd server && go test ./internal/db/...`
- **Tests:** `go test -count=1 ./internal/db/...` → ok (7 tests)
- **Check this:** column types in `0001` (hash `code` as 32-byte `bytea`; `action_id` made `NOT NULL`) — the ledger module (M1) may need to change them with a new migration. The Docker branch of `test-db.sh` was **not run** here (no Docker daemon).
- **Not done / uncertain:** pgx v5.13 needs Go 1.25; Go's `GOTOOLCHAIN=auto` fetched go1.25.0 here (installed Go is 1.24.7). The build machine needs Go ≥ 1.25.

### [ ] M0 · F0.1 — `feat(foundation): Go module, server and auditor commands, Vite React app`
- **Built:** Go module in `server/` with `cmd/cms-server` and `cmd/cms-auditor` (each prints "no features built yet" and exits 1); Vite + React + TypeScript app in `web/`. No `internal/` packages yet: each is created by the feature that needs it (CLAUDE.md §5, no scaffolding). `cmd/cms-verify` is P2.
- **Read first:** `server/go.mod`, `web/package.json`, `web/src/App.tsx`
- **Try it:** `cd server && go build ./...` · `cd web && npm ci && npm run build`
- **Tests:** `go build ./... && go vet ./...` → ok; `npm run build` → built 15 modules, 0 errors
- **Check this:** new web dependencies, pinned exactly — see D-1 / ADR-015.
- **Not done / uncertain:** TypeScript 7 is the current release; `tsc -b` was replaced by `tsc -p .` (single project).

---

## Decisions to confirm
<!-- Template: ### [ ] D-<n> · <topic> — <date>
- **Question:** …  **Chosen:** …  **Why:** …  **Undo cost:** low / medium / high -->

### [ ] D-1 · New dependencies: PostgreSQL driver and web toolchain — 2026-12-15
- **Question:** Go has no PostgreSQL driver in its standard library; the web app needs a test runner. Which dependencies?  **Chosen:** `pgx/v5` (through `database/sql` only), Vite + React plugin + TypeScript + type packages, `vitest`; all pinned exactly ([ADR-015](docs/02-architecture/adr/ADR-015-build-and-test-dependencies.md), status Proposed).  **Why:** writing the wire protocol and SCRAM ourselves is security code we must not write; Vitest reuses Vite's build.  **Undo cost:** low (driver hidden behind `database/sql`).

### [ ] D-58 · Backups and drill (F9.2, F7.5) — 2026-12-23
- **Taken:** each server has its own backup account and its own key. The drill needs only one account with an empty database on a spare computer; it does not test accounts and rights. When the Auditor cannot be asked, the drill can still pass and its report says "not compared".
- Comparing with the running Auditor needs the main server's key on the spare computer. Whoever has it can act as the main server towards the Auditor, so the guide makes this step optional.
- The system deletes no old backup. The weekly copy off site is carried by hand.

### [ ] D-90 · A disk image of more than about 1 TB cannot be recorded — 2026-12-31
- **Question:** the page reads about 170 MB a second at best, and a sign-in ends after 2 hours without a request. May the page keep the sign-in alive while it reads a file that the officer chose?  **Chosen:** no change; the limit stands in the user guide and in ADR-063.  **Why:** keeping a sign-in alive without the officer weakens the idle limit.  **Undo cost:** low

### [ ] D-89 · A step without a DSC says "Recorded, awaiting Auditor" — 2026-12-26
- FR-AUD-06 gives the words "Signed, awaiting Auditor". A session action (ADR-014), such as a report download, is not signed, so the custody timeline says "Recorded" for it. Every signed step uses the words of the SRS.

### [ ] D-88 · The root certificate of the certifying authority is set by one person — 2026-12-26
- The person who has the main server puts it into the server settings, during installation or a maintenance window. It is not a user's certificate, so it does not go through the two signed steps of FR-ADM-04.

### [ ] D-87 · The Lab Manager confirms the law with the signature of the acceptance — 2026-12-26
- FR-CRT-02 asks the Lab Manager to confirm which law applies. The acceptance page shows the recorded answer, and the signature of the acceptance is taken as the confirmation. There is no separate step.

### [x] D-86 · The four PDFs are rebuilt with the new name — 2026-12-26
- **Approved by Priyanshu** on 2026-12-26 (E.5): `CMS-Pipeline-Architecture-v2.pdf`, `CMS-Gaps-Covered.pdf`, `CMS-Architecture-Explained.pdf` (all in `docs/reference/`) and `technical-specification.pdf`.
- **Changed:** the name, also in the pictures of the screens, and "blockchain ledger" to "hash-chained ledger". The pipeline and the gaps say otherwise the same as before. On Priyanshu's word the pipeline PDF says "hash-chained ledger" wherever it said "ledger", for the client. The explained document no longer says that nothing is built. The specification has the clauses of today; it is built again at the end (E.4).

### [ ] D-85 · The command log needs its own certificate and port — 2026-12-26
- **Chosen:** the log of database commands goes to the Auditor on port 8449 with a certificate that the web server's account cannot use (finding M5). Without the two settings the Auditor starts, warns, takes the log from nobody, and the alert "no log arrives" follows.
- **Effect:** an installation of an earlier version adds the certificate and the port when it is updated.

### [ ] D-84 · A server does not start when the add-only protection is gone — 2026-12-26
- **Chosen:** at start, both programs look whether the ledger's add-only triggers and rights are there, and stop with a clear message if not (ADR-056, finding M2). A server that is running is not stopped: the Auditor raises an alert at its next comparison and holds the ledger.
- **Why:** a missing protection comes from somebody changing the database, not from a crash. After an ordinary crash the servers start as before.

### [ ] D-83 · One officer may state at most 40 GiB of unfinished uploads — 2026-12-26
- **Why:** one officer could take the whole room of 100 GiB for a day.
- **Chosen:** 40 GiB, two of the largest files. The existing test of the total spreads its uploads over several officers now; what it expects is the same.  **Undo cost:** low.

### [ ] D-82 · The end date of a DSC is kept at sign-in — 2026-12-26
- **Why:** the reminder knew the end date only of officers who had signed with their present DSC (ADR-054).
- **Chosen:** the fingerprint and the end date of the certificate are stored with each sign-in. One expectation in `reminders_test.go` changes: an officer who has signed nothing now gets the reminder too.  **Undo cost:** low.

### [ ] D-81 · Menu entries for the new pages — 2026-12-26
- **Chosen:** "Find cases" and "Items to collect" stand in the menu, because a page that is not in the menu is not found. Two existing tests that fixed the old menu were changed in exactly this.  **Undo cost:** low.

### [ ] D-80 · Ten features beyond the plan — 2026-12-26
- **Chosen by Priyanshu:** all ten ideas I1 to I10 are built: M4 F4.22, M5 F5.15 to F5.20, M6 F6.21, M10 F10.8 and F10.9. The plan has 136 features now. The full run of the MVP comes after them.  **Undo cost:** low, except F6.21 (it changes how old proofs are checked).

### [ ] D-79 · The last open questions decided without the law officer and the IT staff — 2026-12-25
- **Chosen by Priyanshu:** nobody of the law or IT side can be asked now, so safe choices are made for the MVP and can be changed later: Q19, Q20, Q21, Q23, Q29, Q30, Q31. No retention period is set, so no file is erased (Q34). Old backups are removed by the system: kept are 90 days and one of each month for a year (M9 F9.7). Three features are added (M8 F8.8, F8.9, M9 F9.7); the plan has 126 features now.
- **Not a legal opinion:** the certificate and the court package need a law officer before they are used in a court.  **Undo cost:** low.

### [ ] D-78 · Sample data of a test of the signing program (M2 audit S4) — 2026-12-25
- **Chosen:** the made-up action "x" in one existing test becomes a known action, because the program now refuses actions that it does not know. What the test checks is unchanged. The same for `TestBackup_HoldsNoSignInOfTheAuditorsPages_FR_ADM_05`: its made-up sign-in row gets a value for the new required column `user_block` (M2 audit S3).  **Undo cost:** low.

### [ ] D-77 · Answers to Q10, Q11, Q17 and Q26 — 2026-12-25
- **Chosen by Priyanshu:** see these questions. Four features are added (M4 F4.19 to F4.21, M10 F10.6); the plan has 122 features now (123 with F10.7 of Q28). FR-WF-11 is made stricter by Q11.  **Undo cost:** medium.

### [ ] D-76 · Corrections of the case form, and uploaded files at release (Q8, Q4) — 2026-12-25
- **Chosen by Priyanshu:** after acceptance and before release, the FIR number, dates, sections, court and police station can be corrected with the second signature of the Lab Manager (FR-LED-05 is widened). Uploaded files count as kept with the release. The plan has 118 features now.  **Undo cost:** medium.

### [ ] D-75 · An officer resets one lost factor alone (Q39, ADR-042) — 2026-12-25
- **Question:** may an officer set a new password or authenticator without two other persons?  **Chosen by Priyanshu:** yes. Way chosen: a new password with the DSC and the authenticator code; a new authenticator with the DSC and the password. With both lost, two persons are needed as before.  **Price:** whoever holds an officer's DSC with its PIN and the phone can set a new password.  **Undo cost:** low.

### [ ] D-74 · A hold after a restore ends by itself (Q36, FR-ALR-04) — 2026-12-25
- **Question:** must both officers sign before work goes on after a crash and a restore?  **Chosen by Priyanshu:** no. Only when the hold came from records missing at the end of the main ledger, all were put back, and the full check matches. The incident stays open until both have signed. Any other difference holds as before.  **Undo cost:** medium.

### [ ] D-73 · Seven features added at Priyanshu's word — 2026-12-25
- **Question:** which screens of the mockups that had no page are built?  **Chosen:** Help, Roles, System health, Backups (M5 F5.11 to F5.14), Verify a case and Audit reports (M6 F6.19, F6.20), and the QR code of Q24 (M5 F5.10). The plan has 114 features now, before it had 107 (116 with D-74 and D-75). The test that says there is no Help "until there is one" changes with F5.11.  **Undo cost:** low.

### [ ] D-72 · The tool log of an amended report (M10 audit S1, ADR-036) — 2026-12-24
- **Question:** may an amended report name the same tool log as the report before?  **Chosen:** yes, as the log; never as the report.  **Why:** when only the words of a report are corrected, the tool was not run again.  **Undo cost:** low.

### [ ] D-71 · Sample data of one test completed (M5 audit S4) — 2026-12-24
- **Question:** may an existing test be touched, when the server now also sends the analyst's user ID?  **Chosen:** the ID was added to the sample data of one test in `web/src/several.test.tsx`; its checks are unchanged.  **Why:** two analysts of one name can only be told apart by the ID.  **Undo cost:** low.

### [ ] D-70 · An erasure order received too early (M11 review C3, ADR-037) — 2026-12-24
- **Question:** may a second order be given when an order on the ground of the period does not count, because the Auditor received it before the period ended?  **Chosen:** no. The application now refuses such an order before it is signed and when it is saved, unless the day by the Auditor's clock is after the last day kept. One written around the application removes nothing, and the Auditor looks for its files as for any case.  **Why:** keeping files too long can be repaired, removing them cannot.  **Undo cost:** low.

### [ ] D-69 · Review by an analyst who found a difference (M10 audit S2) — 2026-12-24
- **Question:** may an analyst who signed a fingerprint difference in a case approve its technical review as acting Team Lead?  **Chosen:** no, like the author of a report.  **Why:** nobody should review the own work.  **Undo cost:** low.

### [ ] D-68 · Author of an amended report (M10 review C2, ADR-036) — 2026-12-24
- **Question:** when another analyst was named only to re-seal an item, who signs its amended report?  **Chosen:** the analyst who was assigned the item for examination, never the one named for re-sealing.  **Why:** the report is signed by the person who examined.  **Undo cost:** low before the pilot, higher after it. See Q26 (b).

### [ ] D-67 · Erasure of files (F11.2, ADR-037) — 2026-12-24
- **Question:** the documents ask for two signatures and NIST SP 800-88, but not who signs, what goes and who carries it out.
- **Chosen:** Lab Manager, then Team Lead; closed cases only; no acting officer. Neither signer may be an IO of the case or have examined it (FR-WF-11). The Lab Manager who accepted the case may sign, because a laboratory with one Lab Manager could otherwise never erase.
- **Chosen:** signing removes nothing. The command is run by hand, asks the Auditor first, and can be run again until nothing is left. During a hold it removes nothing.
- **What it means:** the software deletes files. Clearing or destroying a disk is done by the person whom the order names.

### [ ] D-66 · Large disk images at signing (M2 review, C1) — 2026-12-24
- **Question:** the signing program reads a file when it is picked and once more at the click on "Sign". Every step had 10 minutes. A 500 GB image needs about an hour for one reading.
- **Chosen:** the time does not run while a file is read, and the page shows the progress. A file that was read quickly is read again at signing, as before. A file that took long is not read twice: the program keeps it open, and signs only if its size and time of change are the same. The signing window says so.
- **What it means:** the officer signs "this file had this fingerprint when I read it", which stays true. A change after the reading that also sets back the time of the file would not be seen at signing. It is seen at the next comparison of the fingerprint.

### [ ] D-65 · Acting officers (F10.1, ADR-035) — 2026-12-23
- **Who appoints:** the Super Admin proposes. The Lab Manager confirms for a Team Lead, the Auditor confirms for the Lab Manager. The same two end it early.
- **What it gives:** case work only (Q28). Nobody can do both sides of a step, once as self and once acting.
- **When:** whole days of IST. The server judges each request by its time, and each record by the time it was saved. A sign-in begun earlier gives nothing after the end.
- The person signs with their own DSC, and the record names whom they act for.

### [ ] D-64 · Reopening and figures (F10.2, F10.3, ADR-036) — 2026-12-23
- **Reopening:** by the Lab Manager with one DSC signature, only from "released" or "closed", never on hold, and not by a Lab Manager who was IO of the case. Only the named items are examined again. While reopened: no correction, no change of analyst, no lock code. At the new release each item takes back its custody status.
- **An amended report** must say what changed, and its file must differ from every earlier one.
- **Figures** name no officer. A month is a month of IST.

### [ ] D-63 · After a restore of the Auditor server (ADR-034) — 2026-12-23
- **Lost records** are sent again by the main server, each with the receipt that the Auditor gave at the time. The Auditor knows its own signature: a changed record is refused with an alert, the same record is stored with its old receipt. Its signatures are not judged a second time.
- **A restore that nobody reported** is noticed and holds the whole ledger until both officers sign.
- **Lost for good:** entries of the audit log that were sent after the backup, because the main server deletes an entry once it is sent. The full check then says that they were "removed on the main server", which is wrong in this case; the guide explains it. *To confirm:* should the main server keep sent entries for some days longer, at least as long as the time between two backups?

### [ ] D-62 · Holds after the code review of M6 — 2026-12-23
- **A signature that became doubtful only through a later list of cancelled DSCs** gives an alert that names the records. It gives no hold (Q23). A signature that was bad when it was made still holds.
- **A refused record** holds the whole ledger as soon as the comparison finds it. This corrects D-54.
- **An empty store:** when records name files and the store holds none of them, the store counts as not readable: one alert, no hold of single cases.
- **Added 2026-12-24:** the main server judges a saved record by the list that the record itself names. A list that comes later, of the issuing authority or of the root, locks nothing there. New signatures are always judged by the newest lists. The Auditor finds and alerts a later withdrawal.

### [ ] D-61 · Court package page and import of lists (F8.3 to F8.6) — 2026-12-23
- **Taken:** the Super Admin brings a new list of cancelled DSCs and signs; a Lab Manager confirms with a signature within 10 minutes (ADR-033, Q22). Both are judged by the lists held and by the new list.
- No import during the installation or while the whole ledger is held. The folder on the server remains for these cases; it leaves no record in the ledger.
- When the newest record of a case is not yet in a signed check, the first press asks the Auditor for one and the officer presses again later.
- The panel "Blockchain check" is now called "Ledger check", to keep to the approved wording.
- "Residing/employed at" and all legal statements of the certificate stay blank.
- **Tests changed, each a fault in the test:** the court rows share the one Auditor of the test; an officer uploads the file that the registration names; each row of the refusal test counts its own entries, because the limit of D-59 is shared by one minute.

### [ ] D-60 · The IO's report download (F6.15) — 2026-12-23
- **Taken:** the Auditor server gets a second address for officers' signing programs only. It accepts the officer's DSC certificate, shows an IO the release of the officer's own case, and takes an alert. Nothing can be changed there. Every call is in the audit log.
- All reports of a case are saved, or none. An earlier file is never written over.
- A report that differs raises an alert, not a hold, because the word of one computer is no proof. One officer can raise at most 5 such alerts in an hour.
- With elliptic keys only the P-256 kind works for this connection.

### [ ] D-59 · Limit on audit entries without a sign-in (M7 review, S3) — 2026-12-23
- **Taken:** requests by nobody signed in give at most 60 entries a minute for one address and 600 in all. After that the log says that the limit was reached and how many requests were left out. The same limit stands on the officers' address of the Auditor.
- What a signed-in officer does is always recorded, and so is every failed sign-in. FR-LOG-01 says "every attempt": please confirm this exception.
- **Widened on 2026-12-24 (M7 audit, A1, A3, B3, B5):** the limit now also counts attempts refused after the sign-in limit, and calls that a fault ended before anybody was named. An officer whose DSC is known is counted apart, so strangers cannot hide that officer's entries. Reaching the limit raises one alert for a flood. Please confirm it with D-59.

### [ ] D-57 · Court package (F8.1 to F8.3, F8.7) — 2026-12-23
- **Taken:** the Lab Manager and the case's present IO may export, only for a released case that is not on hold and that the Auditor has fully checked. The export is written in the audit log, not in the ledger (the SDS names no such ledger action).
- The person who checks gives two fingerprints from paper: the Auditor's key and the root certificate. The key also lies in the package and is used only if it has that fingerprint. FR-VER-01 says "never from the package"; this is read as met.
- Only the released reports are in the package. Other files are listed with their fingerprints. Only holds are printed as incidents, without the differences of other cases.
- The verifier checks signatures, order, roles, receipts, count and proofs. It does not repeat the checks of the content of each step; the Auditor made them on receipt.

### [ ] D-56 · The Auditor's screens (F6.14 with F6.11, F6.12) — 2026-12-23
- **Taken:** only the Auditor signs in on the Auditor server. The screens have their own address; their settings are optional, so that an installation without them still starts. The accounts there are set up apart from the main server.
- The two officers sign the differences too, as part of the content. The files of a held case are read every night. A file that no case names, or a store that cannot be read, raises an alert and holds nothing.
- The signing program takes a second allowed address, that of the Auditor server.
- The page says "Hash-chained ledger", not "Blockchain" as in the picture: no blockchain product is used.
- **Existing test extended:** the table of routes and roles (`matrix_test.go`) gets two rows; no existing row changed.

### [ ] D-55 · Admin account, encrypted backup, second copy of the files (F7.4, F7.7) — 2026-12-23
- **Super Admin's database account:** sees four numbers only: size of the database, connections, their limit, running time. The SDS gave it PostgreSQL's own monitoring role, but that role shows the commands of others, which can hold case data. So it is taken away.
- **Encrypted backup:** with a method of the Go standard library (HPKE, RFC 9180). The server holds only the key that locks. The key that opens stays offline with a named person. **If that key is lost, no backup can be opened.**
- **A changed, cut or renamed backup is refused.** **Limit:** a person with the locking key can make a false backup; it is found by the SHA-256 that each backup prints, when that number is kept away from the server and compared before a restore. The Auditor's check after a restore finds changed records, and changes of the audit log up to the newest signed checkpoint.
- **Second copy of the evidence files:** made every night, read back and compared. Nothing is replaced or removed. The Auditor looks at the second store too and raises an alert when a copy is missing for more than 36 hours.
- **A lost file is put back by hand,** so that somebody notices.
- **The nightly backup itself, its copy at another place and the restore drill** come with F9.2.

### [ ] D-54 · Hold, incident and release (F6.11, F6.12, F6.16) — 2026-12-22
- **Who decides a hold:** only the Auditor, from what it finds itself. A report of the main server alone gives an alert, not a hold.
- **How far a hold goes:** a changed case row or an older record holds that case. A changed user, or the newest record of the ledger, holds everything.
- **No new way into the main server:** it fetches the hold and restore records from the Auditor. The SDS had the Auditor send them.
- **Release:** the Auditor signs first, then the Lab Manager, both on the same text. It is refused while the difference is still there. The second signature may come days later.
- **Not as the SDS says, see Q15:** SDS §3.6 wants a hold of the whole ledger when the Auditor refuses a record. For now this raises an alert at once. No report can be released after it, because later records get no receipt.

### [ ] D-53 · Audit log, nightly file check and clock (F7.1 to F7.3, F6.10, F6.13) — 2026-12-22
- **Every request that acts, and every refused attempt, gives one entry.** Opening a case is logged too; if this entry cannot be written, the case is not shown.
- **Who reads the log:** nobody on the main server, whatever the role. It is read on the Auditor's own screens (F6.14).
- **Numbers without gaps:** a missing number shows that an entry was removed. **Limit:** someone who controls the main server can leave out an entry before it gets a number.
- **Nightly file check:** the Auditor reads the files itself, some each night, all within 30 days. It needs read-only access to the evidence storage.
- **Test changed:** one test wanted no entry after a refused attempt. The SRS wants one (FR-LOG-01). The test now asks for exactly one entry, marked refused, for each attempt.

### [ ] D-52 · Checks when a case is opened, released or downloaded (F6.8, F6.9) — 2026-12-22
- **Auditor switched off:** a case can still be opened, and the page says that the Auditor's copy was not compared. A release or a download is refused.
- **Wrong or false answer of the Auditor:** the case is not opened.
- **Second download:** refused for a few seconds, until the Auditor has confirmed the first one.
- **Old test replaced:** the one that expected release and download to be refused "until F6.8". Now a test shows that they are refused without the Auditor.

### [ ] D-51 · Rows are compared with the ledger before each action (S13, T7) — 2026-12-22
- **Rule:** before an action is saved, the rows of the case and of the users are compared with the ledger. If one was changed by hand, the action is refused and the row is not overwritten, so the trace stays.
- **Nine older tests change:** they changed a row by hand and then expected a correct action to be saved. Now they put the row back first. Every refusal in them stays. Test data that had a registration without rows now has its rows.
- **Hidden characters:** the two joiners are allowed only in a text with Hindi letters.

### [ ] D-50 · Live alert from the command log (F6.6) — 2026-12-22
- **Weak point, to be closed next:** the alert recognises a tool by its name, and a person can change that name. With the password of the application account and a renamed tool, reading or changing rows by hand raises no command alert. A change is still found by the 30-second comparison, but not a change that is changed back. **Chosen:** a change of case data that has no ledger record in the same transaction will also raise an alert. Reading by hand in this way stays unseen; the password must be protected.
- **Backup:** the nightly backup leaves out the table of open sign-ins, because no other account may read it.
- **Super Admin:** reading and routine care of the database are noted; anything else raises an alert.
- **New settings of the database** (times in UTC, messages in English, names of the log files) are required and stand in the installation guide.
- **Certificate:** the sending program uses the main server's certificate. So a person who controls the web program could send false log lines, but cannot remove an alert.
- **Two test cases changed, 2026-12-23:** both imitate the commands of the main server when a case is opened. The server now sends one command more, first, and the tests send it too. Without it the Auditor raises an alert, as it should.
- **At an update** the programs of the main server and of the Auditor must be replaced together.

### [ ] D-49 · How several officers sign one action (F5.9) — 2026-12-22
- **Time:** all officers sign the same content within 10 minutes of its preparation. After that they start again. The next officer must be told and be ready. The ledger's limit of 11 minutes is not changed. Correction to D-45: an officer can try again within 10 minutes, not 11.
- **Order:** the officers sign in a fixed order. Before the last signature nothing is in the ledger. The officer whose turn it is can refuse, and the first officer can withdraw.
- **Being asked to sign gives no access to the case,** only to the content that is to be signed.
- **Confirming a user change (D-46):** the second officer signs a text with the name, role, certificate and also whether the account is open or being closed.
- **Test removed:** the one that expected such actions to be refused "for now". Its own comment said that F5.9 replaces it. The new addresses were added to the table of every address with every role.

### [ ] D-48 · After the last security check of M4 — 2026-12-22
- **N1, a cancelled DSC found late:** the hourly check looks at each signature only once. If a list of cancelled DSCs arrives after that, an old signature is not checked again. **Chosen:** when the Auditor gets a new list, it checks every signature again. This must be done before M6 can pass.
- **N2, a "late" record:** the Auditor must also store an alert for it, not only the mark.
- **N3, hidden characters:** a text may hold no invisible character, except the two that Hindi needs. Without this, a correction could add only a character that nobody can see.

### [ ] D-47 · Choices made for the addresses behind the screens (F5.7) — 2026-12-22
- **How a case is checked on opening:** its rows are written again from the ledger into temporary tables and compared (ADR-020, Proposed). The application account needs one more right for this: temporary tables only.
- **Limits:** 100 waiting actions for one officer, 200 drafts for one IO, 20 GiB and one hour for one upload.
- **Files:** the same bytes sent again as another type of file are refused.
- **Words:** the Team Lead's tile reads "Cases in examination", because it counts cases and not items.
- **Draft PIN:** the encrypted PIN in a draft does not show its length either (as in D-43).

### [ ] D-46 · The second officer must see what is confirmed — 2026-12-22
- **Found in the trial run of F5.6:** when a second officer confirms a new user, the signing program shows only the number of the proposal, because the signed record holds nothing else.  **Chosen:** the confirmation will also hold the name, role and certificate fingerprint, and the server will refuse it if they differ from the proposal. Built with F5.9, before any real data. Until then the installation guide tells the officers to compare the number.
- **Smaller choices for the audit fixes (D-43):** a case year lies between 2000 and the present year; the time rule holds for the first users too; the make and model of a device may be in Hindi, the numbers may not.  **Undo cost:** low.

### [ ] D-45 · The web addresses behind the screens (F5.7) — 2026-12-22
- **Question:** some points are not in the documents.  **Chosen:**
  - **Two officers signing one action:** the documents do not say how the second officer sees and signs it. Until that is built (new row F5.9), the change of IO, the change of analyst after receipt, and corrections of what identifies a device cannot be made from the screens. Everything with one signature can.
  - The release and the download of a report stay closed until the checks before a release (F6.8) are built.
  - The Lab Manager and the Team Lead see every case; an IO the cases he or she has now; an analyst the cases with an item assigned to him or her now. Another officer's case and an unknown case give the same answer.
  - A refusal carries a fixed code and plain words, nothing internal.
  - A wrong signature does not use up the prepared action; the officer can try again within the 11 minutes.
  - The lock PIN can be replaced while the case is a draft, and is never sent back.
  - The history of a case shows each correction with the old value, the new value and the reason.  **Undo cost:** low.

### [ ] D-44 · First users and account set-up (F5.6) — 2026-12-22
- **Question:** the documents say who the first three users are and that each signs, but not how it is done.  **Chosen:**
  - One computer with a browser and the signing program, and each officer's token in turn. The server reads the certificate from the token; nobody types a fingerprint. The officers read it on the screen before they sign.
  - An interrupted installation goes on where it stopped. Once it is finished it can never be opened again.
  - Each officer sets the password alone, after proving who he or she is with the DSC. The authenticator secret is shown once, as text, and counts only after a correct code is entered. Nobody else learns either.
  - A password has at least 12 characters. Limits on attempts are as at sign-in (D-35).
  - These pages need no sign-in, because nobody has an account yet. They are listed apart from the two sign-in addresses.
  - During installation only the installers may be able to reach the server (installation guide §11). Anyone else with a valid DSC could disturb it, and it would have to be started again.  **Undo cost:** low.

### [ ] D-43 · Rules put right after the second security audit of M4 — 2026-12-22
- **A newer list of cancelled DSCs:** the two servers receive new lists at different moments. A record that names a list the Auditor does not have yet is stored and marked late, not refused. Refusing it would stop every later record of every officer. Everything else about the record is still checked.
- **Signed time:** more than 60 seconds in the future is refused. Up to 11 minutes in the past stays allowed.
- **Text:** a reason needs at least one visible letter or digit. Hidden characters that change the reading order are refused; those that Hindi needs are allowed. Serial number, UIN, UID and cloud ID take plain (ASCII) characters only.
- **Case number:** no leading zeros, a possible year.
- **Lock PIN:** its length can no longer be seen in the database. The record does not hold a fingerprint of the stored PIN, so nobody can prove later which PIN was stored; the SDS now says so.
- **Limit:** at most 500 items in one case.
- **Tests changed:** the Auditor's test for an unknown list now expects "late".  **Undo cost:** low before real data; the PIN format cannot be changed for rows already stored.

### [ ] D-42 · Checks before a release or download (F6.8, F6.9) — 2026-12-22
- **Question:** the SDS leaves some points open.  **Chosen:**
  - Before a release, every file that any record of the case names is read again and compared, older reports too. The Auditor must answer, and must have every record of the case. Any error stops the release.
  - The Auditor's answer is tied to the question by a one-time number, so an old answer cannot be used again.
  - The long reading is done before the ledger is locked. A file changed in the seconds between the check and the saving is caught by the officer's own comparison at download and by the nightly file check (F6.10), not by this check.
  - The alert "a record waits more than 5 minutes for the Auditor" is made on the main server, because the Auditor may be the one that is off. It is kept in the audit log until the alerts screen exists (F6.14).
  - The function that saves an action without these checks stays in the code for the other actions and for tests. The web addresses must use the checked one for all actions; the security audit of M5 checks this.  **Undo cost:** low.

### [ ] D-41 · Three rules put right after the second review of M4 — 2026-12-22
- **Change of analyst:** the present analyst signs only while he or she is an analyst. Before, someone who had become an administrator could still sign, against CLAUDE.md §6. The Team Lead now gives the reason instead.
- **Download of the report:** the IO may download it also after the case is closed. SDS §10.3 names no end, and a case with only uploaded files closes at once after release.
- **Corrections:** the rules table now says what SDS §3.5 says: only after acceptance, only an IO or the Lab Manager.
- **Tests changed, to follow the SDS:** the table test (no correction in "submitted" and "rejected", download in "closed"), and three tests that expected the older rule. New tests cover each rule.  **Undo cost:** low.

### [ ] D-40 · The live alert from the database's command log (F6.6) — 2026-12-22
- **Question:** SDS §6 judges a command by its account and the computer it came from only. Is that enough?  **Chosen:** stricter. An alert is also raised when a service account:
  - is used by hand with the `psql` program;
  - changes the structure of the database, takes another role or copies a table out (the main server's and the Auditor's accounts);
  - is refused a command for lack of right.
- Every use of the emergency account raises an alert, also during planned maintenance. A log that stops, or a log file that is removed, is an alert too.
- An alert keeps the time, account, computer, program and the shape of the command. All values in it are removed, so no password or name is kept.
- **Effect:** the checks by hand in installation guide §14.2 will raise alerts. The nightly backup would too, until its missing right is solved (guide §13).  **Undo cost:** low.

### [ ] D-39 · The regular checks of the Auditor (F6.3 to F6.5) — 2026-12-22
- **Question:** SDS §5.3 leaves some points open.  **Chosen:**
  - A difference in the main database does not stop the signed checkpoint, as §5.3 step 7 says. Only a fault in the Auditor's own copy does.
  - The same difference raises one alert, not one every 30 seconds. A changed difference, or the same one after a clean check, raises a new alert.
  - The 60 seconds without a comparison are counted from the last finished one, or from the start of the program.
  - The checks do not cover passwords, open sign-ins, lock PINs, stored files (F6.10), database rights (F6.6) or the clock (F6.13).
  **Undo cost:** low.

### [ ] D-38 · The server program (F5.5) — 2026-12-22
- **Question:** the documents leave some points of the installation open.  **Chosen:**
  - One configuration file, readable by its owner only. Every entry is required; a wrong or unknown one is refused and named, without showing any password.
  - Sign-in needs a current list of cancelled DSCs, as signing does (Q9). New lists put in the folder are used without a restart; a broken or older list never replaces a good one.
  - The server does not start if the database is not up to date or the ledger check fails.
  - If the Auditor cannot be reached, the server goes on and says so in its log.
  - Browsers connect with TLS 1.3 only. The pages may call nothing but the server and the signing program on the officer's own computer.
- **Tests changed:** two sign-in tests now store a list first, because sign-in needs one. No check in them changed.  **Undo cost:** low.

### [ ] D-37 · Corrections (F1.7) — 2026-12-22
- **Question:** SDS §3.5 names the groups and the signers, but not each field.  **Chosen:**
  - Only the latest registration and the acceptance can be corrected, field by field (list in Q8). A value is replaced; none is added or removed.
  - The new value passes the same check as the first one. The same value again is refused.
  - A correction is corrected by a new one that names the first block again. The latest counts.
  - Only the officer who signed the first block corrects it. After a change of IO nobody can correct the registration: the old IO has lost the case and the new one did not sign it.
  - For identity fields the officer signs first and any active Lab Manager second.
- **Tests changed:** two tests that wanted corrections refused as "not built" are removed, because corrections are being built. New tests cover the refusals.  **Undo cost:** low.

### [ ] D-36 · A test changed for the lock PIN (F4.16) — 2026-12-22
- **Question:** one older test wanted a PIN reveal on a closed case refused as "out of order" by the general save function. D-33 says that function refuses every reveal by name.  **Chosen:** the test now sends the reveal to `RevealSecret`, the only function that may save one, and still wants "out of order", no block and no PIN. Nothing was loosened.  **Undo cost:** none.
- **Also:** one block may give items of two absent analysts to a new one with one reason, because the same officers sign.

### [ ] D-35 · Sign-in: limits and the permanent record — 2026-12-22
- **Question:** SDS §12 asks for limits on wrong attempts and gives no numbers.  **Chosen:**
  - 5 failures in 15 minutes for one user, and 20 for one address.
  - An attempt signed with the officer's own DSC token is not stopped by these counts, so nobody without the token can keep an officer out. It has a count of its own: 5 failures in 15 minutes.
  - Every refusal gives the same answer, and every attempt is recorded. A request that is not a proper attempt (from another web site, too large, not readable) is refused and not recorded, so that a flood of them cannot fill the ledger. An unknown user ID is recorded as "unknown", because people sometimes type a password there.
  - Every sign-in gets a permanent number that is never changed or removed. A download or a comment carries that number in its block.
  **Undo cost:** low (numbers in the code).

### [ ] D-34 · What the Auditor checks before it stores a block (F6.2) — 2026-12-22
- **Question:** SDS §3.6 leaves some cases open.  **Chosen:**
  - The Auditor uses only its own blocks, its own root certificates and its own revocation lists. It does not check that a file named in a block is really in the store, because it has no file store; the nightly file check (F6.10) does that.
  - A block that waited because the Auditor could not be reached is stored and marked "late". Differences of up to 60 seconds are not late.
  - A certificate withdrawn before the block was saved: refused. Withdrawn between saving and receipt: stored and marked late.
  - The main server's clock is sent with each block. If it is missing, the block is stored and marked late.
  **Not decided:** how new revocation lists reach the Auditor server; a feature must be added for it.  **Undo cost:** low.

### [ ] D-33 · Resubmission, change of analyst and the lock PIN (F4.14 to F4.16) — 2026-12-22
- **Question:** the SDS leaves some points open.  **Chosen:**
  - **Lock PIN:** it belongs to one version of the registration. When a rejected case is sent again, the IO types the PIN again. An older PIN is never shown, so a wrong PIN can be corrected, and an item number used for another device cannot show the first device's PIN.
  - **Removed item:** an item left out of the new version keeps its row, with the status "removed". Its number in other letter case is refused.
  - **Change of analyst:** once an item has been received by anyone, every later change needs the Team Lead, the present analyst and the new analyst, or a reason why the present one cannot sign. Only the Team Lead can start a change.
  - **Showing a PIN:** the block is saved first. If the PIN then cannot be decrypted, the block stays and the analyst is told that nothing was shown.
  **Undo cost:** low before the pilot; the PIN rule changes a table.

### [ ] D-32 · The two servers accept only each other's certificate (ADR-019) — 2026-12-22
- **Question:** the SDS asks for TLS with both sides verified, and names no certificate authority.  **Chosen:** each server holds the fingerprint of the other's certificate and accepts no other. The receipts are signed with ECDSA P-256. The Auditor's database account is `cms_auditor`.  **Why:** there are only two ends, and no authority key that could be misused.  **Undo cost:** low; but a renewed certificate must be entered on the other server first, or the feed stops.

### [ ] D-31 · How the signing program behaves where the documents are silent — 2026-12-22
- **Question:** building F2.5 and F2.6, the SDS leaves some points open.  **Chosen:**
  - The sign-in challenge has a form of its own, so a sign-in can never be turned into a signed action, or the other way round.
  - The 30 idle minutes count only what the signing program sees: its own window, and requests to sign or pick a file. Reading case pages does not count, so the token may lock a little earlier than the SDS says. The officer stays signed in and types the PIN again.
  - For an action that adds files (registration, acceptance, receipt, imaging, report, re-seal), every fingerprint must belong to a file the officer picked in this sitting. A review, a release and a mismatch only show their fingerprints, because the officer does not hold those files. SDS §11 read word for word would refuse them; it will be reworded.
  - Only the first officer who signs may sign in one sitting.
  - F2.5 cannot be finished before M6: receipts and the 5-minute warning need the Auditor server.
  **Undo cost:** low.

### [ ] D-30 · Motion on the screens without a library — 2026-12-22
- **Question:** you asked for the SANGRAH animations here, and some more, from a trusted source, without slowing the screens.  **Chosen:** your own SANGRAH code is the source; it is plain CSS and small browser features. The extra ones (page change, timeline drawing) use web standards built into the browser. No library was added.  **Why:** nothing extra to download or to keep safe, and it works offline. If you later want drag or physics effects, Motion (`motion`, MIT licence) would be the library to consider; it needs an ADR. Rules: `docs/04-ui/ui-spec.md` §6.  **Undo cost:** low (one CSS section).

### [ ] D-29 · Rules made stricter after the M4 reviews — 2026-12-22
- **Question:** the reviews (B1–B5, S1–S13) found gaps that the earlier decisions D-16, D-23, D-26 and D-27 had left or caused.  **Chosen:**
  - **Approval names what it approves** (changes D-23): `review.approved` lists every item with its report's fingerprint, or `not_examined`, in the same form as the release.
  - **Old signatures are refused:** the signed time may not be earlier than the case's last block, nor more than 11 minutes from the time of saving (SDS §3.6).
  - **"Not examined" items need an end** (changes D-16 and D-27, answers Q3): FR-WF-14 closes a case only when every item is returned or kept. So a "Not examined" item is re-sealed and returned, or kept, like any other. The SDS drawing said otherwise; the SRS wins.
  - **Items can be assigned until release,** not only before the first receipt.
  - **Own work, wider:** the analyst who signed a mismatch may not later sign "Not examined" for it. The officer who registered the case, or was its IO, may not accept, reject, review or release it. This matters only after a change of role.
  - **Seal numbers:** letters, digits and `- / . _` only; "different" ignores letter case; a new seal number may be used once in a case.
  - **Report and log** of one item must be different files.
  - **Unbuilt actions are refused:** resubmission, change of analyst, corrections and PIN reveal (F4.14–F4.16, F1.7).
  - **Tests changed on purpose:** those that pinned the empty approval, and those where "Not examined" counted as an end after release. One test recorded a download that listed one of two released items; it now lists both.
  **Undo cost:** low before go-live.

### [ ] D-28 · Change of IO and re-sealing by another analyst — 2026-12-16
- **Question:** building F4.13, the SDS names the signers and "the reason", but no shapes or rules.  **Chosen:**
  - `item.reseal_assigned`: the Team Lead names one active analyst for one or more items of the case, with a reason per item, only at the re-seal step. The item's analyst column is not changed; the ledger records who may re-seal. The latest naming wins.
  - `case.io_changed`: one block signed by the Lab Manager first and the new IO second, over the same content, with the reason. Allowed in every state except closed. The latest change wins; a change back to a former IO is allowed.
  - "The old IO loses access" is enforced for the signed return (`items.returned`). Session actions such as comments and report downloads do not yet check the IO; that comes with the screens and access checks (FR-AUTH-03).
  - Not decided: naming the analyst the item already has, or changing to the current IO. Both are accepted as written.
  **Undo cost:** low.

### [ ] D-27 · Return to the IO and closing the case — 2026-12-16
- **Question:** building F4.12, FR-WF-14 says the IO signs for each returned item and the case closes when every item is returned or kept; the details are not given.  **Chosen:**
  - Only the officer who registered the case may sign the return (`ErrNotIO`). A change of IO is F4.13 and will extend this.
  - The block names each item with the seal number the IO sees, and who handed the items over. The seal number must equal the new seal from the re-seal block in the ledger; otherwise the return is refused. No condition or "received by" field is recorded on return.
  - The case closes in the block where nothing is left to return: every item returned, kept or not examined. So a case whose items are all kept closes when the last item is kept, with no return block. This changed one F4.1 test expectation (`next_test.go`, all kept gave "resealed", now "closed"); the spec wins.
  - **Gap:** a released case whose items are all "not examined", with none kept, has no action left and stays released. **You decide:** whether the release should close such a case.
  **Undo cost:** low.

### [ ] D-26 · Re-seal and keeping — 2026-12-16
- **Question:** building F4.11, SDS row 11 names the re-seal fields but not their rules.  **Chosen:**
  - The analyst assigned to the item (from the ledger) re-seals it in one block, which may cover several of their items: a new seal number, a photograph of the seal impression and the condition with at least one photograph (all photographs stored files). The seal impression is kept in the block only (no column).
  - The new seal number must differ from the one at registration (the old seal was broken to examine the item).
  - The Lab Manager may sign "kept" with a reason per item (`item.kept`, step 11).
  - **Differs from the SDS:** the SDS says uploaded files "become Kept on release, with no action". The state machine does not do that yet: an uploaded file cannot be re-sealed, so the Lab Manager signs "kept" for it before the case can move on. Nothing is lost; to follow the SDS exactly, the release would move uploaded files to kept. **You decide.**
  **Undo cost:** low.

### [ ] D-25 · Holds as seen by the workflow — 2026-12-15
- **Question:** building F4.10, placing and releasing holds belongs to the Auditor (M6), but the workflow must already refuse actions on a held case.  **Chosen:** the hold is read from the case's ledger blocks (`hold.placed`, `incident.restored`, `hold.released`, SDS 7 and 10.3). While held, every workflow action is refused (comments and report downloads too: SDS 10.3 says "every action except the three hold actions"); a restore does not lift the hold; a release needs two signatures by two different people. The workflow never writes hold blocks itself. **Limit, blocking for M6:** the release is checked here only by its shape; M6 must check the incident record and that the signers are the Auditor and the Lab Manager with valid signatures (noted in `phases/P1-mvp/M6-auditor.md`). No hold column in `cases` (SDS 2.1).  **Undo cost:** low.

### [ ] D-24 · What the release holds — 2026-12-15
- **Question:** building F4.9, FR-WF-08 says all item reports are released to the IO "as one case report"; no document names a combined file.  **Chosen:** the case report is the set of item reports. One `report.released` block lists every item of the case once: a reported item with the fingerprint of its latest signed report (an older report, for example one replaced after a return, is refused); an item "Not examined" with a `not_examined: true` marker. Items stay "reported" until re-seal (F4.11). **You decide:** whether a single combined case-report file (for example a PDF) is wanted; it would be added as one more stored file in the release block.  **Undo cost:** low before go-live.

### [ ] D-23 · Reviews, returns and self-review — 2026-12-15
- **Question:** building F4.8, the SRS says no one reviews their own work (FR-WF-11) but roles never overlap, and the review blocks' fields are not given.  **Chosen:**
  - Self-review can only happen when a person's role changes during a case (two-person role change). It is read from the ledger: anyone who signed a report in the case may not do its technical review; anyone who signed a report or a technical review (approve or return) may not do its final review or release.
  - Approve holds no data. A return (technical or final) names the items and one reason per item; those items go back to the analyst ("verified") and the technical review is done again.
  - Final approval is the release (F4.9), which already carries the self-review check.
  **Undo cost:** low.

### [ ] D-22 · What a report block holds — 2026-12-15
- **Question:** building F4.7, SDS 10.3 names "tool and version" but not the block's shape.  **Chosen:** one `report.signed` block may report several items of the signing analyst, one entry per item: the report file and the tool's log file (each `{alg, sha256}` and a stored file), one tool name and one tool version. No findings or summary field (the report file holds them). No `reports` table yet: the report's file is found from its block. **You decide:** whether several tools per item are needed, and whether P1 needs the SDS `reports` table (for the case report, FR-WF-08, and the M5 screens).  **Undo cost:** low before go-live.

### [ ] D-21 · "Not examined" block — 2026-12-15
- **Question:** building F4.6, the SRS/SDS say only that the Lab Manager signs "Not examined" with "the reason".  **Chosen:** one block may cover several items in mismatch, with one reason per item (`reasons: [{mark, reason}]`); it does not point back to the mismatch block (the state machine already requires the item to be in "mismatch"). Only the Lab Manager signs; an item "Not examined" counts as finished for the technical review (FR-WF-12, FR-WF-17).  **Undo cost:** low (one parser).

### [ ] D-20 · Receipt, imaging and mismatch details — 2026-12-15
- **Question:** building F4.5, SDS §10 gives the steps but not the block fields.  **Chosen:**
  - "Refused and flagged" (SDS 10.3): a receipt or imaging whose seal number or fingerprint does not match is refused, nothing is saved; the analyst then signs `item.mismatch`, which records the registered and the found values and puts the item in "mismatch".
  - A broken seal with the right number is recorded, not refused (as D-17).
  - The registered seal and fingerprint are read from the signed registration block, not from the working tables. Registration has no field for an uploaded file's fingerprint, so it is taken from the case document of kind `other` whose mark is the item's mark. **Check this:** a dedicated per-item fingerprint field at registration would be clearer.
  - "Upload" (one-signature receipt with fingerprint) only for items of type `digital_files`, and always for them.
  - Imaging records the image fingerprint and the verification fingerprint, each with its algorithm name; tool and version come with the report (FR-WF-06).
  - Only the analyst named in the latest assignment block may receive, image or flag the item; the working table's analyst column is not trusted.
  **Undo cost:** low before go-live.

### [ ] D-19 · Assigning analysts: block shape and the one-click rule — 2026-12-15
- **Question:** building F4.4, FR-WF-04 says one click may cover items of several cases, one block per case; the docs do not say what happens when one case in the click is refused, nor the block's shape.  **Chosen:**
  - One `items.assigned` block per case lists the item marks and, beside them, one `{mark, analyst}` per item, so items of one case can go to different analysts in one block.
  - Each analyst named must be an active analyst at that block (refused otherwise).
  - One click is all-or-nothing: if any case in it is refused, no block is saved for any case (`workflow.ApplyAll`, new `ledger.AppendAllChecked`). Two blocks for one case in one click are refused; the signing program merges a case's items into one block.
  - The item row gets `status = assigned` and its analyst; the case row moves to `assigned` once every item is assigned.
  **Undo cost:** low; per-case partial saves would change two tests.

### [ ] D-18 · Priorities and case status in the working tables — 2026-12-15
- **Question:** building F4.3, the docs say only that the IO's priority is "kept and shown beside" the Lab Manager's.  **Chosen:** the queue sorts by the approved priority when there is one, else the requested one (built in F3.3). Acceptance and rejection also set `cases.status` to `accepted` / `rejected`, because the queue filters on it. **Check this:** the table calls a new case `registered` while the state machine calls it `submitted` — an existing naming mismatch, harmless but worth aligning. If a case's working row is missing, Apply still saves the block and writes no row; the rebuild recreates the rows from the ledger.  **Undo cost:** low.

### [ ] D-17 · What the acceptance block holds — 2026-12-15
- **Question:** building F4.2, the docs do not list the acceptance fields.  **Chosen:**
  - Checks are for the whole case: seals intact, documents present, condition as described (yes/no each), optional notes. A "no" is recorded, not refused.
  - Handed over by / received by: a name, with optional rank and ID.
  - The accept block holds only the Lab Manager's priority; the IO's requested priority stays in the registration block and both are shown side by side (FR-WF-03).
  - Condition on arrival (SDS 10.3, FR-ITEM-06): every item of the case exactly once, in the same form as the condition at seizure, each photograph a stored file. Written into `items.condition_arrived` by F4.3.
  - A reject holds only the reason (SDS 10.3).
  - A missing Part A is shown at acceptance but not recorded in the block (FR-CRT-03 says "shown").
  - Roles per action follow SDS 10.3; comments and corrections stay open to any role until the features that know the case's officers.
  **Undo cost:** low before go-live.

### [ ] D-16 · Workflow transitions the SDS does not spell out — 2026-12-15
- **Question:** building F4.1, SDS §10 left gaps in the 12-step state machine.  **Chosen** (the reading that refuses more):
  - A fingerprint mismatch puts the item in a "mismatch" state; it counts as finished only once the Lab Manager signs "Not examined" (FR-WF-17).
  - An uploaded file goes from assigned straight to verified on receipt (`data.upload`); a device goes assigned → received → verified.
  - The case moves only along the SDS 10.2 arrows, one step per block. Technical review starts once every item is reported or "Not examined"; re-sealed and closed count "Not examined" items as done (otherwise such a case could never close — **check this with the lab**).
  - The report download is allowed only after release; a correction is refused from release onward; a change of IO is allowed in every state except closed; comments in every state.
  - A lock PIN can be revealed only for an item that is received or verified.
  - The action names and the `data.items` / `data.upload` keys of action blocks are fixed by these tests.
  - Every action needs an active user whose registered role matches the block's role. Which role may take which action is added from F4.2.
  **Undo cost:** low before go-live (one rules table in `server/internal/workflow/state.go`).

### [ ] D-15 · What happens when a broken block is found in the ledger — 2026-12-15
- **Question:** M3 re-audit R3: since the S2 fix every user change checks the whole chain, so one bad row (inserted by someone with database insert rights) stops all user changes, while case blocks can still be added after it and can never be rebuilt. No document says how the system recovers.  **Chosen for now:** nothing is changed automatically; the ledger is never edited. The system stops on a broken chain (it refuses user changes and rebuilds), which is the safe side: a broken chain is an incident, to be handled by the Auditor's hold and two-person release (M6). **Planned:** `AppendChecked` will check the last block before adding one and refuse every new block while it is broken (R3/R4), so case blocks also stop. **You decide:** the recovery procedure (who investigates, how the ledger is restored from the Auditor's copy or a backup).  **Undo cost:** low; it is a procedure, not data.

### [ ] D-14 · Optional fields are left out, never sent as empty (null) — 2026-12-15
- **Question:** found while building F3.10: the ledger's canonical form refuses `null` (so a block's bytes have one form only), but the case, document and item checks built in F3.2–F3.8 expected optional fields as `null`. A real block could never have passed them.  **Chosen:** an optional field with no value is left out of the block; an explicit `null` is refused; required fields must be present. The ledger rule is unchanged (it is also what the Auditor and the offline verifier check).  **Effect:** the F3.2–F3.8 tests were changed to this rule (optional key missing → accepted; `null` → refused); every other rule is unchanged.  **Undo cost:** low before go-live.

### [ ] D-13 · Case reference format — 2026-12-15
- **Question:** no document defines the laboratory's case reference; the examples are "311/2026" and "318/2026".  **Chosen:** 1 to 6 digits, a slash, then the 4-digit year (e.g. `311/2026`). Strict, so look-alike characters cannot make two references that read the same.  **Undo cost:** low before go-live; a wider format can be allowed later, a narrower one cannot.

### [ ] D-12 · Evidence item details the docs do not define — 2026-12-15
- **Question:** the SRS names the 8 item types and their fields, but no document gives the type codes, the mark format, the per-type fields or which device fields are required.  **Chosen:** type codes `mobile`, `computer`, `storage_media`, `cctv`, `drone`, `sim`, `digital_files`, `online_account`; mark 1–32 characters of letters, digits and `/ . _ -`, unique in the case even ignoring capitals; make and model required for the five physical device types; IMEI 15 digits with a valid check digit; MAC as six hex pairs; per-type fields as a short list of named text values (no fixed list yet); condition at seizure needs at least one photograph; seizure time with its time zone, stored in UTC. Any field named like a PIN, password or pattern is refused, so a lock code can never reach a block (FR-ITEM-05).  **Also:** F3.6, F3.7 and F3.8 are built as one change, because they are fields of the same item record.  **Undo cost:** low before go-live.

### [ ] D-11 · How long a sign-in session lasts on the server — 2026-12-15
- **Question:** security audit S3: sessions never expired. The docs say the sign-in ends on sign-out or token removal (FR-AUTH-05), and that a 30-minute token idle lock keeps the officer signed in, but give no server limit.  **Chosen:** a session ends 12 hours after sign-in, or after 2 hours with no request, whichever is first. Both are constants in `server/internal/auth/session.go`.  **Undo cost:** low (two constants).

### [ ] D-10 · May the person being changed sign one step of their own change? — 2026-12-15
- **Question:** code review N5. The spec does not forbid the user being changed (e.g. an Auditor being promoted) from confirming their own change, or the same certificate being registered to two users.  **Chosen for now:** not yet refused; recorded here. **Recommended:** refuse both (the target may sign neither step; a certificate fingerprint may belong to only one user).  **Undo cost:** low.

### [ ] D-9 · How the first users are created at installation — 2026-12-15 (tightened after code review B1/N4 and security audit S1/S8)
- **Question:** the two-person rule (FR-ADM-04) needs a Super Admin and a Lab Manager before anyone can be added. The docs do not say how the first ones are made.
- **Chosen:** installation lasts until there is at least one active Super Admin, one active Lab Manager and one active Auditor. During it, each signer must be named, with the same role, by an installation proposal, and signs with the certificate named there. Only the Super Admin and the Lab Manager may propose their own record, and only during installation. A user ID may be named by only one installation proposal, and one certificate may belong to only one user. Every step is DSC-signed and checked at saving and again on rebuild. Example: Super Admin proposes self; Lab Manager proposes self; Super Admin proposes the Auditor; Lab Manager confirms the Auditor; the Auditor confirms the Super Admin and the Lab Manager (installation ends).
- **After installation:** every signer must be an active user with the role they claim, and a proposal can be confirmed only while its proposer is active and still holds a role allowed to propose that change. Open installation proposals from anyone who never became active cannot be confirmed. During installation only Super Admin, Lab Manager and Auditor records may be proposed, and installation cannot end while anyone who proposed or confirmed one of its records is not an active user (security re-audit R1).
- **Stalled installation (re-audit R5):** a mistake or an outsider's block can leave installation unable to end (it fails closed). Then the ledger is discarded and installation done again, before go-live. Run installation with only the installers able to reach the server.
- **Risk:** whoever holds the first three certificates creates the first accounts, so installation must be done with the officers present and the first blocks checked by the Auditor.  **Undo cost:** low before go-live.

### [ ] D-8 · Which signing program on the officer's computer — 2026-12-15  ⚠ needs your decision
- **Question:** how the browser reaches the DSC USB token (ADR-004 left this open).  **Proposed:** our own small Go program `cms-signer` using the token's PKCS#11 driver, with its own window that shows what is signed ([ADR-017](docs/02-architecture/adr/ADR-017-signing-program.md), options compared there). Needs a PKCS#11 binding (new dependency).  **Update 2026-12-22:** accepted under your general approval, so F2.5, F2.6 and the sign-in endpoint are being built. Confirm it in Q1.  **Undo cost:** high once officers have it installed.

### [ ] D-7 · Password hash dependency: Argon2id from golang.org/x/crypto — 2026-12-15
- **Question:** NFR-SEC-01 needs a memory-hard password hash; Go's standard library has none.  **Chosen:** `golang.org/x/crypto/argon2` v0.61.0 (Go project's own library), [ADR-016](docs/02-architecture/adr/ADR-016-password-hash.md), status Proposed. It needs Go 1.26, so the module now says `go 1.26.0`.  **Why:** writing a password hash ourselves is not allowed (CLAUDE.md §5); x/crypto is the standard choice. Newest release taken for its security fixes.  **Undo cost:** low (one file; stored hashes name their algorithm).

### [ ] D-6 · `project` and corrections are built with the first actions — 2026-12-15
- **Question:** M1 lists F1.6 (`project(blocks) → rows`) and F1.7 (corrections), but no action or working-copy table exists yet; they come with M2 (users) and M3 (cases).  **Chosen:** F1.6 is built together with M2 F2.8 (the user blocks) and extended in M3; F1.7 after M3/M4. Marked ⛔ in M1 with the reason; notes added to M2 and M3.  **Why:** building them now would mean designing M2–M4's tables and actions early, inside the ledger module (no speculative code, CLAUDE.md §5).  **Undo cost:** low.

### [ ] D-5 · A Merkle proof does not by itself fix the tree size — 2026-12-15
- **Question:** the test-writer's tests expected any wrong tree size to fail verification. The executor showed that, by RFC 9162, a proof binds the size only through the shape of its path: e.g. leaf 6's proof for size 11 also verifies for sizes 10, 12, 16 against the same root.  **Chosen:** follow the RFC (spec wins, CLAUDE.md §4). The orchestrator changed the two "wrong size" sub-cases to: every size whose proof has another length must be refused. The size is bound by the Auditor's signed checkpoint (size, root, signature, SDS §2.5), which the checks (M6) must compare.  **Why:** no correct verifier can pass the original cases; the safety comes from the signed size.  **Undo cost:** low.

### [ ] D-4 · Every envelope names its kind — 2026-12-15
- **Question:** SDS §3.2 shows `"kind":"session"` for a session action but no kind in the DSC example.  **Chosen:** every envelope carries `"kind"`: `"dsc"` or `"session"`, inside the hashed bytes.  **Why:** the Auditor must refuse a session block for a DSC action (§3.6 step 4); an explicit kind in every block cannot be confused by a missing key.  **Undo cost:** low now, high once real blocks exist.

### [ ] D-3 · Super Admin's database account cannot connect to the system's database — 2026-12-15
- **Question:** SDS §2.7 gives the Super Admin's account `pg_monitor` and no rights on any table. Should it be allowed to connect to the system's database at all?  **Chosen:** no. `CONNECT` on the system's database is granted only to `cms_app`, `cms_auditor_ro`, `cms_backup` and `cms_emergency`; health figures are read through the `postgres` database, which sees the same server-wide views.  **Why:** least access; no table, function or sequence of the system can be reached even if a grant is later made to `PUBLIC` by mistake.  **Undo cost:** low (one `GRANT CONNECT`).

### [ ] D-2 · Who writes the M0 set-up code — 2026-12-15
- **Question:** CLAUDE.md §2 gives production code to the executor agent.  **Chosen:** for M0 (project set-up, no business logic) the orchestrator wrote the files directly, still test first; business features from M1 on go through test-writer → executor.  **Why:** set-up files are small and mechanical; briefing two agents costs more than the change.  **Undo cost:** low.

---

## Module reviews
<!-- Template: ### <module> — code review: PASS/FAIL, security audit: PASS/FAIL
- Findings fixed (commit): …   Findings left open: …   Full record: docs/08-reviews/<file> -->

### [ ] M5 F5.34 to F5.38 and M10 F10.10 (steps, search index, Attach, demo button) — code review: one blocking finding, fixed; security audit: passed, three smaller findings fixed (2026-12-31)
- **Blocking:** a file that was changed or removed while it was sent was taken for a lost connection, and the page waited without end.
- **Changed by the audit:** the court papers and the receipt say that this system never received the image of an item. A package exported before fails in the newer verifier.
- **Open for you:** D-90, a disk image of more than about 1 TB.
- **Full record:** [`docs/08-reviews/M5-attach-and-steps.md`](docs/08-reviews/M5-attach-and-steps.md)

### [ ] M5 F5.21 to F5.33 (look, search, filters) — code review: three blocking findings, fixed; security audit: passed, six smaller findings fixed (2026-12-29)
- **Blocking:** a filter could hide a case on hold without a word, and three lists of the Team Lead did not get the hold from the server at all; a table printed with a filter did not say so; words of the search stayed for the next officer.
- **Full record:** [`docs/08-reviews/M5-look-and-search.md`](docs/08-reviews/M5-look-and-search.md)

### [ ] Whole system (E.3) — code review: passed; security audit: two blocking findings, fixed (2026-12-26)
- **Blocking:** E1 and E2 together: a command hidden in a maintenance window could weaken the add-only protection of `sign_ins` and `files` unseen.
- **Not done:** the fixes were not audited a second time by the security-auditor.
- **Full record:** [`docs/08-reviews/E-whole-system.md`](docs/08-reviews/E-whole-system.md)

### [ ] Features added after the module reviews — code review: four blocking findings, fixed; security audit: two blocking findings, fixed (2026-12-26)
- **Blocking:** A1, a replaced analyst could review a reopened case; A2, a lawful erasure after a hold that ended by itself was taken for missing files; B1, the demo used the upload folder of the real system; B2, a receipt said "corrected afterwards" of an earlier correction.
- **Security audit:** S1, a stolen Auditor key could bring in a foreign key; S2, the restore drill passed a backup rewritten with a foreign key. Both were in the new change of the Auditor's key, before it was merged.
- **Full record:** [`docs/08-reviews/added-features.md`](docs/08-reviews/added-features.md)

### [ ] M8 Court package (F8.1–F8.7) — code review: three blocking findings, fixed; security audit: one blocking finding, fixed (2026-12-24)
- **Blocking:** B1, a good package failed when a token did not hold the root certificate; B2, a ZIP file with hidden content passed; B3, the hold without an end, the same as in M6. **Security audit:** A1, a list that covers only some certificates of an authority made cancelled DSCs good again. No changed package was found that passes the check.
- **Full record:** [`docs/08-reviews/M8-court-package.md`](docs/08-reviews/M8-court-package.md)

### [ ] M6 Auditor (F6.1–F6.16) — code review: four blocking findings, fixed; security audit: three blocking findings, fixed (2026-12-24)
- **Blocking:** B1 to B4, all about holds: one that looks finished and is not, two that come without need, and one record that stops the others.
- **Full record:** [`docs/08-reviews/M6-auditor.md`](docs/08-reviews/M6-auditor.md)

### [ ] M7 Admin limits (F7.1–F7.7, with F9.2) — code review: one blocking finding, fixed; security audit: three blocking findings in the audit log, fixed → PASS (2026-12-24)
- **Blocking:** B1, a full check could raise a false alarm and hold the whole ledger with no way to release it. Looking for the same fault elsewhere found two more, fixed too: one could have allowed a release while a difference was still there.
- **Full record:** [`docs/08-reviews/M7-admin-limits.md`](docs/08-reviews/M7-admin-limits.md)

### [ ] M4 Workflow (F4.1–F4.16, with F1.6 and F1.7) — second code review: one blocking finding, fixed; second security audit: one blocking finding (T1), fixed; check of the fixes: PASS (2026-12-22)
- **Main cause:** six actions were open in the state machine with nothing checking them, so wrong roles, other people's cases and forged blocks got through. F4.4 had been marked done without the change of analyst, and F4.2 without the resubmission. Both are now features of their own.
- **Blocking:** B1–B5 and S1–S5. **Full record:** [`docs/08-reviews/M4-workflow.md`](docs/08-reviews/M4-workflow.md)

### [ ] M3 Intake (F3.1–F3.10) — code review: FAIL → fixed, security audit: FAIL → fixed → PASS (re-audit of 6a58ed0)
- **Findings fixed (commit):** B1 forged case block with NULL columns skipped the signature check; B2 roles taken from unchecked user blocks; N1, N2, N3, N5, N7 (`fix(cases): close M3 review B1, B2, N1–N3, N5, N7`). New API `users.VerifiedHistory` / `History.At`; migration 0012.
- **Findings left open:** N4 (Seal ignores lock_held), N6 (photograph fingerprints lack an algorithm name), N8 (media-type mismatch, mutable AllowedTypes), N9 (Rebuild relies on the Auditor's chain check), N10 (duplicated test PKI). Full record: `docs/08-reviews/M3-intake.md`.
- **Security audit:** FAIL. Blocking: S1 (a `files` row added first can point a fingerprint at another file; `Open` never re-hashes; includes N8) — fixed, S2 (Rebuild has no chain check: `n`, `prev`, `code`, `action_id` are not checked; includes N9) — fixed, S3 (photograph fingerprints have no algorithm name; was N6) — fixed. Orchestrator note: in `audit_s3_test.go` the "alg not text" case uses `int64(256)` (the ledger accepts only int64 numbers) and the "alg null" case stops at the ledger, which refuses null content before Register or Project can see it (D-14). Non-blocking: S4 (Reveal must run inside AppendChecked in M4), S5–S10. Fixed in 036eaf9 (S3), a9df249 (S1), 6a58ed0 (S2).
- **Re-audit:** PASS. New non-blocking: R1 (`Open` reader checks the hash only at EOF; a read by length then Close does not check) — fixed in `fix(storage): closing a file checks the rest of it (M3 re-audit R1)`, R2 (a row with the right path but wrong size or type stays; Register only checks the row exists), R3 (one bad row stops all user changes; see D-15), R4 (Save hashes the whole ledger under the lock; Rebuild checks the chain twice).

### [ ] M6 (F6.17, F6.18) — review and audit: all 12 findings fixed; M6 is closed (2026-12-24)
- **Blocking, fixed:** W1 to W3. After a maintenance window an alert could stay silent, an old check could close the window, and a window could miss its place in the ledger.
- **Full record:** [`docs/08-reviews/M6-auditor.md`](docs/08-reviews/M6-auditor.md), last part

### [ ] M2 (F2.1–F2.9) — security audit: S1 accepted as a risk (Q40), the others fixed (2026-12-26)
- **Open by choice:** the Super Admin and the Lab Manager together can take over the Auditor's account. An alert is raised on the Auditor server; whoever has taken over the account can read it too.
- **Full record:** [`docs/08-reviews/M2-identity.md`](docs/08-reviews/M2-identity.md), last part

### [ ] M9 (F9.1, F9.2, F9.4, F9.5) — code review: all 11 findings fixed (2026-12-24); security audit: one blocking and 14 other findings, fixed (2026-12-26)
- **Blocking, fixed:** C1, `cms-server put-back` could record a file with size 0 for good although the second store holds it. It now refuses first.
- **Full record:** [`docs/08-reviews/M9-operations.md`](docs/08-reviews/M9-operations.md)

### [ ] M10 (F10.1–F10.4) — code review: all 9 findings fixed; security audit passed, its 8 smaller findings fixed (2026-12-24)
- **Blocking:** C1, a genuine court package can fail its check after an appointment of an acting officer was ended early.
- **Check this:** C2. The analyst named only for re-sealing no longer gets the right to sign the amended report. See Q26 (b).
- **Full record:** [`docs/08-reviews/M10-lab-processes.md`](docs/08-reviews/M10-lab-processes.md)

### [ ] M5 Screens (F5.1–F5.9) — code review: all 24 findings fixed; security audit passed, its 8 smaller findings fixed (2026-12-24)
- **Blocking:** the device PIN of another draft could be stored (C1); an analyst with more than one item often cannot reveal a PIN (C2); a form changed during signing showed nothing although the earlier text was saved (C3); a Part A certificate could be signed for the wrong item (C4).
- **Full record:** [`docs/08-reviews/M5-screens.md`](docs/08-reviews/M5-screens.md)

### [ ] M11 Retention (F11.1, F11.2) — code review: all 12 findings fixed; security audit: one blocking finding; all fixed (2026-12-25)
- **Blocking, fixed:** C1, after a restore from an older backup the erase command could delete files that a newer case needs. It now removes nothing unless the main ledger holds every record that the Auditor holds.
- **Blocking, fixed:** S1 of the audit, the Auditor raised no alert when files were removed by hand under an erasure order that came too early. The first erasure still waits for the answers to Q34.
- **Full record:** [`docs/08-reviews/M11-retention.md`](docs/08-reviews/M11-retention.md)

### [ ] M2 Identity (F2.1–F2.4, F2.7, F2.8, M1 F1.6) — code review: FAIL → fixed, security audit: FAIL → fixed → PASS (second re-audit of 7a53c94); review of the finished module: one blocking finding, fixed; its security audit follows F2.9 (2026-12-24)
- **Findings fixed (commit):** sign-in challenge replay, decoy issuer, old revocation list (`fix(auth): bind sign-in to the server challenge…`); user changes bound to verified signatures, case-carrying user blocks (`fix(users): bind user changes to verified DSC signatures…`).
- **Security fixes:** S1, S2, S3, S5, S8 (`fix(identity): close security audit S1-S3, S5, S8`). Re-audit: S1–S3, S5, S8 closed; new blocking R1 (installation window lets two outside DSCs confirm an analyst) fixed in `fix(users): installation proposes only the three first roles and ends only with every participant active`; R2–R4 open (ceremony order, back-dated `saved_at` until M6 receipts, S5 guard only for nil check).
- **Findings left open:** code review N1–N3, N7, N9, N11; security S4, S6, S7, S9–S13 (brute-force limits, timing, KeyUsage must close before the sign-in endpoint opens).
- **Full record:** [`docs/08-reviews/M2-identity.md`](docs/08-reviews/M2-identity.md)

### [ ] M1 Ledger (F1.1–F1.5) — code review: FAIL → fixed, security audit: FAIL → fixed → PASS
- **Findings fixed (commit):** content schema not enforced (`fix(ledger): enforce the signed content schema…`); folded JSON keys could file a signed block under another case (`fix(ledger): read signed content with exact keys…`); invalid UTF-8, exact constraint name, `limit:` comments, tech-spec clauses.
- **Findings left open:** `saved_at` before the lock (noted in M6); `case_seq` 32-bit column. F1.6/F1.7 not yet built (D-6).
- **Full record:** [`docs/08-reviews/M1-ledger.md`](docs/08-reviews/M1-ledger.md)

### [ ] M0 Foundation — code review: FAIL → fixed, security audit: PASS
- **Findings fixed (commit):** add-only test passed with `ledger_blocks` triggers removed (`fix(db): add-only test must see…`); swallowed `RESET ROLE`/unlock errors (`fix(db): close owner and lock sessions…`); network test could pass unwatched (`fix(netcheck): …`); migration race and repeated numbers (`fix(db): create schema_migrations at bootstrap…`); stray memberships, PUBLIC lock and large-object functions, default EXECUTE on new functions (`fix(db): bootstrap refuses stray memberships…`); test database folder and socket made private, `.gitignore` for keys (`fix(tools): …`).
- **Findings left open:** the emergency account can switch off the triggers by design — its live alert is M6 (noted there). Docker test mode trusts 127.0.0.1. The network test proves little until the programs run.
- **Full record:** [`docs/08-reviews/M0-foundation.md`](docs/08-reviews/M0-foundation.md)

---

## Debug notes
<!-- Template: ### <date> · <symptom>
- **Failed:** …  **Tried:** …  **Likely cause:** …  **Status:** open / fixed in <commit> -->

### 2026-12-28 · the full `make test` on the Mac
- **Failed, fixed:** (1) the backup tests: the first `pg_dump` of the `PATH` was version 14 and the test database is 16; `make test` and `make validation-record` now take the programs of the test database (`tools/test-db.sh bin`). (2) The tests of the database log: PostgreSQL did not start without a locale; the set-up of the tests now gives one. (3) One web test: the change that lets a long status take several lines had changed the class that marks a problem. It was committed with this test failing, because the output was only searched for words; the page is corrected, the test is not changed.
- **Still failing, 9 Go tests that need Linux:** `strace`: `TestServe_ConnectsOnlyToWhatTheConfigurationNames_NFR_OPS_01`, `TestVerify_UsesNoNetworkWhileItChecksAPackage_FR_VER_01`, `TestTrace_SeesOutsideDialAndIgnoresInternal`, `TestPrograms_NoOutsideConnection_NFR_OPS_01`. `/proc` or `/dev/full`: `TestBackup_AndOpenStreamALargeDatabase_FR_ADM_03`, `TestFileCopy_StreamsALargeFile_NFR_AVL_02`, `TestServe_WarnsAtTheStartOfAnUploadFolderThatCannotBeWritten`, `TestUploadParts_AFullDiskSaysSo`. A disk that keeps `A` and `a` apart: `TestVerify_NamesThatDifferOnlyInCaseFail_FR_VER_01` (the program still says FAILED on the Mac, with another reason).
- **Tried:** the full run once with fix 1; after it the package `dblog` and all web tests again with fixes 2 and 3 (608 of 608). The tests of the documents pass. No test was skipped or loosened.
- **Status:** open. Run `make test` and `make validation-record` on Linux; on a Mac the record would show these 9 as not passed.

### 2026-12-28 · the tests on the Mac: PostgreSQL 14 and no signing driver
- **Failed:** `tools/test-db.sh` took the first `initdb` it found, which was PostgreSQL 14, and said nothing. The tests of the signing program looked for SoftHSM only where Linux keeps it.  **Tried:** the script now takes version 16 only and stops with a message when there is none; the tests know the place of Homebrew. The packages `token`, `signer` and `cms-signer` passed on the Mac with PostgreSQL 16.  **Cause:** both were written for Linux.  **Status:** fixed in `fix(test-db): …` and `test(signer): …` of this day. The full run is in the entry above.

### 2026-12-28 · `make demo` did not start on the Mac
- **Failed:** PostgreSQL ended with "postmaster became multithreaded during startup". The test of the demo also failed: the path of the socket was too long.  **Tried:** the test now starts the demo without a locale; it failed before the fix and passes after it (`go test ./internal/demo`).  **Cause:** PostgreSQL on macOS does not start without a locale in the environment, and the temporary folder of macOS has a long path.  **Status:** fixed in `fix(demo): start PostgreSQL on macOS without a locale in the shell`. The test uses `/tmp`, as the demo does.

### 2026-12-16 · netcheck tests fail on the Mac (no `strace`)
- **Failed:** `TestTrace_SeesOutsideDialAndIgnoresInternal` and `TestPrograms_NoOutsideConnection_NFR_OPS_01`: `strace` not found. Every other package passes on the Mac (Go 1.27, PostgreSQL 16, local cluster).
- **Tried:** nothing; the tests are not changed. `strace` is Linux only.
- **Likely cause:** the check traces system calls with `strace`. Run these two on Linux; a macOS equivalent (`dtruss`) would need an ADR.
- **Status:** open. `tools/test-db.sh` now also works with macOS `stat`.


### 2026-12-15 · `TestCheckSignature_ForgedNewerListIgnored_FR_SIG_01` failed once
- **Failed:** once, in one `make test` run before the S1 commit; the error text was not captured (only the `--- FAIL` line).
- **Tried:** 200 runs of the test alone and 3 full `go test ./...` runs: all passed.
- **Likely cause:** unknown. The test stores a list from a second CA with the same name and a new random key; a rare key or serial collision in the test fixture, or list ordering by issue time, are candidates. Not related to S1 (no auth code changed).
- **Status:** open. Next time it fails, keep the full output (`go test -count=500 -run ForgedNewerListIgnored ./internal/auth/ -v`).

### 2026-12-15 · `make test` failed now and then: "tuple concurrently updated" in bootstrap
- **Failed:** 2 of 4 runs, in the `db` or `ledger` package's set-up.  **Tried:** ran the suite 6 times after the fix: all green.  **Likely cause:** Go runs test packages at the same time; each bootstraps its own database, but accounts belong to the whole PostgreSQL server, and advisory locks are per database, so Bootstrap's lock did not keep them apart. One test also adds a stray membership on purpose, which another package's bootstrap could see.  **Status:** fixed in `fix(db): serialise test bootstraps across packages with a server-wide test lock` (`dbtest.LockServer`).

### 2026-12-15 · A test run hung on an advisory lock
- **Failed:** a new test took a session advisory lock as `cms_auditor_ro` (allowed before the fix) and then waited for the same lock as `cms_app`.  **Tried:** changed the test to the "try" and transaction-scoped lock forms only, so a wrongly granted lock can never block it.  **Likely cause:** test design.  **Status:** fixed in `fix(db): bootstrap refuses stray memberships…`. Orphan sessions in the test cluster were ended by hand.

---

## Guide: how to review code an AI wrote

⭐ **Your job is no longer typing code. It is knowing what the code does, proving it works, and catching where it is quietly wrong.**

### 1. Review one feature (15–30 minutes)
1. **Read the entry above**, not the code. What was it meant to do? Which SRS IDs?
2. **See the shape of the change:** `git show --stat <hash>`. Many files for a small feature is a warning sign.
3. **Read the tests first.** Tests are the claim. Ask: do they check what the SRS says, or only what the code happens to do? Would they fail if the logic were wrong?
4. **Read the "Read first" files.** For each function, say aloud in one sentence what it does. If you cannot, that is the thing to dig into.
5. **Run it yourself:** the *Try it* command, then `make test`. Never trust a green result you did not see.
6. **Break it on purpose:** change one line in the core logic (for example, a hash input) and run the tests. If they still pass, the tests are weak. Undo with `git checkout .`.

### 2. What AI code gets wrong most often
| Smell | How to spot it |
|---|---|
| Test that cannot fail | It checks that a function returns *something*, not the right thing |
| Swallowed errors | `_ = err`, empty `catch`, `|| true`, a log line with no return |
| Hard-coded answers | A value in the code that equals a value in the test |
| Extra code nobody asked for | Interfaces with one implementation, config for fixed values, "for later" helpers |
| Edited tests | `git log -p -- '*_test.go'` shows a test loosened after it failed |
| Wrong layer | The same check copied into three handlers instead of one shared function |
| Integrity rule broken | Any `UPDATE` or `DELETE` touching ledger or audit tables (`git grep -nE "UPDATE|DELETE" -- server/`) |

### 3. How to debug
1. **Reproduce:** one command that shows the failure every time.
2. **Read the error fully.** The first line is the symptom; the file and line further down is usually the cause.
3. **Narrow it down:** `git bisect` finds the commit that broke it; `go test -run TestName ./pkg/...` runs a single test.
4. **Form one guess, test it, then fix the root cause** — the shared function all callers use, not each caller.
5. **End with a regression test** that fails before the fix and passes after.
6. Ask Claude: *"Explain why this fails, show me the line, don't fix it yet."* Understand first, then let it fix.

### 4. How to understand the code base
- Start at the entry points (`main.go` files), then follow one request end to end: screen → API → ledger block → Auditor.
- Keep the architecture open beside the code: `docs/02-architecture/architecture.md` and `docs/reference/CMS-Pipeline-Architecture-v2.pdf`.
- `learn/` has one short file per concept. Read the one for the module you are reviewing.
- Useful prompts: *"Draw a Mermaid diagram of how <feature> flows through the code."* · *"What would break if I deleted <function>?"* · *"Which test covers <SRS ID>?"*

### 5. Maintaining it
- Leave decisions in *Decisions to confirm* unticked until you agree; if you disagree, ask Claude to change it and log why in an ADR.
- Every `limit:` comment is a known ceiling: `git grep -n "limit:"` lists them all.
- When a module review shows the same mistake twice, add a rule to `CLAUDE.md` §4 or §5 so agents stop making it.
