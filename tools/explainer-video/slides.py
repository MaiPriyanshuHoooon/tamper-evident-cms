"""Slide text and narration. Each slide: (top label, HTML body, what is said)."""
import os

UI = os.path.join(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))), "docs/04-ui/mockups")

def bullets(title, items, big=False):
    return f'<h1>{title}</h1><ul>' + "".join(f'<li{" class=big" if big else ""}>{i}</li>' for i in items) + "</ul>"

def cards(title, items, cols=2):
    return f'<h1>{title}</h1><div class="grid" style="grid-template-columns:repeat({cols},1fr)">' + "".join(f'<div class="card"><b>{a}</b><span>{b}</span></div>' for a, b in items) + "</div>"

def shot(title, img):
    return f'<h1>{title}</h1><img class="shot" src="file://{UI}/{img}.png">'

# ---------- the 12 steps, drawn with one step highlighted
STEPS = [("IO", "Register the case", "FIR, sections, court, due date"), ("IO", "Add evidence items", "device details, photos, files"),
         ("Lab Manager", "Acceptance check", "seals and papers; accept or reject"), ("Lab Manager", "Set priority", "Critical, Urgent or Routine"),
         ("Team Lead", "Assign an analyst", "for each item separately"), ("Analyst", "Receive and verify", "seal; image fingerprint"),
         ("Analyst", "Examine and report", "names the tool and version"), ("Team Lead", "Technical review", "never the author"),
         ("Lab Manager", "Final review, release", "a different person again"), ("IO", "Receive the report", "downloads it"),
         ("Analyst", "Re-seal the items", "new seal number and photo"), ("IO", "Take the items back", "signs; the case closes")]

def flow(hi=None):
    o = ['<svg viewBox="0 0 1720 760" style="width:100%;max-height:700px">']
    for i, (who, what, note) in enumerate(STEPS):
        r, c = divmod(i, 4); c = c if r % 2 == 0 else 3 - c
        x, y = 20 + c * 430, 20 + r * 250
        on = hi is None or i in hi
        o.append(f'<g opacity="{1 if on else 0.22}"><rect x="{x}" y="{y}" width="380" height="180" rx="14" fill="{"#fff3c4" if hi and i in hi else "#fff"}" stroke="#111" stroke-width="{5 if hi and i in hi else 3}"/>'
                 f'<text x="{x+190}" y="{y+42}" font-size="24" text-anchor="middle" fill="#555">{who}</text>'
                 f'<text x="{x+190}" y="{y+92}" font-size="33" font-weight="700" text-anchor="middle">{i+1}. {what}</text>'
                 f'<text x="{x+190}" y="{y+138}" font-size="23" text-anchor="middle" fill="#333">{note}</text></g>')
        if i < 11:
            if c in (0, 1, 2) and r % 2 == 0 or c in (1, 2, 3) and r % 2 == 1:
                x1, x2 = (x + 380, x + 430) if r % 2 == 0 else (x, x - 50)
                o.append(f'<line x1="{x1}" y1="{y+90}" x2="{x2}" y2="{y+90}" stroke="#111" stroke-width="4" marker-end="url(#a)"/>')
            else:
                o.append(f'<line x1="{x+190}" y1="{y+180}" x2="{x+190}" y2="{y+250}" stroke="#111" stroke-width="4" marker-end="url(#a)"/>')
    o.insert(1, '<defs><marker id="a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto"><path d="M0 0L10 5L0 10z"/></marker></defs>')
    return "".join(o) + "</svg>"

def chain(changed=False):
    blocks = [("Block 1", "Case registered", "—", "a3f9"), ("Block 2", "Case accepted", "a3f9", "5d0c" if changed else "7c21"), ("Block 3", "Item assigned", "7c21", "e04b"), ("Block 4", "Item received", "e04b", "91aa")]
    o = ['<svg viewBox="0 0 1720 330" style="width:100%"><defs><marker id="b" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto"><path d="M0 0L10 5L0 10z"/></marker></defs>']
    for i, (n, a, p, c) in enumerate(blocks):
        x = 10 + i * 340; bad = changed and i in (1, 2)
        o.append(f'<rect x="{x}" y="20" width="290" height="230" rx="12" fill="{"#fde2e2" if bad else "#fff"}" stroke="#111" stroke-width="{5 if bad else 3}"/>'
                 f'<text x="{x+145}" y="70" font-size="34" font-weight="700" text-anchor="middle">{n}</text><text x="{x+145}" y="115" font-size="26" text-anchor="middle">{a}</text>'
                 f'<text x="{x+145}" y="165" font-size="26" text-anchor="middle">previous: {p}</text><text x="{x+145}" y="215" font-size="28" font-weight="700" text-anchor="middle">code: {c}</text>')
        o.append(f'<line x1="{x+290}" y1="135" x2="{x+340}" y2="135" stroke="#111" stroke-width="4" marker-end="url(#b)"/>')
    o.append(f'<rect x="1370" y="60" width="330" height="150" rx="12" fill="#fff" stroke="#111" stroke-width="3"/><text x="1535" y="115" font-size="30" font-weight="700" text-anchor="middle">Auditor\'s copy</text>'
             f'<text x="1535" y="165" font-size="26" text-anchor="middle">{"Block 2 = 7c21 ≠ 5d0c ✗" if changed else "all codes match ✓"}</text>')
    if changed:
        o.append('<text x="445" y="300" font-size="26" text-anchor="middle" font-style="italic">changed: new code</text><text x="785" y="300" font-size="26" text-anchor="middle" font-style="italic">link broken: expects 7c21</text>')
    return "".join(o) + "</svg>"

# ---------- video 1: the pipeline as it stands
P = "Part 1 · The pipeline"
V1 = [
 (P, '<h1 style="font-size:76px;margin-top:180px">Blockchain Integrated Case Management System</h1><p class="big">Part 1: how the pipeline works today (version 2)</p>',
  "Hello Priyanshu. This video explains the pipeline of the case management system, as it stands in version 2. Part 2 goes through every point of the review, with my own judgement on each. Part 3 covers the holes we found ourselves, and a proposal to remove most of the signing friction. Nothing in parts 2 and 3 has been changed yet. It waits for your approval."),
 (P, bullets("What the system is for", ["A forensic laboratory receives digital evidence from investigating officers.", "Every handling of that evidence must be recorded: who, what, when.", "In court, the defence may say the record was changed later.", "The system makes such a change <b>detectable</b>, and shows who signed each step."], True),
  "First, what the system is for. A forensic laboratory receives digital evidence, such as phones, hard disks and C C T V footage, from investigating officers. Every handling of that evidence must be recorded: who did what, and when. This is the chain of custody. In court, the defence may argue that the record was changed later. The system's job is to make any such change detectable, and to show which officer signed each step. Note the word detectable. We never claim it is impossible to change."),
 (P, cards("Who uses it", [("Investigating Officer (IO)", "registers the case, sends items, receives the report, takes items back"), ("Lab Manager", "accepts cases, sets priority, final review, releases the report"),
   ("Team Lead", "assigns each item to an analyst, does the technical review"), ("Analyst", "receives the item, examines it, writes the report, re-seals it"),
   ("Auditor", "an independent person on a separate server who watches the record"), ("Super Admin, Database Admin", "run the system, but cannot see or change any case")]),
  "These are the people who use it. The investigating officer, whom I will call the I O, registers the case, sends the items, receives the report and takes the items back. The Lab Manager accepts cases, sets the priority, does the final review and releases the report. The Team Lead assigns each item to an analyst and does the technical review. The analyst receives the item, examines it and writes the report. The Auditor is an independent person, working on a separate server, who watches the record. And the two administrators run the machines, but they cannot see or change any case."),
 (P, flow(), "Here is the whole workflow, in twelve steps. It starts at the top left with the I O registering the case, snakes down the page, and ends with the I O taking the items back. Let us walk through it."),
 (P, flow({0, 1}), "Steps one and two belong to the I O. The I O registers the case with the F I R number, the sections of law, the court and the legal due date. Then the I O adds each evidence item: the make, model, serial number and I M E I, the condition of the device when it was seized, photographs, and any files. The I O signs once, and the whole case with all its items is saved."),
 (P, flow({2, 3}), "Steps three and four belong to the Lab Manager. The Lab Manager checks the seals and the papers, and either accepts the case or rejects it with a reason. A rejected case goes back to the I O. On acceptance, the Lab Manager sets the priority: critical, urgent or routine. The priority the I O asked for is kept beside it, so it is visible if the Lab Manager changed it."),
 (P, flow({4, 5, 6}), "Steps five to seven happen for each item separately. The Team Lead assigns every item to an analyst, so a phone can go to the mobile specialist and the C C T V footage to someone else. The analyst confirms the seal is intact, takes an image of the device, and its fingerprint is recorded. Then the analyst examines it and writes the report, naming the tool and version used."),
 (P, flow({7, 8, 9}), "Steps eight to ten are the reviews and the release. When every item has a report, the Team Lead does the technical review. The Team Lead can never review their own report. Then the Lab Manager does the final review, as a different person again. Either can return the work with a reason. When the Lab Manager approves, the reports of all items are released together, and the I O downloads them."),
 (P, flow({10, 11}), "Steps eleven and twelve are new in version 2. The analyst re-seals each item with a new seal number and a photograph. The I O collects it and signs for it, and when every item is returned, or the Lab Manager has signed the reason for keeping it, the case closes. Before, the record stopped at the report, so the return of the evidence was not in the chain of custody."),
 (P, '<h1>Every step becomes a block</h1>' + chain() + '<ul style="margin-top:30px"><li>Each block holds everything recorded, the officer\'s signature, and the code of the block before.</li><li>The code is a SHA-256 fingerprint of the whole block.</li></ul>',
  "Now, how is the record protected? Every signed step becomes a block. A block holds everything recorded on that screen, the officer's digital signature, and the code of the block before it. The code is a SHA 256 fingerprint of the whole block. This chain of blocks is the ledger, and it is the master copy. The ordinary database tables are only a working copy, compared with it."),
 (P, '<h1>If someone changes block 2</h1>' + chain(True) + '<ul style="margin-top:30px"><li>Block 2 gets a new code, so block 3 no longer points to it.</li><li>The Auditor\'s own copy still has the old code.</li></ul>',
  "Suppose someone changes block two. Its code changes, from seven c two one to five d zero c. Block three still says the previous code was seven c two one, so the link is broken. And the Auditor server keeps its own copy of every block, which still has the old code. So the change is found, and it is found precisely: we know which block and which field."),
 (P, cards("The Auditor server and four layers of protection", [("1. Blocked · always", "No administrator's database account can read or change case records."), ("2. Live alert · within 60 seconds", "Every 30 seconds the Auditor compares every case record with its own copy. Any odd database command raises an alert."),
   ("3. Check on use · every time", "A case is checked when opened. Files are fingerprinted again before release."), ("4. Full check · every hour", "Every block, every signature, every table, against the Auditor's copy.")]),
  "The Auditor server is a separate machine, with its own administrator, and no shared passwords. It gives four layers of protection. One: administrators' database accounts simply cannot read or change case records. Two: every thirty seconds, the Auditor compares every case record with its own copy, and any unexpected database command raises an alert. So a change is normally found within sixty seconds. Three: each time a case is opened, it is checked, and files are fingerprinted again before release. Four: every hour, a full check of every block and every signature."),
 (P, shot("What the Auditor sees", "alert"), "This is the Auditor's screen when a change is found. It shows the alert time, the changed block, the field that differs, and the database activity linked to it. The case is placed on hold at once, automatically."),
 (P, bullets("Incident and release of a hold", ["The case is <b>on hold</b>: no step can be taken. The hold lives on the Auditor server.", "Lab Manager and Auditor together put the original back from the Auditor's copy.", "An incident record says what changed, when, by which account, and why.", "The hold is released only when <b>both</b> sign.", "The incident is printed in the court package."]),
  "What happens next? The case is on hold, and nothing can be done on it. The hold is kept on the Auditor server, so the person who made the change cannot lift it from the main server. The Lab Manager and the Auditor together put the original back from the Auditor's copy. They write an incident record: what changed, when, through which account, and why. The hold is released only when both of them sign. And the incident is always printed in the court package, so nothing is hidden from the court."),
 (P, cards("What administrators can and cannot do", [("Super Admin opens a case", "Refused and recorded. Admins see no case content."), ("Super Admin opens own activity log", "Refused. The log is on the Auditor server."),
   ("Database Admin changes a row", "Refused by the database, with a live alert."), ("Someone with full control of the server", "Cannot be refused by any software. It is detected, held, and restored.")]),
  "Four situations about administrators. The Super Admin tries to open a case: refused and recorded. The Super Admin tries to open or delete their own activity log: refused, because it is kept on the Auditor server. The Database Admin tries to change a row: the database refuses, and the Auditor is alerted. And someone with full control of the server itself: no software in the world can refuse that person. Our system detects the change, holds the case, and restores the original. We say this openly in the document, rather than claim more than is true."),
 (P, bullets("Court package and return of items", ["Report, custody timeline, ledger blocks, the Auditor's proof, fingerprints and incidents.", "Section 63 certificate of the Bharatiya Sakshya Adhiniyam, Part A and Part B, pre-filled.", "An offline verifier program lets the court or the defence check it on any computer.", "Court documents call it a hash-chained, add-only ledger with an independent auditor."]),
  "The court package, in phase two, contains the report, the custody timeline, the ledger blocks of the case, the Auditor's signed proof, the file fingerprints and any incidents. It includes the Section 63 certificate of the Bharatiya Sakshya Adhiniyam, with Part A and Part B filled in from the record. An offline verifier program lets the court, or the defence, check the package on any computer. And in court papers we call it a hash chained, add only ledger with an independent auditor, and claim nothing more."),
 (P, '<h1>Technology</h1><table style="zoom:.86"><tr><th>Part</th><th>Choice</th><th>Why</th></tr><tr><td>Servers and verifier</td><td><b>Go</b></td><td>One language; its standard library covers hashing, certificates and web</td></tr><tr><td>Database and ledger</td><td><b>PostgreSQL</b></td><td>Saves the record and its block together, or not at all</td></tr><tr><td>Screens</td><td><b>React + TypeScript</b></td><td>Runs in the browser</td></tr><tr><td>Ledger</td><td><b>SHA-256 chain + Merkle tree</b></td><td>Finds a changed block quickly; proves one case without showing others</td></tr><tr><td>Signatures</td><td><b>Class 3 DSC on USB token</b></td><td>Recognised under the IT Act 2000</td></tr><tr><td>One-time code</td><td><b>Authenticator device</b></td><td>No SMS, no outside network</td></tr><tr><td>Not used</td><td colspan="2">Hyperledger, Ethereum, tokens, cloud, SMS, GPU</td></tr></table>',
  "The technology. Go for the main server, the Auditor server and the offline verifier, because one language means the verifier in court uses the same code. PostgreSQL for the database and the ledger, because it saves a record and its block together, or not at all. React and TypeScript for the screens. A SHA 256 chain with a Merkle tree for the ledger. Class 3 digital signature certificates on U S B tokens for signatures. And an authenticator device for the one time code, because there is no SMS and no outside network. We do not use Hyperledger, Ethereum, tokens or any cloud service."),
 (P, cards("Phases in version 2", [("Phase 1 · MVP", "All 12 steps, the ledger, the Auditor, the four layers, holds, admin limits"), ("Phase 2 · Court and pilot", "Court package and certificate, offline verifier, gateway, backups, first real cases"),
   ("Phase 3 · Laboratory quality", "Tool register, analyst competency, bench notes, corrective action"), ("Phase 4 · Scale", "Very large files, cheaper storage, retention and erasure")]),
  "Finally, the phases as they stand in version 2. Phase one, the M V P, has all twelve steps, the ledger, the Auditor and the holds. Phase two adds the court package and the pilot with real cases. Phase three adds laboratory quality records, and phase four handles scale. In part two, you will see that I now recommend removing most of phase three and four. That ends part one."),
]

# ---------- video 2: every review point, judged
G = "Part 2 · The review, point by point"
VERDICT = {"KEEP": "Keep", "DROP": "Drop", "CHANGE": "Change", "OUT": "Out of scope", "LATER": "Keep, later phase"}
POINTS = [
 ("G-01", "A direct database change is found only by the hourly check", "Someone edits the database directly, and nobody knows for up to an hour.", "KEEP", "This is the core promise of the system. Admin database accounts cannot touch case tables, and the Auditor compares every 30 seconds."),
 ("G-02", "No live alert on database commands", "A suspicious command should raise an alarm at once, not wait for a check.", "KEEP", "The database's own command log streams to the Auditor. An odd command is an alert within 60 seconds."),
 ("G-03", "No check when a case is opened or exported", "A changed record could be printed and sent to court before the next check.", "KEEP", "Cheap and important: check on opening, fingerprint files before release."),
 ("G-04", "Screen 14 showed impossible hash values", "A drawing mistake in our first PDF.", "KEEP", "Already corrected."),
 ("G-05", "No procedure to clear an incident", "After an alert, nobody knew how to restore and resume work.", "KEEP", "Restore from the Auditor's copy, incident record, two signatures."),
 ("G-06", "SMS contradicts 'no outside network'", "SMS needs a mobile network, which the system does not have.", "KEEP", "One-time codes from an authenticator device. Free to fix."),
 ("G-07", "DSC certificates expire before trials end", "A certificate lasts one or two years; a trial can last five.", "KEEP", "Real risk in court. Keep the certificate with each signature and check it as at the time it was received."),
 ("G-08", "'Blockchain' could be over-claimed in court", "Defence lawyers attack big words.", "KEEP", "Costs nothing: court papers say 'hash-chained, add-only ledger with an independent auditor'."),
 ("G-09", "Super Admin can see case contents", "An administrator should not read sensitive evidence.", "KEEP", "Basic need-to-know. Admin accounts see no case content."),
 ("G-10", "Privilege changes need two people", "One admin could give themselves an officer's role or DSC.", "KEEP", "Without it, one person could sign as any officer. Super Admin proposes, Lab Manager confirms."),
 ("G-11", "Device PIN kept in plain text", "The phone's unlock code was readable by anyone with the database.", "KEEP", "Encrypted; only the assigned analyst can reveal it."),
 ("G-12", "Device details for the Section 63 certificate missing", "The court certificate asks for make, model, serial, IMEI and so on.", "KEEP", "Needed for the certificate, and easiest to record at seizure."),
 ("G-13", "Section 63 certificate needs Part A and Part B", "Part A is filled by the party, Part B by the expert.", "LATER", "Required by law. Built in phase 2 with the court package."),
 ("G-14", "Older cases need a Section 65B certificate", "Matters pending before 1 July 2024 stay under the old Evidence Act.", "LATER", "One yes-or-no question at intake decides which certificate. Cheap."),
 ("G-15", "FIR, police station, sections and court not structured", "Typed as free text, so they cannot be searched or reused.", "KEEP", "A few separate fields. Cheap, and used by the certificate."),
 ("G-16", "Legal deadlines (60/90 days) should drive priority", "The system should count days to the charge-sheet deadline.", "CHANGE", "Special laws use different periods; a wrong date would mislead. The IO types the due date; queues sort by it."),
 ("G-17", "Evidence custodian, vault location and barcodes", "A Malkhana store-room with check-in and check-out.", "OUT", "Excluded on your senior's instruction. Handovers between people are still signed."),
 ("G-18", "Condition and power state of the device not recorded", "Was the phone on? In flight mode? Damaged?", "KEEP", "Defence often asks whether the phone connected to a network. A few clicks at seizure and arrival."),
 ("G-19", "Workflow stops at report release", "The return of the items was not recorded.", "KEEP", "The return is part of custody. Steps 11 and 12 added."),
 ("G-20", "No retention, disposal or secure erasure", "Evidence kept forever, or deleted without record.", "LATER", "Needed only after years. Last phase."),
 ("G-21", "No acting officer when one is on leave", "When the Lab Manager is on leave, every case stops.", "LATER", "Real problem: there is only one Lab Manager. A simple dated hand-over in phase 2."),
 ("G-22", "A whole case goes to one analyst", "A phone and CCTV footage need different specialists.", "KEEP", "This is how labs actually work. Each item is assigned separately."),
 ("G-23", "Workload counted by open cases only", "Weight workload by data size and difficulty.", "DROP", "The Team Lead knows the staff. A count of open items is enough; weights would be guesswork."),
 ("G-24", "Multi-terabyte files cannot be uploaded in a browser", "Full disk images are huge.", "DROP", "Images stay on the laboratory's own storage. Only their fingerprints enter the system, so no big uploads are needed."),
 ("G-25", "Second hash (MD5 or SHA-1) for cross-checking tools", "Forensic tools print MD5 and SHA-1 values.", "DROP", "The tool's own log is attached to the report, and it already shows those values. No separate feature."),
 ("G-26", "No interim report for urgent cases", "A quick preliminary report before the full one.", "DROP", "Priority already handles urgency. Add it later only if the laboratory asks."),
 ("G-27", "No tool, version or calibration register", "A list of forensic tools with calibration dates.", "DROP", "The lab's own quality system keeps this, and software has no calibration. The report already names tool and version."),
 ("G-28", "No analyst competency record", "The system should check each analyst is qualified.", "DROP", "Your point exactly: the system runs in a forensic lab, where analysts are trained. Their records belong to the lab's HR and quality files."),
 ("G-29", "No bench notes", "Step-by-step notes made during the examination.", "DROP", "Analysts keep notes in their forensic tools, and can attach them to the report."),
 ("G-30", "Reviews not separated; self-review possible", "The author could approve their own report.", "KEEP", "One rule in the code, and courts question self-checked work."),
 ("G-31", "No non-conforming work and corrective action", "A quality process for when something goes wrong.", "DROP", "Belongs to the laboratory's quality manual, not to the custody system. Incidents are already recorded."),
 ("G-32", "No amended reports", "A mistake found after release must be corrected.", "LATER", "It happens, and the old report must stay visible. Moved to phase 2."),
 ("G-33", "Court summonses not tracked", "Dates when the analyst must appear in court.", "DROP", "Not part of custody. The court diary lives elsewhere."),
 ("G-34", "A DSC signature for every small action causes friction", "Officers will avoid the system if it asks for the token all the time.", "CHANGE", "Gemini is right. New design in part 3: DSC only at custody moments, PIN once per sitting."),
 ("G-35", "No hot and cold storage tiers", "Move old cases to cheaper storage.", "DROP", "A hardware purchase decision, not software. Covered in the hardware document."),
 ("G-36", "No link to ICJS, CCTNS or e-Sakshya", "Exchange data with national police systems.", "OUT", "No outside network, and it needs approval. FIR details are kept in separate fields, ready if approved later."),
 ("G-37", "No turnaround or rejection figures", "How long cases take, and how many are rejected.", "LATER", "Free to compute from times already recorded. One page for the Lab Manager, phase 2."),
 ("G-38", "Requested and approved priority not distinguished", "Did the IO ask Critical, or did the lab decide?", "KEEP", "Two fields. Shows who changed the priority."),
 ("G-39", "CISO as a third signature to release a hold", "A third person to release a hold.", "DROP", "Two independent people are enough. The record can be printed for the CISO."),
 ("G-40", "Outside timestamps and long-term signature formats", "RFC 3161 timestamps, PAdES and CAdES.", "DROP", "They need an outside network. Certificates are kept with each signature instead."),
 ("G-41", "How revocation lists enter a closed network", "How we learn that a DSC was cancelled.", "LATER", "Needed to trust signatures. Copied in by USB, two people, phase 2."),
 ("G-42", "Corrections should name the incident", "Restore entries should say which incident they belong to.", "KEEP", "Free: one field."),
 ("G-43", "Network isolation and shielded bag not recorded", "Was the phone cut off from the network?", "KEEP", "One field, and it answers a common defence question."),
 ("G-44", "Arrival photographs not mandatory", "Photos when the item reaches the lab.", "KEEP", "Protects the lab against the claim that the device was damaged in the lab."),
 ("G-45", "Seal impression at re-sealing", "A photo of the new seal.", "KEEP", "One photo."),
 ("G-46", "Court-ordered erasure", "A court may order data destroyed.", "LATER", "With retention, last phase."),
 ("G-47", "One consolidated report for a case with several analysts", "The IO should get one report, not five.", "KEEP", "All item reports are released together as one."),
 ("G-48", "Training and proficiency-test dates", "Reviewer competence and test dates.", "DROP", "Same as G-28: the lab's own records."),
 ("G-49", "Full trail of review comments", "Every return reason and comment kept.", "KEEP", "Already done by the ledger: every return reason is a block. Separate checklists are dropped."),
]

def spoken(t):
    for a, b in (("IO", "I O"), ("DSC", "D S C"), ("CCTV", "C C T V"), ("FIR", "F I R"), ("IMEI", "I M E I"), ("SHA-256", "SHA 256"), ("SHA-1", "SHA 1"), ("MD5", "M D 5"),
                 ("CISO", "C I S O"), ("RFC 3161", "R F C 3161"), ("PAdES", "pades"), ("CAdES", "cades"), ("ICJS", "I C J S"), ("CCTNS", "C C T N S"), ("USB", "U S B"),
                 ("G-", "G "), ("S-", "S "), ("60/90", "60 or 90"), ("HR", "H R"), ("PIN", "pin"), ("MVP", "M V P")):
        t = t.replace(a, b)
    return t

def point_slide(p):
    gid, title, means, v, why = p
    body = (f'<h1>{gid} · {title}</h1><p style="font-size:30px;color:#555">What it means</p><p class="big" style="margin-bottom:40px">{means}</p>'
            f'<span class="v {v}">{VERDICT[v]}</span><p class="big" style="margin-top:26px">{why}</p>')
    said = spoken(f"{gid}. {title}. What it means: {means} My verdict: {VERDICT[v]}. {why}")
    return (G, body, said)

from collections import Counter
cnt = Counter(p[3] for p in POINTS)
V2 = [
 (G, bullets("How I judged each point", ["I did not simply agree with the review.", "Question for each point: does a <b>custody system</b> in a <b>real forensic lab</b> need it?", "If the lab already does it (training, quality manual, hardware), the system does not repeat it.", "If it protects the evidence in court, it stays."], True),
  "Part 2. The review raised forty nine points. You asked me to judge each one myself, not to agree with the review. My question for each point was simple. Does a custody system, used in a real forensic laboratory, need this? If the laboratory already handles it, through training, its quality manual or its hardware, the system should not repeat it. If it protects the evidence in court, it stays. For each point I will say what it means, my verdict, and why."),
 (G, '<h1>Summary of my verdicts</h1><table><tr><th>Verdict</th><th>Points</th></tr>' + "".join(f'<tr><td><span class="v {k}" style="font-size:28px">{VERDICT[k]}</span></td><td>{cnt[k]}</td></tr>' for k in ("KEEP", "LATER", "CHANGE", "DROP", "OUT")) + '</table><p style="margin-top:30px">Dropping 13 points removes almost all of phase 3 and phase 4.</p>',
  spoken(f"Here is the summary. Keep now: {cnt['KEEP']}. Keep, in a later phase: {cnt['LATER']}. Change the approach: {cnt['CHANGE']}. Drop: {cnt['DROP']}. Out of scope: {cnt['OUT']}. Dropping thirteen points removes almost all of phase three and phase four, which makes the system smaller and quicker to build.")),
] + [point_slide(p) for p in POINTS] + [
 (G, cards("Phases after these verdicts (proposed)", [("Phase 1 · MVP", "All 12 steps, ledger, Auditor, holds, admin limits, lighter signing"), ("Phase 2 · Court and pilot", "Court package and certificates, verifier, acting officer, amended report, turnaround page, first real cases"),
   ("Phase 3 · Retention", "Retention periods and court-ordered erasure"), ("Removed", "Tool register, competency, bench notes, corrective action, summonses, weighted workload, big uploads, storage tiers")]),
  "If you agree with these verdicts, the phases become simpler. Phase one, the M V P, stays as it is, with the lighter signing from part three. Phase two is the court package, the pilot, the acting officer, amended reports and the turnaround page. Phase three becomes only retention and court ordered erasure. The laboratory quality features and the scale features are removed. That ends part two."),
]

# ---------- video 3: holes we found ourselves, and the signing proposal
S = "Part 3 · Holes we found, and lighter signing"
def group(title, rows, said):
    return (S, f'<h1>{title}</h1><table><tr><th style="width:120px">No.</th><th>The hole</th><th>The fix</th></tr>' + "".join(f"<tr><td><b>{a}</b></td><td>{b}</td><td>{c}</td></tr>" for a, b, c in rows) + "</table>", spoken(said))

V3 = [
 (S, bullets("Holes the review did not find", ["Four independent checks attacked our own design.", "They found 47 holes, grouped here into eight themes.", "All are fixed in the design; nothing is built yet.", "One fix I now think is too heavy: S-37."], True),
  "Part 3. Apart from the review, four independent checks attacked our own design, playing a corrupt administrator, officer and analyst. They found forty seven holes. I have grouped them into eight themes. All are already fixed in the design. At the end of this part is the proposal to remove most of the signing friction."),
 group("1. People with power", [("S-01", "An admin could register their own DSC on an officer's account", "Two people for every user change"), ("S-21, S-26", "Nobody named for each server and the storage", "One named person each; master password in two halves"),
   ("S-27", "Database Admin could lock tables and stall the checks", "That account may only view health figures"), ("S-36", "Any IO could open any case", "IOs see their own cases only"),
   ("S-38, S-45", "Two admins together, or the Auditor's own admin", "Officer is told of every change; stated as limits")],
  "Theme one: people with power. S 01: an administrator could register their own D S C against an officer's account and then sign as that officer. Now every user change needs two people. S 21 and S 26: nobody was named as responsible for each server and for the storage. Now one person each, and the master password is sealed in two halves. S 27: the Database Admin could lock the tables and stall the checks. Now that account may only view health figures. S 36: any I O could open any case. Now an I O sees only their own cases. S 38 and S 45: two administrators acting together, or the Auditor server's own administrator, could defeat the checks. The officer is told of every change to their account, and these are stated openly as limits."),
 group("2. The check missed things", [("S-02", "The hourly check ignored the case tables", "Every check compares tables with the ledger"), ("S-03", "The signature was outside the block code", "Code covers signature and certificate"),
   ("S-10, S-47", "Stored files never checked again", "Re-fingerprinted before release and nightly"), ("S-13", "A sealed device had nothing to compare", "Fingerprint at imaging vs at verification"),
   ("S-15, S-18", "Changes through the app's own account; one mismatch stopped all checkpoints", "Auditor recalculates everything itself")],
  "Theme two: the check itself missed things. S 02 was the most serious. The hourly check never looked at the case tables, so a direct change to a row, the very attack in our first PDF, would not have been found. Now every check compares the tables with the ledger. S 03: the signature was not part of the block code. Now it is. S 10 and S 47: stored files were never checked again. Now they are fingerprinted before release and in nightly turns; device images, which stay on lab storage, are checked when used. S 13: a sealed device had no earlier fingerprint to compare with, so the image is fingerprinted when made and again at verification. S 15 and S 18: a change made through the application's own account, and one mismatch stopping every checkpoint. The Auditor now recalculates everything itself."),
 group("3. The Auditor's own copy", [("S-04", "Auditor kept only codes, could not restore", "Keeps whole blocks"), ("S-30, S-44", "Its copy was trusted without checking; after a backup restore it trusted the main server", "Checks itself first; two people sign the count"),
   ("S-12", "Its screens ran on the server being audited", "Served from the Auditor server"), ("S-11", "No trusted clock without internet", "Auditor server is the clock; drift is an alert")],
  "Theme three: the Auditor's own copy. S 04: the Auditor kept only block codes, so it could not restore anything. Now it keeps whole blocks. S 30 and S 44: its copy was trusted without a check, and after being restored from a backup it trusted the main server's list. Now it checks itself first, and two people sign the block count. S 12: the Auditor's screens ran on the very server being audited. Now they run on the Auditor server. S 11: with no internet there is no trusted clock. The Auditor server is the clock, and any drift raises an alert."),
 group("4. Holds", [("S-05", "'On hold' was a database field an admin could switch off", "Hold kept on the Auditor server"), ("S-16", "A change in no single case had no hold", "Whole ledger held"),
   ("S-17", "Disconnecting the Auditor let work continue", "Main server keeps the last signed list of holds"), ("S-28", "A changed case could not accept the hold block", "The Auditor's entry is the hold"),
   ("S-37", "An alert at night reached nobody", "Was: a room staffed day and night. <b>Now proposed: drop</b>")],
  "Theme four: holds. S 05: on hold was just a database field, which the same administrator could switch off. Now the hold lives on the Auditor server. S 16: a change to something outside any case, such as a user record, had no hold. Now the whole ledger is held. S 17: unplugging the Auditor let work continue. Now the main server keeps the last signed list of holds. S 28: a changed case could not accept a hold block, so the Auditor's own entry is the hold. And S 37: an alert at night reached nobody, so we required a room staffed day and night. Looking at it objectively, I now think that is too heavy. The hold is automatic, and nothing can be released at night anyway. So the alert can simply wait for the Lab Manager's sign in next morning. I propose to drop the night room."),
 group("5. Blocks on their way", [("S-06, S-31", "Blocks unprotected while the Auditor was down, or removed before reaching it", "No release without receipts; officer's program checks receipts"), ("S-32, S-46", "A block could be back-dated", "Judged by time received; signed time within 11 minutes"),
   ("S-07, S-08", "Saving needed a forbidden right; simultaneous signers clashed", "Advisory lock; one-time signing ID"), ("S-43", "One refused block blocked all after it", "Hold, then honest blocks saved again")],
  "Theme five: blocks on their way to the Auditor. S 06 and S 31: while the Auditor was unreachable, a new block could be removed before it got there. Now nothing is released without the Auditor's receipt, and the officer's signing program checks for receipts. S 32 and S 46: a block could be back-dated. Now it is judged by the time it was received, and the signed time must be within eleven minutes. S 07 and S 08: saving a block needed a database right we had removed, and two officers signing at once would clash. Fixed with an advisory lock and a one time signing I D. S 43: one refused block stopped every block after it. Now the ledger is held, and honest blocks are saved again afterwards."),
 group("6. Signing honestly", [("S-19", "The server could show one thing and get another signed", "Officer's program shows what is signed"), ("S-24", "The server computed the fingerprint the officer signs", "Officer's computer computes it"),
   ("S-25", "The Auditor did not check the signer's permission", "Role, case, state, two-person rule checked"), ("S-23, S-39", "Corrections could bypass review; IMEI changed after release", "Only free text; identity needs Lab Manager; nothing after release"),
   ("S-40", "The release check ran on the attacked server", "IO's computer fingerprints the report received")],
  "Theme six: signing honestly. S 19: a tampered server could show the officer one thing and have them sign another. Now the signing program on the officer's own computer shows what is being signed. S 24: the server worked out the file fingerprint the officer signs. Now the officer's computer works it out. S 25: the Auditor checked who signed, but not whether that person was allowed to. Now it checks role, case, state and the two person rule. S 23 and S 39: a correction could go around the reviews, and even change an I M E I after release. Now only free text can be corrected, identity details also need the Lab Manager, and nothing after release. S 40: the release check ran on the server that might be under attack. Now the I O's computer fingerprints the report it received, and the Auditor compares."),
 group("7. Court", [("S-09", "A court package could leave out a block", "Blocks numbered per case; Auditor signs the count"), ("S-14", "The system itself must be validated before use", "Signed validation record before the pilot"),
   ("S-20", "A certificate found later to have been withdrawn", "Alert names every block it signed"), ("S-33", "A false package could bring its own verifier", "Verifier key and fingerprint on paper")],
  "Theme seven: court. S 09: a court package could silently leave out a block. Now the blocks of each case are numbered, and the Auditor signs the count. S 14: a laboratory must validate this system before using it on real cases, so a signed validation record comes before the pilot. S 20: a certificate found later to have been withdrawn: an alert names every block it signed. S 33: a forged package could come with its own fake verifier, so the verifier's key and fingerprint are printed on paper at installation."),
 group("8. Dead ends in the workflow", [("S-22, S-42", "Analyst changed after receipt; IO transferred; analyst absent", "Both sign; Lab Manager and new IO sign; Team Lead names another"), ("S-34, S-41", "Fingerprint mismatch left no record, and the case stuck", "Mismatch is a signed block; Lab Manager can mark 'Not examined'"),
   ("S-29", "A lost evidence file could not be restored", "Second nightly write-once copy"), ("S-35", "A software update looked like an attack", "Maintenance window opened by two people")],
  "Theme eight: dead ends in the workflow. S 22 and S 42: what happens when the analyst changes, the I O is transferred, or an analyst is absent at re sealing. Each now has a signed route. S 34 and S 41: a fingerprint mismatch left no record, and then the case could never finish. Now the mismatch is a signed block, and the Lab Manager can mark the item not examined, with a reason. S 29: a lost evidence file could not be restored, so files are copied nightly to a second write once store. S 35: a software update looked exactly like an attack, so two people open a maintenance window."),
 (S, '<h1>The signing friction: today</h1><table><tr><th>Who</th><th>DSC signatures per case today</th></tr><tr><td>IO</td><td>register, receive report, take items back = 3</td></tr><tr><td>Lab Manager</td><td>accept, release = 2</td></tr><tr><td>Team Lead</td><td>assign, review = 2</td></tr><tr><td>Analyst, per item</td><td>receive, verify, report, re-seal, every PIN reveal, every correction = 4+</td></tr></table><p style="margin-top:30px" class="big">And the <b>token PIN is typed every single time</b>. That is the real friction.</p>',
  "Now the signing friction, which the review raised as point G 34, and which you agreed with. Today, the I O signs three times per case, the Lab Manager twice, the Team Lead twice, and the analyst four times or more per item, plus every pin reveal and every correction. And the token pin is typed every single time. The number of signatures is not huge. The real friction is typing the pin again and again, and signing small things that are not custody decisions."),
 (S, cards("Proposal: three changes", [("1. DSC only at custody and decision moments", "Hand-overs, report, approvals, release, return, hold release, user changes. Everything else: sign-in session only, still recorded in the ledger."),
   ("2. Token PIN once per sitting", "Type the PIN at sign-in. After that each DSC signature is one click on 'Sign', after seeing what is signed. Locks after 15 minutes idle, on sign-out, or when the token is pulled out."),
   ("3. Merge and group", "Analyst's receive + verify = one signature. Team Lead assigns items of several cases on one screen, one signature, every item listed."),
   ("What stays the same", "Each custody decision still carries the officer's own DSC, recognised under the IT Act 2000.")], 2),
  "My proposal has three parts. One: the D S C is used only at custody and decision moments. That means hand overs, the report, the two reviews, the release, the return, the hold release and user changes. Everything else, such as saving drafts, comments, pin reveals and free text corrections, needs only the signed in session. It is still recorded in the ledger, marked as a session action. Two: the token pin is typed once per sitting. After that, each signature is a single click on sign, after the officer has seen what is being signed. The token locks after fifteen minutes idle, on sign out, or when it is pulled out. Three: merge and group. The analyst's receive and verify become one signature. And the Team Lead can assign items of several cases on one screen, with one signature, every item listed. What stays the same: every custody decision still carries the officer's own D S C, as recognised under the I T Act."),
 (S, '<h1>The result</h1><table><tr><th>Who</th><th>Before</th><th>After</th></tr><tr><td>IO</td><td>3 signatures, PIN each time</td><td>2 clicks (submit, take items back)</td></tr><tr><td>Lab Manager</td><td>2, PIN each time</td><td>2 clicks</td></tr><tr><td>Team Lead</td><td>2, PIN each time</td><td>2 clicks, several cases at once</td></tr><tr><td>Analyst, per item</td><td>4+, PIN each time</td><td>3 clicks (receive, report, re-seal)</td></tr><tr><td>Token PIN</td><td>every signature</td><td><b>once per sitting</b></td></tr></table>',
  "The result. The I O goes from three signatures with a pin each time, to two clicks. Receiving the report becomes a recorded download, not a signature. The Lab Manager and Team Lead each have two clicks, and the Team Lead can do several cases at once. The analyst has three clicks per item. And the pin is typed once per sitting, instead of every time."),
 (S, bullets("The honest cost of this proposal", ["If an officer walks away with the token plugged in, someone could click 'Sign' within 15 minutes.", "Mitigation: idle lock, screen lock, and the rule 'take your token when you leave'.", "Session-only actions are weaker evidence than DSC. That is why they are never custody decisions.", "The receipt of the report is still fingerprinted and recorded, just without the PIN."]),
  "There is an honest cost. If an officer walks away with the token still plugged in, someone else could click sign within those fifteen minutes. We reduce this with the idle lock, the computer's screen lock, and a simple rule: take your token when you leave the desk. Session only actions are weaker evidence than a D S C signature. That is exactly why no custody decision is ever a session only action."),
 (S, bullets("What I need from you", ["1. Approve, or change, the verdicts on the 49 points (13 dropped).", "2. Approve three phases instead of four.", "3. Approve the lighter signing: DSC at custody moments, PIN once per sitting.", "4. Approve dropping the night duty room (S-37).", "Then I update the design and both PDFs, and a fresh verifier checks them."], True),
  "So here is what I need from you. One: approve or change my verdicts on the forty nine points, of which thirteen are dropped. Two: approve three phases instead of four. Three: approve the lighter signing, with the D S C at custody moments and the pin once per sitting. Four: approve dropping the night duty room. Once you decide, I will update the design and both PDFs, and a fresh verifier will check them. Thank you for watching."),
]

V1 = [(a, b, spoken(c)) for a, b, c in V1]
V3 = [(a, b, c if c == spoken(c) else spoken(c)) for a, b, c in V3]
VIDEOS = [("CMS-Explainer-1-Pipeline", V1), ("CMS-Explainer-2-Review-points", V2), ("CMS-Explainer-3-Our-holes-and-signing", V3)]

# ---------- video 4: why each choice
Y = "Part 4 · Why each choice"
def why(title, problem, choice, rejected, said):
    body = (f'<h1>{title}</h1><div class="grid" style="grid-template-columns:1fr 1fr;gap:26px">'
            f'<div class="card"><b>The problem</b><span style="font-size:30px">{problem}</span></div>'
            f'<div class="card"><b>What we chose</b><span style="font-size:30px">{choice}</span></div></div>'
            f'<div class="card" style="margin-top:26px"><b>Alternatives, and why not</b><span style="font-size:28px">{rejected}</span></div>')
    return (Y, body, spoken(said))

V4 = [
 (Y, bullets("Why each part exists", ["For every part: the problem, what we chose, and what else we could have done.", "One idea runs through all of it: <b>nobody should be able to change the record alone and unseen</b>, not even the people who run the machines."], True),
  "Part 4. Why is each part of the system there? For every part I will say the problem it solves, what we chose, and the alternatives we rejected, with the reason. One idea runs through all of it. Nobody should be able to change the record alone and unseen. Not an officer, not an analyst, and not even the people who run the machines."),
 why("Why a hash chain at all", "A database row can be edited, and the edit leaves no trace in the row itself.",
     "Each block carries the fingerprint of the block before it. Change one, and every later link breaks.",
     "Plain audit log table: the same admin who edits a row can edit the log. Database triggers: can be switched off by the owner.",
     "Why a hash chain at all? An ordinary database row can be edited, and the edit leaves no trace in the row. A normal audit log table does not help, because the same person who edits the row can edit the log. Triggers do not help either, because the database owner can switch them off. In a hash chain each block carries the fingerprint of the block before it, so changing one block breaks every link after it."),
 why("Why the chain alone is not enough", "Someone who controls the server can change a block and then recalculate every later block. The chain looks perfect again.",
     "A second, independent copy: the Auditor server, on a separate machine, run by a different person, with no shared passwords.",
     "Trust the chain alone: rewritten in minutes. Print the latest code daily: manual and slow, but we keep it as a backup (removable media).",
     "Here is the weakness of a hash chain on its own. A person who controls the server can change one block, then recalculate the codes of every block after it, and the chain looks perfect again. So a chain alone proves nothing against the person who runs the machine. You need a copy that person cannot reach. That is the Auditor server: a separate machine, run by a different person, sharing no passwords. If the main server's chain differs from the Auditor's copy, the change is caught. We also copy the Auditor's signed checkpoint daily to removable media, as a last fallback."),
 why("Why not a 'real' blockchain", "Hyperledger, Ethereum and others add consensus: many parties who do not trust each other must agree.",
     "A hash-chained, add-only ledger with Merkle trees, plus an independent Auditor. Trust comes from <b>separate people</b>, not from more machines.",
     "Consensus between servers of one organisation, run by the same administrators, adds cost but no trust. A public chain needs internet and exposes data. Hyperledger is heavy to run and staff.",
     "Why not a real blockchain, such as Hyperledger or Ethereum? The extra thing those systems add is consensus, where many parties who do not trust each other must agree before a block is accepted. That is valuable when several independent organisations share a ledger. Here, one organisation owns every server, and the same administrators would run every node. Consensus among them adds cost and complexity, but no real trust. A public blockchain needs the internet, which this system does not have, and it would expose information. So we keep the useful part of blockchain, the hash chain and the Merkle tree, and we get independence from separate people: the Auditor. On external anchoring, to be honest: we do not anchor to anything on the internet. Our anchor is the Auditor server, and the daily checkpoint on removable media."),
 why("Why a Merkle tree", "With 100,000 blocks, finding which one changed, and proving one case in court, must be quick and must not reveal other cases.",
     "An RFC 6962 Merkle tree over all block codes, and one over each case's blocks.",
     "Compare every block one by one: slow. Give the court the whole ledger: shows other people's cases.",
     "Why a Merkle tree? With a hundred thousand blocks, we must find which one changed quickly, and in court we must prove one case without revealing anyone else's. A Merkle tree combines the codes into a single root. Comparing two trees from the top down goes straight to the changed block. And an inclusion proof shows that one case's blocks are in the ledger, without showing the others."),
 why("Why we replaced the hourly check", "An hour is long enough to change a record, print it for court, and change it back. And the hourly check never looked at the case tables.",
     "Four layers: blocked always, compared every 30 seconds with a live alert, checked on every use, full check every hour.",
     "Check more often only: still a window, and heavy. Check only on use: misses changes to cases nobody opens.",
     "Why did we replace the single hourly check with four layers? An hour is long enough to change a record, print it for court, and change it back before the next check. Worse, the old hourly check never even looked at the case tables. Each layer covers a different gap. Blocking stops ordinary misuse completely. The thirty second comparison and the live alert shrink the window to about a minute. The check on use means nothing leaves the laboratory unchecked, even within that minute. And the hourly full check verifies every signature, which is too heavy to do every thirty seconds."),
 why("Why the ledger is the master copy", "If the tables are the truth and the ledger is only a log, a changed row and a matching changed log look normal.",
     "Every recorded field is in the block. The tables are rebuilt from the blocks, and must match them field by field.",
     "Ledger holds only a fingerprint of the row: cannot say what the original value was, or restore it.",
     "Why is the ledger the master copy, and the tables only a working copy? If the tables were the truth and the ledger just a log, a changed row with a matching changed log would look normal. So every recorded field goes into the block, and the tables must equal what the blocks say, field by field. A ledger that held only a fingerprint of each row could detect a change, but could not say what the original value was, or put it back."),
 why("Why each officer signs with a DSC", "A password proves that a login happened, not who sat at the keyboard. An admin can reset any password.",
     "Class 3 DSC on a USB token. The private key never leaves the token, so not even the server can sign for the officer.",
     "Password and OTP only: admin can reset them. Server signs on the officer's behalf: whoever runs the server holds the key. Aadhaar eSign: needs internet. Biometrics: not a legal signature, needs devices.",
     "Why does each officer sign with a D S C? A password only proves that someone logged in. And an administrator can reset any password, then log in as that officer. A D S C keeps its private key inside the U S B token, and the key never leaves it. So nobody, not even whoever runs the server, can sign as the officer. It is also an electronic signature recognised under the I T Act. We rejected server side signing, because whoever controls the server would hold every key. Aadhaar e Sign needs the internet. Biometrics are not a legal signature and need extra devices."),
 why("Why the signing program on the officer's own computer", "A tampered server could show the officer one thing and send another to the token to sign.",
     "A small program on the officer's PC shows exactly what will be signed, and works out file fingerprints itself.",
     "Let the web page show it: the page comes from the server, so a tampered server controls it.",
     "Why is there a signing program on the officer's own computer? Because a tampered server could show one thing on the web page and send something else to the token. The web page comes from the server, so we cannot trust it for this. The small program on the officer's computer shows exactly what will be signed, and calculates file fingerprints itself."),
 why("Why the Database Admin cannot even read", "Case files hold victims' chats, private photos and lock PINs. Once read, data can leak, and a read leaves no change to detect.",
     "The Database Admin's account sees only health figures. Backups run under a service account and are encrypted as they are made.",
     "Let them read but log it: the log shows the leak after it happened; it cannot undo it. Their job, backups and health, does not need content.",
     "Why can't the Database Admin even read case data? Because case files hold extremely sensitive material: victims' chats, private photographs, phone lock pins. A change can be detected and reversed. A read cannot be reversed. Once someone has seen or copied the data, the harm is done, and nothing in the record has changed for us to detect. Logging the read only tells us afterwards. And the Database Admin's real job, keeping the database healthy and backed up, does not need the content. Backups run under a service account and are encrypted as they are made."),
 why("Why two people for every user change", "Whoever controls accounts can create a fake officer, or attach their own DSC to a real officer.",
     "Super Admin proposes, Lab Manager confirms, both signed; the officer and the Auditor are told.",
     "One trusted admin: one person can then sign as anyone. Lab Manager alone: same problem, moved.",
     "Why does every user change need two people? Whoever controls accounts could create a fake officer, or attach their own D S C to a real officer's account, and then sign as that officer. So the Super Admin proposes, the Lab Manager confirms, both are signed into the ledger, and the officer and the Auditor are told."),
 why("Why the hold lives on the Auditor server", "If 'on hold' is a field in the main database, the person who changed the record can switch it off.",
     "The Auditor server keeps the hold, and refuses receipts for that case. Release needs the Auditor and the Lab Manager.",
     "Hold in the main database: undone by the same attacker. One person releases: that person can hide an incident.",
     "Why does the hold live on the Auditor server? If on hold were a field in the main database, the same person who changed the record could simply switch it off. On the Auditor server, it is out of their reach. And releasing it needs two signatures, the Auditor and the Lab Manager, so no one person can quietly close an incident."),
 why("Why write-once storage for evidence files", "A fingerprint detects a replaced file, but cannot bring the original back.",
     "Write-once storage refuses any change or replacement, plus a second nightly write-once copy.",
     "Ordinary disk with fingerprints only: we would know the file is wrong, with no way to recover it.",
     "Why write once storage for evidence files? A fingerprint tells us a file was replaced, but cannot bring the original back. Write once storage refuses any change or replacement in the first place, and a second nightly copy lets us restore if something still goes wrong."),
 why("Why no internet, no SMS", "Evidence systems are prime targets. Any outside link is a way in, and SMS needs a mobile network.",
     "The system runs on the organisation's own servers, with no outside network. One-time codes come from an authenticator device.",
     "Cloud hosting or SMS codes: data leaves the organisation and adds an attack path.",
     "Why no internet and no SMS? Evidence systems are prime targets, and every outside link is a way in. So the system runs on the organisation's own servers with no outside network. SMS needs a mobile network, so one time codes come from an authenticator device instead."),
 why("Why the Auditor server is the clock", "Without internet there is no trusted time, and a server's clock can be moved to back-date entries.",
     "All servers take time from the Auditor server; a drift of more than 60 seconds is an alert; monthly comparison with Indian Standard Time.",
     "Internet time servers: no internet. Each server's own clock: the attacker controls it.",
     "Why is the Auditor server the clock? Without the internet there is no trusted time source, and a server's clock can be moved to back date entries. So every server takes its time from the Auditor server, a drift of more than sixty seconds raises an alert, and the clock is compared with Indian Standard Time every month. We state openly that the Auditor's own administrator could move it."),
 why("Why one signature per screen, never a blind batch", "Signing many things unseen is easy to attack in court: 'the officer did not know what was signed'.",
     "One signature covers everything shown on one screen, such as a case with all its items.",
     "Batch-sign a day's work at the end: fast, but the officer never saw each item.",
     "Why one signature per screen, and never a blind batch? If an officer signs a whole day's work at once without seeing it, the defence will say the officer did not know what was signed. One signature per screen covers exactly what the officer saw, such as a case with all its items. That is also how the lighter signing in part three stays safe."),
 why("Why we say 'detectable', never 'tamper-proof'", "No software can stop a person who controls the machine. Claiming otherwise fails under cross-examination.",
     "We promise detection: any change is found, pinpointed, held and restored. The limits are written in the document.",
     "Claim 'tamper-proof': one expert witness disproves it, and the whole record loses credibility.",
     "Finally, why do we always say detectable, and never tamper proof? Because no software can stop a person who controls the machine itself. If we claimed tamper proof, one expert witness for the defence could disprove it, and the court would doubt the whole record. So we promise what we can prove: any change is found, pinpointed, held and restored, and the limits are written down openly. That honesty is itself a strength in court. That ends part four."),
]
VIDEOS.append(("CMS-Explainer-4-Why-each-choice", V4))
