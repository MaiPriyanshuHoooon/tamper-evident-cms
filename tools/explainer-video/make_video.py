#!/usr/bin/env python3
"""Narrated explainer videos of the pipeline, the review points and the signing proposal.

Each slide is HTML drawn by headless Chrome, read aloud by macOS `say`, joined by ffmpeg.
Usage: python3 tools/explainer-video/make_video.py [outdir]
"""
import html, os, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
sys.path.insert(0, os.path.join(ROOT, "tools"))
from build_tech_spec import find_chrome  # noqa: E402
from slides import VIDEOS  # noqa: E402

VOICE, RATE, W, H = "Rishi", "172", 1920, 1080
CSS = """
*{box-sizing:border-box;margin:0;padding:0}
body{width:1920px;height:1080px;font-family:Arial,Helvetica,sans-serif;color:#111;background:#fff;padding:50px 80px;overflow:hidden}
.top{font-size:24px;color:#555;letter-spacing:1px;text-transform:uppercase;margin-bottom:18px}
h1{font-size:58px;margin-bottom:34px;line-height:1.15}
h2{font-size:40px;margin:10px 0 22px}
p,li{font-size:34px;line-height:1.45}
ul{margin-left:44px}li{margin-bottom:16px}
.big{font-size:44px;line-height:1.4}
.grid{display:grid;gap:22px}
.card{border:3px solid #111;border-radius:14px;padding:22px 26px}
.card b{font-size:32px}.card span{display:block;font-size:27px;color:#333;margin-top:6px;line-height:1.35}
.v{display:inline-block;padding:8px 22px;border-radius:10px;font-weight:700;font-size:34px;color:#fff}
.KEEP{background:#1d6b3a}.DROP{background:#a12a2a}.CHANGE{background:#b26a00}.OUT{background:#555}.LATER{background:#1f4e8c}.SIMPLER{background:#b26a00}
table{border-collapse:collapse;width:100%}td,th{border:2px solid #111;padding:12px 16px;font-size:28px;text-align:left;vertical-align:top}th{background:#eee}
.dim{opacity:.28}.hi{background:#fff3c4}
img.shot{max-width:100%;max-height:820px;border:2px solid #111;display:block;margin:0 auto}
.foot{position:absolute;bottom:40px;left:100px;right:100px;font-size:24px;color:#666;display:flex;justify-content:space-between}
"""

def page(body, top, n, total):
    return f'<!doctype html><html><head><meta charset="utf-8"><style>{CSS}</style></head><body><div style="zoom:1.32"><div class="top">{html.escape(top)}</div>{body}</div><div class="foot"><span>Blockchain Integrated Case Management System</span><span>{n} / {total}</span></div></body></html>'

def run(cmd, **kw):
    r = subprocess.run(cmd, capture_output=True, text=True, **kw)
    if r.returncode: sys.exit(f"failed: {cmd[0]}\n{r.stderr[-800:]}")

def shoot(chrome, src, png, tmp):
    for _ in range(3):
        try:
            subprocess.run([chrome, "--headless", "--hide-scrollbars", "--allow-file-access-from-files", "--use-mock-keychain",
                            f"--user-data-dir={tmp}", f"--window-size={W},{H}", f"--screenshot={png}", "file://" + src],
                           capture_output=True, timeout=60)
        except subprocess.TimeoutExpired: pass  # headless Chrome on macOS can hang after writing the file
        if os.path.exists(png): return
    sys.exit(f"Chrome did not draw {src}")

def build(name, slides, out, tmp, chrome):
    d = os.path.join(tmp, name); os.makedirs(d)
    def one(i):
        top, body, said = slides[i]
        src, png, aif, mp4 = (os.path.join(d, f"{i:03d}.{e}") for e in ("html", "png", "aiff", "mp4"))
        open(src, "w", encoding="utf-8").write(page(body, top, i + 1, len(slides)))
        shoot(chrome, src, png, os.path.join(d, f"chrome{i}"))
        run(["say", "-v", VOICE, "-r", RATE, "-o", aif, said])
        run(["ffmpeg", "-y", "-loglevel", "error", "-loop", "1", "-i", png, "-i", aif, "-af", "apad=pad_dur=0.8",
             "-c:v", "libx264", "-tune", "stillimage", "-pix_fmt", "yuv420p", "-r", "10", "-c:a", "aac", "-b:a", "128k", "-shortest", mp4])
        return mp4
    with ThreadPoolExecutor(6) as ex: parts = list(ex.map(one, range(len(slides))))
    lst = os.path.join(d, "list.txt"); open(lst, "w").write("".join(f"file '{p}'\n" for p in parts))
    dst = os.path.join(out, name + ".mp4")
    run(["ffmpeg", "-y", "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", lst, "-c", "copy", dst])
    secs = float(subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", dst], capture_output=True, text=True).stdout)
    print(f"{dst}  {len(slides)} slides  {int(secs // 60)}:{int(secs % 60):02d}")

if __name__ == "__main__":
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(ROOT, "build")
    os.makedirs(out, exist_ok=True)
    chrome = find_chrome() or sys.exit("Chrome not found")
    only = sys.argv[2:]
    with tempfile.TemporaryDirectory() as tmp:
        for name, slides in VIDEOS:
            if not only or name in only: build(name, slides, out, tmp, chrome)
