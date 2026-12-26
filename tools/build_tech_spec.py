#!/usr/bin/env python3
"""Build docs/07-product/technical-specification.pdf from the .md source.

Format matches ForenSight's Technical Specifications: A4 landscape, one table
(Sl No. | Parameter | Technical Specifications | Compliance | Solution Proposed),
then a Remarks and Limitations table. Standard library only.

Usage: python3 tools/build_tech_spec.py   (set CHROME=/path/to/chrome if not found)
"""
import glob, html, os, re, shutil, subprocess, sys, tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(ROOT, "docs/07-product/technical-specification.md")
OUT = os.path.join(ROOT, "docs/07-product/technical-specification.pdf")


def parse(text):
    title = re.search(r"^# (.+)$", text, re.M).group(1)
    subtitle = re.search(r"<!-- subtitle: (.+?) -->", text).group(1)
    text = re.sub(r"<!--.*?-->", "", text, flags=re.S)  # drop maintainer notes and clause tags
    sections, remarks, cur = [], [], None
    for line in text.splitlines():
        line = line.rstrip()
        if m := re.match(r"^## (\d+)\. (.+)$", line):
            cur = (m.group(1), m.group(2), []); sections.append(cur)
        elif line.startswith("## Remarks"):
            cur = None
        elif cur and (m := re.match(r"^\d+\. (.+)$", line)):
            cur[2].append(m.group(1).strip())
        elif cur is None and (m := re.match(r"^- \*\*(.+?):\*\* (.+)$", line)):
            remarks.append((m.group(1), m.group(2)))
    return title, subtitle, sections, remarks


def render(title, subtitle, sections, remarks):
    def e(t):  # the source is markdown: **bold**, *italic* and `code`
        t = re.sub(r"\*\*(.+?)\*\*", r"<b>\1</b>", html.escape(t))
        return re.sub(r"`(.+?)`", r"\1", re.sub(r"\*(\S.*?)\*", r"<i>\1</i>", t))
    rows = []
    for no, param, clauses in sections:
        for i, c in enumerate(clauses):
            lead = (f'<td class="c" rowspan="{len(clauses)}">{no}</td>'
                    f'<td class="c" rowspan="{len(clauses)}">{e(param)}</td>') if i == 0 else ""
            rows.append(f"<tr>{lead}<td>{i + 1}. {e(c)}</td><td></td><td></td></tr>")
    rem = "".join(f"<tr><th>{e(k)}</th><td>{e(v)}</td></tr>" for k, v in remarks)
    return f"""<!doctype html><html><head><meta charset="utf-8"><style>
@page{{size:A4 landscape;margin:12mm 12mm 12mm 12mm}}
body{{font:9pt/1.4 Inter,-apple-system,"Helvetica Neue",Arial,sans-serif;color:#000;margin:0}}
.hd{{display:flex;justify-content:space-between;align-items:baseline;margin-bottom:6pt}}
.hd b{{font-size:13pt}}.hd span{{font-size:8.5pt}}
table{{width:100%;border-collapse:collapse;table-layout:fixed}}td,th{{border:1px solid #000;padding:4pt 6pt;vertical-align:top;text-align:left}}
thead th{{text-align:center;font-weight:600}}td.c{{text-align:center;vertical-align:middle}}tr{{break-inside:avoid}}
h2{{font-size:12pt;margin:0 0 6pt}}.rm{{break-before:page}}.rm th{{width:110pt;font-weight:600}}
</style></head><body>
<div class="hd"><b>{e(title)}</b><span>{e(subtitle)}</span></div>
<table><colgroup><col style="width:40pt"><col style="width:110pt"><col><col style="width:95pt"><col style="width:120pt"></colgroup>
<thead><tr><th>Sl No.</th><th>Parameter</th><th>Technical Specifications (the solution shall provide)</th><th>Compliance (Yes/No)</th><th>Solution Proposed</th></tr></thead>
<tbody>{''.join(rows)}</tbody></table>
<div class="rm"><h2>Remarks and Limitations</h2><table>{rem}</table></div></body></html>"""


def find_chrome():
    cands = [os.environ.get("CHROME"),
             "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
             *glob.glob(os.path.expanduser("~/Library/Caches/ms-playwright/chromium_headless_shell-*/chrome-headless-shell-mac-*/chrome-headless-shell")),
             shutil.which("chromium"), shutil.which("google-chrome")]
    return next((c for c in cands if c and os.path.exists(c)), None)


def main():
    page = render(*parse(open(SRC, encoding="utf-8").read()))
    chrome = find_chrome()
    if not chrome:
        sys.exit("Chrome not found; set CHROME=/path/to/chrome")
    with tempfile.TemporaryDirectory() as tmp:
        src = os.path.join(tmp, "spec.html")
        open(src, "w", encoding="utf-8").write(page)
        subprocess.run([chrome, "--headless", "--no-pdf-header-footer", f"--user-data-dir={tmp}/p",
                        f"--print-to-pdf={OUT}", "file://" + src],
                       check=True, capture_output=True, timeout=120)
    print(OUT)


if __name__ == "__main__":
    main()
