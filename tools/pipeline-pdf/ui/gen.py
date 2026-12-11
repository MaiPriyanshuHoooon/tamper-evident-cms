ICON='<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@tabler/icons-webfont@3/dist/tabler-icons.min.css">'
CSS='''*{box-sizing:border-box}body{margin:0;font-family:-apple-system,"SF Pro Text",system-ui,sans-serif;background:#f5f5f7;color:#1d1d1f;font-size:14px;letter-spacing:-.01em;-webkit-font-smoothing:antialiased}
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
'''
def st(kind,t):
    ic={"ok":"ti-check","rev":"ti-eye","ref":"ti-ban","mis":"ti-alert-triangle","hold":"ti-player-pause","wait":"ti-clock","prog":"ti-progress"}[kind]
    return f'<span class="st {"bad" if kind in ("ref","mis","hold") else ""}"><i class="ti {ic}"></i>{t}</span>'
def page(name,user,role,ini,menu,active,bc,title,hr,body,alerts=""):
    m=""
    for it in menu:
        if it[0]=="sec": m+=f'<div class="sec">{it[1]}</div>'; continue
        i,t,c=it; cls="c r" if c and c.startswith("!") else "c"
        m+=f'<div class="it {"on" if t==active else ""}"><i class="ti {i}"></i>{t}{f"<span class={chr(34)}{cls}{chr(34)}>{c.strip(chr(33))}</span>" if c else ""}</div>'
    h=f'''<!doctype html><html><head><meta charset="utf-8">{ICON}<style>{CSS}</style></head><body>
<div class="top"><span class="emb"><i class="ti ti-shield-lock"></i></span><div class="pn">Blockchain Integrated Case Management System<small>Digital evidence and chain of custody</small></div>
<div class="tr"><span><i class="ti ti-bell"></i>{alerts}</span><span><i class="ti ti-help-circle"></i></span><span class="u"><span class="av">{ini}</span><span>{user}<br><span style="opacity:.65;font-size:12px">{role}</span></span></span></div></div>
<div class="wrap"><div class="lm">{m}</div><div class="main"><div class="bc">{bc}</div><div class="h"><h1>{title}</h1><div class="r">{hr}</div></div>{body}</div></div></body></html>'''
    open(name+".html","w").write(h)

IO=[("ti-layout-dashboard","Dashboard",""),("ti-folder-plus","New case",""),("ti-folders","My cases","8"),("ti-file-certificate","Court packages","2"),("sec","Records"),("ti-timeline","Custody history",""),("ti-help-circle","Help","")]
AUD=[("ti-shield-check","Integrity checks",""),("ti-link","Blockchain ledger",""),("ti-alert-triangle","Alerts","!2"),("ti-list-details","Audit log",""),("ti-search","Verify a case",""),("ti-file-report","Audit reports","")]
LM=[("ti-layout-dashboard","Dashboard",""),("ti-inbox","Incoming cases","3"),("ti-flag","Priority queue",""),("ti-checklist","Final review","2"),("ti-users","Analyst workload",""),("ti-alert-triangle","Alerts","!1"),("sec","Records"),("ti-timeline","Custody history","")]
SA=[("ti-users","Users",""),("ti-id-badge","Roles",""),("ti-server","System health",""),("ti-database-export","Backups",""),("ti-folders","Cases (view only)","")]

# 1 intake-a
doc=lambda n,h,ic="ti-file-text": f'<div class="row"><span class="ic"><i class="ti {ic}"></i></span><div style="flex:1"><div style="font-weight:500">{n}</div><div class="sub mono">SHA-256 {h}</div></div>{st("ok","Uploaded")}</div>'
page("intake-a","R. Sharma","Investigating Officer","RS",IO,"New case","Home › New case","Case details",'<span>Draft saved 10:41</span><button class="btn bs">Save draft</button><button class="btn bp">Next: evidence items<i class="ti ti-arrow-right"></i></button>',
f'''<div class="steps"><span class="sp on"><b>1</b>Case details</span><span class="sp"><b>2</b>Evidence items</span><span class="sp"><b>3</b>Review and sign</span></div>
<div class="grid"><div class="card"><div class="ch"><div class="ct">Case information</div><div class="cs">All fields required</div></div><div class="form">
<div class="f"><label>Case reference</label><div class="in">311/2026</div></div><div class="f"><label>Date registered</label><div class="in">08 Dec 2026</div></div>
<div class="f"><label>Unit / station</label><div class="in">Cyber Unit, Sector 17</div></div><div class="f"><label>Investigating Officer</label><div class="in">Insp. R. Sharma</div></div>
<div class="f full"><label>Nature of offence</label><div class="in">Online bank fraud</div></div>
<div class="f full"><label>Examination required, in order of importance</label><div class="in" style="min-height:64px">1. Recover deleted chats and call logs<br>2. Extract bank and UPI app data</div></div>
<div class="f full"><label>Priority</label><div class="seg"><span>Critical</span><span class="on">Urgent</span><span>Routine</span></div></div>
<div class="f full"><label>Reason for priority</label><div class="in">Accused in custody</div></div></div></div>
<div class="stack"><div class="card"><div class="ch"><div class="ct">Documents</div><button class="btn bs" style="padding:6px 12px"><i class="ti ti-upload"></i>Upload</button></div>
{doc("Request letter","9f2c…e41a")}{doc("Seizure list","41ab…07cd")}{doc("Seal impression","c7e0…91f3","ti-photo")}
<div class="row"><span class="ic" style="color:#86868b"><i class="ti ti-file-plus"></i></span><div style="color:#6e6e73">Other document <span class="sub">· optional</span></div></div></div>
<div class="card" style="flex:1"><div class="ch"><div class="ct">Before you continue</div></div>
<div class="row"><i class="ti ti-fingerprint" style="font-size:19px;color:#0f2a4a"></i><div style="color:#3a3a3c;font-size:13.5px">Each document receives a SHA-256 fingerprint on upload.</div></div>
<div class="row"><i class="ti ti-usb" style="font-size:19px;color:#0f2a4a"></i><div style="color:#3a3a3c;font-size:13.5px">You will sign the case with your DSC in step 3.</div></div>
<div class="row"><i class="ti ti-link" style="font-size:19px;color:#0f2a4a"></i><div style="color:#3a3a3c;font-size:13.5px">On signing, the case is added to the blockchain ledger.</div></div></div></div></div>''')

# 2 intake-b
tiles=[("ti-device-mobile","Mobile phone / tablet",1),("ti-device-laptop","Computer / laptop",0),("ti-device-sd-card","Storage media",0),("ti-device-cctv","CCTV recorder",0),("ti-drone","Drone",0),("ti-cpu","SIM card",0),("ti-files","Digital files",0),("ti-cloud","Online account data",0)]
page("intake-b","R. Sharma","Investigating Officer","RS",IO,"New case","Home › New case › 311/2026","Evidence items",'<button class="btn bs"><i class="ti ti-arrow-left"></i>Back</button><button class="btn bp">Next: review and sign<i class="ti ti-arrow-right"></i></button>',
f'''<div class="steps"><span class="sp done"><b>✓</b>Case details</span><span class="sp on"><b>2</b>Evidence items</span><span class="sp"><b>3</b>Review and sign</span></div>
<div class="grid"><div class="stack"><div class="card"><div class="ch"><div class="ct">Add an item</div><div class="cs">Choose the type</div></div><div class="tiles">{"".join(f'<div class="tile {"on" if o else ""}"><i class="ti {i}"></i>{t}</div>' for i,t,o in tiles)}</div></div>
<div class="card" style="flex:1"><div class="ch"><div class="ct">Items in this case</div><div class="cs">3 items</div></div>
<table><thead><tr><th>Mark</th><th>Item</th><th>Seal no.</th><th>Received as</th><th>Status</th></tr></thead><tbody>
<tr class="sel"><td class="mono">A</td><td><div style="font-weight:500">Mobile phone, Samsung A54</div><div class="sub">IMEI 35XXXXXXXXXX41</div></td><td class="mono">CU-2231</td><td>Sealed device</td><td>{st("wait","To be deposited")}</td></tr>
<tr><td class="mono">B</td><td><div style="font-weight:500">SIM card</div><div class="sub">ICCID 8991XXXXXXXXXX27</div></td><td class="mono">CU-2232</td><td>Sealed device</td><td>{st("wait","To be deposited")}</td></tr>
<tr><td class="mono">C</td><td><div style="font-weight:500">Bank CCTV clips, 4 files</div><div class="sub mono">SHA-256 e5d1…2b9a</div></td><td class="mono">—</td><td>Uploaded</td><td>{st("ok","Fingerprint saved")}</td></tr></tbody></table></div></div>
<div class="card"><div class="ch"><div class="ct">Item A · Mobile phone</div><div class="cs">Editing</div></div><div class="form" style="grid-template-columns:1fr;gap:13px">
<div class="f"><label>Make and model</label><div class="in">Samsung Galaxy A54</div></div><div class="f"><label>IMEI</label><div class="in mono">35XXXXXXXXXX41</div></div>
<div class="f"><label>Lock PIN / pattern, if known</label><div class="in">Pattern provided by owner</div></div><div class="f"><label>Seal number</label><div class="in">CU-2231</div></div>
<div class="f"><label>Seized on and place</label><div class="in">07 Dec 2026, 18:20 · Sector 22</div></div><div class="f"><label>Seized by</label><div class="in">SI P. Kumar</div></div>
<div class="f"><label>Photographs</label><div style="display:flex;gap:8px">{"".join('<div class="in" style="width:64px;height:50px;display:grid;place-items:center;color:#86868b"><i class="ti ti-photo" style="font-size:20px"></i></div>' for _ in range(2))}<div class="in" style="width:64px;height:50px;display:grid;place-items:center;color:#86868b"><i class="ti ti-plus"></i></div></div></div>
<button class="btn bp" style="justify-content:center">Save item</button></div></div></div>''')

# 3 audit log
rows=[("09 Dec 11:47:12","V. Kapoor","Super Admin","10.20.4.15","Edit evidence item A · 311/2026","ref","Refused"),
("09 Dec 09:15:40","A. Khan","Analyst","10.20.6.31","Receive items · 311/2026","ok","Completed"),
("09 Dec 02:04:40","R. Batra","Database Admin","10.20.4.22","DB session closed (gateway)","rev","Review"),
("09 Dec 02:00:00","System","Ledger check","—","Ledger check · block 48190 differs","mis","Mismatch"),
("09 Dec 01:52:03","R. Batra","Database Admin","10.20.4.22","DB session opened (gateway)","rev","Review"),
("08 Dec 15:02:11","A. Verma","Team Lead","10.20.5.12","Assign analyst · 311/2026","ok","Completed"),
("08 Dec 14:10:27","S. Mehta","Lab Manager","10.20.5.08","Accept case · 311/2026","ok","Completed"),
("08 Dec 10:52:09","R. Sharma","Investigating Officer","10.31.2.44","Register case · 311/2026","ok","Completed")]
tb=''.join(f'<tr class="{"sel" if i==0 else ""} {"al" if k in ("ref","mis") else ""}"><td class="mono">{a}</td><td>{b}<div class="sub">{c}</div></td><td class="mono">{d}</td><td>{e}</td><td>{st(k,t)}</td></tr>' for i,(a,b,c,d,e,k,t) in enumerate(rows))
page("audit-log","N. Joshi","Auditor","NJ",AUD,"Audit log","Oversight › Audit log","Audit log",'<i class="ti ti-lock"></i>Read only · entries cannot be edited or deleted',
f'''<div style="display:flex;gap:10px;margin-bottom:14px"><div class="fi"><span>From</span>08 Dec 2026</div><div class="fi"><span>To</span>09 Dec 2026</div><div class="fi"><span>Role</span>All roles</div><div class="fi"><span>Result</span>All</div><button class="btn bs" style="margin-left:auto"><i class="ti ti-download"></i>Export signed copy</button></div>
<div class="grid" style="grid-template-columns:minmax(0,1fr) 330px"><div class="card" style="overflow:hidden"><table><thead><tr><th>Date and time</th><th>User</th><th>IP address</th><th>Action</th><th>Result</th></tr></thead><tbody>{tb}</tbody></table><div class="cs" style="padding:12px 18px;border-top:1px solid rgba(0,0,0,.05)">Showing 8 of 1,284 entries</div></div>
<div class="card"><div class="ch"><div class="ct">Event details</div><div class="cs">EVT-2026-120914</div></div><dl>
<dt>Date and time</dt><dd class="mono">09 Dec 2026 11:47:12</dd><dt>User</dt><dd>V. Kapoor · Super Admin</dd><dt>IP address</dt><dd class="mono">10.20.4.15</dd>
<dt>Requested</dt><dd>Edit evidence item A<br>Case 311/2026</dd><dt>Result</dt><dd>{st("ref","Refused")}</dd><dt>Reason</dt><dd>Admin role has no edit permission</dd>
<dt>Ledger block</dt><dd class="mono">#48213 · 3c9e…7a41</dd><dt>Copied to</dt><dd>Auditor server · 11:47:12</dd></dl>
<div class="note"><i class="ti ti-lock"></i>Stored on the Auditor server. Admin accounts have no access.</div></div></div>''',"2")

# 4 alert detail
page("alert","N. Joshi","Auditor","NJ",AUD,"Alerts","Oversight › Alerts › ALR-0091","Ledger mismatch",f'{st("mis","Open")}<button class="btn bs"><i class="ti ti-download"></i>Export signed report</button><button class="btn bp">Start investigation</button>',
f'''<div class="banner"><i class="ti ti-alert-triangle big"></i><div style="flex:1"><div style="font-weight:600">Hourly ledger check failed at 09 Dec 2026, 02:00:00</div><div class="sub" style="font-size:13px">The recalculated code does not match the Auditor's copy. Case 311/2026 has been placed on hold.</div></div></div>
<div class="card" style="margin-bottom:18px"><div class="ch"><div class="ct">Blocks checked</div><div class="cs">Recalculated on the Auditor server</div></div>
<div style="display:grid;grid-template-columns:1fr 24px 1fr 24px 1fr 24px 1fr;align-items:center;padding:4px 18px 18px">
<div class="blk"><b>#48189</b><div class="sub">Case registered</div><div class="mono" style="margin-top:8px">a3f9…02be</div><div style="margin-top:8px">{st("ok","Matches")}</div></div><i class="ti ti-arrow-right" style="text-align:center;color:#86868b"></i>
<div class="blk x"><b>#48190</b><div class="sub">Evidence added</div><div class="mono" style="margin-top:8px">5d0c…91e4 <span class="sub">(was 7c21…4f0a)</span></div><div style="margin-top:8px">{st("mis","Content changed")}</div></div><i class="ti ti-arrow-right" style="text-align:center;color:#86868b"></i>
<div class="blk x"><b>#48191</b><div class="sub">Case accepted</div><div class="mono" style="margin-top:8px">points to 7c21…4f0a</div><div style="margin-top:8px">{st("mis","Link broken")}</div></div><i class="ti ti-arrow-right" style="text-align:center;color:#86868b"></i>
<div class="blk"><b>Latest code</b><div class="sub">At 02:00:00</div><div class="mono" style="margin-top:8px">c8e2…77d1 ≠ 91aa…e3c0</div><div style="margin-top:8px">{st("mis","Does not match copy")}</div></div></div></div>
<div class="grid" style="grid-template-columns:1fr 1fr"><div class="card"><div class="ch"><div class="ct">Alert details</div><div class="cs">ALR-0091</div></div><dl>
<dt>Detected</dt><dd class="mono">09 Dec 2026 02:00:00</dd><dt>Detected by</dt><dd>Hourly ledger check</dd><dt>Case affected</dt><dd>311/2026 · Online bank fraud</dd>
<dt>Block changed</dt><dd class="mono">#48190 · Evidence added</dd><dt>Expected code</dt><dd class="mono">91aa…e3c0 (Auditor copy)</dd><dt>Recalculated</dt><dd class="mono">c8e2…77d1</dd></dl></div>
<div class="card"><div class="ch"><div class="ct">Linked activity and notices</div></div>
<div class="row"><span class="ic"><i class="ti ti-database"></i></span><div style="flex:1"><div>Database session · R. Batra (Database Admin)</div><div class="sub">01:52:03 – 02:04:40 · 10.20.4.22 · via gateway</div></div>{st("rev","Linked")}</div>
<div class="row"><span class="ic"><i class="ti ti-bell"></i></span><div style="flex:1"><div>Lab Manager S. Mehta notified</div><div class="sub">02:00:05 · in app and SMS</div></div>{st("ok","Delivered")}</div>
<div class="row"><span class="ic"><i class="ti ti-player-pause"></i></span><div style="flex:1"><div>Case 311/2026 placed on hold</div><div class="sub">02:00:05 · automatic</div></div>{st("ok","Done")}</div>
<div class="row"><span class="ic"><i class="ti ti-database-export"></i></span><div style="flex:1"><div>Original block restored from Auditor copy for comparison</div><div class="sub">Available to investigation team</div></div>{st("ok","Ready")}</div></div></div>''',"2")

# 5 lab manager dashboard
cases=[("311/2026","Online bank fraud","Cyber Unit, Sector 17","Urgent","A. Khan","hold","On hold · integrity alert"),
("318/2026","Threat messages","Cyber Unit, Sector 34","Critical","P. Rao","prog","Examination"),
("305/2026","Data leak, pen drive","Crime Branch","Routine","S. Das","prog","Technical review"),
("299/2026","Extortion, laptop","Cyber Unit, Sector 17","Urgent","—","wait","Awaiting acceptance"),
("296/2026","Vehicle theft, CCTV","Sector 39 PS","Routine","P. Rao","ok","Released")]
ct=''.join(f'<tr class="{"al" if k=="hold" else ""}"><td class="mono">{a}</td><td><div style="font-weight:500">{b}</div><div class="sub">{c}</div></td><td>{d}</td><td>{e}</td><td>{st(k,t)}</td></tr>' for a,b,c,d,e,k,t in cases)
an=[("A. Khan",5,8),("P. Rao",7,8),("S. Das",3,8),("M. Gill",2,8)]
page("labmanager","S. Mehta","Lab Manager","SM",LM,"Dashboard","Home","Dashboard",'<span>Tuesday, 9 December 2026</span>',
f'''<div class="banner"><i class="ti ti-alert-triangle big"></i><div style="flex:1"><div style="font-weight:600">Integrity alert · Case 311/2026 placed on hold</div><div class="sub" style="font-size:13px">Ledger check at 02:00 found a change in block #48190. The Auditor has been informed. No further work on this case until cleared.</div></div><button class="btn bp">View alert</button></div>
<div class="kp"><div class="card k"><div class="l">Awaiting acceptance</div><div class="n">3</div></div><div class="card k"><div class="l">Critical cases open</div><div class="n">1</div></div><div class="card k"><div class="l">Due this week</div><div class="n">5</div></div><div class="card k"><div class="l">Awaiting final review</div><div class="n">2</div></div></div>
<div class="grid"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">Cases</div><div class="cs">Sorted by priority</div></div><table><thead><tr><th>Case</th><th>Title</th><th>Priority</th><th>Analyst</th><th>Status</th></tr></thead><tbody>{ct}</tbody></table></div>
<div class="card"><div class="ch"><div class="ct">Analyst workload</div><div class="cs">Open cases</div></div>{"".join(f'<div class="row"><span class="ic" style="font-size:12px;font-weight:600">{n.split()[1][0]}{n[0]}</span><div style="flex:1">{n}</div><div class="bar"><span style="width:{o/m*100}%"></span></div><div class="mono" style="width:34px;text-align:right">{o}/{m}</div></div>' for n,o,m in an)}</div></div>''',"1")

# 6 super admin
hist=[("08 Dec 10:52","Case registered and signed","R. Sharma"),("08 Dec 14:10","Seals checked, case accepted, priority Urgent","S. Mehta"),("08 Dec 15:02","Assigned to analyst","A. Verma"),("09 Dec 09:15","Items received, fingerprints match","A. Khan"),("09 Dec 09:40","Item A imaged, fingerprint saved","A. Khan")]
page("superadmin","V. Kapoor","Super Admin","VK",SA,"Cases (view only)","Administration › Cases › 311/2026","Case 311/2026",'<i class="ti ti-lock"></i>View only',
f'''<div class="banner" style="border-left-color:#c4281c"><i class="ti ti-ban big"></i><div style="flex:1"><div style="font-weight:600">Action not permitted</div><div class="sub" style="font-size:13px">Admin accounts cannot add, edit, approve or delete case records. This attempt has been recorded (EVT-2026-120914) and sent to the Auditor.</div></div><span class="mono">09 Dec 2026 11:47:12</span></div>
<div class="grid"><div class="stack"><div class="card" style="overflow:hidden"><div class="ch"><div class="ct">Evidence items</div><div class="cs">No edit option</div></div><table><thead><tr><th>Mark</th><th>Item</th><th>Fingerprint</th><th>Last check</th></tr></thead><tbody>
<tr><td class="mono">A</td><td>Mobile phone, Samsung A54</td><td class="mono">a81f…c302</td><td>{st("ok","Matches")}</td></tr><tr><td class="mono">B</td><td>SIM card</td><td class="mono">07be…11d4</td><td>{st("ok","Matches")}</td></tr><tr><td class="mono">C</td><td>Bank CCTV clips, 4 files</td><td class="mono">e5d1…2b9a</td><td>{st("ok","Matches")}</td></tr></tbody></table></div>
<div class="card" style="overflow:hidden;flex:1"><div class="ch"><div class="ct">Custody history</div><div class="cs">All entries signed</div></div><table><tbody>{"".join(f'<tr><td class="mono">{a}</td><td>{b}</td><td style="color:#6e6e73">{c}</td></tr>' for a,b,c in hist)}</tbody></table></div></div>
<div class="card"><div class="ch"><div class="ct">Super Admin permissions</div></div>
{"".join(f'<div class="row"><i class="ti {"ti-check" if ok else "ti-x"}" style="font-size:17px;color:{"#3a3a3c" if ok else "#c4281c"}"></i><div>{t}</div></div>' for t,ok in [("Manage users and roles",1),("Monitor servers and backups",1),("View cases",1),("Add, edit or delete records",0),("Approve or sign for an officer",0),("View or delete own activity log",0)])}
<div class="note"><i class="ti ti-eye"></i>Every admin action is copied to the Auditor server.</div></div></div>''')
