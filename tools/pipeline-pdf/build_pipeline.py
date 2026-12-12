#!/usr/bin/env python3
"""Build the two PDFs in docs/reference/. Standard library only.

  CMS-Pipeline-Architecture-v2.pdf   the architecture, with phases and technology
  CMS-Gaps-Covered.pdf               every point raised and how it is covered (from gap-register.md)

Usage: python3 tools/pipeline-pdf/build_pipeline.py   (set CHROME=/path/to/chrome if not found)
Screens come from docs/04-ui/mockups/ (rebuild them with ui/screens.py).
"""
import html, os, re, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
sys.path.insert(0, os.path.dirname(HERE))
from build_tech_spec import find_chrome  # noqa: E402

UI = os.path.join(ROOT, "docs/04-ui/mockups")
OUT = os.path.join(ROOT, "docs/reference")
NAME = "Blockchain Integrated Case Management System"

# ---------- drawing helpers (black and white)
DA = ' stroke-dasharray="4 3"'
MK = '<defs><marker id="k" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M0 0L10 5L0 10z" fill="#000"/></marker></defs>'
def svg(w, h, body, mh="230mm"): return f'<svg viewBox="0 0 {w} {h}" font-family="Arial,Helvetica,sans-serif" style="width:100%;max-height:{mh}">{MK}{"".join(body)}</svg>'
def tx(x, y, t, fs=10, a="middle", w=400, it=False): return f'<text x="{x}" y="{y}" text-anchor="{a}" font-size="{fs}" font-weight="{w}"{" font-style=italic" if it else ""}>{t}</text>'.replace("font-style=italic", 'font-style="italic"')
def box(x, y, w, h, lines, bold0=True, dash=False, fs=11.5, sw=1):
    o = [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="#fff" stroke="#000" stroke-width="{sw}"{DA if dash else ""}/>']
    y0 = y + h / 2 - (len(lines) - 1) * 7.5 + 4
    return o + [tx(x + w / 2, y0 + i * 15, t, fs if i == 0 else fs - 1.5, w=700 if i == 0 and bold0 else 400) for i, t in enumerate(lines)]
def ln(d, dash=False, arrow=True): return f'<path d="{d}" fill="none" stroke="#000"{DA if dash else ""}{" marker-end=" + chr(34) + "url(#k)" + chr(34) if arrow else ""}/>'

# ---------- page helpers
CSS = """@page{size:A4;margin:17mm 15mm 15mm 15mm;@bottom-center{content:counter(page);font:9pt Arial}@top-right{content:"%s";font:8.5pt Arial}}
body{font:10.5pt/1.45 Arial,Helvetica,sans-serif;color:#000;margin:0}
h1{break-after:avoid;font-size:13pt;margin:0 0 6pt;border-bottom:1px solid #000;padding-bottom:3pt;display:flex;justify-content:space-between;align-items:baseline}h1 small{font-size:9.5pt;font-weight:400}
h2{font-size:11pt;margin:11pt 0 3pt;break-after:avoid}p{margin:0 0 6pt}.sit{font-size:10pt;margin:0 0 5pt;break-after:avoid}
ul{margin:6pt 0 0;padding-left:16pt}li{margin-bottom:3pt}td ul{margin:0;padding-left:12pt}
table{width:100%%;table-layout:fixed;border-collapse:collapse;font-size:9.6pt;margin-top:6pt}th,td{border:1px solid #000;padding:4.5pt 6pt;text-align:left;vertical-align:top}tr{break-inside:avoid}thead{display:table-header-group}td.m,th.m{text-align:center}
.pb{break-before:page}.cap{text-align:center;font-size:9pt;margin:3pt 0 8pt}img.ui{border:1px solid #000;display:block;margin:0 auto}.keep{break-inside:avoid;margin-top:6pt}
.arr{text-align:center;font-size:10pt;margin:2pt 0 8pt}.arr svg{display:block;margin:0 auto 2pt}
.feat{display:grid;grid-template-columns:1fr 1fr;gap:8pt;margin-top:8pt}.fb{border:1px solid #000;padding:8pt 11pt}.fb b{display:block;font-size:11pt;margin-bottom:3pt}.fb span{font-size:10pt}
.box{border:1.5px solid #000;padding:8pt 11pt;margin:8pt 0}""" % NAME
def ul(items): return "<ul>" + "".join(f"<li>{i}</li>" for i in items) + "</ul>"
def tbl(heads, rows, widths, centre=()):
    c = lambda i: ' class="m"' if i in centre else ""
    return ('<table><colgroup>' + "".join(f'<col style="width:{w}">' if w else "<col>" for w in widths) + '</colgroup><thead><tr>' +
            "".join(f"<th{c(i)}>{h}</th>" for i, h in enumerate(heads)) + "</tr></thead><tbody>" +
            "".join("<tr>" + "".join(f"<td{c(i)}>{v}</td>" for i, v in enumerate(r)) + "</tr>" for r in rows) + "</tbody></table>")
def h1(t, phase=""): return f"<h1><span>{t}</span>{f'<small>{phase}</small>' if phase else ''}</h1>"
def arr(t): return f'<div class="arr"><svg width="14" height="22"><path d="M7 0 V18 M1 12 L7 20 L13 12" stroke="#000" stroke-width="1.4" fill="none"/></svg>{t}</div>'
count = {"screen": 0, "fig": 0}
screens = {}
def shot(name, cap, pre="", w="100%"):
    count["screen"] += 1; screens[name] = count["screen"]
    path = os.path.join(UI, name + ".png")
    if not os.path.exists(path): sys.exit(f"missing screen {path}; run ui/screens.py")
    return f'<div class="keep">{pre}<img class="ui" style="width:{w}" src="file://{path}"><p class="cap">Screen {count["screen"]}: {cap}</p></div>'
def fig(drawing, cap):
    count["fig"] += 1
    return f'<div class="keep">{drawing}<p class="cap">Figure {count["fig"]}: {cap}</p></div>'

# ---------- figure: 12-step workflow
def fig_workflow():
    X = {"io": 70, "lm": 205, "tl": 340, "an": 475}; SX, W, H, G, top = 615, 126, 38, 52, 52
    steps = [("io", "1. Register case", "FIR, sections, due date", "DB"), ("io", "2. Add evidence items", "condition · photos · files", "Storage"),
             ("lm", "3. Acceptance check", "seals, documents", "DB"), ("lm", "4. Set priority", "Critical / Urgent / Routine", "DB"),
             ("tl", "5. Assign analyst", "for each item", "DB"), ("an", "6. Receive and verify", "image · fingerprint", "DB"),
             ("an", "7. Examine, report", "signed with DSC", "Storage"), ("tl", "8. Technical review", "never own report", "DB"),
             ("lm", "9. Final review", "approve and release", "DB"), ("io", "10. Receive report", "IO downloads it", "DB"),
             ("an", "11. Re-seal items", "new seal number", "DB"), ("io", "12. Items returned", "IO signs, case closes", "DB")]
    o = []
    for k, lab in [("io", "Investigating Officer"), ("lm", "Lab Manager"), ("tl", "Team Lead"), ("an", "Analyst")]:
        o += box(X[k] - 64, 6, 128, 28, [lab], fs=10.5)
        o.append(f'<line x1="{X[k]}" y1="34" x2="{X[k]}" y2="{top + G * 12 - 10}" stroke="#000" stroke-width=".5" stroke-dasharray="1 3"/>')
    o += box(SX - 55, 6, 110, 28, ["System"], fs=10.5)
    pos = []
    for i, (k, a, b, st) in enumerate(steps):
        y = top + i * G; pos.append((X[k], y)); o += box(X[k] - W / 2, y, W, H, [a, b], fs=10.6)
        o.append(f'<line x1="{X[k] + W / 2}" y1="{y + H / 2}" x2="{SX - 55}" y2="{y + H / 2}" stroke="#000" stroke-width=".5" stroke-dasharray="1 2"/>')
        o += box(SX - 55, y + 5, 110, 28, [f"{st} + Blockchain"], bold0=False, fs=9.5)
    for i in range(11):
        (x1, y1), (x2, y2) = pos[i], pos[i + 1]; m = y1 + H + 7
        o.append(ln(f"M{x1} {y1 + H} L{x1} {m} L{x2} {m} L{x2} {y2 - 1}"))
    y3 = pos[2][1]; o.append(ln(f"M{X['lm'] - W / 2} {y3 + 28} L3 {y3 + 28} L3 {pos[1][1] + 19} L{X['io'] - W / 2 - 1} {pos[1][1] + 19}", dash=True)); o.append(tx(10, y3 + 40, "rejected, with reason", 9, "start", it=True))
    y7, y8, y9 = pos[6][1], pos[7][1], pos[8][1]
    o.append(ln(f"M{X['tl'] + W / 2} {y8 + 29} L{X['an'] + 40} {y8 + 29} L{X['an'] + 40} {y7 + H + 1}", dash=True)); o.append(tx(X["tl"] + W / 2 + 5, y8 + 41, "returned, with reason", 9, "start", it=True))
    o.append(ln(f"M{X['lm'] + W / 2} {y9 + 29} L{X['an'] + 52} {y9 + 29} L{X['an'] + 52} {y7 + H + 1}", dash=True)); o.append(tx(X["lm"] + W / 2 + 5, y9 + 41, "returned, with reason", 9, "start", it=True))
    yb = top + G * 12 - 4; o += box(4, yb, 676, 26, ["Auditor server: receives every block, checks the record, on a separate machine."], bold0=False, fs=10.5)
    return svg(690, yb + 30, o, "196mm")

# ---------- figure: how a change is detected
def fig_chain():
    o = []
    def blk(x, y, n, data, prev, code, mark=None):
        r = [f'<rect x="{x}" y="{y}" width="124" height="80" fill="#fff" stroke="#000" stroke-width="{2 if mark else 1}"/>', tx(x + 62, y + 17, f"Block {n}", 11, w=700), tx(x + 62, y + 35, data, 9.5), tx(x + 62, y + 52, f"previous: {prev}", 9.5), tx(x + 62, y + 69, f"code: {code}", 9.5, w=700)]
        return r + ([tx(x + 112, y + 16, mark, 14, w=700)] if mark else [])
    for y, title, rows, aud in [(24, "Normal", [("Case registered", "—", "a3f9", None), ("Case accepted", "a3f9", "7c21", None), ("Items assigned", "7c21", "e04b", None), ("Item received", "e04b", "91aa", None)], ["Auditor's copy", "code: 91aa ✓"]),
                                (138, "If Block 2 is changed", [("Case registered", "—", "a3f9", None), ("Case accepted*", "a3f9", "5d0c", "✗"), ("Items assigned", "7c21", "e04b", "✗"), ("Item received", "e04b", "91aa", None)], ["Auditor's copy of", "Block 2: 7c21 ≠ 5d0c ✗"])]:
        o.append(tx(10, y - 8, title, 11, "start", 700))
        for i, (d, p, c, m) in enumerate(rows):
            o += blk(10 + i * 140, y, i + 1, d, p, c, m)
            if i < 3: o.append(ln(f"M{134 + i * 140} {y + 40} L{148 + i * 140} {y + 40}"))
        o.append(ln(f"M554 {y + 40} L568 {y + 40}")); o += box(570, y + 10, 124, 60, aud, fs=10.8)
    o += [tx(212, 236, "changed: new code", 9.5, it=True), tx(352, 236, "link broken", 9.5, it=True)]
    return svg(700, 244, o, "90mm")

# ---------- figure: four layers
def fig_layers():
    o = box(6, 70, 104, 54, ["Change", "by any user,", "incl. admins"], fs=11)
    data = [("1. Blocked", ["No administrator's", "database account can", "read or change cases"], "always"), ("2. Live alert", ["The Auditor compares", "every record with", "its own copy"], "within 60 seconds"),
            ("3. Check on use", ["Record checked when", "opened; files too", "before release"], "every time"), ("4. Full check", ["Every block, signature,", "record and the", "Auditor's copy"], "every hour")]
    for i, (a, b, t) in enumerate(data):
        x = 140 + i * 141; o += box(x, 40, 128, 88, [a] + b, fs=11.5); o.append(tx(x + 64, 146, t, 10.5, w=700))
        o.append(ln(f"M{110 if i == 0 else x - 13} 97 L{x - 2} 97", dash=i > 0))
    o += [tx(6, 24, "Each layer is a further chance to catch a change.", 10.5, "start", it=True)]
    return svg(704, 154, o, "62mm")

# ---------- figure: incident
def fig_incident():
    o = []
    a = [("Change found", "record ≠ ledger"), ("Alert", "Lab Manager + Auditor"), ("Case on hold", "kept on Auditor server"), ("Original restored", "by two people together")]
    b = [("Printed in court", "package of the case"), ("Hold released", "new ledger block"), ("Two signatures", "Auditor + Lab Manager"), ("Incident record", "what, when, who, cause")]
    for i, (p, q) in enumerate(a):
        o += box(10 + i * 175, 10, 150, 48, [p, q]);
        if i < 3: o.append(ln(f"M{160 + i * 175} 34 L{183 + i * 175} 34"))
    o.append(ln("M610 58 L610 84"))
    for i, (p, q) in enumerate(b):
        o += box(10 + i * 175, 86, 150, 48, [p, q])
        if i < 3: o.append(ln(f"M{185 + i * 175} 110 L{162 + i * 175} 110"))
    return svg(700, 142, o, "52mm")

# ---------- figure: system overview
def fig_system():
    o = []
    for i, u in enumerate(["Investigating Officer", "Lab Manager", "Team Lead", "Analyst"]):
        o += box(14 + i * 112, 8, 106, 34, [u], fs=10); o.append(ln(f"M{67 + i * 112} 42 L{67 + i * 112} 56 L235 56", arrow=False))
    o.append(ln("M235 56 L235 74")); o += box(125, 76, 220, 38, ["Sign-in", "password + one-time code + DSC"], fs=11)
    o += ['<rect x="8" y="126" width="454" height="166" fill="none" stroke="#000" stroke-width=".7"/>', tx(16, 142, "Main server", 10.5, "start", 700)]
    o.append(ln("M235 114 L235 138")); o += box(115, 140, 240, 42, ["Application server", "all actions pass through here"])
    for x, lab in [(20, ["Blockchain ledger", "master copy of", "every action"]), (175, ["Database", "working copy of", "case records"]), (330, ["Evidence storage", "files, write-once"])]:
        o.append(ln(f"M235 182 L235 200 L{x + 60} 200 L{x + 60} 222")); o += box(x, 224, 120, 56, lab, fs=11)
    o += box(520, 8, 150, 34, ["Auditor"], fs=10.5); o.append(ln("M595 42 L595 138"))
    o += box(520, 140, 150, 140, ["Auditor server", "separate machine", "", "copy of every block", "live alerts, holds", "hourly check", "clock, audit log"], fs=11.5)
    o.append(ln("M355 152 L518 152")); o.append(tx(408, 147, "every block", 9.5, it=True)); o += [ln("M520 212 L235 212 L235 222"), tx(491, 207, "30 s check", 9.5, it=True)]
    o.append(ln("M520 170 L357 170")); o.append(tx(408, 184, "signed receipt · hold", 9.5, it=True))
    o.append(ln("M235 280 L235 302 L540 302 L540 282")); o.append(tx(400, 314, "database's own command log", 9.5, it=True))
    o += box(20, 372, 130, 46, ["Super Admin", "users, server health"], dash=True)
    o += box(200, 372, 150, 46, ["Access gateway", "records every session"])
    o += [ln("M150 395 L198 395", dash=True), ln("M275 372 L275 332 L80 332 L80 294", dash=True), ln("M350 395 L620 395 L620 282", dash=True)]
    o += [tx(92, 346, "upkeep of the server: no case content", 9.5, "start", it=True), tx(485, 389, "every admin session copied", 9.5, it=True)]
    return svg(690, 446, o, "112mm")

# ---------- figure: technology
def fig_tech():
    o = box(10, 20, 150, 96, ["Officer's computer", "web browser", "React + TypeScript", "DSC token (PKCS#11)"], fs=11.5)
    o += box(230, 10, 200, 46, ["Application server", "Go"]); o += box(230, 92, 94, 52, ["Database", "PostgreSQL"], fs=11); o += box(336, 92, 94, 52, ["Storage", "write-once", "NAS"], fs=11)
    o += box(510, 10, 170, 46, ["Auditor server", "Go + PostgreSQL"]); o += box(510, 92, 170, 52, ["Offline verifier", "Go, one program file", "for court or defence"], fs=11, dash=True)
    o += [ln("M160 33 L228 33"), tx(194, 27, "TLS", 10), ln("M430 33 L508 33"), tx(469, 27, "mutual TLS", 10), ln("M277 56 L277 90"), ln("M383 56 L383 90")]
    o += [ln("M430 118 L508 118", dash=True), tx(469, 112, "court package", 9)]
    return svg(690, 152, o, "48mm")

# ---------- figure: phases
def fig_phases():
    o = []
    for i, (a, b, c, d) in enumerate([("Phase 1", "MVP", "Every step recorded,", "changes detected"), ("Phase 2", "Court and pilot", "Court package,", "first real cases"), ("Phase 3", "Retention", "Retention periods,", "court-ordered erasure")]):
        o += box(8 + i * 231, 8, 200, 78, [a, b, c, d], fs=12.5, sw=2 if i == 0 else 1)
        if i < 2: o.append(ln(f"M{208 + i * 231} 47 L{239 + i * 231} 47"))
    return svg(690, 94, o, "34mm")

# ---------- content
P1, P2, P12 = "Phase 1 (MVP)", "Phase 2", "Phases 1 and 2"

FEATURES = [("Chain of custody", "Every handover is recorded, from registration until the item is returned."), ("Evidence integrity", "SHA-256 fingerprint of each file at entry, and of each device image when it is made. Stored files are checked again before release and in nightly turns; device images, which stay on laboratory storage, when used."),
            ("Tamper-evident record", "Blockchain ledger. A change is refused, or normally found within 60 seconds."), ("Signed by the officer", "Every custody step and decision signed with the officer's own DSC; PIN once per sitting."),
            ("No single control", "Administrator accounts cannot read or change a case. User changes need two people."), ("Independent audit", "The Auditor, on a separate server, keeps a copy of every block."),
            ("Court-ready", "Court package with full history and the Section 63 certificate, Parts A and B."), ("Own servers", "Runs in the organisation's data centre. No outside network.")]

# One row per feature: (area, feature, phase). This is the table the reader uses to see which phase covers what.
MATRIX = [
 ("Sign-in and users", [("Password, one-time code and DSC; six roles; refused unless allowed", 1), ("Administrator accounts see no case content; user changes need two people", 1), ("Acting officer: duties handed over for fixed dates when someone is on leave; every action shows “acting for”", 2)]),
 ("Intake", [("Case details with FIR, police station, sections, court and legal due date", 1), ("Device details for the Section 63 certificate; condition and power state; photographs", 1), ("Lock PIN or pattern encrypted, seen only by the assigned analyst", 1)]),
 ("Workflow", [("Twelve steps with returns; one analyst for each item; no one reviews their own report", 1), ("Items re-sealed and returned to the IO", 1), ("DSC only at custody steps and decisions; PIN once per sitting; only the report download and comments are session actions", 1), ("Amended report: a released case is reopened, and the old report stays", 2)]),
 ("Ledger and Auditor", [("Blockchain ledger with Merkle tree; signature inside every signed block", 1), ("Auditor server: copy of every block, live alert, check on use, hourly check", 1), ("Stored files checked in nightly turns; second nightly copy", 1), ("Hold, restore and release with two signatures", 1), ("Signatures checked as at the time received, after the certificate expires", 1)]),
 ("Screens", [("Dashboard for each role; custody timeline; audit log", 1), ("Turnaround time, time at each step, rejections by unit", 2)]),
 ("Court", [("Court package: report, timeline, ledger proof, incidents", 2), ("Section 63 certificate (Parts A and B), or Section 65B for older cases", 2), ("Offline verifier program", 2)]),
 ("Validation", [("Validation record of this system, before the pilot (ISO/IEC 17025, clause 7.11)", 2)]),
 ("Operations", [("Access gateway that records administrator sessions", 2), ("Encrypted nightly backup with a tested restore; load test; pilot", 2), ("Retention period or court order, then secure erasure (NIST SP 800-88) with two signatures", 3)]),
]
READY = [("1. MVP", "B0–B4", "A case goes through all 12 steps. A change made with full control of the server is normally found within 60 seconds, the case is held, and only two signatures release it."),
         ("2. Court and pilot", "B5–B6", "A court package is verified on a separate computer. Backup and restore are tested. The pilot is running."),
         ("3. Retention", "B7", "A file is erased only after its retention period or on a court order, with two signatures, and its ledger record and fingerprint stay.")]

TECH = [("Application server, Auditor server, offline verifier", "<b>Go</b>", "One language for all three, so the verifier in court uses the same code as the server. Its standard library covers hashing, certificates and web."),
        ("Database and ledger", "<b>PostgreSQL</b>", "Saves a record and its ledger block together or not at all. Permissions make the ledger add-only. Built-in command log."),
        ("Screens", "<b>React + TypeScript</b>", "Runs in the browser; nothing to install except the DSC driver and signing program."),
        ("Signing program", "<b>Small program on the officer's computer</b>, chosen in build step B1", "Holds the DSC PIN for one sitting; shows what is about to be signed; fingerprints files itself; checks receipts and the released report directly with the Auditor."),
        ("Ledger", "<b>SHA-256 hash chain + Merkle tree</b> (RFC 6962)", "Finds a changed block quickly, and proves one case without showing the others."),
        ("Signatures", "<b>Class 3 DSC</b> on USB token (PKCS#11, X.509)", "Electronic signature recognised under the IT Act 2000."),
        ("One-time code", "<b>Authenticator device</b> (TOTP, RFC 6238)", "Works with no outside network. No SMS."),
        ("Passwords and secrets", "<b>Argon2id; AES-256-GCM</b>", "Passwords are kept only as a slow one-way hash; lock PINs are encrypted."),
        ("Network", "<b>TLS</b>, with both sides verified between servers", "All traffic encrypted."),
        ("Evidence storage", "<b>Write-once NAS</b>", "Refuses change or replacement of a saved file.")]
NOTUSED = "Not used: Hyperledger or any other multi-party blockchain, public chains, tokens, cloud services, SMS, GPU, and live links to outside systems such as ICJS, CCTNS or e-Sakshya. FIR details are stored in separate fields, so the data is ready if a link is approved later."

BASIS = [("Request with case details and list of exhibits", "West Bengal Police CFDEEL, Form FM-01", "1–2"), ("Request raised online; priority request; e-signature; tracking at every stage", "Haryana FSL, TraKea system", "1–12"),
         ("Seals checked; forwarding letter and attested documents", "Delhi FSL guidelines; CFDEEL Form FM-30", "3"), ("Evidence examined by a notified laboratory", "IT Act 2000, Section 79A (CFDEEL notified 2023)", "6–7"),
         ("Officers sign custody steps and decisions electronically", "IT Act 2000 (Digital Signature Certificate)", "1–9, 11–12"), ("Certificate for electronic records, Parts A and B, with hash value", "Bharatiya Sakshya Adhiniyam 2023, Section 63 and Schedule; upheld in <i>Pune Bar Association v. Union of India</i>, Supreme Court, 22 May 2026", "2, 10"),
         ("Older matters stay under the earlier law", "Bharatiya Sakshya Adhiniyam 2023, Section 170(2); Indian Evidence Act 1872, Section 65B", "1, 10"), ("Competence of testing laboratories", "ISO/IEC 17025:2017", "5–9")]

def matrix():
    rows = ""
    for area, feats in MATRIX:
        for i, (f, p) in enumerate(feats):
            lead = f'<td rowspan="{len(feats)}"><b>{area}</b></td>' if i == 0 else ""
            rows += f'<tr>{lead}<td>{f}</td>' + "".join(f'<td class="m">{"●" if p == n else ""}</td>' for n in (1, 2, 3)) + "</tr>"
    return ('<table style="font-size:9.2pt"><colgroup><col style="width:88pt"><col><col style="width:44pt"><col style="width:44pt"><col style="width:58pt"></colgroup>'
            '<thead><tr><th>Area</th><th>Feature</th><th class="m">1<br>MVP</th><th class="m">2<br>Court</th><th class="m">3<br>Retention</th></tr></thead><tbody>' + rows.replace("<td>", '<td style="padding:3pt 6pt">').replace('<td class="m">', '<td class="m" style="padding:3pt">') + "</tbody></table>")

def architecture():
    b = f"""<section>{h1("1. Purpose")}
<p>The {NAME} records the full handling of digital evidence, from the registration of a case until the report is released and the items are returned.</p>
<p>Every action is saved in a blockchain ledger, and every custody step and decision is signed by the officer who takes it. An independent Auditor server receives every entry and checks the whole record. The organisation can therefore show, for internal governance and in court, who recorded each step and when, and that a later change to the record can be detected. The limits are stated in Section 7.</p>
<div style="height:8pt"></div>{h1("2. Key features")}<div class="feat">{"".join(f'<div class="fb"><b>{a}</b><span>{c}</span></div>' for a, c in FEATURES)}</div>
<div class="box" style="margin-top:12pt"><b>Version 2.</b> This version answers the review of the first version. The main changes: a change is normally found within 60 seconds instead of one hour; administrator accounts see no case content; legal and device details are recorded at intake; each item has its own analyst; items are returned and signed for; officers type their DSC PIN once per sitting instead of for every action; and the system is delivered in three phases (Section 11). Where a section belongs to one phase, its top right says so.</div>
{fig_phases()}</section>

<section class="pb">{h1("3. Roles and case workflow", P1)}
<p>Each user holds exactly one role. The two reviews are always by two different people, and never by the author of the report.</p>
{tbl(["Role", "What the role does", "Signs with DSC", "Never does"], [
 ["<b>Investigating Officer (IO)</b>", "Registers the case and its items, receives the report, takes the items back", "Submit; return of items; change of IO (new IO)", "Sees another officer's case"],
 ["<b>Lab Manager</b>", "Accepts or rejects a case, sets priority, gives the final review and releases the report; confirms user changes; co-signs the release of a hold", "Acceptance or rejection; final review and release; reason for keeping an item; “Not examined”; change of IO; user changes; maintenance window; hold release", "Reviews a report they reviewed technically"],
 ["<b>Team Lead</b>", "Assigns each item to an analyst and gives the technical review", "Assignment and reassignment; technical review", "Reviews their own report"],
 ["<b>Analyst</b>", "Receives each assigned item, examines it, writes the report, re-seals it", "Receipt; imaging fingerprints or a mismatch; lock-PIN reveal; report; re-seal; change of analyst", "Sees items not assigned to them"],
 ["<b>Auditor</b>", "An independent person who works on the separate Auditor server: watches alerts and checks, keeps the incident record, co-signs the release of a hold", "Incident record; hold release; maintenance window; changes to the Lab Manager's account", "Changes a case record"],
 ["<b>Super Admin</b>", "Proposes changes to users, roles and certificates; watches server and database health and backups", "Proposed user changes", "Sees, changes or signs any case record"]],
 ["96pt", "", "150pt", "100pt"])}
<p style="font-size:9.6pt">There is no separate Database Admin: database health is watched from the Super Admin's account, which cannot read case tables.</p>
{fig(fig_workflow(), "Case workflow in 12 steps. Dashed arrows: returned with a reason.")}
{ul(["Every action is added to the blockchain ledger. Custody steps and decisions are also signed with the officer's DSC. Only two actions, which change no record, custody or decision, are <b>session actions</b>: downloading the report and adding a comment. They are recorded with the officer's sign-in, without a DSC signature.", "The DSC PIN is typed once per sitting, into the signing program on the officer's own computer, never into the web page. The program shows what is about to be signed, and the officer clicks “Sign”. The token locks after 15 minutes idle, on sign-out or removal. One signature covers one screen; nothing unseen is signed. One click may assign several cases, one signed block per case.", "Steps 5 to 7 are per item. Receipt is one signature; a device's imaging fingerprints, a second. A mismatch is recorded; the Lab Manager may sign the item “Not examined”. Changes of analyst or IO are signed, and every handover is recorded. Two different people review, never the author. An IO sees only their own cases; an analyst, their own items."])}</section>

<section class="pb">{h1("4. Case and evidence intake", P1)}
{ul(["The legal due date is entered by the IO, and every queue sorts by it within each priority. It is not calculated, because special laws set different periods.", "Device details match the Section 63 certificate: make, model, colour, serial number, and IMEI, UIN, UID, MAC or Cloud ID.", "The condition of the device is recorded at seizure and at arrival: power, network isolation (flight mode, shielded bag), battery, damage, SIM and memory card. Photographs are required both times.", "The lock PIN or pattern is encrypted. In the application, only the analyst assigned to the item can see it, and each time is signed and recorded.", "When files are uploaded, the source's signed Part A certificate is asked for.", "Full device images stay on the laboratory's own storage. Only their fingerprints are in the ledger.", "The officer's own computer works out the SHA-256 fingerprint of each uploaded file, and will not sign if the server's value differs. For a sealed device, the fingerprint taken at imaging is compared with the one taken at verification, and a mismatch is recorded."])}
<div style="height:8pt"></div>{shot("intake-a", "Investigating Officer · Case details, with the legal details and due date.")}{shot("intake-b", "Investigating Officer · Evidence items, with device details and condition.")}</section>

<section class="pb">{h1("5. Blockchain ledger and detection of changes", P1)}
<p>Every action is saved as a block. A block holds all recorded details, the file fingerprints, the officer's DSC signature and certificate (or, for a session action, the number of the sign-in record), and the code of the previous block. The <b>ledger is the master copy</b>; the database tables are a working copy that is compared with it.</p>
{fig(fig_chain(), "How a changed block is found")}{fig(fig_layers(), "Four layers of protection")}
{ul(["Every 30 seconds the Auditor server compares every case record with its own copy. The database's own command log is also sent to it, so a refused or unexpected command also raises an alert. If no comparison is completed for 60 seconds, that is an alert too. The case is placed on hold at once, so an alert raised at night waits safely for the Lab Manager's and the Auditor's next sign-in.", "The Auditor server keeps a copy of every whole block and answers with a signed receipt. Until then the screen says “Signed, awaiting Auditor”. The system will not release a report or court package without receipts for every block of the case.", "The ledger can only be added to. A mistake is corrected by a new signed entry that names the earlier one. After acceptance only free text can be corrected this way; identity details such as the IMEI also need the Lab Manager; after release nothing is. A decision, seal number or fingerprint is never corrected.", "Before giving a receipt, the Auditor checks that the signer may take that action on that case, refuses a custody action sent as a session action, and that the time the officer signed is within 11 minutes of saving. Every hour it signs a checkpoint of its own copy.", "Stored files are fingerprinted again before release, and in nightly turns, each at least once in 30 days. The IO downloads the report only through the signing program. It checks each report against the fingerprint named in the release block, which it fetches directly from the Auditor server; a difference is shown to the IO and alerts the Auditor.", "Several officers can sign at the same moment: each signs a one-time ID, and the database gives the block numbers one at a time."])}
{shot("alert", "Auditor · Block #48186 was changed at 01:58:47 and found at 01:58:52.", arr("If a change gets through, the Auditor sees:"))}
{shot("labmanager", "Lab Manager · Alert received; case 311/2026 on hold.", arr("The Lab Manager is alerted at once. The Lab Manager's dashboard later that morning:"))}</section>

<section class="pb">{h1("6. Incident and release of a hold", P1)}
{fig(fig_incident(), "From a change to the release of the hold")}
{ul(["The hold is kept on the Auditor server, so changing the main database or disconnecting the Auditor server does not lift it. Its ledger block, with the incident number, is added after the restore.", "If the change is in no single case, such as a user record, the whole ledger is held. The same happens if the Auditor refuses an entry (honest entries waiting behind it are saved again afterwards from what the officers signed), if the Auditor's check of its own copy fails, or after the Auditor server is restored from a backup; two people then compare its count with a checkpoint kept on removable media.", "If the Auditor server cannot be reached, the main server keeps its last signed list of holds and goes on refusing those cases.", "The Auditor server first checks its own copy. The Lab Manager and the Auditor then open a sealed emergency account together, which no one person can open, and put the original back. Evidence files come from a second nightly copy; a file that cannot be restored is named in the release and shown in the court package. The ledger value then returns to exactly the Auditor's value.", "The hold is released only when both the Auditor and the Lab Manager sign. A third signature, such as the CISO's, is not needed; the CISO can be given the printed record.", "Every incident of a case is printed in its court package (Phase 2). The gateway session number on these screens appears from Phase 2."])}
{shot("incident", "Auditor and Lab Manager · Incident ALR-0091: one signature given, one awaited.")}</section>

<section class="pb">{h1("7. If someone tries to see or change a record", P12)}
<p>Administrators run the system, but their accounts cannot see or change case records. Each attempt made through them is refused and recorded on the Auditor server.</p>
<h2>Situation 1: The Super Admin tries to open a case</h2><p class="sit">Refused and recorded. The Super Admin manages users, but each change to a user, role or certificate must be confirmed by the Lab Manager, and the officer and the Auditor are told, so one person alone cannot become an officer.</p>
{shot("superadmin", "Super Admin · Case records not available; a user change awaits the Lab Manager.")}
<h2>Situation 2: The Super Admin tries to open or delete their own activity log</h2><p class="sit">Admin activity is kept on the Auditor server. The attempt is refused and recorded.</p>
{shot("sa-log", "Super Admin · Activity log not available to admin accounts.")}
<h2>Situation 3: A Super Admin tries to read or change a record through the database</h2><p class="sit">The Super Admin's database account may only view health figures. The database refuses, and the Auditor is alerted within 60 seconds.</p>
<h2>Situation 4: Someone with full control of the server changes a record</h2><p class="sit">No software can refuse a person who controls the machine itself. The change is normally detected within 60 seconds, the case is placed on hold, and the system will not release it. The gateway shown on this screen is Phase 2.</p>
{shot("audit-db", "Auditor · Situations 3 and 4: two commands refused with an alert, then a change detected.")}
<h2>What the system cannot do</h2>{ul(["It cannot <b>refuse</b> a person with full control of the main server. It detects the change. If that person also makes the server give the Auditor false answers, the change may stay hidden for longer, but the Auditor's copy cannot be changed from the main server, so a record that differs from it fails the check of the court package. Such a person could also read case data and lock PINs, and reading cannot be detected. For this reason the master password is sealed in two halves.", "The Auditor server holds case details, so its administrator could read them. That person is named by the organisation, and the disk and backups are encrypted.", "If the Auditor server's administrator and a main-server administrator act together, the checks can be defeated. The Lab Manager and the Auditor together could misuse the emergency account; its use is logged. The Super Admin and the Lab Manager together could register a false certificate; the officer is told.", "The Auditor server's administrator, alone, could move the clock of all servers or lift a hold. Their log is chained to the main server, so deleting it would show.", "An officer who leaves the DSC token in the computer leaves up to 15 minutes in which someone else could click “Sign”. Officers take the token with them, and the computer's screen lock also applies.", "A session action (a download or a comment) rests on the main server's record and the Auditor's receipt, not on the officer's signature. For this reason session actions never change a record, custody or decision.", "It shows that a record is unchanged since it was entered, unless the people named above act together. It does not show that the evidence was genuine before that."])}</section>

<section class="pb">{h1("8. System overview", P12)}
{fig(fig_system(), "System overview. Dashed: no right to see or change any case record.")}
{ul(["All users work through one application server. The one-time code comes from an authenticator device; there is no SMS.", "The Auditor server is separate, has its own sign-in and screens, and works even if the main server is down. It is looked after by one named person from outside the laboratory's IT staff, who has no account in the system. It is the clock for all servers, and a server that differs by more than 60 seconds raises an alert.", "The system runs on the organisation's own servers, with no outside network. One named person looks after the main server and one the evidence storage. The storage refuses deletion until a file's retention period ends.", "The access gateway is added in Phase 2. Until then, administrators work from one named computer and the database command log records their database commands.", "A software update is done in a maintenance window opened and closed by the Auditor and the Lab Manager."])}
<h2>How each user sees the system</h2>
{shot("login", "Sign-in for all users: password, one-time code and DSC. The DSC PIN is typed in the signing program, not on this page.", w="62%")}{shot("io-dash", "Investigating Officer · Dashboard.")}
{shot("tl-dash", "Team Lead · Assigns an analyst to each item and signs with DSC.")}{shot("an-dash", "Analyst · Own queue, sorted by priority and due date. The Lab Manager dashboard is Screen %d." % screens["labmanager"])}
<h2>Where each action is saved</h2>
{shot("case-timeline", "Case custody timeline: each step with its signature or session mark, and its ledger block.")}{shot("ledger", "Auditor · Blockchain ledger. Each block holds the code of the block before it.")}
{shot("checks", "Auditor · Integrity checks. After the restore, the calculated value again equals the Auditor's copy.")}</section>

<section class="pb">{h1("9. Court package and return of items", P12)}
<h2>Court package (Phase 2)</h2>
{ul(["Contents: report, custody timeline, ledger blocks of the case, proof from the Auditor, file fingerprints, incidents and certificates. An offline verifier program checks it on any computer, using the Auditor's key and the verifier's own fingerprint, printed and signed on paper at installation, never taken from the package.", "Certificate: Section 63 of the Bharatiya Sakshya Adhiniyam 2023, Part A and Part B, pre-filled. For a matter already pending before 1 July 2024, Section 65B of the Indian Evidence Act 1872. Wording to be approved by the law officer.", "The blocks of a case are numbered 1, 2, 3… and the Auditor signs the count, so a missing block is visible.", "DSC certificates expire before some trials end. Each signature is therefore kept with its certificate and revocation list, and is checked as at the time the Auditor received it. New revocation lists arrive on removable media, as a two-person step. An outside timestamp service (RFC 3161) is not used, because it would need a network link out. The time rests on the Auditor server's clock, which is compared monthly with Indian Standard Time. If a certificate is later found to have been withdrawn before it signed, an alert names every block signed with it.", "Court documents call the record a “hash-chained, add-only ledger with an independent auditor”, and claim nothing more."])}
{shot("court-package", "Lab Manager · Court package with the certificate.", w="78%")}
<h2>Return of items (Phase 1)</h2><p class="sit">The laboratory re-seals each item with a new seal number, seal impression and photograph. The IO signs for it, and the person handing it over is recorded. If an item is kept, the Lab Manager signs the reason. The case then closes.</p>
{shot("item-return", "Steps 11 and 12 · Items re-sealed and returned.")}</section>

<section class="pb">{h1("10. Technology")}
{fig(fig_tech(), "Technology used")}{tbl(["Part", "Technology", "Why"], TECH, ["120pt", "135pt", ""])}<p style="margin-top:8pt"><b>{NOTUSED.split(":")[0]}:</b>{NOTUSED.split(":", 1)[1]}</p></section>

<section class="pb">{h1("11. Phases")}
{fig(fig_phases(), "Three phases")}<p><b>MVP</b> (minimum viable product) means the smallest version that does the whole job safely. Real cases are entered only from the pilot in Phase 2. The build plan splits the work into build steps B0 to B7.</p>{tbl(["Phase", "Build plan", "Ready when"], READY, ["110pt", "62pt", ""])}
<h2>Which phase covers what</h2><p style="font-size:9.6pt">The tool and version used are named in every report from Phase 1, with the tool's own log attached.</p>{matrix()}
<h2>Not built, and why</h2><p style="font-size:9.6pt">Some points raised in the review are not built. Tool, calibration, analyst-competence and training records, bench notes, separate review checklists and corrective action are kept by the laboratory's own quality system; the analysts are already trained and authorised, and every review comment is already a ledger block. A second hash (MD5 or SHA-1) is in the tool's own log, attached to each report. Court summonses, weighted workload, interim reports, very large uploads, storage tiers and outside timestamps are not part of the custody record, or are not needed. The reason for each is in the gaps document.</p></section>

<section class="pb">{h1("12. Basis in established practice")}{tbl(["Practice", "Source", "Step"], BASIS, ["", "215pt", "44pt"])}</section>"""
    return b

# ---------- gaps PDF, generated from gap-register.md
SEE = dict(zip([f"G-{i:02d}" for i in range(1, 50)],
    "5, 7|5|5|8|6|8|9|9|7|7|4|4|9|9|4|4|—|4|3, 9|11|11|3|11|4, 11|11|11|11|11|11|3|11|11|11|3|11|10|11|3|6|9|9|5, 6|4|4|9|11|3|11|11".split("|")))
SEE.update(zip([f"S-{i:02d}" for i in range(1, 48)], "7|5|5|5, 6|6|5|5|5|9|5|8|8|4|11|5|6|6|5|3|9|8|3, 9|5|4|5|8|5, 7|6|6|6|5|5|9|4|8|3|5|7|5|5|3|3|5, 6|6|7|5|1, 4".split("|")))
PHASE = {"P1": "1 · MVP", "P2": "2 · Court", "P3": "3 · Retention", "—": "—"}
SEE.update({k: "—" for k in ("G-23", "G-25", "G-26", "G-27", "G-28", "G-29", "G-31", "G-33", "G-35", "G-48")})
SEE.update({"G-24": "4", "G-32": "11", "G-49": "3", "S-37": "5"})

def gaps():
    groups, cur = [], None
    for line in open(os.path.join(ROOT, "docs/01-requirements/gap-register.md"), encoding="utf-8"):
        if line.startswith("## "): cur = (line[3:].strip(), []); groups.append(cur)
        elif re.match(r"^\| [GS]-\d", line): cur[1].append([c.strip() for c in line.strip().strip("|").split("|")])
    rows = [r for _, rs in groups for r in rs]
    g = [r for r in rows if r[0][0] == "G"]; s = [r for r in rows if r[0][0] == "S"]
    n = lambda rs, d: sum(r[2] == d for r in rs)
    words = re.compile(r"FR-[A-Z]+-\d+")
    clean = lambda t: html.escape(re.sub(r"\s*\((?:G|S)-\d+\)", "", t).replace("P1–P3", "phases 1–3").replace(" P1", " phase 1").replace(" P3", " phase 3"), quote=False)
    body = f"""<section>{h1("Gaps covered: review of the pipeline architecture")}
<p>The first version of the pipeline architecture was reviewed. This document lists <b>the points raised</b>, what the design does about each one, and in which phase it is built. Section numbers refer to <b>CMS-Pipeline-Architecture-v2.pdf</b>.</p>
{tbl(["", "Points", "Fixed in the design", "Fixed differently", "Planned for a later phase", "Dropped", "Left out"],
     [["<b>Raised in the review</b>"] + [str(x) for x in (len(g), n(g, "Fixed"), n(g, "Fixed differently"), n(g, "Planned"), n(g, "Dropped"), n(g, "Left out"))],
      ["<b>Found by our own check</b>"] + [str(x) for x in (len(s), n(s, "Fixed"), n(s, "Fixed differently"), n(s, "Planned"), n(s, "Dropped"), n(s, "Left out"))]], ["130pt", "", "", "", "", "", ""], (1, 2, 3, 4, 5, 6))}
{ul(["<b>Fixed:</b> the design has changed. <b>Fixed differently:</b> solved in another way, with the reason. <b>Planned:</b> designed now, built in the phase shown. <b>Dropped:</b> judged not needed in a custody system used inside a forensic laboratory, with the reason. <b>Left out:</b> outside the scope.", "Every point was judged on its own merits, not accepted because it was raised.", "This is the design. No software has been built yet.", "Phases: 1 MVP · 2 Court and pilot · 3 Retention."])}
<h2>Not done as suggested, and why</h2>
{tbl(["Point", "Reason"], [[f"<b>{r[0]}</b> {clean(r[1])}", clean(r[3])] for r in rows if r[2] in ("Dropped", "Left out", "Fixed differently")], ["190pt", ""])}</section>"""
    for k, (title, rs) in enumerate(groups):
        body += f'<section class="{"pb" if k == 0 else "pb2"}"><h1 style="margin-top:14pt"><span>{title}</span></h1>' + tbl(["No.", "Gap", "How it is covered", "Status", "Phase", "See"],
            [[f"<b>{r[0]}</b>", clean(r[1]), clean(r[3]), r[2], PHASE[r[5]], SEE[r[0]]] for r in rs], ["36pt", "130pt", "", "58pt", "58pt", "32pt"]) + "</section>"
    return body

def write_pdf(name, body):
    chrome = find_chrome()
    if not chrome: sys.exit("Chrome not found; set CHROME=/path/to/chrome")
    out = os.path.join(OUT, name)
    with tempfile.TemporaryDirectory() as tmp:
        src = os.path.join(tmp, "doc.html")
        open(src, "w", encoding="utf-8").write(f'<!doctype html><html><head><meta charset="utf-8"><title>{name[:-4]}</title><style>{CSS}</style></head><body>{body}</body></html>')
        if os.path.exists(out): os.remove(out)
        try:
            subprocess.run([chrome, "--headless", "--no-pdf-header-footer", "--allow-file-access-from-files", "--use-mock-keychain", f"--user-data-dir={tmp}/p", f"--print-to-pdf={out}", "file://" + src], capture_output=True, timeout=120)
        except subprocess.TimeoutExpired: pass  # headless Chrome on macOS can hang after the file is written; the check below decides
    if not os.path.exists(out): sys.exit(f"Chrome did not write {out}")
    print(out)

if __name__ == "__main__":
    write_pdf("CMS-Pipeline-Architecture-v2.pdf", architecture())
    write_pdf("CMS-Gaps-Covered.pdf", gaps())
