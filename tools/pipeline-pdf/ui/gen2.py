exec(open('gen.py').read())
TL=[("ti-layout-dashboard","Dashboard",""),("ti-user-plus","Assign analyst","1"),("ti-checklist","Technical review","2"),("ti-users","Team workload",""),("sec","Records"),("ti-timeline","Custody history","")]
AN=[("ti-layout-dashboard","My queue",""),("ti-microscope","Examinations","3"),("ti-file-pencil","Reports",""),("sec","Records"),("ti-timeline","Custody history","")]
AUD2=[("ti-shield-check","Integrity checks",""),("ti-link","Blockchain ledger",""),("ti-alert-triangle","Alerts","!2"),("ti-list-details","Audit log",""),("ti-search","Verify a case",""),("ti-file-report","Audit reports","")]
SA2=[("ti-users","Users",""),("ti-id-badge","Roles",""),("ti-server","System health",""),("ti-database-export","Backups",""),("ti-folders","Cases (view only)",""),("sec","Account"),("ti-history","My activity","")]
def kp(items): return '<div class="kp">'+''.join(f'<div class="card k"><div class="l">{l}</div><div class="n">{n}</div></div>' for l,n in items)+'</div>'
def tbl(heads,rows): return '<table><thead><tr>'+''.join(f'<th>{h}</th>' for h in heads)+'</tr></thead><tbody>'+''.join(rows)+'</tbody></table>'

# login
open("login.html","w").write(f'''<!doctype html><html><head><meta charset="utf-8">{ICON}<style>{CSS}
.lg{{display:grid;place-items:center;height:calc(100vh - 58px)}}.box{{width:420px;padding:30px 32px}}.box h1{{font-size:24px;font-weight:600;letter-spacing:-.02em;margin:0 0 4px}}
.f{{margin-top:16px}}.dsc{{display:flex;align-items:center;gap:10px;border:1px solid rgba(0,0,0,.1);border-radius:8px;padding:10px 12px;background:#fbfbfd}}</style></head><body>
<div class="top"><span class="emb"><i class="ti ti-shield-lock"></i></span><div class="pn">Blockchain Integrated Case Management System<small>Digital evidence and chain of custody</small></div></div>
<div class="lg"><div><div class="card box"><h1>Sign in</h1><div class="sub" style="font-size:13.5px">Authorised users only</div>
<div class="f"><label style="font-size:12.5px;color:#6e6e73">User ID</label><div class="in" style="margin-top:6px">rsharma.cyber17</div></div>
<div class="f"><label style="font-size:12.5px;color:#6e6e73">Password</label><div class="in" style="margin-top:6px;letter-spacing:3px">••••••••••</div></div>
<div class="f"><label style="font-size:12.5px;color:#6e6e73">One-time password (sent to registered mobile)</label><div class="in mono" style="margin-top:6px;letter-spacing:6px">4 8 2 9 1 7</div></div>
<div class="f"><label style="font-size:12.5px;color:#6e6e73">Digital Signature Certificate</label><div class="dsc" style="margin-top:6px"><i class="ti ti-usb" style="font-size:19px;color:#0f2a4a"></i><div style="flex:1">DSC token detected<div class="sub">Class 3 · R. Sharma · valid to Mar 2028</div></div>{st("ok","Verified")}</div></div>
<button class="btn bp" style="width:100%;justify-content:center;margin-top:22px;padding:11px">Sign in</button></div>
<div class="note" style="border:none;justify-content:center"><i class="ti ti-lock"></i>Every sign-in, including failed attempts, is recorded.</div></div></div></body></html>''')

# IO dashboard
io=[("318/2026","Threat messages","Critical","prog","Examination"),("311/2026","Online bank fraud","Urgent","hold","On hold · integrity alert"),("299/2026","Extortion, laptop","Urgent","wait","Awaiting acceptance"),("287/2026","Fake loan app","Routine","rev","Returned: seal photo missing"),("280/2026","Cheating, WhatsApp","Routine","ok","Report ready")]
page("io-dash","R. Sharma","Investigating Officer","RS",IO,"Dashboard","Home","Dashboard",'<button class="btn bp"><i class="ti ti-plus"></i>New case</button>',
kp([("Open cases","8"),("Awaiting acceptance","1"),("Returned to me","1"),("Reports ready","2")])+
f'''<div class="grid"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">My cases</div><div class="cs">Latest first</div></div>{tbl(["Case","Title","Priority","Status"],[f'<tr class="{"al" if k=="hold" else ""}"><td class="mono">{a}</td><td style="font-weight:500">{b}</td><td>{c}</td><td>{st(k,t)}</td></tr>' for a,b,c,k,t in io])}</div>
<div class="card"><div class="ch"><div class="ct">Reports ready</div><div class="cs">Signed by laboratory</div></div>
<div class="row"><span class="ic"><i class="ti ti-file-certificate"></i></span><div style="flex:1"><div>280/2026 · Court package</div><div class="sub">Report, custody history, Section 63 certificate</div></div><i class="ti ti-download"></i></div>
<div class="row"><span class="ic"><i class="ti ti-file-certificate"></i></span><div style="flex:1"><div>266/2026 · Court package</div><div class="sub">Report, custody history, Section 63 certificate</div></div><i class="ti ti-download"></i></div></div></div>''')

# Team Lead
avail=[("P. Rao",7,8,"Mobile, CCTV"),("A. Khan",5,8,"Mobile, computer"),("S. Das",3,8,"Computer, storage media"),("M. Gill",2,8,"Mobile, drone")]
page("tl-dash","A. Verma","Team Lead","AV",TL,"Assign analyst","Home › Assign analyst","Assign analyst",'<span>Case 299/2026 · accepted by Lab Manager</span>',
kp([("Waiting for analyst","1"),("In examination","9"),("Awaiting my review","2"),("Returned for changes","0")])+
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 400px"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">Analysts available</div><div class="cs">Open cases and experience</div></div>
{tbl(["Analyst","Open cases","","Experience",""],[f'<tr class="{"sel" if n=="S. Das" else ""}"><td style="font-weight:500">{n}</td><td class="mono">{o}/{m}</td><td><div class="bar"><span style="width:{o/m*100}%"></span></div></td><td>{e}</td><td>{"<b style=color:#0f2a4a>Selected</b>" if n=="S. Das" else ""}</td></tr>' for n,o,m,e in avail])}</div>
<div class="card"><div class="ch"><div class="ct">Case 299/2026</div><div class="cs">Urgent</div></div><dl><dt>Title</dt><dd>Extortion, laptop</dd><dt>Items</dt><dd>A · Laptop, Dell Latitude<br>B · Pen drive 32 GB</dd><dt>Examination</dt><dd>Recover deleted files and browser history</dd><dt>Analyst</dt><dd style="font-weight:600">S. Das</dd></dl>
<div style="padding:0 18px 18px"><button class="btn bp" style="width:100%;justify-content:center"><i class="ti ti-usb"></i>Sign with DSC and assign</button></div></div></div>''')

# Analyst
q=[("318/2026","Threat messages","Critical","A · Mobile phone","prog","Examination"),("305/2026","Data leak, pen drive","Routine","A · Pen drive","prog","Writing report"),("301/2026","Sextortion, Instagram","Urgent","Online account data","wait","Items to receive")]
page("an-dash","P. Rao","Analyst","PR",AN,"My queue","Home","My queue",'<span>Tuesday, 9 December 2026</span>',
kp([("Assigned to me","7"),("Critical","1"),("Returned by reviewer","0"),("Reports submitted","12")])+
f'''<div class="grid"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">My cases</div><div class="cs">Sorted by priority</div></div>{tbl(["Case","Title","Priority","Item","Status"],[f'<tr><td class="mono">{a}</td><td style="font-weight:500">{b}</td><td>{c}</td><td>{d}</td><td>{st(k,t)}</td></tr>' for a,b,c,d,k,t in q])}</div>
<div class="card"><div class="ch"><div class="ct">Next step · 318/2026</div></div>
<div class="row"><i class="ti ti-check" style="font-size:17px"></i><div>Items received, seals intact</div></div>
<div class="row"><i class="ti ti-check" style="font-size:17px"></i><div>Image taken, fingerprint matches</div></div>
<div class="row"><i class="ti ti-progress" style="font-size:17px;color:#6e6e73"></i><div>Examination in progress</div></div>
<div class="row"><i class="ti ti-circle" style="font-size:17px;color:#c7c7cc"></i><div style="color:#86868b">Write report and sign with DSC</div></div></div></div>''')

# Case timeline (blockchain USP)
tl=[("08 Dec 11:20","Case registered, 2 documents","R. Sharma · IO","Database + storage","48201"),
("08 Dec 11:34","Item A added · Mobile phone","R. Sharma · IO","Database","48202"),
("08 Dec 16:05","Seals checked, accepted · Critical","S. Mehta · Lab Manager","Database","48207"),
("08 Dec 16:22","Assigned to P. Rao","A. Verma · Team Lead","Database","48208"),
("09 Dec 09:02","Item A received, seal intact","P. Rao · Analyst","Database","48219"),
("09 Dec 09:48","Image taken, fingerprint b42e…0c19","P. Rao · Analyst","Evidence storage","48221")]
rows=''.join(f'<tr><td class="mono">{a}</td><td><div style="font-weight:500">{b}</div><div class="sub">{c} · DSC signed</div></td><td style="color:#3a3a3c">{d}</td><td class="mono">#{e}</td></tr>' for a,b,c,d,e in tl)
page("case-timeline","S. Mehta","Lab Manager","SM",LM,"Custody history","Records › Custody history › 318/2026","Case 318/2026 · Threat messages",f'{st("ok","Ledger verified 10:00")}<button class="btn bs"><i class="ti ti-download"></i>Export court package</button>',
f'''<div class="grid" style="grid-template-columns:minmax(0,1fr) 360px"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">Custody timeline</div><div class="cs">Every step signed and added to the ledger</div></div>{tbl(["Date and time","Action and officer","Saved in","Block"],[rows])}</div>
<div class="stack"><div class="card"><div class="ch"><div class="ct">Evidence storage</div><div class="cs">Write-once</div></div>
<div class="row"><span class="ic"><i class="ti ti-file-text"></i></span><div style="flex:1"><div>Request letter.pdf</div><div class="sub mono">SHA-256 2d7a…9e10</div></div></div>
<div class="row"><span class="ic"><i class="ti ti-photo"></i></span><div style="flex:1"><div>Seal impression.jpg</div><div class="sub mono">SHA-256 f03c…6b2d</div></div></div>
<div class="row"><span class="ic"><i class="ti ti-device-floppy"></i></span><div style="flex:1"><div>Item A image.E01</div><div class="sub mono">SHA-256 b42e…0c19</div></div></div></div>
<div class="card" style="flex:1"><div class="ch"><div class="ct">Blockchain check</div></div><dl><dt>Blocks for case</dt><dd>6</dd><dt>Chain</dt><dd>{st("ok","All links match")}</dd><dt>Auditor copy</dt><dd>{st("ok","Matches")}</dd><dt>Last check</dt><dd class="mono">09 Dec 10:00:00</dd></dl></div></div></div>''')

# Ledger explorer
bl=[("48221","09 Dec 09:48:11","318/2026","Image taken","P. Rao","e17d…a903","4c08…5b2e"),("48220","09 Dec 09:31:40","305/2026","Report signed","S. Das","9b3a…71c4","e17d…a903"),
("48219","09 Dec 09:02:05","318/2026","Item received","P. Rao","50fe…c88d","9b3a…71c4"),("48218","08 Dec 18:44:52","299/2026","Case accepted","S. Mehta","d2c1…0e77","50fe…c88d"),
("48217","08 Dec 17:10:09","296/2026","Report released","S. Mehta","7a90…3f21","d2c1…0e77"),("48216","08 Dec 16:58:30","301/2026","Case registered","K. Singh","0c4b…e6a5","7a90…3f21")]
page("ledger","N. Joshi","Auditor","NJ",AUD2,"Blockchain ledger","Oversight › Blockchain ledger","Blockchain ledger",'<i class="ti ti-lock"></i>Add-only · blocks cannot be edited or removed',
kp([("Blocks in ledger","48,221"),("Latest block","#48221"),("Latest code","4c08…5b2e"),("Auditor copy","Matches")]).replace('<div class="n">4c08…5b2e</div>','<div class="n mono" style="font-size:22px">4c08…5b2e</div>')+
f'''<div class="card" style="overflow:hidden"><div class="ch"><div class="ct">Latest blocks</div><div class="cs">Each block holds the code of the block before it</div></div>{tbl(["Block","Time","Case","Action","Signed by","Previous code","Block code"],[f'<tr><td class="mono">#{a}</td><td class="mono">{b}</td><td class="mono">{c}</td><td>{d}</td><td>{e}</td><td class="mono">{f}</td><td class="mono">{g}</td></tr>' for a,b,c,d,e,f,g in bl])}</div>''',"2")

# Integrity checks
ck=[("09 Dec 10:00:00","48,221","4c08…5b2e","ok","Matches"),("09 Dec 09:00:00","48,218","d2f4…19ab","ok","Matches"),("09 Dec 08:00:00","48,218","d2f4…19ab","ok","Matches"),
("09 Dec 03:00:00","48,218","8e5f…d391","mis","Mismatch · ALR-0091"),("09 Dec 02:00:00","48,218","c8e2…77d1","mis","Mismatch · ALR-0091"),("09 Dec 01:00:00","48,218","91aa…e3c0","ok","Matches")]
page("checks","N. Joshi","Auditor","NJ",AUD2,"Integrity checks","Oversight › Integrity checks","Integrity checks",'<span>Runs every hour on the Auditor server</span><button class="btn bs"><i class="ti ti-player-play"></i>Run check now</button>',
kp([("Last check","10:00"),("Next check","11:00"),("Checks this month","216"),("Open alerts","1")])+
f'''<div class="card" style="overflow:hidden"><div class="ch"><div class="ct">Recent checks</div><div class="cs">Recalculated code compared with the Auditor's copy</div></div>{tbl(["Check time","Blocks checked","Recalculated code","Result"],[f'<tr class="{"al" if k=="mis" else ""}"><td class="mono">{a}</td><td class="mono">{b}</td><td class="mono">{c}</td><td>{st(k,t)}</td></tr>' for a,b,c,k,t in ck])}</div>''',"2")

# Super Admin tries own activity log
page("sa-log","V. Kapoor","Super Admin","VK",SA2,"My activity","Account › My activity","My activity",'',
f'''<div class="banner"><i class="ti ti-ban big"></i><div style="flex:1"><div style="font-weight:600">Not available to admin accounts</div><div class="sub" style="font-size:13px">Admin activity is stored on the Auditor server. It cannot be opened, edited or deleted from here. This attempt has been recorded (EVT-2026-121003).</div></div><span class="mono">09 Dec 2026 12:05:31</span></div>
<div class="grid"><div class="card" style="display:grid;place-items:center;padding:60px 20px;text-align:center"><div><i class="ti ti-lock" style="font-size:40px;color:#86868b"></i><div style="font-size:17px;font-weight:600;margin-top:12px">Your activity log is held by the Auditor</div><div class="sub" style="font-size:13.5px;margin-top:6px;max-width:440px">Ask the Auditor for a signed copy if you need one.</div></div></div>
<div class="card"><div class="ch"><div class="ct">Recorded for every admin action</div></div>
{"".join(f'<div class="row"><i class="ti ti-check" style="font-size:17px"></i><div>{t}</div></div>' for t in ["Date, time and IP address","Page or record opened","Action requested and result","Server and database sessions"])}
<div class="note"><i class="ti ti-eye"></i>Copied to the Auditor server at the same moment.</div></div></div>''')

# Auditor: DB admin edit
rows2=[("09 Dec 02:04:40","DB session closed (gateway)","rev","Review"),("09 Dec 02:00:00","Ledger check · block 48190 differs","mis","Mismatch"),
("09 Dec 01:58:47","UPDATE evidence_items · 1 row","mis","Record changed"),("09 Dec 01:55:12","SELECT evidence_items · case 311/2026","rev","Review"),("09 Dec 01:52:03","DB session opened (gateway)","rev","Review")]
tb2=''.join(f'<tr class="{"sel" if i==2 else ""} {"al" if k=="mis" else ""}"><td class="mono">{a}</td><td>{"System" if "Ledger" in e else "R. Batra"}<div class="sub">{"Ledger check" if "Ledger" in e else "Database Admin"}</div></td><td>{e}</td><td>{st(k,t)}</td></tr>' for i,(a,e,k,t) in enumerate(rows2))
page("audit-db","N. Joshi","Auditor","NJ",AUD2,"Audit log","Oversight › Audit log","Audit log",'<i class="ti ti-lock"></i>Read only · entries cannot be edited or deleted',
f'''<div style="display:flex;gap:10px;margin-bottom:14px"><div class="fi"><span>Date</span>09 Dec 2026</div><div class="fi"><span>Role</span>Database Admin</div><div class="fi"><span>Source</span>Database gateway</div><button class="btn bs" style="margin-left:auto"><i class="ti ti-download"></i>Export signed copy</button></div>
<div class="grid" style="grid-template-columns:minmax(0,1fr) 380px"><div class="card" style="overflow:hidden">{tbl(["Date and time","User","Action","Result"],[tb2])}<div class="cs" style="padding:12px 18px;border-top:1px solid rgba(0,0,0,.05)">Showing 5 entries · session GW-7741</div></div>
<div class="card"><div class="ch"><div class="ct">Event details</div><div class="cs">EVT-2026-120871</div></div><dl>
<dt>Date and time</dt><dd class="mono">09 Dec 2026 01:58:47</dd><dt>User</dt><dd>R. Batra · Database Admin</dd><dt>Session</dt><dd class="mono">GW-7741 · 10.20.4.22</dd>
<dt>Command</dt><dd class="mono">UPDATE evidence_items<br>SET seal_no = 'CU-2239'<br>WHERE id = 'A' (311/2026)</dd><dt>Effect</dt><dd>{st("mis","Officer's DSC no longer valid")}</dd><dt>Detected</dt><dd>Hourly check 02:00 · ALR-0091</dd><dt>Copied to</dt><dd>Auditor server · 01:58:47</dd></dl>
<div class="note"><i class="ti ti-lock"></i>Gateway recording cannot be switched off by admins.</div></div></div>''',"2")
