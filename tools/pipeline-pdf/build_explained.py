#!/usr/bin/env python3
"""Build docs/reference/CMS-Architecture-Explained.pdf from docs/00-project/architecture-explained.md.

Same style and figures as the pipeline PDF. Each ```mermaid block is replaced, in order, by a figure from
build_pipeline (FIGS below). Handles only the markdown that file uses.
Usage: python3 tools/pipeline-pdf/build_explained.py
"""
import html, os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import build_pipeline as bp

SRC = os.path.join(bp.ROOT, "docs/00-project/architecture-explained.md")
FIGS = [(lambda: bp.fig_workflow().replace("max-height:196mm", "max-height:150mm"), "The 12 steps of a case"), (bp.fig_day, "An analyst's morning: PIN at sign-in, one click per signature"),
        (bp.fig_chain, "The hash chain"), (bp.fig_incident, "Incident and hold release")]


def inline(s):
    s = html.escape(s, quote=False)
    s = re.sub(r"\*\*(.+?)\*\*", r"<b>\1</b>", s)
    s = re.sub(r"(?<![\w*])\*(.+?)\*(?!\w)", r"<i>\1</i>", s)
    s = re.sub(r"`(.+?)`", r"<code>\1</code>", s)
    return s


def convert(md):
    out, figs, lines, i, seen = [], iter(FIGS), md.splitlines(), 0, False
    while i < len(lines):
        l = lines[i]
        if l.startswith("```"):
            j = lines.index("```", i + 1)
            if l == "```mermaid":
                f, cap = next(figs)
                out.append(bp.fig(f(), cap))
            i = j + 1; continue
        if l.startswith("|"):
            rows = []
            while i < len(lines) and lines[i].startswith("|"):
                if not re.match(r"^\|[\s:|-]+\|$", lines[i]):
                    rows.append([inline(c.strip()) for c in lines[i].strip("|").split("|")])
                i += 1
            out.append(bp.tbl(rows[0], rows[1:], [""] * len(rows[0]))); continue
        for tag, pat in (("ul", r"^- (.+)"), ("ol", r"^\d+\. (.+)")):
            if re.match(pat, l):
                items = []
                while i < len(lines) and re.match(pat, lines[i]):
                    items.append(f"<li>{inline(re.match(pat, lines[i]).group(1))}</li>"); i += 1
                out.append(f"<{tag}>{''.join(items)}</{tag}>"); break
        else:
            if l.startswith("# "):
                out.append(bp.h1(inline(l[2:])))
            elif l.startswith("## "):
                out.append(f'<div style="margin-top:{16 if seen else 8}pt">{bp.h1(inline(l[3:]))}</div>'); seen = True
            elif l.startswith("### "):
                out.append(f"<h2>{inline(l[4:])}</h2>")
            elif re.match(r"^\*\*\".+\"\*\*$", l):
                out.append(f'<h2 class="q">{inline(l[2:-2])}</h2>')
            elif l.strip() and l != "---":
                out.append(f"<p>{inline(l)}</p>")
            i += 1
    assert next(figs, None) is None, "fewer mermaid blocks than figures"
    return "<section>" + "\n".join(out) + "</section>"


if __name__ == "__main__":
    bp.write_pdf("CMS-Architecture-Explained.pdf", convert(open(SRC, encoding="utf-8").read()))
