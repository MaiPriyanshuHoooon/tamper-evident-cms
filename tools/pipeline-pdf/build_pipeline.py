F='font-family="Arial,Helvetica,sans-serif"'
DA=' stroke-dasharray="4 3"'
AR=' marker-end="url(#k)"'
IT=' font-style="italic"'
NO=""
MK='<defs><marker id="k" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M0 0L10 5L0 10z" fill="#000"/></marker></defs>'
def svg(w,h,body,mh="230mm"): return f'<svg viewBox="0 0 {w} {h}" {F} style="width:100%;max-height:{mh}">{MK}{"".join(body)}</svg>'
def box(x,y,w,h,lines,bold0=True,dash=False,fs=11.5):
    o=[f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="#fff" stroke="#000"{DA if dash else NO}/>']
    n=len(lines); y0=y+h/2-(n-1)*7.5+4
    for i,t in enumerate(lines): o.append(f'<text x="{x+w/2}" y="{y0+i*15}" text-anchor="middle" font-size="{fs if i==0 else fs-1.5}" font-weight="{700 if (i==0 and bold0) else 400}">{t}</text>')
    return o
def ln(d,dash=False,arrow=True): return f'<path d="{d}" fill="none" stroke="#000"{DA if dash else NO}{AR if arrow else NO}/>'
def tx(x,y,t,fs=10,a="middle",w=400,it=False): return f'<text x="{x}" y="{y}" text-anchor="{a}" font-size="{fs}" font-weight="{w}"{IT if it else NO}>{t}</text>'

# ---------- P1 architecture
o=[]
users=["Investigating Officer","Lab Manager","Team Lead","Analyst"]
for i,u in enumerate(users): o+=box(20+i*130,10,120,36,[u],fs=11)
o+=box(560,10,120,36,["Auditor"],fs=11)
o.append(ln("M270 46 L270 78")); o+=[ln(f"M{80+i*130} 46 L{80+i*130} 62 L270 62",arrow=False) for i in range(4)]
o+=box(170,80,200,40,["Login","password + OTP · DSC signing"])
o.append(ln("M270 120 L270 148"))
o+=box(140,150,260,44,["Application server","all actions pass through here"])
for x,lab in [(40,["Database","case details, users"]),(210,["Evidence storage","files · write-once"]),(380,["Blockchain ledger","record of every action"])]:
    o.append(ln(f"M270 194 L270 214 L{x+60} 214 L{x+60} 238",arrow=True)); o+=box(x,240,120,48,lab)
o.append(ln("M500 264 L558 264")); o+=box(560,236,120,56,["Auditor server","separate · keeps","ledger copy"])
o.append(ln("M620 46 L620 234"))
o+=box(20,340,140,40,["Super Admin","users, servers"],dash=True); o+=box(190,340,140,40,["Database Admin","database upkeep"],dash=True)
o.append(ln("M90 340 L90 312 L100 290",dash=True)); o.append(ln("M260 340 L260 310 L110 290",dash=True))
o.append(ln("M330 360 L620 360 L620 294",dash=True)); o.append(tx(470,354,"every admin action recorded at Auditor",9.5,it=True))
o.append(tx(175,398,"Dashed: no right to change any record or evidence.",9.5,it=True))
p1=svg(700,410,o,"150mm")

# ---------- P2 workflow with system lane
X={'io':70,'lm':205,'tl':340,'an':475}; SX=615; W,H,G=124,42,60; top=58
steps=[('io','1. Register case','case details, documents','DB'),('io','2. Add evidence','items · files uploaded','Storage'),
('lm','3. Acceptance check','seals, documents','DB'),('lm','4. Set priority','Critical / Urgent / Routine','DB'),
('tl','5. Assign analyst','by workload','DB'),('an','6. Receive and verify','image · fingerprint','Storage'),
('an','7. Examine, report','signed with DSC','Storage'),('tl','8. Technical review','approve / return','DB'),
('lm','9. Final review','approve and release','DB'),('io','10. Receive report','and court package','DB')]
o=[]
for k,lab in [('io','Investigating Officer'),('lm','Lab Manager'),('tl','Team Lead'),('an','Analyst')]:
    o+=box(X[k]-64,6,128,30,[lab],fs=10.5); o.append(f'<line x1="{X[k]}" y1="36" x2="{X[k]}" y2="{top+G*10}" stroke="#000" stroke-width=".5" stroke-dasharray="1 3"/>')
o+=box(SX-55,6,110,30,["System"],fs=10.5)
pos=[]
for i,(k,a,b,st) in enumerate(steps):
    y=top+i*G; pos.append((X[k],y)); o+=box(X[k]-W/2,y,W,H,[a,b],fs=10.8)
    o.append(f'<line x1="{X[k]+W/2}" y1="{y+H/2}" x2="{SX-55}" y2="{y+H/2}" stroke="#000" stroke-width=".5" stroke-dasharray="1 2"/>')
    o+=box(SX-55,y+6,110,30,[f"{st} + Blockchain"],bold0=False,fs=9.5)
for i in range(9):
    (x1,y1),(x2,y2)=pos[i],pos[i+1]; m=y1+H+9
    o.append(ln(f"M{x1} {y1+H} L{x1} {m} L{x2} {m} L{x2} {y2-1}"))
y3=pos[2][1]; o.append(ln(f"M{X['lm']-W/2} {y3+30} L4 {y3+30} L4 {top+21} L{X['io']-W/2-1} {top+21}",dash=True)); o.append(tx(20,y3+43,"rejected, with reason",9,"start",it=True))
y7=pos[6][1]; y8=pos[7][1]; o.append(ln(f"M{X['tl']+W/2} {y8+32} L{X['an']+50} {y8+32} L{X['an']+50} {y7+H+1}",dash=True)); o.append(tx(X['tl']+W/2+6,y8+45,"returned",9,"start",it=True))
y9=pos[8][1]; o.append(ln(f"M{X['lm']+W/2} {y9+32} L{X['tl']+40} {y9+32} L{X['tl']+40} {y8+H+1}",dash=True)); o.append(tx(X['lm']+W/2+6,y9+45,"returned",9,"start",it=True))
yb=top+G*10+4; o+=box(4,yb,676,30,["Auditor: checks at every stage, on a separate server."],bold0=False,fs=10.5)
p2=svg(690,yb+34,o,"215mm")

# ---------- P3 intake
o=[]
o.append(f'<rect x="20" y="10" width="660" height="150" fill="#fff" stroke="#000" stroke-width="1.4"/>'); o.append(tx(32,30,"Case",12,"start",700))
fields=[("Case reference",""),("Unit / station",""),("Investigating Officer",""),("Examination required",""),("Priority","Critical  /  Urgent  /  Routine"),("Documents","request letter · seizure list · seal impression")]
for i,(a,b) in enumerate(fields):
    c=i%2; r=i//2; x=32+c*325; y=44+r*36
    o.append(tx(x,y+14,a,10,"start",700)); o.append(f'<rect x="{x+130}" y="{y}" width="180" height="22" fill="#fff" stroke="#000" stroke-width=".7"/>'); o.append(tx(x+136,y+15,b,8.6,"start"))
o.append(ln("M350 160 L350 196")); o.append(tx(358,182,"add each item separately",9.5,"start",it=True))
types=[("Mobile phone / tablet","IMEI · lock PIN / pattern"),("Computer / laptop","serial no. · drives"),("Storage media","HDD, SSD, pen drive, card"),("CCTV recorder","cameras · time range"),
("Drone","serial no. · memory card"),("SIM card","SIM serial (ICCID)"),("Digital files","uploaded · source"),("Online account data","provider · account ID")]
for i,(a,b) in enumerate(types):
    c=i%4; r=i//4; x=20+c*167; y=200+r*62; o+=box(x,y,157,50,[a,b],fs=10.5)
o.append(f'<rect x="20" y="332" width="660" height="34" fill="#fff" stroke="#000" stroke-dasharray="4 3"/>'); o.append(tx(350,353,"Every item: exhibit mark · seal no. · date and place of seizure · seizing officer · photographs",10))
p3=svg(700,372,o,"130mm")

# ---------- P4 prevent
o=[]
o+=box(10,130,120,66,["Change request","by any user,","incl. admins"])
walls=[("Application","no edit option"),("Database","add-only tables"),("Evidence storage","write-once files"),("Server access","only via recorded gateway")]
for i,(a,b) in enumerate(walls):
    x=170+i*130
    o.append(f'<rect x="{x}" y="60" width="22" height="206" fill="#fff" stroke="#000" stroke-width="1.4"/>')
    for yy in range(70,266,14): o.append(f'<line x1="{x}" y1="{yy}" x2="{x+22}" y2="{yy+10}" stroke="#000" stroke-width=".5"/>')
    o.append(tx(x+11,46,a,10.5,w=700)); o.append(tx(x+11,284,b,9.5))
    res="✗ refused" if i<3 else "● recorded"
    o.append(tx(x+11,302,res,10.5,w=700))
o.append(ln("M130 163 L166 163")); 
for i in range(3): o.append(ln(f"M{192+i*130} 163 L{296+i*130} 163",dash=True))
o.append(tx(260,150,"if bypassed",9,it=True)); o.append(tx(390,150,"if bypassed",9,it=True)); o.append(tx(520,150,"if bypassed",9,it=True))
o.append(ln("M612 163 L650 163 L650 330 L560 330",dash=True)); o+=box(380,315,180,32,["Auditor alerted (next page)"],bold0=False,fs=10)
p4=svg(700,356,o,"130mm")
tests=[("Application","Super Admin tries to edit a record.","Refused, attempt logged."),("Database","A change command is run on the database.","Refused by the database."),("Evidence storage","A stored file is deleted or replaced.","Refused by the storage."),("Server access","An admin opens a server session.","Appears on the Auditor's screen.")]

# ---------- P5 detect
o=[]
def blk(x,y,n,data,prev,code,mark=None):
    r=[f'<rect x="{x}" y="{y}" width="124" height="80" fill="#fff" stroke="#000" stroke-width="{2 if mark else 1}"/>',tx(x+62,y+17,f"Block {n}",11,w=700),tx(x+62,y+35,data,9.5),tx(x+62,y+52,f"previous: {prev}",9.5),tx(x+62,y+69,f"code: {code}",9.5,w=700)]
    if mark: r.append(tx(x+112,y+16,mark,14,w=700))
    return r
B=[("Case registered","—","a3f9"),("Evidence added","a3f9","7c21"),("Case accepted","7c21","e04b"),("Analyst assigned","e04b","91aa")]
o.append(tx(10,16,"Normal",11,"start",700))
for i,(d,p,c) in enumerate(B):
    o+=blk(10+i*140,24,i+1,d,p,c)
    if i<3: o.append(ln(f"M{134+i*140} 64 L{148+i*140} 64"))
o.append(ln("M554 64 L572 64")); o+=box(574,34,116,60,["Auditor copy","code: 91aa"])
o.append(tx(10,138,"If Block 2 is changed",11,"start",700))
B2=[("Case registered","—","a3f9",None),("Evidence added*","a3f9","5d0c","✗"),("Case accepted","7c21","e04b","✗"),("Analyst assigned","e04b","91aa",None)]
for i,(d,p,c,m) in enumerate(B2):
    o+=blk(10+i*140,146,i+1,d,p,c,m)
    if i<3: o.append(ln(f"M{134+i*140} 186 L{148+i*140} 186"))
o.append(tx(212,244,"changed: new code",9.5,it=True)); o.append(tx(352,244,"link broken",9.5,it=True))
o.append(ln("M554 186 L572 186")); o+=box(574,156,116,60,["Auditor recalculates","c8e2 ≠ copy 91aa ✗"])
o.append(ln("M632 216 L632 262")); o+=box(520,264,170,36,["Alert: Lab Manager + Auditor"],fs=10.5)
o.append(tx(10,330,"Hourly check",11,"start",700))
hc=[("Ledger","sends latest code"),("Auditor server","recalculates"),("Compare","with its copy")]
for i,(a,b) in enumerate(hc):
    o+=box(10+i*150,340,130,44,[a,b])
    o.append(ln(f"M{140+i*150} 362 L{158+i*150} 362"))
o+=box(460,336,110,24,["Match: verified"],bold0=False,fs=10); o+=box(460,366,110,24,["No match: alert"],bold0=False,fs=10)
o.append(ln("M440 362 L450 362 L450 348 L458 348",arrow=True)); o.append(ln("M450 362 L450 378 L458 378"))
p5=svg(700,396,o,"150mm")

cmp_=[("Request with case details and list of exhibits","West Bengal Police CFDEEL, Form FM-01","Steps 1–2"),
("Request raised online; priority request; e-signature; tracking at every stage","Haryana FSL, TraKea system","Steps 1–10"),
("Seals checked; forwarding letter and attested documents","Delhi FSL guidelines; CFDEEL Form FM-30","Step 3"),
("Evidence examined by a notified laboratory","IT Act 2000, Section 79A (CFDEEL notified 2023)","Steps 6–7"),
("Officers sign electronically","IT Act 2000 (Digital Signature Certificate)","All steps"),
("Certificate for electronic records in court","Bharatiya Sakshya Adhiniyam 2023, Section 63","Step 10")]
def tbl(h,rows,w):
    return '<table><tr>'+''.join(f'<th style="width:{w[i]}">{t}</th>' for i,t in enumerate(h))+'</tr>'+''.join('<tr>'+''.join(f'<td>{c}</td>' for c in r)+'</tr>' for r in rows)+'</table>'



# Super Admin attempt swimlane (black and white)
o=[]
LY={'adm':20,'sys':105,'led':190,'aud':275,'lm':360}
for k,y in list(LY.items())[1:]: o.append(f'<line x1="0" y1="{y-2}" x2="760" y2="{y-2}" stroke="#000" stroke-width=".5" stroke-dasharray="2 3"/>')
for k,lab in [('adm','Super Admin'),('sys','System checks'),('led','Blockchain ledger'),('aud','Auditor server'),('lm','Lab Manager')]: o.append(tx(4,LY[k]+47,lab,11,"start",700))
XC=[110,240,370,500,630]
def sb(lane,col,a,b,thick=False):
    x=XC[col]; y=LY[lane]+12
    r=box(x,y,120,54,[a,b],fs=11)
    if thick: r[0]=r[0].replace('stroke="#000"','stroke="#000" stroke-width="2"')
    return r
o+=sb('adm',0,"1. Tries to change","a date or a name")
o+=sb('sys',1,"2. Normal screens","no edit option")
o+=sb('aud',1,"Attempt logged","time, user, IP")
o+=sb('adm',2,"3. Opens database","only via gateway")
o+=sb('aud',2,"Session logged","start and end")
o+=sb('adm',3,"4. Edits a row","in the database")
o+=sb('sys',3,"5. Signature fails","officer's DSC invalid",True)
o+=sb('led',3,"Chain broken","block link fails",True)
o+=sb('aud',4,"6. Hourly check","code does not match",True)
o+=sb('lm',4,"7. Alert","case placed on hold",True)
o+=[ln("M170 86 L170 144 L238 144"),ln("M230 50 L368 50"),ln("M300 171 L300 285",dash=True),ln("M430 86 L430 285",dash=True),ln("M490 59 L498 59"),
    ln("M560 86 L560 115"),ln("M560 171 L560 200"),ln("M620 229 L690 229 L690 285"),ln("M690 341 L690 370"),ln("M490 314 L628 314",dash=True)]
o+=[tx(238,44,"Path B: database",9.5,"start",it=True),tx(176,99,"Path A: app",9.5,"start",it=True),tx(500,308,"linked",9.5,"start",it=True)]
o.append(f'<rect x="110" y="380" width="380" height="40" fill="#fff" stroke="#000" stroke-dasharray="4 3"/>')
o.append(tx(300,397,"The admin cannot hide the change: the Auditor server",10)); o.append(tx(300,411,"is separate and admins cannot log in to it.",10))
sad=svg(760,432,o,"150mm")
feats=[("Chain of custody","Every handover is recorded: who, when and why."),("Evidence integrity","SHA-256 fingerprint at entry, checked at every handover."),
("Tamper-evident record","Blockchain ledger. Any change is detected within one hour."),("Signed by the officer","Every step signed with the officer's own DSC."),
("No single control","Not even the Super Admin can change a record."),("Independent audit","Auditor on a separate server checks the ledger."),
("Court-ready","Court package with full history; supports BSA Section 63."),("Own servers","Runs in the organisation's data centre. No outside network.")]
fg='<div class="feat">'+''.join(f'<div class="fb"><b>{a}</b><span>{b}</span></div>' for a,b in feats)+'</div>'
def ul(items): return '<ul>'+''.join(f'<li>{i}</li>' for i in items)+'</ul>'
U="ui3/"
def shot(f,cap,h=None): return f'<img class="ui" src="{U}{f}.png"{f" style=height:{h}mm;width:auto;margin:0 auto" if h else ""}><p class="cap">{cap}</p>'
n=[0]
def shot(f,cap,pre=""):
    n[0]+=1; return f'<div class="blk2">{pre}<img class="ui" src="ui3/{f}.png"><p class="cap">Screen {n[0]}: {cap}</p></div>'
def arr(t): return f'<div class="arr"><svg width="14" height="22"><path d="M7 0 V18 M1 12 L7 20 L13 12" stroke="#000" stroke-width="1.4" fill="none"/></svg>{t}</div>'
html=f"""<!doctype html><html><head><meta charset="utf-8"><style>
@page{{size:A4;margin:17mm 15mm 15mm 15mm;@bottom-center{{content:counter(page);font:9pt Arial}}@top-right{{content:"Blockchain Integrated Case Management System";font:8.5pt Arial}}}}
body{{font:10.5pt/1.45 Arial,Helvetica,sans-serif;color:#000;margin:0}}
h1{{font-size:13pt;margin:0 0 6pt;border-bottom:1px solid #000;padding-bottom:3pt}}p{{margin:0 0 6pt}}
ul{{margin:6pt 0 0;padding-left:16pt}}li{{margin-bottom:3pt}}
table{{width:100%;table-layout:fixed;border-collapse:collapse;font-size:9.8pt;margin-top:6pt}}th,td{{border:1px solid #000;padding:5pt 6pt;text-align:left;vertical-align:top}}
.pb{{break-before:page}}.cap{{text-align:center;font-size:9pt;margin:3pt 0 8pt}}
img.ui{{width:100%;border:1px solid #000;display:block}}.blk2{{break-inside:avoid}}.arr{{text-align:center;font-size:10pt;margin:2pt 0 8pt;break-inside:avoid}}.arr svg{{display:block;margin:0 auto 2pt}}h2{{font-size:11pt;margin:10pt 0 3pt;break-after:avoid}}.sit{{font-size:10pt;margin:0 0 5pt;break-after:avoid}}
.feat{{display:grid;grid-template-columns:1fr 1fr;gap:8pt;margin-top:8pt}}.fb{{border:1px solid #000;padding:9pt 11pt;min-height:22mm}}.fb b{{display:block;font-size:11pt;margin-bottom:4pt}}.fb span{{font-size:10pt}}
</style>"""

# ---------- hardware diagrams
def area(x,y,w,h,label): return [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="none" stroke="#000" stroke-dasharray="5 4"/>',tx(x+10,y+18,label,11,"start",700)]
o=area(10,10,500,300,"Main data centre")
o+=box(30,40,140,46,["Firewall ×2","network entry"],fs=11)
o+=box(190,40,140,46,["Application ×2","one takes over"],fs=11)
o+=box(350,40,140,46,["Access gateway","records admin sessions"],fs=11)
o+=box(30,130,140,46,["Database ×2","primary + standby"],fs=11)
o+=box(190,130,140,46,["Ledger nodes ×3","2 of 3 must agree"],fs=11)
o+=box(350,130,140,46,["Evidence storage","write-once"],fs=11)
o+=box(190,230,140,46,["Backup server","+ backup disk"],fs=11)
o+=[ln("M170 63 L188 63"),ln("M260 86 L260 128"),ln("M260 108 L100 108 L100 128"),ln("M260 108 L420 108 L420 128"),
    ln("M260 176 L260 228")]
o+=area(540,10,210,120,"Separate room, own admin")
o+=box(560,50,170,56,["Auditor server","copy of latest code","audit log"],fs=11)
o+=area(540,160,210,150,"Backup site")
o+=box(560,195,170,96,["Application ×1","Database standby","Ledger node ×1","Storage copy"],bold0=False,fs=11.5)
o+=[ln("M320 176 L320 200 L525 200 L525 78 L558 78",dash=True),tx(430,195,"hourly check",9.5,it=True),ln("M330 253 L558 253",dash=True),tx(445,246,"copy every night",9.5,it=True)]
hw1=svg(760,320,o,"105mm")
o=area(10,10,500,240,"Single data centre")
o+=box(30,40,140,46,["Firewall ×1"],fs=11)
o+=box(190,40,140,62,["Server host 1","Application, Database,","Ledger nodes 1–2"],fs=11)
o+=box(350,40,140,62,["Server host 2","Database standby,","Ledger node 3, gateway"],fs=11)
o+=box(190,150,140,46,["Evidence storage","write-once"],fs=11)
o+=box(350,150,140,46,["Backup","tape or disk"],fs=11)
o+=[ln("M170 63 L188 63"),ln("M260 102 L260 148"),ln("M420 102 L420 148")]
o+=area(540,10,210,110,"Separate room, own admin")
o+=box(560,48,170,56,["Auditor server","copy of latest code","audit log"],fs=11)
o+=box(560,170,170,50,["Off-site copy","weekly, kept locked"],dash=True,fs=11)
o+=[ln("M300 40 L300 28 L525 28 L525 76 L558 76",dash=True),tx(420,24,"hourly check",9.5,it=True),ln("M490 185 L558 195",dash=True)]
hw2=svg(760,260,o,"85mm")
asm=[("Users","120 in total; about 50 signed in at the same time"),("Cases","2,000 a year, about 3 evidence items each"),("Records kept","10 years"),("Growth margin","30% added to every storage figure"),("GPU","Not needed. The system stores and checks records; it does not process images or video.")]
stA=[("Case documents and photos","50 MB","0.1 TB","1 TB"),("Uploaded files (CCTV clips, digital files)","500 MB","1 TB","10 TB"),("Reports and court packages","20 MB","0.04 TB","0.4 TB"),
("Database (case records)","—","0.005 TB","0.05 TB"),("Blockchain ledger (about 40 blocks a case)","—","under 0.001 TB","0.01 TB"),("Audit log and gateway recordings","—","0.15 TB","1.5 TB"),
("<b>Total, with 30% margin</b>","","<b>about 1.7 TB</b>","<b>about 17 TB, plan 20 TB</b>")]
stB=[("Everything in Option A","","1.7 TB","20 TB"),("Forensic images (4,000 devices a year × 100 GB)","100 GB a device","400 TB","4,000 TB (4 PB)"),
("Kept on disk (latest 2 years)","","","about 800 TB usable"),("Older images on LTO-9 tape, 2 copies","","","about 450 tapes of 18 TB")]
hwR=[("Application server","2","16 cores, 64 GB RAM, 2 × 960 GB SSD (mirrored)"),("Database server","2","16 cores, 128 GB RAM, 4 × 1.92 TB SSD"),
("Blockchain ledger node","3","8 cores, 32 GB RAM, 2 × 1.92 TB SSD"),("Auditor server","1","8 cores, 32 GB RAM, 2 × 1.92 TB SSD"),("Access gateway","1","4 cores, 16 GB RAM, 2 × 960 GB SSD"),
("Evidence storage","1","Storage A: write-once NAS, two controllers, 20 TB usable, can grow<br>Storage B: storage system of about 800 TB usable + LTO-9 tape library"),
("Backup server","1","8 cores, 32 GB RAM, backup disk 2 × the evidence storage (Storage A: 40 TB)"),
("Backup site","3 servers + storage","1 application, 1 database standby, 1 ledger node, copy of evidence storage"),
("Network and power","—","2 firewalls, 2 network switches (10 Gb), 2 UPS")]
hwE=[("Server host","2","24 cores, 192 GB RAM, 6 × 1.92 TB SSD; either host can run everything alone"),("Auditor server","1","8 cores, 32 GB RAM, 2 × 1.92 TB SSD; must stay a separate machine"),
("Evidence storage","1","Storage A: write-once NAS, 20 TB usable<br>Storage B: as in the recommended option"),("Backup","1","LTO-9 tape drive or backup disk; weekly copy kept off site"),("Network and power","—","1 firewall, 1 network switch, 1 UPS")]
cmpo=[("Physical servers","12 (9 main, 3 backup site)","3"),("If one server fails","Work continues","Work continues on the other host, slower"),
("If the whole site is lost (fire, flood)","Backup site takes over; up to one day of uploads to re-check","Restore from the off-site copy; several days; up to one week of data at risk"),
("Ledger independence","3 nodes on separate machines","3 nodes on 2 machines"),("Auditor","Separate machine","Separate machine")]
html+=f"""</head><body>
<section><h1>1. Purpose</h1>
<p>The Blockchain Integrated Case Management System records the full handling of digital evidence, from the registration of a case to the release of the final report.</p>
<p>Every action is signed by the officer who takes it and saved in a blockchain ledger. An independent Auditor checks the ledger every hour. The organisation can therefore show, for internal governance and in court, that each item of evidence was handled correctly and that no record was changed.</p>
<h1 style="margin-top:14pt">2. Key features</h1>{fg}</section>
<section class="pb"><h1>3. Case workflow</h1>
{p2.replace('max-height:215mm','max-height:190mm')}<p class="cap">Figure 1: Case workflow. Dashed arrows: returned with a reason.</p>
{ul(["Each step is signed with the officer's Digital Signature Certificate (DSC).","Each step is saved in the database or evidence storage, and added to the blockchain ledger.","A case can be returned with a reason at acceptance, technical review and final review."])}</section>
<section class="pb"><h1>4. Case and evidence intake</h1>
{shot("intake-a","Investigating Officer · Case details")}{shot("intake-b","Investigating Officer · Evidence items")}
{ul(["Case details first, then each evidence item separately.","Each uploaded file receives a SHA-256 fingerprint at once.","Sealed devices are deposited at the laboratory and imaged there."])}</section>
<section class="pb"><h1>5. Blockchain ledger and detection of changes</h1>
<p>Every action is saved as a block linked to the previous block. Every hour, the Auditor server recalculates the chain and compares it with its own copy.</p>
{p5}<p class="cap">Figure 2: How a change is detected</p>
{shot("alert","Auditor · Ledger mismatch. Block #48190 changed; the next link and the latest code no longer match.",arr("The hourly check fails. The Auditor sees:"))}
{shot("labmanager","Lab Manager · Integrity alert received; case 311/2026 on hold.",arr("At the same moment, the alert goes to the Lab Manager and the case is placed on hold:"))}
{ul(["No one can change a block without breaking the link to the next block.","The Auditor's copy is on a separate server that administrators cannot open.","The Lab Manager sees the alert at once. Work on the case stops until it is cleared."])}</section>
<section class="pb"><h1>6. If an administrator tries to change a record</h1>
<p>Administrators run the system but cannot change case records. Each attempt is refused or detected, and always recorded on the Auditor server.</p>
<h2>Situation 1: The Super Admin tries to edit an evidence item</h2><p class="sit">The admin account has no edit option. The attempt is refused and sent to the Auditor.</p>
{shot("superadmin","Super Admin · Action not permitted (EVT-2026-120914).")}
<h2>Situation 2: The Super Admin tries to open or delete their own activity log</h2><p class="sit">Admin activity is stored only on the Auditor server. The attempt is refused and recorded.</p>
{shot("sa-log","Super Admin · Activity log not available to admin accounts.")}
<h2>Situation 3: The Database Admin changes a record directly in the database</h2><p class="sit">Database access is only through a recorded gateway. The command is recorded, the officer's signature fails, and the next hourly check raises the alert shown in Section 5.</p>
{shot("audit-db","Auditor · Audit log of the database session, showing the exact command.")}
<h2>In all three situations</h2>{ul(["The attempt is recorded with date, time, user and IP address.","The record is copied to the Auditor server at the same moment.","No administrator can switch off, edit or delete this record."])}</section>
<section class="pb"><h1>7. System overview</h1>
<div style="width:150mm;margin:0 auto">{p1}</div><p class="cap">Figure 3: System overview</p>
{ul(["All users work through one application server, after password, OTP and DSC.","The Auditor server is separate. Administrators cannot log in to it.","The system runs on the organisation's own servers, with no outside network."])}
<h2>How each user sees the system</h2>
{shot("login","Sign-in for all users: password, one-time password and DSC.")}
{shot("io-dash","Investigating Officer · Dashboard")}
{shot("tl-dash","Team Lead · Assigns an analyst by workload and signs with DSC.")}
{shot("an-dash","Analyst · Own queue, sorted by priority. The Lab Manager dashboard is Screen 4.")}
<h2>Where each action is saved</h2>
{shot("case-timeline","Case custody timeline: each step signed, where it is saved, and its ledger block.")}
{shot("ledger","Auditor · Blockchain ledger. Each block holds the code of the block before it.")}
{shot("checks","Auditor · Hourly integrity checks.")}</section>
<section class="pb"><h1>8. Hardware requirement</h1>
<p>Planning figures for the full system. They are assumptions, to be replaced with the laboratory's real numbers.</p>
{tbl(["Assumption","Value"],asm,["140pt",""])}
<h2>Storage: two options</h2>
<p class="sit"><b>Storage A:</b> the system stores case documents, photos, uploaded files and reports. Full device images stay on the laboratory's existing forensic storage; only their fingerprints are kept.</p>
{tbl(["Storage A","Per case","Per year","10 years"],stA,["","70pt","90pt","110pt"])}
<p class="sit" style="margin-top:8pt"><b>Storage B:</b> the system also keeps every forensic image of phones, computers and recorders.</p>
{tbl(["Storage B","Per item","Per year","10 years"],stB,["","80pt","80pt","120pt"])}
<ul><li>To recalculate: cases a year × size per case × years kept, plus 30%.</li><li>The blockchain ledger stays small: it holds codes and fingerprints, not the files.</li></ul></section>
<section class="pb"><h1>8.1 Recommended option: main site and backup site</h1>
{hw1}<p class="cap">Figure 4: Recommended hardware layout</p>
{tbl(["Component","Qty","Each"],hwR,["120pt","60pt",""])}
<ul><li>Sized for 120 users with room to grow for 10 years.</li><li>Users need no new computer; each officer needs a Class 3 DSC token.</li></ul></section>
<section class="pb"><h1>8.2 Economical option: single site</h1>
{hw2}<p class="cap">Figure 5: Economical hardware layout</p>
{tbl(["Component","Qty","Each"],hwE,["120pt","60pt",""])}
<h2>Comparison</h2>
{tbl(["","Recommended","Economical"],cmpo,["130pt","",""])}</section>
<section class="pb"><h1>9. Basis in established practice</h1>
{tbl(["Practice","Source","Step"],cmp_,["","190pt","60pt"])}</section></body></html>"""
open('v7.html','w').write(html); print('ok')
