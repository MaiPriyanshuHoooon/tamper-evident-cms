#!/usr/bin/env python3
"""Build the two PDFs in docs/reference/. Standard library only.

  CMS-Pipeline-Architecture-v2.pdf   the architecture, with phases and technology
  CMS-Gaps-Covered.pdf               the main gaps and how each is covered, with screens (full list: gap-register.md)

Usage: python3 tools/pipeline-pdf/build_pipeline.py   (set CHROME=/path/to/chrome if not found)
Screens come from docs/04-ui/mockups/ (rebuild them with ui/screens.py).
"""
import os, subprocess, sys, tempfile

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
.box{border:1.5px solid #000;padding:8pt 11pt;margin:8pt 0}
.gap{border-top:1px solid #000;padding-top:6pt;margin-top:10pt;break-inside:avoid;display:inline-block;width:100%%}.gap .keep{margin-top:4pt}.gh{display:flex;justify-content:space-between;gap:12pt;break-after:avoid;font-size:10.8pt;margin-bottom:3pt}.gh span{white-space:nowrap;font-size:9.5pt}.gap p{font-size:10pt;margin:0 0 4pt;break-after:avoid}
h2.q{font-size:11.5pt;margin-top:14pt;border-left:3px solid #000;padding-left:7pt}""" % NAME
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
            ("3. Check on use", ["Record checked when", "opened; files too", "before release"], "every time"), ("4. Hourly check", ["Every block, signature,", "record and the", "Auditor's copy"], "every hour")]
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

# ---------- figure: an analyst's morning with the DSC
def fig_day():
    ev = [("08:58", "Signs in", "password, code,", "PIN typed once", True), ("09:02", "Receives items", "one click", "“Sign”", False), ("09:05–09:47", "Takes the image", "in the forensic tool;", "token locks", None),
          ("09:48", "Token unlocked", "PIN typed again;", "still signed in", True), ("09:48", "Image fingerprints", "one click", "“Sign”", False), ("later", "Report", "one click", "“Sign”", False)]
    o = [ln("M10 62 L690 62", arrow=True)]
    for i, (t, a, b, c, pin) in enumerate(ev):
        x = 14 + i * 113
        o += box(x, 80, 104, 62, [a, b, c], fs=10.5, dash=pin is None, sw=2 if pin else 1)
        o += [f'<circle cx="{x + 52}" cy="62" r="{6 if pin else 4}" fill="{"#000" if pin else "#fff"}" stroke="#000"/>', tx(x + 52, 46, t, 10.5, w=700)]
    o += [tx(10, 20, "P. Rao, Analyst, 09 Dec 2026.  ● PIN typed     ○ one click on “Sign”, no PIN", 10.5, "start", it=True)]
    return svg(700, 150, o, "52mm")

# ---------- figure: why a separate Auditor server
def fig_why_auditor():
    o = [tx(170, 16, "One server only", 11.5, w=700), tx(530, 16, "Main server and Auditor server", 11.5, w=700)]
    o += box(40, 30, 260, 50, ["Main server", "blocks 1, 2, 3 … 48,223"], fs=11)
    o += box(40, 110, 260, 58, ["Person with full control", "changes block 2 and recalculates", "every later code in under a second"], fs=11, dash=True)
    o.append(ln("M170 110 L170 82")); o += [tx(170, 192, "The chain still looks correct.", 10.5, it=True), tx(170, 208, "Nothing shows the change.", 10.5, w=700)]
    o += box(380, 30, 140, 50, ["Main server", "changed block 2"], fs=11, dash=True)
    o += box(560, 30, 140, 50, ["Auditor server", "own copy of block 2"], fs=11, sw=2)
    o += [ln("M520 55 L558 55", arrow=False), tx(540, 49, "≠", 14, w=700)]
    o += box(380, 110, 320, 58, ["Compared every 30 seconds", "different machine, different person,", "no shared password"], fs=11)
    o += [ln("M450 82 L450 108"), ln("M630 82 L630 108"), tx(540, 192, "The copies differ: alert, and the case is held.", 10.5, it=True), tx(540, 208, "A change made by one person is found.", 10.5, w=700)]
    o.append('<line x1="345" y1="4" x2="345" y2="214" stroke="#000" stroke-width=".6" stroke-dasharray="2 3"/>')
    return svg(710, 218, o, "76mm")

# ---------- figure: how the 30-second comparison works
def fig_check():
    o = box(8, 40, 170, 70, ["Auditor server", "expected rows, worked out", "from its own copy"], fs=11, sw=2)
    o += box(260, 40, 170, 70, ["Main database", "rows as they are now,", "read in one snapshot"], fs=11)
    o += box(512, 40, 180, 70, ["Compare", "same? wait 30 seconds", "different? alert + hold"], fs=11)
    o += [ln("M178 75 L258 75"), tx(218, 68, "reads", 9.5, it=True), ln("M430 75 L510 75"), tx(470, 68, "codes", 9.5, it=True)]
    o += [ln("M602 110 L602 132 L93 132 L93 112", dash=True), tx(348, 146, "every 30 seconds; no result for 60 seconds is also an alert", 10, it=True)]
    o += [tx(93, 26, "1. Knows what each record should say", 10, it=True), tx(345, 26, "2. Reads, with its own read-only account", 10, it=True), tx(602, 26, "3. Decides", 10, it=True)]
    return svg(700, 154, o, "54mm")

# ---------- figure: access gateway
def fig_gateway():
    o = box(10, 30, 140, 50, ["Super Admin", "looks after servers"], fs=11, dash=True)
    o += box(240, 22, 180, 66, ["Access gateway", "the only way in;", "records every session"], fs=11, sw=2)
    o += box(510, 10, 180, 40, ["Main server", "and database"], fs=10.5); o += box(510, 64, 180, 40, ["Auditor server", "keeps the recordings"], fs=10.5)
    o += [ln("M150 55 L238 55"), ln("M420 42 L508 30"), ln("M420 68 L508 82", dash=True), tx(470, 96, "copy of each recording", 9.5, it=True)]
    o += [tx(350, 118, "Direct sign-in to a server, without the gateway, is refused.", 10, it=True)]
    return svg(700, 126, o, "44mm")

# ---------- content
P1, P2, P12 = "Phase 1 (MVP)", "Phase 2", "Phases 1 and 2"

FEATURES = [("Chain of custody", "Every handover is recorded, from registration until the item is returned."), ("Evidence integrity", "SHA-256 fingerprint of each file at entry, and of each device image when it is made. Stored files are checked again before release and in nightly turns; device images, which stay on laboratory storage, when used."),
            ("Tamper-evident record", "Blockchain ledger. A change is refused, or normally found within 60 seconds."), ("Signed by the officer", "Every custody step and decision signed with the officer's own DSC; PIN once per sitting."),
            ("No single control", "Administrator accounts cannot read or change a case. User changes need two people."), ("Independent audit", "The Auditor, on a separate server, keeps a copy of every block."),
            ("Court-ready", "Court package with full history and the Section 63 certificate, Parts A and B."), ("Own servers", "Runs in the organisation's data centre. No outside network.")]

SIGNS = [("1–2", "IO", "Registers the case and its items, and submits", "DSC: one signature for the case and all its items"), ("3–4", "Lab Manager", "Accepts or rejects the case; sets the priority", "DSC"),
         ("5", "Team Lead", "Assigns an analyst to each item", "DSC: one click may cover several cases"), ("6", "Analyst", "Receives the items and checks the seals", "DSC; for a device, a second signature when its image is taken"),
         ("7", "Analyst", "Writes the report and names the tool used", "DSC"), ("8", "Team Lead", "Technical review: approves or returns", "DSC"), ("9", "Lab Manager", "Final review: releases or returns", "DSC"),
         ("10", "IO", "Downloads the report", "<b>No DSC.</b> Recorded with the sign-in; the signing program checks the report"), ("11", "Analyst", "Re-seals the items", "DSC"), ("12", "IO", "Signs for the returned items; the case closes", "DSC"),
         ("any", "Any officer", "Adds a comment", "<b>No DSC.</b> Recorded with the sign-in")]

BUILD = [("Phase 1 · MVP", "B0–B4", [
    ("B0 Setup", ["Project, database and test tools set up.", "The database refuses any change to a ledger block; no person can sign in as the owner of the tables.", "A test proves that the system makes no outside network connection."]),
    ("B1 Ledger and sign-in", ["The blockchain ledger: blocks, block codes, Merkle tree, corrections as new blocks.", "Several officers can sign at the same moment.", "Sign-in with password, one-time code and DSC. Six roles, each allowed only its own actions.", "The signing program: PIN once per sitting, shows what is signed, one click on “Sign”.", "Changes to users, roles and certificates need two people."]),
    ("B2 Intake (steps 1–2)", ["Case form with FIR, police station, sections, court and legal due date.", "Evidence items with device details, condition at seizure and photographs.", "File fingerprints worked out on the officer's own computer; files kept on write-once storage.", "Lock PIN or pattern kept encrypted.", "The IO signs once for the case and all its items."]),
    ("B3 Workflow (steps 3–12)", ["Acceptance or rejection, priority, an analyst for each item.", "Receipt, imaging, report, technical and final review, release.", "Re-seal and return of items; the case closes.", "Every dashboard and the custody timeline."]),
    ("B4 Auditor and protection", ["Separate Auditor server with its own copy of every block and signed receipts.", "Comparison every 30 seconds, live alert, check on use, hourly check, nightly file check.", "Hold, restore and two-signature release; the incident record.", "Administrators blocked from case records; audit log on the Auditor server.", "The IO's report check at download; encrypted backups."])],
    "A case goes through all 12 steps. A change made with full control of the server is normally found within 60 seconds, the case is held, and only two signatures release it."),
 ("Phase 2 · Court and pilot", "B5–B6", [
    ("B5 Court package", ["Court package: report, custody timeline, ledger proof, incidents.", "Section 63 certificate, Parts A and B; Section 65B for older matters.", "Offline verifier program for the court or the defence.", "New revocation lists brought in on removable media."]),
    ("B6 Pilot", ["Access gateway for administrators.", "Backup with a tested restore; load test; installation guide.", "Acting officer during leave; amended report; turnaround figures.", "Signed validation record of this system, then the pilot with real cases."])],
    "A court package is verified on a separate computer. Backup and restore are tested. The pilot is running."),
 ("Phase 3 · Retention", "B7 only", [("B7 Retention", ["Retention period for each case.", "Files erased only after that period or on a court order, with two signatures. The ledger record and the fingerprint stay."])],
    "Erasure with one signature is refused, and the ledger still proves what was held.")]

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
         ("Older matters stay under the earlier law", "Bharatiya Sakshya Adhiniyam 2023, Section 170(2); Indian Evidence Act 1872, Section 65B", "1, 10"), ("Competence of testing laboratories", "ISO/IEC 17025:2017", "5–9"),
         ("Append-only Merkle log checked by independent monitors", "Certificate Transparency, RFC 6962", "all")]

def q(t): return f'<h2 class="q">{t}</h2>'
def build():
    out = ""
    for name, steps, bs, ready in BUILD:
        out += f'<div><h2>{name} <span style="font-weight:400">· {"build step B7" if steps == "B7 only" else "build steps " + steps}</span></h2>' + tbl(["Build step", "What is built"], [[f"<b>{b}</b>", ul(items)] for b, items in bs], ["130pt", ""]) + f'<p style="font-size:9.8pt;margin-top:4pt"><b>Ready when:</b> {ready}</p></div>'
    return out

def architecture():
    b = f"""<section>{h1("1. Purpose")}
<p>The {NAME} records the full handling of digital evidence, from the registration of a case until the report is released and the items are returned.</p>
<p>Every action is saved in a blockchain ledger, and every custody step and decision is signed by the officer who takes it. An independent Auditor server receives every entry and checks the whole record. The organisation can therefore show, for internal governance and in court, who recorded each step and when, and that a later change to the record can be detected. The limits are stated in Section 10. The system is built in three phases (Section 14); where a section belongs to one phase, its top right says so.</p>
<div style="height:8pt"></div>{h1("2. Key features")}<div class="feat">{"".join(f'<div class="fb"><b>{a}</b><span>{c}</span></div>' for a, c in FEATURES)}</div></section>

<section class="pb">{h1("3. Roles", P1)}
<p>Each user holds exactly one role. The two reviews are always by two different people, and never by the author of the report.</p>
{tbl(["Role", "What the role does", "Signs with DSC", "Never does"], [
 ["<b>Investigating Officer (IO)</b>", "Registers the case and its items, receives the report, takes the items back", "Submit; return of items; change of IO (new IO)", "Sees another officer's case"],
 ["<b>Lab Manager</b>", "Accepts or rejects a case, sets priority, gives the final review and releases the report; confirms user changes; co-signs the release of a hold", "Acceptance or rejection; final review and release; reason for keeping an item; “Not examined”; change of IO; user changes; maintenance window; hold release", "Reviews a report they reviewed technically"],
 ["<b>Team Lead</b>", "Assigns each item to an analyst and gives the technical review", "Assignment and reassignment; re-seal by another analyst; technical review", "Reviews their own report"],
 ["<b>Analyst</b>", "Receives each assigned item, examines it, writes the report, re-seals it", "Receipt; imaging fingerprints or a mismatch; lock-PIN reveal; report; re-seal; change of analyst", "Sees items not assigned to them"],
 ["<b>Auditor</b>", "An independent person who works on the separate Auditor server: watches alerts and checks, keeps the incident record, co-signs the release of a hold", "Incident record; restore; hold release; maintenance window; changes to the Lab Manager's and the Super Admin's own accounts", "Changes a case record"],
 ["<b>Super Admin</b>", "Proposes changes to users, roles and certificates; watches server and database health and backups", "Proposed user changes", "Sees, changes or signs any case record"]],
 ["96pt", "", "150pt", "100pt"])}
<p style="font-size:9.6pt;margin-top:6pt">There is no separate Database Admin: database health is watched from the Super Admin's account, which cannot read case tables. How each role signs is shown in Section 5.</p></section>

<section class="pb">{h1("4. Case workflow", P1)}
{fig(fig_workflow(), "Case workflow in 12 steps. Dashed arrows: returned with a reason.")}
<p style="font-size:9.8pt">Steps 5 to 7 are done for each item separately. An IO sees only their own cases; an analyst, only their own items.</p></section>

<section class="pb">{h1("5. How officers sign: the DSC and its PIN", P1)}
<p>A <b>DSC</b> (Digital Signature Certificate) is the officer's electronic signature, held on a USB token issued to that officer. A signature made with it can only have been made with that token and its PIN, so it shows that the officer took the step, and not the server or another person. The <b>PIN</b> unlocks the token.</p>
<p>To keep this easy for the officer, the PIN is typed <b>once per sitting</b>, not for every action. After that, each signature is <b>one click</b> on “Sign”. A small <b>signing program</b> on the officer's own computer does the signing and shows exactly what is being signed.</p>
<h2>Which steps use the DSC</h2>
{tbl(["Step", "Who", "What the officer does", "Signature"], SIGNS, ["32pt", "70pt", "", "190pt"])}
<p style="font-size:9.8pt;margin-top:6pt">For a whole case with one device, that is 10 signatures shared by four people: the IO 2, the Lab Manager 2, the Team Lead 2 and the analyst 4. Each is one click.</p>
<h2>1. At sign-in: the PIN, once</h2>
{shot("sp-pin", "Signing program · The PIN is typed once, at sign-in, into the program on the officer's computer. It never goes into the web page.", w="66%")}
<h2>2. At each step: one click</h2>
{shot("sp-sign", "Analyst · Step 6. The analyst clicks “Sign” on the web page; the signing program shows what will be signed; one more click signs it. No PIN is asked.")}
{shot("sp-done", "Signing program · After signing: the Auditor server's receipt is checked.", w="62%")}
<h2>3. Through the day</h2>
{fig(fig_day(), "An analyst's morning. The PIN is typed at sign-in and after an idle lock, never for each signature.")}
<p style="font-size:9.8pt">After 30 minutes without activity the token locks, but the officer stays signed in: the next signature simply asks for the PIN again. Every click, key or signature in the application restarts the 30 minutes, so an officer who keeps working is never asked; work in another program, such as the forensic tool, does not count. This stops another person from signing with a token left in the computer. Signing out or removing the token ends the sign-in.</p>
<h2>4. Step 10: the report download, without a DSC</h2>
{shot("sp-download", "Signing program · Step 10. The report is checked against the release block held by the Auditor server before it is saved.", w="70%")}
<p style="font-size:9.8pt">Only two actions use no DSC: the report download and comments. They change no record, custody or decision, so a signature would add nothing. They are recorded with the officer's sign-in. The Auditor server refuses any other action sent without a DSC.</p></section>

<section class="pb">{h1("6. Case and evidence intake", P1)}
{ul(["The legal due date is entered by the IO, and every queue sorts by it within each priority. It is not calculated, because special laws set different periods.", "Device details match the Section 63 certificate: make, model, colour, serial number, and IMEI, UIN, UID, MAC or Cloud ID.", "The condition of the device is recorded at seizure and at arrival: power, network isolation (flight mode, shielded bag), battery, damage, SIM and memory card. Photographs are required both times.", "The lock PIN or pattern is encrypted. In the application, only the analyst assigned to the item can see it, and each time is signed and recorded.", "When files are uploaded, the source's signed Part A certificate is asked for.", "Full device images stay on the laboratory's own storage. Only their fingerprints are in the ledger.", "The officer's own computer works out the SHA-256 fingerprint of each uploaded file, and will not sign if the server's value differs. For a sealed device, the fingerprint taken at imaging is compared with the one taken at verification, and a mismatch is recorded."])}
<div style="height:8pt"></div>{shot("intake-a", "Investigating Officer · Case details, with the legal details and due date.")}{shot("intake-b", "Investigating Officer · Evidence items, with device details and condition.")}</section>

<section class="pb">{h1("7. Blockchain ledger and detection of changes", P1)}
<p>Every action is saved as a <b>block</b>. A block holds the details of the action, the file fingerprints, the officer's DSC signature, and the code of the block before it. The <b>ledger is the master copy</b>; the database tables are a working copy that is compared with it.</p>
{fig(fig_chain(), "How a changed block is found")}
{shot("alert", "Auditor · Block #48186 was changed at 01:58:47; alert at 01:58:49, confirmed at 01:58:52. The gateway session shown is Phase 2.", arr("If a change gets through, the Auditor sees:"))}
{shot("labmanager", "Lab Manager · Alert received; case 311/2026 on hold.", arr("The Lab Manager sees the alert when they next sign in:"))}
<h2>What the screens above show</h2>
{ul(["The Auditor server compared its copy with the main server and found that block #48186 had changed. It placed case 311/2026 on hold at once. Nothing can be done on the case until two people release it (Section 8).", "The alert waits on the screen. If it is raised at night, the case stays safely on hold until the Lab Manager and the Auditor sign in.", "The ledger can only be added to. A mistake is corrected by a new signed entry that names the earlier one. A decision, seal number or fingerprint is never corrected; after release nothing is.", "No report or court package is released until the Auditor server has receipted every block of the case. Until then the screen says “Signed, awaiting Auditor”.", "How the checks work, and what they cost, is explained in Section 9."])}</section>

<section class="pb">{h1("8. Incident and release of a hold", P1)}
{fig(fig_incident(), "From a change to the release of the hold")}
{shot("incident", "Auditor and Lab Manager · Incident ALR-0091: one signature given, one awaited.")}
<h2>What the screen above shows</h2>
{ul(["<b>Who can lift a hold?</b> Only two people together: the Auditor and the Lab Manager, each signing with their own DSC. Here the Auditor has signed and the Lab Manager has not, so the case is still on hold.", "<b>Why can't someone switch the hold off in the database?</b> The hold is not stored in the main database. It is stored on the Auditor server. Changing the main database does not lift it. If the Auditor server is unplugged, the main server keeps the last list of holds it received and goes on refusing those cases.", "<b>How is the record put right?</b> The original is copied back from the Auditor server's copy. For this, the Lab Manager and the Auditor open a sealed emergency account together; neither can open it alone. A lost evidence file comes from the second nightly copy.", "<b>What if the change is not in one case,</b> for example a user record? Then all work stops until the same two people release it.", "<b>Is it hidden afterwards?</b> No. Every incident of a case is printed in its court package (Phase 2)."])}</section>

<section class="pb">{h1("9. Key questions", P12)}
{q("Q1. Why do we need a separate Auditor server?")}
<p>A blockchain kept on one server proves little. A person with full control of that server can change one block and recalculate the codes of all later blocks, and the chain looks correct again. This is fast: 100,000 blocks were recalculated in 0.27 seconds on a laptop in our test.</p>
<p>The Auditor server keeps its own copy of every block, on a different machine, looked after by a different person, with no shared password. A change on the main server no longer matches that copy. <b>So no one person, not even the main server's administrator, can change the record without it being found.</b></p>
{fig(fig_why_auditor(), "Without and with the Auditor server")}
{q("Q2. How do the four layers of protection work together?")}
<p>Each layer catches what the one before may miss. The example is the incident of 9 December shown in Sections 7 and 8.</p>
{fig(fig_layers(), "Four layers of protection")}
{tbl(["Layer", "What it does", "In the example of 9 December"], [
 ["<b>1. Blocked</b>", "Administrators' database accounts cannot read or change case tables at all. This matters because a read cannot be detected later.", "01:55 and 01:57: R. Batra, a Super Admin, tries to read and then change case 311/2026. Both refused; one alert, ALR-0090."],
 ["<b>2. Live alert</b>", "The database's command log goes to the Auditor as it is written, and the Auditor compares the records every 30 seconds. Catches a change by any account, even one with full control.", "01:58:47: the same change made with the server's master account. Alert at 01:58:49, confirmed 01:58:52, case on hold 01:58:53."],
 ["<b>3. Check on use</b>", "A case is checked against the ledger every time it is opened, and its files before release or download. Works even if layer 2 has stopped.", "Anyone opening case 311/2026 that night would have been refused."],
 ["<b>4. Hourly check</b>", "Every block, signature and code is recalculated, and the Auditor signs a checkpoint of its own copy.", "02:00 to 07:00: each hourly check reported the mismatch, until the restore at 07:24."]], ["70pt", "", "170pt"])}
{shot("checks", "Auditor · Integrity checks of 9 December. After the restore, the calculated value again equals the Auditor's copy.")}
{q("Q3. How does the 30-second check work, and does it slow the system?")}
{fig(fig_check(), "The comparison every 30 seconds")}
{ul(["The Auditor server knows what every record should say, because it holds every block. It keeps this in memory and updates it as each new block arrives.", "Every 30 seconds it reads the case records and block codes from the main database, with its own read-only account, in one consistent snapshot. Reading does not block officers' work.", "It compares the two. If they are the same, it waits. If not, it raises an alert, places the hold and starts the full check. If no comparison finishes for 60 seconds, that is an alert too.", "<b>Cost, measured:</b> on a laptop, with 100,000 test blocks and 30,000 item records in PostgreSQL, recalculating every block code inside the database took 0.3 seconds, and one digest for each case's records took 0.05 seconds. Every 30 seconds, that is about 1 to 2% of one processor core. The work grows with the size of the ledger.", "<b>If the ledger grows very large:</b> each round reads only the records whose database row version has changed since the last round. Any change made through the database, by any account, gives a row a new version; a change made by editing the database files directly is still found by the hourly check. The full read then moves to the hourly check. This is a change inside the Auditor server only.", "<b>Why this method:</b> database triggers and rules can be switched off by whoever controls the database, and so can permissions. An independent copy that is compared often cannot be changed from the main server. The same method, a Merkle log checked by independent monitors (RFC 6962), is used for web security certificates."])}
{q("Q4. What happens if the Auditor server is switched off or cut off?")}
{ul(["Officers keep working. New blocks are saved and shown as “Signed, awaiting Auditor”.", "No report or court package is released until every block of the case has the Auditor's receipt.", "Cases on hold stay on hold. No comparison for 60 seconds is itself an alert.", "When the Auditor server is back, it receives the waiting blocks and checks them before giving receipts."])}
{q("Q5. What is the access gateway?")}
<p>An access gateway is a single, controlled door that administrators must pass through to reach the servers. It records each session: who, when, and every command typed. A copy of each recording goes to the Auditor server. A Super Admin uses it to look after the servers, never to see cases. A sign-in to a server that does not come through the gateway is refused.</p>
{fig(fig_gateway(), "The access gateway (Phase 2)")}
<p style="font-size:9.8pt">The gateway comes in Phase 2. Until then, administrators work from one named computer, and the database's command log records their database commands.</p>
{q("Q6. Is a DSC needed at every step?")}
{ul(["No law we found asks for a DSC at every step. The law asks for the Section 63 certificate, signed (Parts A and B), with the hash value, and for a chain of custody that can be shown.", "This system uses the DSC only where a person takes custody of evidence or makes a decision: 10 signatures for a whole case with one device. Each is one click after the PIN is typed once.", "Why not fewer? A step recorded without a signature rests only on the server's record, and a person with full control of the server could add a false one. With the officer's signature, the court can see that the officer took the step.", "Steps that change nothing, the download and comments, have no DSC."])}</section>

<section class="pb">{h1("10. If someone tries to see or change a record", P12)}
<p>Administrators run the system, but their accounts cannot see or change case records. Each attempt made through them is refused and recorded on the Auditor server.</p>
<h2>Situation 1: The Super Admin tries to open a case</h2><p class="sit">Refused and recorded. The Super Admin manages users, but each change to a user, role or certificate must be confirmed by the Lab Manager, and the officer and the Auditor are told, so one person alone cannot become an officer.</p>
{shot("superadmin", "Super Admin · Case records not available; a user change awaits the Lab Manager.")}
<h2>Situation 2: The Super Admin tries to open or delete their own activity log</h2><p class="sit">Admin activity is kept on the Auditor server. The attempt is refused and recorded.</p>
{shot("sa-log", "Super Admin · Activity log not available to admin accounts.")}
<h2>Situation 3: A Super Admin tries to read or change a record through the database</h2><p class="sit">The Super Admin's database account may only view health figures. The database refuses, and the Auditor is alerted within 60 seconds.</p>
<h2>Situation 4: Someone with full control of the server changes a record</h2><p class="sit">No software can refuse a person who controls the machine itself. The change is normally detected within 60 seconds, the case is placed on hold, and the system will not release it. The gateway session shown on this screen is Phase 2.</p>
{shot("audit-db", "Auditor · Situations 3 and 4: two commands refused with an alert, then a change detected.")}
<h2>Situation 5: An analyst tries to open an item assigned to someone else</h2><p class="sit">Refused and recorded. An analyst sees only their own items, and an IO only their own cases.</p>
<h2>Situation 6: An officer leaves the DSC token in the computer</h2><p class="sit">After 30 minutes without activity the token locks, and the PIN is needed again. Within those 30 minutes, someone else at that computer could click “Sign”; officers are told to take the token with them, and the computer's screen lock also applies.</p>
<h2>Situation 7: Someone replaces a report file on the evidence storage</h2><p class="sit">The storage is write-once and refuses it. If a file still changed, its fingerprint would no longer match the ledger: this is checked before release, at the IO's download and in the nightly turn of checks.</p>
<h2>What the system cannot do</h2>{ul(["It cannot <b>refuse</b> a person with full control of the main server. It detects the change. If that person also makes the server give the Auditor false answers, the change may stay hidden for longer, but the Auditor's copy cannot be changed from the main server, so a record that differs from it fails the check of the court package. Such a person could also read case data and lock PINs, and reading cannot be detected. For this reason the master password is sealed in two halves.", "The Auditor server holds case details, so its administrator could read them. That person is named by the organisation, and the disk and backups are encrypted.", "If the Auditor server's administrator and a main-server administrator act together, the checks can be defeated. The Lab Manager and the Auditor together could misuse the emergency account; its use is logged. The Super Admin and the Lab Manager together could register a false certificate; the officer is told.", "The Auditor server's administrator, alone, could move the clock of all servers or lift a hold. Their log is chained to the main server, so deleting it would show.", "A session action (a download or a comment) rests on the main server's record and the Auditor's receipt, not on the officer's signature. For this reason session actions never change a record, custody or decision.", "It shows that a record is unchanged since it was entered, unless the people named above act together. It does not show that the evidence was genuine before that."])}</section>

<section class="pb">{h1("11. System overview", P12)}
<p>This section shows the machines that make up the system, who reaches which machine, and what each user sees.</p>
{fig(fig_system(), "System overview. Dashed: no right to see or change any case record.")}
{ul(["All users work through one application server. The one-time code comes from an authenticator device; there is no SMS.", "The Auditor server is separate, has its own sign-in and screens, and works even if the main server is down. It is looked after by one named person from outside the laboratory's IT staff, who has no account in the system. It is the clock for all servers, and a server that differs by more than 60 seconds raises an alert.", "The system runs on the organisation's own servers, with no outside network. One named person looks after the main server and one the evidence storage. The storage refuses deletion until a file's retention period ends.", "Administrators reach the servers only through the access gateway (Q5, Phase 2).", "A software update is done in a maintenance window opened and closed by the Auditor and the Lab Manager."])}
<h2>How each user sees the system</h2>
{shot("login", "Sign-in for all users: password, one-time code and DSC. The DSC PIN is typed in the signing program, not on this page.", w="62%")}{shot("io-dash", "Investigating Officer · Dashboard.")}
{shot("tl-dash", "Team Lead · Assigns an analyst to each item and signs with DSC.")}{shot("an-dash", "Analyst · Own queue, sorted by priority and due date. The Lab Manager dashboard is Screen %d." % screens["labmanager"])}
<h2>Where each action is saved</h2>
{shot("case-timeline", "Case custody timeline: each step with its signature, and its ledger block.")}{shot("ledger", "Auditor · Blockchain ledger. Each block holds the code of the block before it.")}</section>

<section class="pb">{h1("12. Court package and return of items", P12)}
<h2>Court package (Phase 2)</h2>
{ul(["Contents: report, custody timeline, ledger blocks of the case, proof from the Auditor, file fingerprints, incidents and certificates. An offline verifier program checks it on any computer, using the Auditor's key and the verifier's own fingerprint, printed and signed on paper at installation, never taken from the package.", "Certificate: Section 63 of the Bharatiya Sakshya Adhiniyam 2023, Part A and Part B, pre-filled. For a matter already pending before 1 July 2024, Section 65B of the Indian Evidence Act 1872. Wording to be approved by the law officer.", "The blocks of a case are numbered 1, 2, 3… and the Auditor signs the count, so a missing block is visible.", "DSC certificates expire before some trials end. Each signature is therefore kept with its certificate and revocation list, and is checked as at the time the Auditor received it. New revocation lists arrive on removable media, as a two-person step. An outside timestamp service (RFC 3161) is not used, because it would need a network link out. The time rests on the Auditor server's clock, which is compared monthly with Indian Standard Time. If a certificate is later found to have been withdrawn before it signed, an alert names every block signed with it.", "Court documents call the record a “hash-chained, add-only ledger with an independent auditor”, and claim nothing more."])}
{shot("court-package", "Lab Manager · Court package with the certificate.", w="78%")}
<h2>Return of items (Phase 1)</h2><p class="sit">The laboratory re-seals each item with a new seal number, seal impression and photograph. The IO signs for it, and the person handing it over is recorded. If an item is kept, the Lab Manager signs the reason. The case then closes.</p>
{shot("item-return", "Steps 11 and 12 · Items re-sealed and returned.")}</section>

<section class="pb">{h1("13. Technology")}
{fig(fig_tech(), "Technology used")}{tbl(["Part", "Technology", "Why"], TECH, ["120pt", "135pt", ""])}<p style="margin-top:8pt"><b>{NOTUSED.split(":")[0]}:</b>{NOTUSED.split(":", 1)[1]}</p></section>

<section class="pb">{h1("14. Phases and build plan")}
{fig(fig_phases(), "Three phases")}<p><b>MVP</b> (minimum viable product) means the smallest version that does the whole job safely. Real cases are entered only from the pilot in Phase 2. Each phase is built in build steps; each build step ends with a test that must pass before the next starts. The tool and version used are named in every report from Phase 1, with the tool's own log attached.</p>
{build()}
<h2>Not built, and why</h2><p style="font-size:9.6pt">Some points raised in the review are not built. Tool, calibration, analyst-competence and training records, bench notes, separate review checklists and corrective action are kept by the laboratory's own quality system; the analysts are already trained and authorised, and every review comment is already a ledger block. A second hash (MD5 or SHA-1) is in the tool's own log, attached to each report. Court summonses, weighted workload, interim reports, very large uploads, storage tiers and outside timestamps are not part of the custody record, or are not needed. The reason for each is in the gaps document.</p></section>

<section class="pb">{h1("15. Basis in established practice")}{tbl(["Practice", "Source", "Step"], BASIS, ["", "215pt", "44pt"])}</section>"""
    return b

# ---------- gaps PDF: the gaps that matter, how each is covered, with the screen where one shows it
PH = {1: "Phase 1 · MVP", 2: "Phase 2 · Court and pilot", 3: "Phase 3 · Retention"}
GAPS = [
 ("Protecting the record", [
  ("A change made directly in the database was found only by the hourly check", "Four layers now: administrators' database accounts cannot read or change cases at all; a live alert and a comparison with the Auditor server every 30 seconds; a check every time a case is opened; and the hourly check. A change is normally found within 60 seconds and the case is placed on hold at once.", 1, "7, 9", "alert", "Auditor · A change at 01:58:47: alert at 01:58:49, confirmed at 01:58:52. The gateway session shown is Phase 2."),
  ("The hourly check did not compare the case records themselves, so a changed record would not have been found (found by our own check)", "The ledger is now the master copy. The case records are compared with it every 30 seconds by the Auditor server, which reads them with its own account, so a change is found whichever account made it.", 1, "9", "checks", "Auditor · Integrity checks: the mismatch is reported until the original is restored."),
  ("There was no way to clear an incident and release a hold", "The original is restored from the Auditor server's copy by two people together. The hold is released only when the Auditor and the Lab Manager both sign. Every incident is printed in the case's court package.", 1, "8", "incident", "Incident record: one signature given, one awaited."),
  ("A hold could be switched off in the database, and the Auditor server kept only codes, so it could not restore a record (found by our own check)", "The hold is kept on the Auditor server, not in the main database. The Auditor server keeps a full copy of every block, so it can put the original back.", 1, "8", None, None),
  ("Work could continue while the Auditor server could not be reached (found by our own check)", "Blocks show “Signed, awaiting Auditor” until the Auditor's receipt arrives, and the officer's signing program checks each receipt. Nothing is released or exported without receipts for every block of the case.", 1, "7, 9", "sp-done", "Signing program · The Auditor's receipt is checked after each signature."),
 ]),
 ("Access and signatures", [
  ("The Super Admin could see case contents", "Administrator accounts see no case content. Every attempt is refused and recorded on the Auditor server, where administrators cannot reach it.", 1, "10", "audit-log", "Auditor · The Super Admin's attempt to open a case, refused and recorded."),
  ("One person could change user rights, or register their own DSC against an officer's account", "Every change to a user, role or certificate is proposed by the Super Admin and confirmed by the Lab Manager, both signed. The officer and the Auditor are told.", 1, "10", "superadmin", "Super Admin · A change waits for the Lab Manager's confirmation."),
  ("A DSC for every small action would slow officers down", "The DSC is used only where a person takes custody or a decision: 10 signatures for a whole case with one device. The PIN is typed once per sitting; each signature is then one click, after the signing program shows what is being signed. The download and comments need no DSC.", 1, "5", "sp-sign", "Analyst · One click signs; the signing program shows exactly what is signed."),
  ("The officer had to trust the server: it worked out the fingerprint that the officer signed, and checked the released report itself (found by our own check)", "The signing program on the officer's own computer works out each file's fingerprint and refuses to sign if the server's value differs. At step 10 it checks the report directly against the release block held by the Auditor server.", 1, "5", "sp-download", "Signing program · The report is checked before it is saved."),
  ("One-time codes by SMS needed an outside network", "No SMS. The one-time code comes from an authenticator device, and alerts appear in the application.", 1, "11", "login", "Sign-in: password, one-time code from an authenticator, and DSC."),
  ("DSC certificates expire before many trials end", "Each signature is kept with its certificate and revocation list and is checked as at the time the Auditor server received it, so it stays valid after the certificate expires.", 1, "12", None, None),
  ("Any IO could open any case (found by our own check)", "An IO sees only their own cases, and an analyst only their assigned items.", 1, "3", None, None),
 ]),
 ("Evidence and the law", [
  ("Device details needed for the Section 63 certificate, and the condition of the device, were not recorded", "Make, model, colour, serial number and IMEI, UIN, UID, MAC or Cloud ID are recorded for each item, with its condition (power, flight mode or shielded bag, damage) and photographs at seizure and at arrival.", 1, "6", "intake-b", "Investigating Officer · Device details and condition for each item."),
  ("FIR, police station, sections and court were not separate fields, and legal deadlines did not drive the queue", "Each is a separate field. The IO enters the legal due date and its reason, and every queue sorts by it. It is not calculated, because special laws set different periods.", 1, "6", "intake-a", "Investigating Officer · Legal details and due date."),
  ("The device lock PIN or pattern was kept as plain text", "It is encrypted. Only the analyst assigned to the item can reveal it, and each reveal is signed and recorded.", 1, "6", None, None),
  ("The Section 63 certificate needs Part A and Part B, and older matters need a Section 65B certificate", "The court package pre-fills both parts. The case records whether the matter was pending before 1 July 2024, and the right certificate is produced. Wording to be approved by the law officer.", 2, "12", "court-package", "Lab Manager · Court package with the Section 63 certificate."),
  ("A court package could leave out a block unnoticed (found by our own check)", "The blocks of each case are numbered 1, 2, 3…, and the Auditor server signs the count. An offline verifier program checks the package on any computer.", 2, "12", None, None),
  ("“Blockchain” could be over-claimed in court", "Court documents describe the record as a “hash-chained, add-only ledger with an independent auditor”, and claim nothing more.", 2, "12", None, None),
 ]),
 ("Laboratory work", [
  ("A whole case went to one analyst", "Each item is assigned to its own analyst. The review starts when every item is reported.", 1, "4", "tl-dash", "Team Lead · An analyst for each item, then one click on “Sign”."),
  ("The workflow stopped at the release of the report", "Step 11: the laboratory re-seals each item with a new seal number, impression and photograph. Step 12: the IO signs for it, and the case closes.", 1, "12", "item-return", "Steps 11 and 12 · Items re-sealed and returned."),
  ("Reviews were not separated, and an analyst could review their own report", "Self-review is refused. The technical and final reviews are by two different people. Every return reason and comment is kept in the ledger.", 1, "4", None, None),
  ("Requested and approved priority were not told apart", "Both are kept and shown.", 1, "7", "labmanager", "Lab Manager · Requested and approved priority side by side."),
  ("No acting officer during leave, no amended reports, no turnaround figures", "An acting officer for fixed dates, with every action shown as “acting for”. A released case can be reopened for an amended report; the old report stays. Turnaround time and rejections by unit.", 2, "14", None, None),
  ("No retention period or secure erasure", "A retention period for each case. Files are erased only after it ends or on a court order, with two signatures; the ledger record and fingerprint stay.", 3, "14", None, None),
 ]),
]

def gaps():
    n, body = 0, f"""<section>{h1("Gaps covered: review of the pipeline architecture")}
<p>The first version of the pipeline architecture was reviewed. This document shows <b>the main gaps</b> that were found, how the new design closes each one, and in which phase it is built. Some were found by the review, and some by our own check of the design; the second kind are marked. Where a screen of the application shows the answer, it is included.</p>
<p>Section numbers refer to <b>CMS-Pipeline-Architecture-v2.pdf</b>. Phases: <b>1 MVP</b> · 2 Court and pilot · 3 Retention. This is the design; no software has been built yet.</p>
<h2>At a glance</h2>{ul(["A change to the record is now found within about 60 seconds, not up to an hour later, and the case is held at once.", "An independent Auditor server keeps its own copy of every block, so a change made by any one person is found.", "Administrators can no longer see or change case records, and no one person can change a user's rights.", "Officers type their DSC PIN once per sitting; each signature is then one click.", "Legal and device details for the Section 63 certificate are recorded at intake; each item has its own analyst; items are returned and signed for."])}
<p>Of the {sum(len(i) for _, i in GAPS)} gaps below, {sum(g[2] == 1 for _, i in GAPS for g in i)} are closed in Phase 1 (MVP), {sum(g[2] == 2 for _, i in GAPS for g in i)} in Phase 2 and {sum(g[2] == 3 for _, i in GAPS for g in i)} in Phase 3.</p>"""
    for k, (group, items) in enumerate(GAPS):
        body += f'<h1 style="margin-top:{10 if k == 0 else 4}pt">{group}</h1>' if k == 0 else f'</section><section class="pb">{h1(group)}'
        for gap, cover, ph, sec, scr, cap in items:
            n += 1
            body += (f'<div class="gap"><div class="gh"><b>{n}. {gap}</b><span>{PH[ph]}</span></div><p><b>Covered:</b> {cover} <i>(Section {sec})</i></p>'
                     + (shot(scr, cap, w="84%") if scr else "") + "</div>")
    body += f"""</section><section class="pb">{h1("Points not taken up, and why")}
<p>Every point was judged on its own merits for a system used inside a forensic laboratory, not accepted because it was raised.</p>
<p>Records that belong to the laboratory's own quality system are not built into this system: the register of tools and calibration, analyst competence and training records, bench notes, separate review checklists, and corrective action. The analysts are already trained and authorised, every report already names the tool and version, and every review comment is already in the ledger.</p>
<p>A second hash (MD5 or SHA-1) is not used for integrity, because both can be forged; the forensic tool's own log, which shows those values, is attached to each report. Very large uploads are not needed, because full device images stay on the laboratory's own storage and only their fingerprints enter the system. Storage tiers are a hardware decision. Court summonses, weighted workload and interim reports are not part of the custody record; priority already handles urgent cases.</p>
<p>A third signature (the CISO's) to release a hold is not needed: two independent people, the Auditor and the Lab Manager, already sign, and the incident record can be printed for the CISO. Outside timestamp services are not used, because they need a network link out. A room staffed day and night is not needed, because a case on hold cannot be released until two people sign.</p>
<p>Malkhana integration (custodian, vault location, barcodes) is left out on instruction; person-to-person handovers are still signed and recorded. Live links to ICJS, CCTNS or e-Sakshya are left out because the system has no outside network; FIR details are kept in separate fields, so the data is ready if a link is approved later.</p></section>"""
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
    count.update(screen=0, fig=0)
    write_pdf("CMS-Gaps-Covered.pdf", gaps())
