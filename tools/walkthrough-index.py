#!/usr/bin/env python3
"""Rebuilds walkthrough/README.md from phases/: a row per feature, linked to its file when one exists."""
import glob,os,re
out=["# Walkthrough index","","One file per built feature: the algorithm, then where it lives in the code. Mirrors `phases/`. Rebuild this page with `python3 tools/walkthrough-index.py`.",""]
for ph in sorted(glob.glob("phases/P*/M*.md")):
    pdir,mod=ph.split("/")[1],os.path.basename(ph)[:-3]
    rows=[l for l in open(ph) if re.match(r"\| (✅|⛔|⬜|🔨|[^|]+) \| F\d+\.\d+ \|",l)]
    if not rows: continue
    out+=[f"## {pdir} / {mod}","","| Status | ID | Feature | Walkthrough |","|---|---|---|---|"]
    for r in rows:
        c=[x.strip() for x in r.split("|")[1:-1]]
        st,fid,name=c[0],c[1],c[2].replace("|","/")
        fs=glob.glob(f"walkthrough/{pdir}/{mod}/{fid}-*.md")
        link=f"[{os.path.basename(fs[0])}]({pdir}/{mod}/{os.path.basename(fs[0])})" if fs else ("not built" if st!="✅" else "missing")
        out.append(f"| {st} | {fid} | {name} | {link} |")
    out.append("")
open("walkthrough/README.md","w").write("\n".join(out))
