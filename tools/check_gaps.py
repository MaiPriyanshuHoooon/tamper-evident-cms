#!/usr/bin/env python3
"""Checks the documents agree with each other. No AI, standard library only.

Usage: python3 tools/check_gaps.py      exit 0 = all checks pass
"""
import glob, os, re, sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
os.chdir(ROOT)
bad = []
read = lambda p: open(p, encoding="utf-8").read()

# 1. Requirements: unique IDs, valid phase
srs = re.findall(r"^\| ((?:FR|NFR)-[A-Z]+-\d+) \| .+ \| (P[1-3]|[^|]*) \| [^|]+ \|$", read("docs/01-requirements/SRS.md"), re.M)
req = dict(srs)
if len(req) != len(srs): bad.append("SRS: duplicate requirement ID")
bad += [f"SRS: {i} has no valid phase ({p!r})" for i, p in srs if not re.fullmatch(r"P[1-3]", p)]

# 2. Gap register: complete, every row decided, every requirement exists, phase agrees with the SRS
gaps = {}
for line in read("docs/01-requirements/gap-register.md").splitlines():
    if not re.match(r"^\| [GS]-\d", line): continue
    cells = [c.strip() for c in line.strip("|").split("|")]
    if len(cells) != 6: bad.append(f"gap row has {len(cells)} cells: {line[:60]}"); continue
    gid, point, decision, what, reqs, phase = cells
    gaps[gid] = cells
    if decision not in ("Fixed", "Fixed differently", "Planned", "Dropped", "Left out"): bad.append(f"{gid}: unknown decision {decision!r}")
    if not what: bad.append(f"{gid}: nothing said")
    ids = re.findall(r"(?:FR|NFR)-[A-Z]+-\d+", reqs)
    if not ids: bad.append(f"{gid}: no requirement")
    bad += [f"{gid}: {i} is not in the SRS" for i in ids if i not in req]
    if decision in ("Left out", "Dropped"):
        if phase != "—": bad.append(f"{gid}: {decision.lower()} but has phase {phase}")
    elif decision == "Fixed" and phase != "P1": bad.append(f"{gid}: Fixed but built in {phase}; use Planned")
    elif phase not in {req.get(i) for i in ids}: bad.append(f"{gid}: phase {phase} but its requirements are {[(i, req.get(i)) for i in ids]}")
for prefix, n in (("G", 49), ("S", 47)):
    bad += [f"gap {prefix}-{i:02d} missing" for i in range(1, n + 1) if f"{prefix}-{i:02d}" not in gaps]

# 3. Every requirement ID used anywhere exists in the SRS; every FR is in the technical specification
docs = [p for p in glob.glob("docs/**/*.md", recursive=True)] + glob.glob("learn/*.md") + ["CLAUDE.md", "README.md"]
for p in docs:
    if p.startswith("docs/02-architecture/adr/"): continue  # ADRs may name removed requirements
    for i in set(re.findall(r"\b(?:FR|NFR)-[A-Z]+-\d+\b", read(p))):
        if i not in req: bad.append(f"{p}: unknown requirement {i}")
spec = read("docs/07-product/technical-specification.md")
bad += [f"technical specification: {i} not covered" for i in req if i.startswith("FR-") and i not in spec]

# 4. Old claims that must be gone. The register, ADRs and SRS may name what was removed.
may_quote = ("docs/01-requirements/", "docs/02-architecture/adr/", "docs/08-reviews/")
banned = {r"tamper-proof": "over-claim", r"\bSMS\b": "no SMS", r"registered mobile": "no SMS", r"Cases? \(view only\)": "admins see no cases",
          r"\b10[- ]step|\bten-step": "12 steps", r"within (one|an) hour": "detection is faster now", r"(?<!> )\bR1\b(?! --)": "phases are P1-P3", r"[Mm]alkhana": "left out on instruction",
          r"\bP4\b|\bB8\b|[Pp]hase 4": "three phases now (ADR-014)", r"PIN each time|day and night": "lighter signing; no night room (ADR-014)",
          r"FR-(LAB-0[1-6]|ITEM-0[78]|WF-15|DASH-05|RET-01)\b": "dropped requirement (ADR-014)"}
negated = re.compile(r"[Nn]o SMS|not tamper-proof|never (use|call it|claim)|[Oo]ut of scope", re.I)
for p in docs:
    if p.startswith(may_quote): continue
    for n, line in enumerate(read(p).splitlines(), 1):
        for pat, why in banned.items():
            if re.search(pat, line) and not negated.search(line): bad.append(f"{p}:{n}: {why}: {line.strip()[:80]}")

# 5. Links between documents resolve
for p in docs:
    for target in re.findall(r"\]\(([^)#\s]+)(?:#[^)]*)?\)", read(p)):
        if "://" not in target and not os.path.exists(os.path.join(os.path.dirname(p), target)): bad.append(f"{p}: broken link {target}")

# 6. phases/: every requirement is in a module file of its SRS phase, and in the same module as build-phases.md
PDIR = {"P1": "phases/P1-mvp", "P2": "phases/P2-court-and-pilot", "P3": "phases/P3-retention"}
where = {}
for d in PDIR.values():
    for f in glob.glob(f"{d}/M*.md"):
        for i in set(re.findall(r"(?:FR|NFR)-[A-Z]+-\d+", read(f))):
            where.setdefault(i, set()).add((d, os.path.basename(f).split("-")[0]))
bp = {}
for line in read("docs/05-delivery/build-phases.md").splitlines():
    mm = re.search(r"\| (M\d+) [^|]+\|", line)
    if mm:
        for i in re.findall(r"(?:FR|NFR)-[A-Z]+-\d+", line.split("|")[-2]): bp[i] = mm.group(1)
for i, p in req.items():
    locs = where.get(i, set())
    if len(locs) != 1: bad.append(f"phases/: {i} is in {len(locs)} modules, expected 1"); continue
    d, mod = next(iter(locs))
    if PDIR.get(p) != d: bad.append(f"phases/: {i} is in {d}, but the SRS says {p}")
    if bp.get(i) != mod: bad.append(f"phases/: {i} is in {mod}, but build-phases.md puts it in {bp.get(i)}")
bad += [f"phases/: {i} is not in the SRS" for i in where if i not in req]

# 7. No text that a court sees claims more than the approved description (FR-CRT-04, G-08). The package, certificate
#    and verifier texts, the pages and the guide for courts: no wording excuses a line here. Comments are not seen.
#    limit: a claim split by code (two strings joined with +) is not found.
CLAIMS = re.compile(r"tamper[\s-]*proof|block[\s-]*chain|(?:cannot|can\s+not)\s+be\s+(?:changed|altered|tampered\s+with)"
                    r"|immutable|unalterable|impossible\s+to\s+alter", re.I)


def blanked(text, pattern):
    """text with every match of pattern removed, the line numbers kept."""
    return re.sub(pattern, lambda m: "\n" * m.group().count("\n"), text)


guide = "docs/07-product/user-guide.md"
court = {}  # path -> (first line number, text)
for p in glob.glob("server/internal/courtpkg/*.go") + glob.glob("server/cmd/cms-verify/*.go") + \
        glob.glob("web/src/*.ts") + glob.glob("web/src/*.tsx"):
    if not re.search(r"_test\.go$|\.test\.tsx?$", p):
        court[p] = (1, blanked(blanked(read(p), r"(?ms)^[ \t]*\{?/\*.*?\*/\}?"), r"(?m)^[ \t]*//.*$"))
section = re.search(r"(?ms)^## 8\. .*?(?=^## |\Z)", read(guide))
if section: court[guide] = (read(guide)[:section.start()].count("\n") + 1, section.group())
else: bad.append(f"{guide}: section 8, for courts, is not there")
for p, (first, text) in court.items():
    for m in CLAIMS.finditer(text):
        claim = " ".join(m.group().split())
        bad.append(f"{p}:{first + text[:m.start()].count(chr(10))}: over-claim in a text a court sees: {claim}")

print(f"{len(req)} requirements, {len(gaps)} gaps, {len(docs)} documents and {len(court)} court texts checked")
print("\n".join(f"  FAIL {b}" for b in bad) or "  all checks pass")
sys.exit(bool(bad))
