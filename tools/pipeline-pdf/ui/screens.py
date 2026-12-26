#!/usr/bin/env python3
"""Draw every UI mockup in docs/04-ui/mockups/ (HTML drawn here, captured by headless Chrome). Standard library only.

Usage: python3 tools/pipeline-pdf/ui/screens.py [screen ...]     (no name = every screen)
Set CHROME=/path/to/chrome if it is not found. Every example follows one story: 09 Dec 2026, cases 311, 318, 305, 299, 301, 296.
"""
import glob, html, json, os, re, shutil, subprocess, sys, tempfile

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../.."))
OUT = os.path.join(ROOT, "docs/04-ui/mockups")
WIDTH = 1440
# limit: the icon font comes from the internet at capture time (drawing tool only, never the product); measure() stops if it did not load.
# Without it: unpack the npm package @tabler/icons-webfont and set TABLER_CSS=file:///.../dist/tabler-icons.min.css
ICON = f'<link rel="stylesheet" href="{os.environ.get("TABLER_CSS", "https://cdn.jsdelivr.net/npm/@tabler/icons-webfont@3/dist/tabler-icons.min.css")}">'
CSS = '''*{box-sizing:border-box}body{margin:0;font-family:-apple-system,"SF Pro Text",Inter,system-ui,sans-serif;background:#f5f5f7;color:#1d1d1f;font-size:14px;letter-spacing:-.01em;-webkit-font-smoothing:antialiased}
.top{height:58px;background:#0f2a4a;color:#fff;display:flex;align-items:center;padding:0 24px;gap:14px}
.emb{width:34px;height:34px;border:1.5px solid #c9a227;border-radius:50%;display:grid;place-items:center;color:#c9a227;font-size:17px}
.pn{font-weight:600;font-size:15.5px;letter-spacing:-.01em}.pn small{display:block;font-weight:400;font-size:11.5px;opacity:.7;margin-top:1px}
.tr{margin-left:auto;display:flex;align-items:center;gap:20px;font-size:13px;color:rgba(255,255,255,.88)}.tr i{font-size:17px}.tr .u{display:flex;align-items:center;gap:10px;border-left:1px solid rgba(255,255,255,.2);padding-left:20px}
.av{width:30px;height:30px;border-radius:50%;background:rgba(255,255,255,.14);display:grid;place-items:center;font-size:12px;font-weight:600}
.wrap{display:grid;grid-template-columns:228px 1fr;min-height:calc(100vh - 58px)}
.lm{background:#fff;border-right:1px solid rgba(0,0,0,.07);padding:16px 12px;display:flex;flex-direction:column;gap:2px}
.lm .sec{font-size:11.5px;color:#86868b;padding:14px 12px 6px;font-weight:500}
.lm .it{display:flex;align-items:center;gap:11px;padding:9px 12px;border-radius:8px;color:#3a3a3c;font-size:14px}.lm .it i{font-size:18px;color:#6e6e73}
.lm .on{background:rgba(15,42,74,.07);color:#0f2a4a;font-weight:600}.lm .on i{color:#0f2a4a}
.lm .c{margin-left:auto;font-size:12px;color:#6e6e73;font-weight:500}.lm .c.r{color:#fff;background:#c4281c;border-radius:999px;padding:0 7px}
.main{padding:22px 30px 30px}.bc{font-size:12.5px;color:#86868b;margin-bottom:6px}
.h{display:flex;align-items:flex-end;justify-content:space-between;margin-bottom:18px}.h h1{font-size:26px;font-weight:600;letter-spacing:-.025em;margin:0}.h .r{font-size:13px;color:#6e6e73;display:flex;gap:10px;align-items:center}
.card{background:#fff;border:1px solid rgba(0,0,0,.07);border-radius:12px;box-shadow:0 1px 2px rgba(0,0,0,.03)}
.ch{display:flex;align-items:center;justify-content:space-between;padding:15px 18px 12px}.ct{font-size:15px;font-weight:600}.cs{font-size:12.5px;color:#86868b}
table{width:100%;border-collapse:collapse}th{font-size:12px;font-weight:500;color:#86868b;text-align:left;padding:9px 18px;border-top:1px solid rgba(0,0,0,.06);border-bottom:1px solid rgba(0,0,0,.06);background:#fafafa;white-space:nowrap}
td{padding:12px 18px;border-bottom:1px solid rgba(0,0,0,.05);white-space:nowrap;vertical-align:middle}tr:last-child td{border-bottom:none}
.mono{font-family:"SF Mono",ui-monospace,Menlo,monospace;font-size:12.5px;color:#3a3a3c}.sub{font-size:12px;color:#86868b;margin-top:2px}
tr.sel td{background:rgba(15,42,74,.04)}tr.al td:first-child{box-shadow:inset 3px 0 #c4281c}
.st{display:inline-flex;align-items:center;gap:6px;font-size:13px;color:#3a3a3c}.st i{font-size:16px;color:#6e6e73}.st.bad{color:#1d1d1f;font-weight:600}.st.bad i{color:#c4281c}
.btn{border:none;border-radius:8px;padding:9px 16px;font:500 13.5px -apple-system,system-ui;display:inline-flex;align-items:center;gap:7px}.bp{background:#0f2a4a;color:#fff}.bs{background:#fff;border:1px solid rgba(0,0,0,.14);color:#1d1d1f}
.grid{display:grid;grid-template-columns:minmax(0,1fr) 380px;gap:18px;align-items:stretch}.stack{display:flex;flex-direction:column;gap:18px}
.fi{background:#fff;border:1px solid rgba(0,0,0,.1);border-radius:8px;padding:8px 12px;font-size:13px}.fi span{color:#86868b;margin-right:8px}
dl{display:grid;grid-template-columns:120px 1fr;gap:11px 12px;margin:0;padding:6px 18px 16px;font-size:13.5px}dt{color:#86868b}dd{margin:0}
.note{display:flex;gap:9px;align-items:center;font-size:12.5px;padding:12px 18px;border-top:1px solid rgba(0,0,0,.06);color:#6e6e73}
.form{display:grid;grid-template-columns:1fr 1fr;gap:16px 20px;padding:4px 18px 18px}.f label{display:block;font-size:12.5px;color:#6e6e73;margin-bottom:6px}.in{border:1px solid rgba(0,0,0,.1);background:#fbfbfd;border-radius:8px;padding:10px 12px;min-height:40px}.full{grid-column:1/-1}
.steps{display:flex;gap:0;margin-bottom:18px;background:#fff;border:1px solid rgba(0,0,0,.07);border-radius:10px;width:max-content}.sp{display:flex;align-items:center;gap:9px;padding:10px 18px;font-size:13.5px;color:#86868b;border-right:1px solid rgba(0,0,0,.06)}.sp:last-child{border-right:none}.sp b{width:22px;height:22px;border-radius:50%;border:1.5px solid #c7c7cc;display:grid;place-items:center;font-size:12px}
.sp.on{color:#0f2a4a;font-weight:600}.sp.on b{background:#0f2a4a;border-color:#0f2a4a;color:#fff}.sp.done b{border-color:#0f2a4a;color:#0f2a4a}
.seg{display:flex;gap:8px}.seg span{flex:1;text-align:center;padding:9px;border-radius:8px;border:1px solid rgba(0,0,0,.1);background:#fbfbfd}.seg .on{border:1.5px solid #0f2a4a;background:rgba(15,42,74,.06);font-weight:600;color:#0f2a4a}
.row{display:flex;align-items:center;gap:12px;padding:12px 18px;border-top:1px solid rgba(0,0,0,.05)}.row:first-child{border-top:none}.ic{width:34px;height:34px;border-radius:9px;background:#f2f2f4;display:grid;place-items:center;font-size:18px;color:#3a3a3c;flex:none}
.tiles{display:grid;grid-template-columns:repeat(4,1fr);gap:10px;padding:2px 18px 18px}.tile{border:1px solid rgba(0,0,0,.09);border-radius:10px;padding:13px 14px;display:flex;align-items:center;gap:10px;font-size:13.5px;background:#fbfbfd}.tile i{font-size:20px;color:#3a3a3c}.tile.on{border:1.5px solid #0f2a4a;background:rgba(15,42,74,.05);font-weight:600}
.banner{display:flex;align-items:center;gap:14px;background:#fff;border:1px solid rgba(0,0,0,.08);border-left:4px solid #c4281c;border-radius:10px;padding:14px 18px;margin-bottom:18px}
.banner i.big{font-size:22px;color:#c4281c}.kp{display:grid;grid-template-columns:repeat(4,1fr);gap:16px;margin-bottom:18px}.k{padding:16px 18px}.k .l{font-size:12.5px;color:#6e6e73}.k .n{font-size:28px;font-weight:600;letter-spacing:-.03em;margin-top:6px}
.bar{height:6px;border-radius:3px;background:#ececf0;width:120px;overflow:hidden}.bar span{display:block;height:100%;background:#0f2a4a}
.blk{border:1px solid rgba(0,0,0,.12);border-radius:10px;padding:12px 14px;font-size:12.5px;min-width:0}.blk b{font-size:13.5px}.blk.x{border:1.5px solid #c4281c}
td .sub{white-space:normal}.c3{grid-template-columns:repeat(3,minmax(0,1fr))}.s2{grid-column:span 2}.form>*{min-width:0}
.in.mono{line-height:20px}.fs{font-size:12.5px;font-weight:600;color:#0f2a4a;padding:10px 18px 8px}.tight th,.tight td{padding-left:14px;padding-right:10px}.tight th:first-child,.tight td:first-child{padding-left:18px}
.pat{display:grid;grid-template-columns:repeat(3,30px);gap:10px;padding:12px;border:1px solid rgba(0,0,0,.1);background:#fbfbfd;border-radius:10px;flex:none}.pat span{width:30px;height:30px;border-radius:50%;border:1.5px solid #c7c7cc;display:grid;place-items:center}.pat span::after{content:"";width:8px;height:8px;border-radius:50%;background:#86868b}
.cert{display:grid;grid-template-columns:1fr 1fr;border-top:1px solid rgba(0,0,0,.06)}.cert>div+div{border-left:1px solid rgba(0,0,0,.06)}.cert dl{gap:10px 12px;font-size:13px}.cert .st{align-items:flex-start;white-space:normal}.cert .st i{margin-top:1px}
'''

# ---------- parts
ICONS = {"ok": "ti-check", "rev": "ti-eye", "ref": "ti-ban", "mis": "ti-alert-triangle", "hold": "ti-player-pause", "wait": "ti-clock", "prog": "ti-progress"}
def st(kind, t): return f'<span class="st {"bad" if kind in ("ref", "mis", "hold") else ""}"><i class="ti {ICONS[kind]}"></i>{t}</span>'
def mono(t): return f'<span class="mono">{t}</span>'
def icon(i): return f'<i class="ti {i}"></i>' if i else ""
def btn(t, before="", primary=False, after="", style=""):
    return f'<button class="btn {"bp" if primary else "bs"}" style="{style}">{icon(before)}{t}{icon(after)}</button>'
def card(title, note, body, style="", head=""):
    return f'''<div class="card" style="overflow:hidden;{style}"><div class="ch"><div class="ct">{title}</div>{head or f'<div class="cs">{note}</div>'}</div>{body}</div>'''
def tbl(heads, rows): return '<table><thead><tr>' + ''.join(f'<th>{h}</th>' for h in heads) + '</tr></thead><tbody>' + ''.join(rows) + '</tbody></table>'
def tr(cells, kind=""): return f'<tr class="{kind}">' + ''.join(f'<td>{c}</td>' for c in cells) + '</tr>'
def two(a, b): return f'<div style="font-weight:500">{a}</div><div class="sub">{b}</div>'
def dl(pairs, wide=120): return f'<dl style="grid-template-columns:{wide}px 1fr">' + ''.join(f'<dt>{a}</dt><dd>{b}</dd>' for a, b in pairs) + '</dl>'
def row(ic, title, sub="", right="", sc="sub"):
    return f'''<div class="row"><span class="ic">{icon(ic)}</span><div style="flex:1;min-width:0"><div>{title}</div>{f'<div class="{sc}">{sub}</div>' if sub else ""}</div>{right}</div>'''
def tick(icon, text, sub="", colour="#3a3a3c", tcol="inherit"):
    return f'<div class="row"><i class="ti {icon}" style="font-size:17px;color:{colour}"></i><div style="color:{tcol}">{text}{f"<div class=sub>{sub}</div>" if sub else ""}</div></div>'
done = lambda t, s="": tick("ti-check", t, s)
todo = lambda t, s="": tick("ti-circle", t, s, "#c7c7cc", "#86868b")
def note(icon, t): return f'<div class="note"><i class="ti {icon}"></i>{t}</div>'
def banner(icon, title, text, right=""): return f'<div class="banner"><i class="ti {icon} big"></i><div style="flex:1"><div style="font-weight:600">{title}</div><div class="sub" style="font-size:13px">{text}</div></div>{right}</div>'
def kp(*items): return '<div class="kp">' + ''.join(f'<div class="card k"><div class="l">{l}</div><div class="n" style="{"font-size:22px;line-height:34px" if len(n) > 6 else ""}">{n}</div></div>' for l, n in items) + '</div>'
def f(label, value, cls="", mono=False):
    return f'''<div class="f {cls}"><label>{label}</label>{value if value.startswith("<div") else f'<div class="in {"mono" if mono else ""}">{value}</div>'}</div>'''
def seg(options, on): return '<div class="seg">' + ''.join(f'<span class="{"on" if o == on else ""}">{o}</span>' for o in options) + '</div>'
def steps(*s): return '<div class="steps">' + ''.join(f'<span class="sp {c}"><b>{n}</b>{t}</span>' for n, t, c in s) + '</div>'
def box(t, on): return f'<span class="st" style="color:{"#1d1d1f" if on else "#6e6e73"}"><i class="ti {"ti-square-check" if on else "ti-square"}"></i>{t}</span>'
def photos(n, add=True):
    b = lambda i: f'<div class="in" style="width:64px;height:50px;display:grid;place-items:center;color:#86868b"><i class="ti {i}" style="font-size:20px"></i></div>'
    return f'<div style="display:flex;gap:8px">{b("ti-photo") * n}{b("ti-plus") if add else ""}</div>'
def select(t): return f'<div class="in" style="display:flex;align-items:center;justify-content:space-between">{t}<i class="ti ti-chevron-down" style="color:#86868b"></i></div>'
SEC, HOLD = '<div class="fs">{}</div>', "On hold"

# ---------- people and their menus (icon, text, count; "!" = alert count)
IO = [("ti-layout-dashboard", "Dashboard", ""), ("ti-folder-plus", "New case", ""), ("ti-folders", "My cases", "5"), ("ti-package", "Items to collect", "1"), ("ti-file-certificate", "Court packages", "1"), ("sec", "Records"), ("ti-timeline", "Custody history", ""), ("ti-help-circle", "Help", "")]
LM = [("ti-layout-dashboard", "Dashboard", ""), ("ti-inbox", "Incoming cases", "1"), ("ti-flag", "Priority queue", ""), ("ti-checklist", "Final review", ""), ("ti-file-certificate", "Court packages", ""), ("ti-users", "Analysts' open items", ""), ("ti-user-check", "User changes", "1"), ("ti-alert-triangle", "Alerts", "!1"), ("sec", "Records"), ("ti-timeline", "Custody history", "")]
TL = [("ti-layout-dashboard", "Dashboard", ""), ("ti-user-plus", "Assign analyst", "1"), ("ti-checklist", "Technical review", "1"), ("ti-users", "Team", ""), ("sec", "Records"), ("ti-timeline", "Custody history", "")]
AN = [("ti-layout-dashboard", "My queue", ""), ("ti-microscope", "Examinations", "2"), ("ti-file-pencil", "Reports", ""), ("sec", "Records"), ("ti-timeline", "Custody history", "")]
AUD = [("ti-shield-check", "Integrity checks", ""), ("ti-link", "Hash-chained ledger", ""), ("ti-alert-triangle", "Alerts", "!1"), ("ti-list-details", "Audit log", ""), ("ti-search", "Verify a case", ""), ("ti-file-report", "Audit reports", "")]
SA = [("ti-users", "Users", ""), ("ti-id-badge", "Roles", ""), ("ti-server", "System health", ""), ("ti-database-export", "Backups", ""), ("sec", "Account"), ("ti-history", "My activity", "")]
IO08 = [(x[0], x[1], "0") if x[1] in ("Items to collect", "Court packages") else x for x in IO]  # intake screens are on 08 Dec, before case 296 was released
WHO = {"RS": ("R. Sharma", "Investigating Officer", IO, ""), "SM": ("S. Mehta", "Lab Manager", LM, "1"), "AV": ("A. Verma", "Team Lead", TL, ""), "PR": ("P. Rao", "Analyst", AN, ""), "NJ": ("N. Joshi", "Auditor", AUD, "1"), "VK": ("V. Kapoor", "Super Admin", SA, "")}
READONLY = '<i class="ti ti-lock"></i>Read only · entries cannot be edited or deleted'

SCREENS = {}
def shell(top, body):
    return f'''<!doctype html><html><head><meta charset="utf-8">{ICON}<style>{CSS}</style></head><body>
<div class="top"><span class="emb"><i class="ti ti-shield-lock"></i></span><div class="pn">Tamper-Evident Case Management System<small>Digital evidence and chain of custody</small></div>{top}</div>{body}</body></html>'''
def page(name, ini, active, bc, title, hr, body, menu=None):
    user, role, menu0, alerts = WHO[ini]
    menu = menu or menu0
    m = ""
    for it in menu:
        if it[0] == "sec": m += f'<div class="sec">{it[1]}</div>'; continue
        i, t, c = it
        m += f'<div class="it {"on" if t == active else ""}"><i class="ti {i}"></i>{t}<span class="c {"r" if c.startswith("!") else ""}">{c.strip("!")}</span></div>'
    if not any(it[1] == active for it in menu): sys.exit(f"{name}: no menu item {active!r}")
    SCREENS[name] = shell(f'<div class="tr"><span><i class="ti ti-bell"></i>{alerts}</span><span><i class="ti ti-help-circle"></i></span><span class="u"><span class="av">{ini}</span><span>{user}<br><span style="opacity:.65;font-size:12px">{role}</span></span></span></div>',
        f'<div class="wrap"><div class="lm">{m}</div><div class="main"><div class="bc">{bc}</div><div class="h"><h1>{title}</h1><div class="r">{hr}</div></div>{body}</div></div>')

# ---------- sign in
lab = lambda t, v: f'<div style="margin-top:16px"><div style="font-size:12.5px;color:#6e6e73;margin-bottom:6px">{t}</div>{v}</div>'
SCREENS["login"] = shell("", f'''<div style="display:grid;place-items:center;padding:44px 0 34px"><div>
<div class="card" style="width:420px;padding:30px 32px"><h1 style="font-size:24px;font-weight:600;letter-spacing:-.02em;margin:0 0 4px">Sign in</h1><div class="sub" style="font-size:13.5px">Authorised users only</div>
{lab("User ID", '<div class="in">rsharma.cyber17</div>')}{lab("Password", '<div class="in" style="letter-spacing:3px">••••••••••</div>')}
{lab("One-time code (from your authenticator)", '<div class="in mono" style="letter-spacing:6px">4 8 2 9 1 7</div>')}
{lab("Digital Signature Certificate (DSC)", f'<div class="in" style="display:flex;align-items:center;gap:10px"><i class="ti ti-usb" style="font-size:19px;color:#0f2a4a"></i><div style="flex:1">DSC token detected<div class="sub">Class 3 · R. Sharma · valid to Mar 2028</div><div class="sub">PIN entered in the signing program, once per sitting; locks after 30 minutes idle</div></div>{st("ok", "Verified")}</div>')}
{btn("Sign in", primary=True, style="width:100%;justify-content:center;margin-top:22px;padding:11px")}</div>
<div class="note" style="border:none;justify-content:center"><i class="ti ti-lock"></i>Every sign-in, including failed attempts, is recorded. </div></div></div>''')

# ---------- Investigating Officer
io = [("311/2026", "Online bank fraud", "Urgent", "05 Feb 2027", "hold", "On hold · integrity alert"), ("318/2026", "Threat messages", "Critical", "20 Jan 2027", "prog", "Examination"), ("299/2026", "Extortion", "Urgent", "—", "wait", "Awaiting assignment"),
      ("296/2026", "Vehicle theft, CCTV", "Routine", "—", "wait", "Items to collect"), ("287/2026", "Fake loan app", "—", "—", "rev", "Returned: seal photo missing"), ("280/2026", "Cheating, WhatsApp", "Routine", "—", "ok", "Closed, items returned")]
page("io-dash", "RS", "Dashboard", "Home", "Dashboard", btn("New case", "ti-plus", True),
kp(("Open cases", "5"), ("On hold", "1"), ("Returned to me", "1"), ("Items to collect", "1")) +
f'''<div class="grid">{card("My cases", "Latest activity first", tbl(["Case", "Title", "Priority", "Legal due date", "Status"], [tr([mono(a), f'<span style="font-weight:500">{b}</span>', c, d, st(k, t)], "al" if k == "hold" else "") for a, b, c, d, k, t in io]))}
<div class="stack">{card("Items to collect", "Sign for receipt", row("ti-package", "296/2026 · Item A, CCTV recorder", "Re-sealed by the laboratory", '<i class="ti ti-chevron-right"></i>'))}
{card("Reports ready", "Signed by the laboratory", row("ti-file-certificate", "296/2026 · Report", "Released 08 Dec 2026, 17:10", '<i class="ti ti-download"></i>') + row("ti-file-certificate", "280/2026 · Court package", "Report, custody history, Section 63 certificate", '<i class="ti ti-download"></i>'), "flex:1")}</div></div>''')

doc = lambda n, h, ic="ti-file-text": row(ic, n, "SHA-256 " + h, st("ok", "Uploaded"), "sub mono")
info = lambda ic, t: f'<div class="row"><i class="ti {ic}" style="font-size:19px;color:#0f2a4a"></i><div style="color:#3a3a3c;font-size:13.5px">{t}</div></div>'
page("intake-a", "RS", "New case", "Home › New case", "Case details", '<span>Draft saved 10:41</span>' + btn("Save draft") + btn("Next: evidence items", "", True, "ti-arrow-right"), menu=IO08, body=
steps(("1", "Case details", "on"), ("2", "Evidence items", ""), ("3", "Review and sign", "")) +
f'''<div class="grid"><div class="stack">{card("Case information", "All fields required", '<div class="form c3">' +
 f("Case reference", "311/2026") + f("Date registered", "08 Dec 2026") + f("Unit", "Cyber Unit, Sector 17") + f("Investigating Officer", "Insp. R. Sharma") + f("Nature of offence", "Online bank fraud", "s2") +
 f("Examination required, in order of importance", '<div class="in" style="min-height:62px;line-height:1.5">1. Recover deleted chats and call logs<br>2. Extract bank and UPI app data</div>', "full") +
 f("Priority requested", seg(["Critical", "Urgent", "Routine"], "Critical"), "s2") + f("Reason", "Accused in custody") + '</div>')}
{card("Legal details", "At least one of FIR, General Diary or court order", '<div class="form c3">' +
 f("FIR number", "412/2026") + f("FIR date", "06 Dec 2026") + f("Police station", "Cyber Crime, Sector 17") + f("Sections of law", "BNS 318(4), 319(2); IT Act 66D", "s2") + f("Forwarding court", "Judicial Magistrate") +
 f("Legal due date", "05 Feb 2027") + f("Reason for this date", "Accused in custody", "s2") +
 f'<div class="full" style="display:flex;align-items:center;justify-content:space-between;border-top:1px solid rgba(0,0,0,.06);padding-top:14px"><div>Was this matter pending before 1 July 2024?<div class="sub">This decides which certificate the court needs.</div></div><div style="width:180px">{seg(["Yes", "No"], "No")}</div></div></div>')}</div>
<div class="stack"><div class="card"><div class="ch"><div class="ct">Documents</div>{btn("Upload", "ti-upload", style="padding:6px 12px")}</div>
{doc("Request letter", "9f2c…e41a")}{doc("Seizure list", "41ab…07cd")}{doc("Seal impression", "c7e0…91f3", "ti-photo")}
<div class="row"><span class="ic" style="color:#86868b"><i class="ti ti-file-plus"></i></span><div style="color:#6e6e73">Other document <span class="sub">· optional</span></div></div></div>
{card("Before you continue", "", info("ti-fingerprint", "Each document receives a SHA-256 fingerprint on upload.") + info("ti-calendar-due", "Enter the legal due date yourself. The system does not calculate it.") + info("ti-flag", "The Lab Manager decides the final priority. Your request is kept beside it.") + info("ti-usb", "You will sign once with your DSC in step 3. One signature covers the case and all its items.") + info("ti-link", "On signing, the case is added to the hash-chained ledger."), "flex:1")}</div></div>''')

tiles = [("ti-device-mobile", "Mobile phone / tablet"), ("ti-device-laptop", "Computer / laptop"), ("ti-device-sd-card", "Storage media"), ("ti-device-cctv", "CCTV recorder"), ("ti-drone", "Drone"), ("ti-cpu", "SIM card"), ("ti-files", "Digital files"), ("ti-cloud", "Online account data")]
sgl = lambda t: f'<span style="font-weight:500">{t}</span>'
page("intake-b", "RS", "New case", "Home › New case › 311/2026", "Evidence items", btn("Back", "ti-arrow-left") + btn("Next: review and sign", "", True, "ti-arrow-right"), menu=IO08, body=
steps(("✓", "Case details", "done"), ("2", "Evidence items", "on"), ("3", "Review and sign", "")) + '<div class="stack">' +
card("Add an item", "Choose the type", '<div class="tiles" style="grid-template-columns:repeat(8,1fr)">' + "".join(f'<div class="tile {"on" if i == 0 else ""}" style="flex-direction:column;gap:7px;text-align:center;padding:13px 8px;font-size:13px"><i class="ti {ic}"></i>{t}</div>' for i, (ic, t) in enumerate(tiles)) + '</div>') +
card("Items in this case", "3 items", tbl(["Mark", "Item", "Identification", "Seal number", "Received as", "Part A certificate from the source", "Status"], [
 tr([mono("A"), sgl("Mobile phone, Samsung A54"), mono("IMEI 35XXXXXXXXXX41"), mono("CU-2231"), "Sealed device", "—", st("wait", "To be deposited")], "sel"),
 tr([mono("B"), sgl("SIM card"), mono("ICCID 8991XXXXXXXXXX27"), mono("CU-2232"), "Sealed device", "—", st("wait", "To be deposited")]),
 tr([mono("C"), sgl("Bank CCTV clips, 4 files"), mono("4 fingerprints saved"), "—", "Uploaded", st("ok", "Part A certificate: attached"), st("ok", "Uploaded")])])) +
card("Item A · Mobile phone", "Editing", f'''<div style="display:grid;grid-template-columns:1fr 1fr"><div style="border-right:1px solid rgba(0,0,0,.06)">{SEC.format("Device details, for the court certificate")}<div class="form">
{f("Make and model", "Samsung Galaxy A54")}{f("Colour", "Black")}{f("Serial number", "R5XXXXXXXXK", mono=True)}{f("IMEI", "35XXXXXXXXXX41", mono=True)}</div>
{SEC.format("Seizure")}<div class="form">{f("Seal number", "CU-2231")}{f("Seized by", "SI P. Kumar")}{f("Seized on", "07 Dec 2026, 18:20")}{f("Place", "Sector 22")}</div>
{SEC.format("Photographs")}<div style="padding:4px 18px 18px">{photos(3)}</div></div>
<div>{SEC.format("Condition at seizure")}<div class="form">{f("Power", seg(["On", "Off"], "Off"))}{f("Flight mode or shielded bag", seg(["On", "Off"], "On"))}{f("Battery level", "40%, then switched off")}{f("Visible damage", "Crack, top left of screen")}{f("SIM card", seg(["Present", "Absent"], "Absent"))}{f("Memory card", seg(["Present", "Absent"], "Absent"))}</div>
{SEC.format("Lock PIN or pattern, if known")}<div style="display:flex;gap:24px;align-items:center;padding:6px 18px 20px"><div class="pat">{"<span></span>" * 9}</div><div style="flex:1">{f'<div class="st" style="font-weight:600;font-size:14px"><i class="ti ti-lock"></i>Held, hidden</div>'}<div class="sub" style="font-size:12.5px;line-height:1.5;margin-top:6px">Draw the pattern, or type the dot numbers or the PIN. Only the analyst assigned to this item can reveal it. Each reveal is signed and recorded.</div></div></div>
<div style="padding:0 18px 18px">{btn("Save item", primary=True, style="width:100%;justify-content:center")}</div></div></div>''') + '</div>')

# ---------- Lab Manager
cases = [("318/2026", "Threat messages", "Critical", "Critical", "20 Jan 2027", "P. Rao", "prog", "Examination"), ("311/2026", "Online bank fraud", "Critical", "Urgent", "05 Feb 2027", "A. Khan, P. Rao", "hold", "On hold"), ("299/2026", "Extortion", "Urgent", "Urgent", "—", "—", "wait", "Awaiting assignment"),
         ("305/2026", "Data leak, pen drive", "Routine", "Routine", "—", "S. Das", "rev", "Technical review"), ("296/2026", "Vehicle theft, CCTV", "Routine", "Routine", "—", "P. Rao", "ok", "Report released"), ("301/2026", "Sextortion, online account", "Urgent", "—", "—", "—", "wait", "Awaiting acceptance")]
load = [("P. Rao", 4), ("A. Khan", 2), ("S. Das", 1), ("M. Gill", 0)]
page("labmanager", "SM", "Dashboard", "Home", "Dashboard", '<span>Wednesday, 9 December 2026, 10:30</span>',
banner("ti-alert-triangle", "Integrity alert · Case 311/2026 is on hold", "A change to block #48186 was found at 01:58:52. The original has been restored. The Auditor has signed the release; your signature is awaited.", btn("Review and sign", "", True)) +
kp(("Awaiting acceptance", "1"), ("Awaiting final review", "0"), ("On hold", "1"), ("Awaiting return of items", "1")) +
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 280px">{card("Cases", "Sorted by approved priority, then legal due date", '<div class="tight">' + tbl(["Case", "Title", "Requested", "Approved", "Legal due date", "Analysts", "Status"], [tr([mono(a), sgl(b), f'<span style="color:#6e6e73">{c}</span>', d, e, g, st(k, t)], "al" if k == "hold" else "") for a, b, c, d, e, g, k, t in cases]) + '</div>')}
{card("Analysts' open items", "Open items", "".join(f'<div class="row"><span class="ic" style="font-size:12px;font-weight:600">{n[0]}{n.split()[1][0]}</span><div style="flex:1">{n}</div><div class="bar" style="width:70px"><span style="width:{o / 8 * 100}%"></span></div><div class="mono" style="width:16px;text-align:right">{o}</div></div>' for n, o in load))}</div>''')

# ---------- Team Lead
avail = [("P. Rao", 4, "Mobile, CCTV"), ("A. Khan", 2, "Mobile, computer"), ("S. Das", 1, "Computer, storage media"), ("M. Gill", 0, "Storage media, drone")]
pick = {"S. Das": "Item A", "M. Gill": "Item B"}
page("tl-dash", "AV", "Assign analyst", "Home › Assign analyst", "Assign analyst", '<span>Case 299/2026 · accepted by the Lab Manager on 08 Dec 2026, 18:44</span>',
kp(("Cases awaiting assignment", "1"), ("Items in examination", "2"), ("Awaiting my review", "1"), ("Returned for changes", "0")) +
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 440px">{card("Analysts available", "Open items", tbl(["Analyst", "Open items", "", "Selected for"], [tr([sgl(n), mono(o), f'<div class="bar" style="width:80px"><span style="width:{o / 8 * 100}%"></span></div>', f'<b style="color:#0f2a4a">{pick.get(n, "")}</b>'], "sel" if n in pick else "") for n, o, _ in avail]))}
<div class="card"><div class="ch"><div class="ct">Case 299/2026 · Extortion</div><div class="cs">Priority: Urgent</div></div>
<div class="row"><span class="ic"><i class="ti ti-device-laptop"></i></span><div style="flex:1">{two("Item A", "Laptop, Dell Latitude")}</div><div style="width:170px">{select("S. Das")}</div></div>
<div class="row"><span class="ic"><i class="ti ti-device-usb"></i></span><div style="flex:1">{two("Item B", "Pen drive 32 GB")}</div><div style="width:170px">{select("M. Gill")}</div></div>
<div class="note"><i class="ti ti-eye-check"></i>You will do the technical review. The reviewer is never the author of a report, so you cannot be chosen as an analyst here.</div>
<div style="padding:4px 18px 18px">{btn("Sign", "ti-usb", True, style="width:100%;justify-content:center")}<div class="sub" style="text-align:center;margin-top:8px">One click signs both items. Items of several cases can be listed here; each case gets its own signed block.</div></div></div></div>''')

# ---------- Analyst
q = [("318/2026", "A", "Mobile phone", "Critical", "20 Jan 2027", "prog", "Examination"), ("318/2026", "B", "SIM card", "Critical", "20 Jan 2027", "wait", "Image to be taken"), ("311/2026", "C", "Bank CCTV clips, 4 files", "Urgent", "05 Feb 2027", "hold", "On hold"), ("296/2026", "A", "CCTV recorder", "Routine", "—", "wait", "Awaiting collection")]
page("an-dash", "PR", "My queue", "Home", "My queue", '<span>Wednesday, 9 December 2026</span>',
kp(("Items with me", "4"), ("Critical", "2"), ("On hold", "1"), ("Returned by reviewer", "0")) +
f'''<div class="grid"><div class="stack"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">My items</div><div class="cs">Sorted by priority, then legal due date</div></div>{tbl(["Case", "Item", "Description", "Priority", "Legal due date", "Status"], [tr([mono(a), mono(b), sgl(c), d, e, st(k, t)], ("al" if k == "hold" else "") + (" sel" if i == 0 else "")) for i, (a, b, c, d, e, k, t) in enumerate(q)])}</div>
{card("Lock PIN · 318/2026, item A", "", f'<div style="display:flex;align-items:center;gap:14px;padding:0 18px 18px"><div style="flex:1"><span class="st" style="font-weight:600">{icon("ti-lock")}Held, hidden</span><div class="sub" style="font-size:12.5px;margin-top:4px">You can reveal it because this item is assigned to you.</div></div>{btn("Reveal lock PIN · Sign", "ti-key")}</div>', "flex:1")}</div>
{card("Next step · 318/2026, item A", "", done("Item received, seal intact (signed)", "09 Dec 2026 09:02") + done("Image taken and verified, fingerprint b42e…0c19 matches (signed)", "09 Dec 2026 09:48") + tick("ti-progress", "Examination in progress", "", "#6e6e73") + todo("Name the tool and version", "For example: Autopsy, version 4.21.0") + todo("Upload the report, then Sign"))}</div>''')

# ---------- custody timeline, case 318/2026
tl = [("08 Dec 11:20:31", "1–2", "Case registered, 2 items", "R. Sharma · Investigating Officer", "48190"), ("08 Dec 16:05:14", "3–4", "Accepted, priority Critical", "S. Mehta · Lab Manager", "48205"), ("08 Dec 16:22:40", "5", "Items A, B assigned to P. Rao", "A. Verma · Team Lead", "48206"),
      ("09 Dec 09:02:05", "6", "Items A, B received, seals intact", "P. Rao · Analyst", "48221"), ("09 Dec 09:48:11", "6", "Item A image taken, fingerprint b42e…0c19", "P. Rao · Analyst", "48223")]
todo_steps = [("6", "Item B image taken and verified", "wait", "Awaiting"), ("7", "Examination and report, items A and B", "prog", "In progress"), ("8", "Technical review by the Team Lead", "wait", "Awaiting"), ("9", "Final review by the Lab Manager", "wait", "Awaiting"), ("10", "Report released to the Investigating Officer", "wait", "Awaiting"), ("11", "Items re-sealed by the analyst", "wait", "Awaiting"), ("12", "Investigating Officer signs for the returned items", "wait", "Awaiting")]
BLOCKCHAIN = card("Ledger check", "", dl([("Case blocks", "5, none missing"), ("Chain", st("ok", "All links match")), ("Case tables", st("ok", "Match the ledger")), ("Auditor's copy", st("ok", "Matches")), ("Receipts", st("ok", "All received")), ("Hourly check", mono("09 Dec 2026 10:00:00"))], 110) + '<div style="margin-top:auto">' + note("ti-info-circle", "The case is checked against the ledger every time it is opened.") + '</div>', "display:flex;flex-direction:column")
page("case-timeline", "SM", "Custody history", "Records › Custody history › 318/2026", "Case 318/2026 · Threat messages", st("ok", "Checked against the ledger on opening"),
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 330px;margin-bottom:18px">{card("Custody timeline", "Every custody step and decision is signed with DSC and added to the ledger", '<div class="tight">' + tbl(["Case block", "Date and time", "Step", "Action and officer", "Ledger block", "Auditor's receipt"], [tr([f"{i} of 5", mono(a), s, two(b, c + " · DSC signed"), mono("#" + e), st("ok", "Received")]) for i, (a, s, b, c, e) in enumerate(tl, 1)]) + '</div>')}
{BLOCKCHAIN}</div>
<div class="grid" style="grid-template-columns:minmax(0,1fr) 330px">{card("Remaining steps", "12 steps in all", tbl(["Step", "Action", "Status"], [tr([a, f'<span style="color:#6e6e73">{b}</span>', st(k, t)]) for a, b, k, t in todo_steps]))}
{card("Files and fingerprints", "SHA-256", row("ti-file-text", "Request letter.pdf", "SHA-256 2d7a…9e10", sc="sub mono") + row("ti-photo", "Seal impression.jpg", "SHA-256 f03c…6b2d", sc="sub mono") + row("ti-device-floppy", "Item A image", "SHA-256 b42e…0c19", sc="sub mono") + note("ti-info-circle", "The image stays on the laboratory's own storage. Its fingerprint is in the ledger."))}</div>''')

# ---------- Auditor: ledger and integrity checks
bl = [("48223", "09 Dec 09:48:11", "318/2026", "Item A image taken, fingerprint b42e…0c19", "P. Rao", "a91c…3e07"), ("48222", "09 Dec 09:31:40", "305/2026", "Report signed", "S. Das", "e17d…a903"), ("48221", "09 Dec 09:02:05", "318/2026", "Items A, B received, seals intact", "P. Rao", "9b3a…71c4"), ("48220", "09 Dec 07:25:10", "311/2026", "Original restored, ALR-0091", "N. Joshi", "6e55…d0b8"),
      ("48219", "09 Dec 07:24:40", "311/2026", "Hold placed at 01:58:53, ALR-0091", "Auditor server", "2c7f…94a1"), ("48218", "08 Dec 18:44:52", "299/2026", "Case accepted", "S. Mehta", "50fe…c88d"), ("48217", "08 Dec 17:10:09", "296/2026", "Report released", "S. Mehta", "d2c1…0e77")]
page("ledger", "NJ", "Hash-chained ledger", "Oversight › Hash-chained ledger", "Hash-chained ledger", '<i class="ti ti-lock"></i>Add-only · a changed or removed block is detected',
kp(("Blocks in ledger", "48,223"), ("Latest root", '<span class="mono" style="font-size:20px">4c08…5b2e</span>'), ("Hourly check, 10:00:00", "Matches"), ("Auditor receipts", "All received")) +
card("Latest blocks", "Each block holds the code of the block before it", tbl(["Block", "Time", "Case", "Action", "Signed by", "Previous code", "Block code"], [tr([mono("#" + a), mono(b), mono(c), d, e, mono(bl[i + 1][5]), mono(g)]) for i, (a, b, c, d, e, g) in enumerate(bl[:-1])])))

NIGHT = ("48,218", "c8e2…77d1", "91aa…e3c0", "mis", "Mismatch · ALR-0091")
ck = [("10:00:00", "Hourly", "48,223", "4c08…5b2e", "4c08…5b2e", "ok", "Matches"), ("09:00:00", "Hourly", "48,220", "d2f4…19ab", "d2f4…19ab", "ok", "Matches"), ("08:00:00", "Hourly", "48,220", "d2f4…19ab", "d2f4…19ab", "ok", "Matches"), ("07:24:30", "Immediate", "48,218", "91aa…e3c0", "91aa…e3c0", "ok", "Matches, after restore"),
      ("03:00–07:00", "Hourly, 5 checks", *NIGHT), ("02:00:00", "Hourly", *NIGHT), ("01:58:52", "Immediate", "48,218", "c8e2…77d1", "91aa…e3c0", "mis", "Mismatch · ALR-0091"), ("01:00:00", "Hourly", "48,218", "91aa…e3c0", "91aa…e3c0", "ok", "Matches")]
page("checks", "NJ", "Integrity checks", "Oversight › Integrity checks", "Integrity checks", '<span>Records compared every 30 seconds · full check every hour</span>' + btn("Run check now", "ti-player-play"),
kp(("Last check", "10:00"), ("Next check", "11:00"), ("Last result", "Matches"), ("Open incidents", "1")) +
card("Checks on 09 Dec 2026", "Run on the Auditor server: chain, signatures, case tables and Merkle root", tbl(["Time", "Type", "Blocks", "Root calculated", "Auditor's copy", "Result"], [tr([mono(a), b, mono(c), mono(d), mono(e), st(k, t)], "al" if k == "mis" else "") for a, b, c, d, e, k, t in ck])))

# ---------- Auditor: the alert
def blk(head, sub, code, status, x=False): return f'<div class="blk {"x" if x else ""}"><b>{head}</b><div class="sub">{sub}</div><div class="mono" style="margin-top:8px">{code}</div><div style="margin-top:8px">{status}</div></div>'
ARROW = '<i class="ti ti-arrow-right" style="text-align:center;color:#86868b"></i>'
page("alert", "NJ", "Alerts", "Oversight › Alerts › ALR-0091", "Ledger mismatch", st("mis", "Open") + btn("Export signed report", "ti-download") + btn("Open incident record", "", True),
banner("ti-alert-triangle", "Live alert at 09 Dec 2026, 01:58:49. The immediate check at 01:58:52 found a mismatch.", "A command was run that did not come from a service account. Block #48186 and one record no longer match the Auditor's copy. Case 311/2026 is on hold.") +
card("Blocks checked", "Recalculated on the Auditor server at 01:58:52", '<div style="display:grid;grid-template-columns:1fr 24px 1fr 24px 1fr 24px 1fr;align-items:center;padding:4px 18px 18px">' + ARROW.join([
 blk("#48185", "290/2026 · Report signed", "a3f9…02be", st("ok", "Matches")), blk("#48186", "311/2026 · Case registered, 3 items", '5d0c…91e4 <span class="sub">(was 7c21…4f0a)</span>', st("mis", "Content changed"), True),
 blk("#48187", "305/2026 · Item received", "points to 7c21…4f0a", st("mis", "Link broken"), True), blk("Ledger root", "Calculated ≠ Auditor's copy", "c8e2…77d1 ≠ 91aa…e3c0", st("mis", "Does not match"))]) + '</div>', "margin-bottom:18px") +
f'''<div class="grid" style="grid-template-columns:1fr 1fr"><div class="stack">{card("Record that differs", "Case 311/2026, item A", tbl(["Field", "Ledger (Auditor's copy)", "Case table on the main server"], [tr(["Seal number", mono("CU-2231"), f'<span class="st bad"><i class="ti ti-alert-triangle"></i><span class="mono" style="font-weight:600;color:#1d1d1f">CU-2239</span></span>'])]))}
{card("Alert details", "ALR-0091", dl([("Detected", mono("09 Dec 2026 01:58:49")), ("Detected by", "Database command log, sent live to the Auditor"), ("Confirmed by", "Immediate check, 01:58:52"), ("Case affected", "311/2026 · Online bank fraud"), ("Change made with", "Master account of the main server"), ("Now", "Original restored at 07:24:10. Release awaits the Lab Manager's signature.")], 130), "flex:1")}</div>
{card("Linked activity and notices", "", row("ti-database", "Database session opened · R. Batra (Super Admin)", "01:52:03 · session GW-7741 · 10.20.4.22 · through the gateway", st("rev", "Linked")) + row("ti-ban", "SELECT on case 311/2026", "01:55:12 · no read right · alert ALR-0090 at 01:55:14", st("ref", "Refused")) + row("ti-ban", "UPDATE of item A's seal number", "01:57:30 · no write right · added to ALR-0090", st("ref", "Refused")) +
 row("ti-server", "Same change made with full control of the server", "01:58:47 · master account", st("mis", "Detected")) + row("ti-player-pause", "Case 311/2026 placed on hold", "01:58:53 · automatic, on the Auditor server", st("hold", HOLD)) + row("ti-bell", "Lab Manager S. Mehta and Auditor N. Joshi alerted", "01:58:53 · shown in the application. Out of hours, shown at their next sign-in", st("wait", "Awaiting sign-in")))}</div>''')

# ---------- incident and release of the hold
ev = [("01:57:30", "Change refused", "UPDATE of item A's seal number by R. Batra. Added to alert ALR-0090.", "ref", "Refused"), ("01:58:47", "Same change made with the master account", "Items table and block #48186, with full control of the main server.", "mis", "Detected"), ("01:58:52", "Immediate check", "Block #48186 and item A differ from the Auditor's copy.", "mis", "Mismatch"), ("01:58:53", "Hold placed by the Auditor server", "Recorded on the Auditor server.", "hold", HOLD),
      ("07:24:10", "Original restored from the Auditor's copy", "Emergency account opened by Lab Manager and Auditor together.", "ok", "Restored"), ("07:24:30", "Immediate check", "Ledger root is again exactly the Auditor's value.", "ok", "Matches"), ("10:20", "Release signed by the Auditor", "N. Joshi, with DSC.", "ok", "Signed"), ("Now", "Release to be signed by the Lab Manager", "The case stays on hold until both have signed.", "wait", "Awaiting")]
page("incident", "SM", "Alerts", "Alerts › ALR-0091", "Incident ALR-0091 · Release hold", st("hold", "Case 311/2026 on hold") + btn("Print record", "ti-printer"),
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 410px;margin-bottom:18px">{card("What happened", "09 Dec 2026", tbl(["Time", "Event", "Result"], [tr([mono(a), two(b, c), st(k, t)], "sel" if a == "Now" else "") for a, b, c, k, t in ev]))}
<div class="stack">{card("Incident record", "Recorded by the Auditor", dl([("What changed", f'Item A, seal number: {mono("CU-2231")} changed to {mono("CU-2239")}'), ("Cause", "Master account of the main server, used during R. Batra's session GW-7741. Referred for inquiry."), ("Restored", "From the Auditor's copy"), ("Root calculated", mono("91aa…e3c0")), ("Auditor's copy", mono("91aa…e3c0")), ("Root now", st("ok", "Matches"))], 110))}
{card("Signatures", "Both are needed", row("ti-user-check", "N. Joshi · Auditor", "Signed with DSC, 09 Dec 2026 10:20", st("ok", "Signed")) + row("ti-user", "S. Mehta · Lab Manager", "You", st("wait", "Awaiting")) +
 f'<div style="border-top:1px solid rgba(0,0,0,.06);padding:16px 18px 18px"><div style="display:flex;gap:10px;margin-bottom:14px;font-size:13.5px"><i class="ti ti-square-check" style="font-size:18px;color:#0f2a4a"></i><div>I have read this record. I agree that the original is restored and that work on the case may continue.</div></div>{btn("Sign with DSC and release the hold", "ti-usb", True, style="width:100%;justify-content:center")}</div>', "flex:1")}</div></div>
{card("After both have signed", "", tick("ti-player-play", "Work on case 311/2026 can continue.", "", "#0f2a4a") + tick("ti-link", "The signatures are added to the ledger as a new block.", "", "#0f2a4a") + tick("ti-printer", "This incident will be printed in the court package.", "", "#0f2a4a"))}''')

# ---------- court package (P2), case 296/2026
pk = [("ti-file-text", "Report, item A", "Signed by P. Rao, Analyst", "Fingerprint matches"), ("ti-timeline", "Custody history", "Steps 1 to 11", "Matches the ledger"), ("ti-link", "Case blocks, Merkle root and proofs", "Numbered, count signed by the Auditor", "No block missing"), ("ti-shield-check", "Auditor's signed checkpoint", "09 Dec 2026 10:00:00", "Signature valid"), ("ti-fingerprint", "File fingerprints and hash report", "SHA-256; image value as signed by the analyst", "Stored files recalculated"), ("ti-file-certificate", "Section 63 certificate, Part A and Part B", "Filled in from the case record", "Awaiting signatures"), ("ti-alert-triangle", "Incidents of this case", "None", "Nothing to disclose"), ("ti-device-usb", "Offline verifier program", "For the court or the defence to check the package", "Included")]
GREY = '<span style="color:#86868b">To be filled in by the person signing</span>'
def source(on): return '<div style="display:flex;flex-wrap:wrap;gap:6px 14px">' + ''.join(box(t, t == on) for t in ["Computer / storage media", "DVR", "Mobile", "Flash drive", "CD / DVD", "Server", "Cloud", "Other"]) + '</div>'
DEVICE = [("Digital record source", source("DVR")), ("Make and model", "CP Plus, 8-channel recorder"), ("Colour", "Black"), ("Serial number", mono("XXXXXXXX58")), ("IMEI / UIN / UID / MAC / Cloud ID", mono("MAC XX:XX:XX:XX:4C:19")), ("Other information", "Item A, case 296/2026")]
HASH = [("Hash value", mono("7be2…40fd") + ' <span class="sub">(printed in full)</span>'), ("Algorithm", '<div style="display:flex;gap:14px">' + ''.join(box(t, t == "SHA-256") for t in ["SHA-1", "SHA-256", "MD5", "Other"]) + '</div>'), ("Hash report", box("Enclosed", True))]
WHEN = [("Date", '<span style="color:#86868b">DD/MM/YYYY, at signing</span>'), ("Time (IST)", '<span style="color:#86868b">24 hours, at signing</span>'), ("Place", GREY)]
ID = [("Name", GREY), ("Son / daughter / spouse of", GREY), ("Residing / employed at", GREY)]
part_a = ID + DEVICE + [("Lawful control", box("The device was under lawful control, in regular use and working properly", False)), ("The device is, by me", '<div style="display:flex;gap:6px 14px;flex-wrap:wrap">' + ''.join(box(t, False) for t in ["Owned", "Maintained", "Managed", "Operated"]) + '</div>')] + HASH + [("Name and signature", st("wait", "Awaiting the party's signature"))] + WHEN
EXPERT = [("Name", "P. Rao"), ("Son / daughter / spouse of", GREY), ("Residing / employed at", "Forensic laboratory")]
part_b = EXPERT + DEVICE + HASH + [("Name, designation and signature", st("wait", "Awaiting DSC · P. Rao, Analyst"))] + WHEN
page("court-package", "SM", "Court packages", "Court packages › 296/2026", "Court package · Case 296/2026", st("ok", "Checked before export, 10:30") + btn("Export draft", "ti-download", False),
f'''<div class="grid" style="margin-bottom:18px">{card("Contents", "Checked again at every export", '<div class="tight">' + tbl(["Document", "Check before export"], [tr([f'<div style="display:flex;align-items:center;gap:14px;margin:-3px 0"><i class="ti {i}" style="font-size:20px;color:#6e6e73"></i><div>{two(a, b)}</div></div>', st("wait" if c == "Ready to sign" else "ok", c)]) for i, a, b, c in pk]) + '</div>')}
<div class="stack">{card("Law that applies", "", '<div style="padding:0 18px 16px"><div style="font-size:17px;font-weight:600">BSA Section 63</div><div class="sub" style="font-size:13px;margin-top:4px">As recorded at registration, confirmed by the Lab Manager.</div></div>')}
{card("Signatures needed", "", row("ti-signature", "Part A, item A", "The party", st("wait", "Awaiting")) + row("ti-signature", "Part B, item A", "P. Rao · Analyst", st("wait", "Awaiting")) + row("ti-signature", "Part A, this system's own records", "S. Mehta · Lab Manager", st("wait", "Awaiting")) + row("ti-signature", "Part B, this system's own records", "The expert", st("wait", "Awaiting")))}
{card("How the record is described", "", '<div style="padding:0 18px 14px;font-size:13.5px;line-height:1.5">A hash-chained, add-only ledger with an independent auditor.</div>' + note("ti-lock", "If any check fails, the export is refused."), "flex:1;display:flex;flex-direction:column;justify-content:space-between")}</div></div>
{card("Section 63 certificate · Item A", "", f'<div class="cert"><div><div class="fs">Part A · To be filled by the party</div>{dl(part_a, 190)}</div><div><div class="fs">Part B · To be filled by the expert</div>{dl(part_b, 190)}</div></div>', head='<span class="st" style="font-weight:500"><i class="ti ti-pencil"></i>Draft wording, to be approved by the law officer</span>')}''')

# ---------- steps 11 and 12: return of items, case 296/2026
page("item-return", "RS", "Items to collect", "Items to collect › 296/2026", "Return of items · Case 296/2026", '<span>Vehicle theft, CCTV · report released 08 Dec 2026, 17:10</span>',
steps(("✓", "Step 11: re-sealed by the laboratory", "done"), ("12", "Step 12: sign for the items", "on")) +
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 420px"><div class="stack">{card("Item to be returned", "1 item", tbl(["Mark", "Item", "Laboratory seal number", "Re-sealed by"], [tr([mono("A"), sgl("CCTV recorder"), mono("LAB-0417"), "P. Rao · Analyst"], "sel")]))}
{card("Step 11 · Item A as re-sealed", "Signed with DSC by P. Rao", dl([("New seal number", mono("LAB-0417")), ("Condition", "Power off. No visible damage. Hard disk inside."), ("Examination", "Completed, report released"), ("Photographs", photos(2, False))], 150) + note("ti-link", "Added to the hash-chained ledger."), "flex:1")}</div>
{card("Step 12 · Your receipt", "Item A", f"""<div class="form" style="grid-template-columns:1fr">{f("Seal number on the item", "LAB-0417", mono=True)}{f("Seal", seg(["Intact", "Not intact"], "Intact"))}{f("Condition", seg(["As described", "Different"], "As described"))}
<div style="display:flex;gap:10px;font-size:13.5px"><i class="ti ti-square-check" style="font-size:18px;color:#0f2a4a"></i><div>I have received item A with the laboratory seal intact.</div></div>
{btn("Sign", "ti-usb", True, style="justify-content:center")}</div>""" + note("ti-info-circle", "This is the only item of the case. When you sign for it, the case is closed."))}</div>''')

# ---------- Auditor: audit log
ADMIN = {"V. Kapoor": ("Super Admin", "10.20.4.15"), "R. Batra": ("Super Admin", "10.20.4.22"), "N. Joshi": ("Auditor", "—"), "A. Khan": ("Analyst", "10.20.6.31"), "Auditor server": ("Automatic", "—"), "A. Verma": ("Team Lead", "10.20.5.12"), "Master account": ("Main server", "—")}
al = [("09 Dec 12:05:31", "V. Kapoor", "Open own activity log", "ref", "Refused"), ("09 Dec 11:47:12", "V. Kapoor", "Open case 311/2026", "ref", "Refused"), ("09 Dec 09:15:40", "A. Khan", "Receive items · 311/2026", "ref", "Refused, on hold"), ("09 Dec 07:24:10", "N. Joshi", "Restore original, with Lab Manager", "ok", "Completed"),
      ("09 Dec 01:58:53", "Auditor server", "Place hold · 311/2026", "hold", HOLD), ("09 Dec 01:58:52", "Auditor server", "Immediate check · block #48186", "mis", "Mismatch"), ("09 Dec 01:57:30", "R. Batra", "UPDATE items · 311/2026", "ref", "Refused"), ("09 Dec 01:55:14", "Auditor server", "Live alert ALR-0090", "mis", "Alert"), ("09 Dec 01:55:12", "R. Batra", "SELECT items · 311/2026", "ref", "Refused"), ("09 Dec 01:52:03", "R. Batra", "Database session opened", "rev", "Recorded")]
BAD = ("ref", "mis", "hold")
def log(rows, sel, ip=True): return tbl(["Date and time", "User"] + ["IP address"] * ip + ["Action", "Result"], [tr([mono(a), f'{u}<div class="sub">{ADMIN[u][0]}</div>'] + [mono(ADMIN[u][1])] * ip + [e, st(k, t)], ("sel " if i == sel else "") + ("al" if k in BAD else "")) for i, (a, u, e, k, t) in enumerate(rows)])
def filters(*fs): return '<div style="display:flex;gap:10px;margin-bottom:14px">' + ''.join(f'<div class="fi"><span>{a}</span>{b}</div>' for a, b in fs) + btn("Export signed copy", "ti-download", style="margin-left:auto") + '</div>'
foot = lambda t: f'<div class="cs" style="padding:12px 18px;border-top:1px solid rgba(0,0,0,.05)">{t}</div>'
page("audit-log", "NJ", "Audit log", "Oversight › Audit log", "Audit log", READONLY,
filters(("Date", "09 Dec 2026"), ("Role", "All roles"), ("Result", "Refused, alerts and incidents")) +
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 330px"><div class="card tight" style="overflow:hidden">{log(al, 1)}{foot("Latest entries first")}</div>
<div class="card"><div class="ch"><div class="ct">Event details</div><div class="cs">EVT-2026-120914</div></div>{dl([("Date and time", mono("09 Dec 2026 11:47:12")), ("User", "V. Kapoor · Super Admin"), ("IP address", mono("10.20.4.15")), ("Requested", "Open case 311/2026"), ("Result", st("ref", "Refused")), ("Reason", "Admin accounts cannot see case records"), ("Shown to user", "Nothing from the case"), ("Recorded on", "Auditor server")])}
{note("ti-lock", "Stored on the Auditor server. Admin accounts have no access.")}
<div class="ch" style="border-top:1px solid rgba(0,0,0,.06)"><div class="ct">Also by this user</div></div>{row("ti-ban", "Open own activity log", "12:05:31 · EVT-2026-121003", st("ref", "Refused"))}</div></div>''')

db = [("09 Dec 01:58:53", "Auditor server", "Hold placed on case 311/2026", "hold", HOLD), ("09 Dec 01:58:52", "Auditor server", "Immediate check: block #48186 and item A differ", "mis", "Mismatch"), ("09 Dec 01:58:49", "Auditor server", "Live alert: command not from a service account", "mis", "Alert"), ("09 Dec 01:58:47", "Master account", "Items table and block #48186 changed", "mis", "Detected"),
      ("09 Dec 01:57:30", "R. Batra", "UPDATE items · case 311/2026", "ref", "Refused"), ("09 Dec 01:55:14", "Auditor server", "Live alert ALR-0090: refused command", "mis", "Alert"), ("09 Dec 01:55:12", "R. Batra", "SELECT items · case 311/2026", "ref", "Refused"), ("09 Dec 01:52:03", "R. Batra", "Database session opened (gateway)", "rev", "Recorded")]
page("audit-db", "NJ", "Audit log", "Oversight › Audit log", "Audit log", READONLY,
filters(("Date", "09 Dec 2026"), ("Source", "Database command log and gateway"), ("Linked to", "ALR-0091")) +
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 400px"><div class="card tight" style="overflow:hidden">{log(db, 4, False)}{foot("8 entries · linked to session GW-7741 and alert ALR-0091")}</div>
<div class="stack">{card("1 · Refused", "01:57:30", dl([("User", "R. Batra · Super Admin"), ("Session", mono("GW-7741 · 10.20.4.22")), ("Command", '<span class="mono">UPDATE items<br>SET seal_no = &#39;CU-2239&#39; …</span>'), ("Result", st("ref", "Refused")), ("Reason", "This account cannot read or change case records")], 90))}
{card("2 · Detected", "01:58:47", dl([("Account", "Master account of the main server"), ("Change", f'Seal number {mono("CU-2231")} to {mono("CU-2239")}, and block #48186'), ("Live alert", mono("01:58:49")), ("Confirmed", mono("01:58:52") + " · ALR-0091")], 90) + note("ti-info-circle", "Full control of a server cannot be refused by software. The change was detected, and the original was restored."), "flex:1")}</div></div>''')

# ---------- Super Admin
us = [("K. Singh", "Investigating Officer", "Change proposed", "wait", "Awaiting confirmation"), ("R. Sharma", "Investigating Officer", "Registered", "ok", "Active"), ("S. Mehta", "Lab Manager", "Registered", "ok", "Active"), ("A. Verma", "Team Lead", "Registered", "ok", "Active"), ("A. Khan", "Analyst", "Registered", "ok", "Active"), ("P. Rao", "Analyst", "Registered", "ok", "Active"), ("S. Das", "Analyst", "Registered", "ok", "Active"), ("M. Gill", "Analyst", "Registered", "ok", "Active"), ("N. Joshi", "Auditor", "Registered", "ok", "Active"), ("V. Kapoor", "Super Admin", "Registered", "ok", "Active"), ("R. Batra", "Super Admin", "Registered", "ok", "Active")]
page("superadmin", "VK", "Users", "Administration › Users", "Users", btn("Propose a new user", "ti-user-plus", True),
banner("ti-ban", "Case records are not available to admin accounts", "Your attempt to open a case has been refused and recorded (EVT-2026-120914). The Auditor can see it.", mono("09 Dec 2026 11:47:12")) +
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 420px">{card("Users", "Every change needs two people", tbl(["Name", "Role", "DSC certificate", "Status"], [tr([sgl(a), b, f'<span style="color:#6e6e73">{c}</span>', st(k, t)], "sel" if k == "wait" else "") for a, b, c, k, t in us]))}
<div class="stack">{card("Proposed change", "New DSC certificate", dl([("Officer", "K. Singh · Investigating Officer"), ("Change", "New DSC certificate")], 90) + row("ti-user-check", "V. Kapoor · Super Admin", "Proposes the change", st("ok", "Signed with DSC")) + row("ti-user", "S. Mehta · Lab Manager", "Confirms the change", st("wait", "Awaiting")) + note("ti-info-circle", "Awaiting Lab Manager's confirmation. The present certificate stays in use until then."))}
{card("Super Admin permissions", "", "".join(tick("ti-check" if ok else "ti-x", t, "", "#3a3a3c" if ok else "#c4281c") for t, ok in [("Manage users and roles, with a second person", 1), ("Monitor servers and backups", 1), ("View cases", 0), ("Add, edit or delete records", 0), ("Approve or sign for an officer", 0), ("View own activity log", 0)]) + note("ti-eye", "Every admin action is recorded on the Auditor server."), "flex:1")}</div></div>''')

page("sa-log", "VK", "My activity", "Account › My activity", "My activity", "",
banner("ti-ban", "Not available to admin accounts", "Admin activity is stored on the Auditor server. It cannot be opened, edited or deleted from here. This attempt has been recorded (EVT-2026-121003).", mono("09 Dec 2026 12:05:31")) +
f'''<div class="grid"><div class="card" style="display:grid;place-items:center;padding:50px 20px;text-align:center"><div><i class="ti ti-lock" style="font-size:40px;color:#86868b"></i><div style="font-size:17px;font-weight:600;margin-top:12px">Your activity log is held by the Auditor</div><div class="sub" style="font-size:13.5px;margin-top:6px;max-width:440px">Ask the Auditor for a signed copy if you need one.</div></div></div>
{card("Recorded for every admin action", "", "".join(done(t) for t in ["Date, time and IP address", "Page or record requested", "Action requested and result", "Server and database sessions"]) + note("ti-eye", "Sent to the Auditor server at the same moment."))}</div>''')


# ---------- signing program on the officer's own computer (not the web page)
WIDTHS = {}
WIN = '''<style>.win{background:#fff;border:1px solid rgba(0,0,0,.18);border-radius:10px;box-shadow:0 18px 50px rgba(0,0,0,.28);overflow:hidden}
.wt{height:40px;background:#e9ebee;border-bottom:1px solid rgba(0,0,0,.1);display:flex;align-items:center;gap:10px;padding:0 14px;font-size:13px;color:#3a3a3c}.wt b{font-weight:600}.wt .x{margin-left:auto;color:#86868b;font-size:16px}
.wb{padding:20px 22px 22px}.wb h2{font-size:19px;font-weight:600;margin:0 0 4px;letter-spacing:-.02em}.wb .row{padding:10px 0}.wb .note{padding:12px 0 0;margin-top:6px}.wb dl{padding:6px 0 10px}
.desk{background:#d9dde3;display:grid;place-items:center;padding:46px 0}</style>'''
def win(title, body, w=520): return f'<div class="win" style="width:{w}px"><div class="wt"><i class="ti ti-signature" style="font-size:17px;color:#0f2a4a"></i><b>CMS Signing Program</b><span style="color:#86868b">· on this computer</span><span class="x"><i class="ti ti-x"></i></span></div><div class="wb"><h2>{title}</h2>{body}</div></div>'
def desk(name, body, w=900):
    WIDTHS[name] = w
    SCREENS[name] = f'<!doctype html><html><head><meta charset="utf-8">{ICON}<style>{CSS}</style>{WIN}</head><body><div class="desk">{body}</div></body></html>'

desk("sp-pin", win("Unlock your DSC token", f"""<div class="sub" style="font-size:13.5px;margin-bottom:8px">Asked when you sign in, and again only after the token has locked.</div>
{row("ti-usb", "DSC token · P. Rao", "Class 3 · valid to Aug 2027")}
{row("ti-login", "Requested by: sign-in to the Case Management System", "09 Dec 2026, 08:58")}
<div style="margin-top:12px"><div style="font-size:12.5px;color:#6e6e73;margin-bottom:6px">Token PIN</div><div class="in" style="letter-spacing:5px">••••••</div></div>
{btn("Unlock", "ti-lock-open", True, style="width:100%;justify-content:center;margin-top:16px;padding:11px")}
{note("ti-shield-lock", "The PIN goes only to the token. It is never sent to the server or typed into the web page.")}
<div class="sub" style="font-size:12.5px;margin-top:8px;line-height:1.5">The token stays unlocked for this sitting. After 30 minutes idle it locks and you stay signed in; your next signature asks for the PIN. Signing out or removing the token ends the sitting.</div>"""))

desk("sp-done", win("Signed", f"""{row("ti-circle-check", "Items received · Case 318/2026, items A and B", "Signed with your DSC at 09 Dec 2026, 09:02:05")}
{row("ti-clock", "Sent to the Auditor server", "Shown as “Signed, awaiting Auditor” until the receipt arrives", st("ok", "Sent"))}
{row("ti-shield-check", "Auditor's receipt received", "Ledger block #48221 · checked by this program", st("ok", "Received"))}
{note("ti-info-circle", "If a receipt does not arrive within 5 minutes, this program warns you.")}""", 520), 800)

desk("sp-download", win("Report download · Case 296/2026", f"""<div class="sub" style="font-size:13.5px;margin-bottom:6px">The report is checked on this computer before it is saved.</div>
{row("ti-server", "Release block #48217, fetched directly from the Auditor server", "Released by S. Mehta · Lab Manager, 08 Dec 2026, 17:10", st("ok", "Signature valid"))}
{row("ti-signature", "Report, item A: analyst's signature and the Auditor's receipts", "Signed by P. Rao · Analyst", st("ok", "Valid")) + row("ti-file-text", "Report, item A", "SHA-256 e5a0…1c3b, as named in the release block", st("ok", "Matches"))}
{row("ti-folder", "Saved to Documents › CMS › 296-2026-report.pdf", "09 Dec 2026, 10:12")}
{note("ti-info-circle", "A download changes no record, so it is a session action: recorded with your sign-in, without a DSC signature. If the report differed, it would not be saved, and the Auditor would be alerted.")}""", 600), 900)

RECV = [("A", "Mobile phone", "CU-2244"), ("B", "SIM card", "CU-2245")]
POP = win("You are about to sign", dl([("Action", "Items received (step 6)"), ("Case", "318/2026 · Threat messages"), ("Item A", "Mobile phone · seal CU-2244 intact"), ("Item B", "SIM card · seal CU-2245 intact"), ("Handed over by", "S. Mehta · Lab Manager"), ("Received by", "P. Rao · Analyst (you)"), ("Time", "09 Dec 2026, 09:02")], 120)
          + '<div class="row" style="color:#3a3a3c"><i class="ti ti-lock-open" style="font-size:18px;color:#0f2a4a"></i><div>Token unlocked for this sitting. No PIN needed.</div></div>'
          + '<div style="display:flex;gap:10px;margin-top:6px">' + btn("Cancel", style="flex:1;justify-content:center") + btn("Sign", "ti-signature", True, style="flex:1;justify-content:center") + '</div>'
          + note("ti-info-circle", "Shown by the program on your computer, not by the web page."), 470)
page("sp-sign", "PR", "Examinations", "Examinations › 318/2026", "Receive items · Case 318/2026", '<span>Threat messages · priority Critical</span>',
WIN + f'''<div style="position:relative;min-height:560px"><div style="width:58%">{card("Items handed to you", "2 items", tbl(["Mark", "Item", "Seal number", "Seal", "Handed over by"], [tr([mono(m), sgl(d), mono(s), seg(["Intact", "Not intact"], "Intact"), "S. Mehta"]) for m, d, s in RECV]) + f'<div style="padding:14px 18px 18px;display:flex;align-items:center;gap:14px">{btn("Sign", "ti-usb", True)}<span class="sub" style="font-size:13px">Your signing program shows what you sign.</span></div>')}</div>
<div style="position:absolute;right:0;top:20px">{POP}</div></div>''')

# ---------- sign-in with the DSC: the web page waits while the signing program asks for the PIN
LSTEP = lambda ok, t, s: f'<div class="row" style="padding:11px 0;border-top:1px solid rgba(0,0,0,.06)"><i class="ti {"ti-circle-check" if ok else "ti-loader-2"}" style="font-size:19px;color:{"#0f2a4a" if ok else "#c9a227"}"></i><div style="flex:1"><div style="font-weight:{400 if ok else 600}">{t}</div><div class="sub">{s}</div></div></div>'
SCREENS["login-dsc"] = shell("", WIN + f'''<div style="display:flex;justify-content:center;gap:40px;align-items:flex-start;padding:44px 0 40px">
<div class="card" style="width:430px;padding:28px 30px"><h1 style="font-size:24px;font-weight:600;letter-spacing:-.02em;margin:0 0 4px">Sign in</h1><div class="sub" style="font-size:13.5px;margin-bottom:14px">rsharma.cyber17</div>
{LSTEP(True, "Password", "Checked")}{LSTEP(True, "One-time code from your authenticator", "Checked")}
{LSTEP(False, "DSC token: type your PIN in the signing program", "The signing program has opened its own window. This page never asks for the PIN.")}
{btn("Waiting for your DSC…", "ti-usb", style="width:100%;justify-content:center;margin-top:16px;padding:11px;color:#86868b")}</div>
<div style="display:flex;flex-direction:column;align-items:center;gap:10px"><div class="sub" style="font-size:13px"><i class="ti ti-arrow-left"></i> opened by itself on the officer's computer</div>
{win("Unlock your DSC token", f"""<div class="sub" style="font-size:13.5px;margin-bottom:8px">For sign-in. You will not be asked again for each signature.</div>
{row("ti-usb", "DSC token · R. Sharma", "Class 3 · valid to Mar 2028")}
{row("ti-login", "Requested by: sign-in to the Case Management System", "09 Dec 2026, 08:55")}
<div style="margin-top:12px"><div style="font-size:12.5px;color:#6e6e73;margin-bottom:6px">Token PIN</div><div class="in" style="letter-spacing:5px">••••••</div></div>
{btn("Unlock", "ti-lock-open", True, style="width:100%;justify-content:center;margin-top:16px;padding:11px")}
{note("ti-shield-lock", "The PIN goes only to the token, never to the server.")}""", 470)}</div></div>''')

# ---------- capture
MEASURE = '''<script>document.fonts.ready.then(async()=>{await document.fonts.load('16px tabler-icons').catch(()=>0);
const bad=[...document.querySelectorAll('html,.card,.in,.btn,.tile,td,.blk,.banner,.it')].filter(e=>e.scrollWidth>e.clientWidth+1&&e.clientWidth).map(e=>e.textContent.trim().slice(0,50));
const hid=[...document.querySelectorAll('table')].filter(t=>t.offsetWidth>t.parentElement.clientWidth+1).map(t=>'table wider than its card: '+t.textContent.trim().slice(0,40));
const ic=[...document.querySelectorAll('.ti')].filter(e=>getComputedStyle(e,'::before').content==='none').map(e=>'no such icon: '+e.className);
document.body.setAttribute('data-m',JSON.stringify({h:document.body.scrollHeight,icons:document.fonts.check('16px tabler-icons'),bad:[...bad,...hid,...ic]}))})</script>'''
def find_chrome():
    cands = [os.environ.get("CHROME"), *sorted(glob.glob(os.path.expanduser("~/Library/Caches/ms-playwright/chromium_headless_shell-*/chrome-headless-shell-mac-*/chrome-headless-shell")), reverse=True), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"]
    return next((c for c in cands if c and os.path.exists(c)), None) or sys.exit("Chrome not found; set CHROME=/path/to/chrome")
W = [WIDTH]
def chrome(tmp, height, *args):
    cmd = [find_chrome(), "--headless", "--hide-scrollbars", "--force-device-scale-factor=2", f"--window-size={W[0]},{height}", "--virtual-time-budget=4000", "--use-mock-keychain", f"--user-data-dir={tmp}/profile", *args]
    with open(os.path.join(tmp, "out"), "w+b") as out:  # a file, not a pipe: Chrome may hang after its work is done and hold a pipe open
        try: subprocess.run(cmd, stdout=out, stderr=subprocess.DEVNULL, timeout=40)
        except subprocess.TimeoutExpired: pass
        out.seek(0); return out.read().decode("utf-8", "replace")
def capture(name, tmp):
    W[0] = WIDTHS.get(name, WIDTH)
    src, png, shot = (os.path.join(tmp, name + e) for e in (".html", ".png", ".measure.html"))
    open(src, "w", encoding="utf-8").write(SCREENS[name])
    open(shot, "w", encoding="utf-8").write(SCREENS[name].replace("</body>", MEASURE + "</body>"))
    found = re.search(r'data-m="([^"]+)"', chrome(tmp, 200, "--dump-dom", "file://" + shot))
    if not found: sys.exit(f"{name}: could not measure the page")
    m = json.loads(html.unescape(found.group(1)))
    if not m["icons"]: sys.exit(f"{name}: icon font did not load")
    height = m["h"]
    chrome(tmp, height, f"--screenshot={png}", "file://" + src)
    if not os.path.exists(png): sys.exit(f"{name}: no picture was written")
    shutil.copyfile(png, os.path.join(OUT, name + ".png"))
    print(f"{name}.png  {W[0] * 2} x {height * 2}", *[f"CHECK clipped: {b!r}" for b in m["bad"]], sep="\n    ", flush=True)

if __name__ == "__main__":
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        for name in sys.argv[1:] or SCREENS: capture(name, tmp)
