#!/usr/bin/env python3
"""Makes the validation record of this system (FR-LAB-07, ADR-039). Standard library only.

    make validation-record                              the whole record, of a clean commit
    python3 tools/validation_record.py run DIR          runs the tests and keeps their results in DIR
    python3 tools/validation_record.py record DIR       writes DIR/validation-record.html from them

`run --draft` allows uncommitted changes, and `run --go ./internal/x` runs only those Go packages. Both make a
record marked DRAFT. `record` ends with code 1 when a test failed, was skipped or was not run.
It refuses results of another commit, and result files that changed after the run.

What it does not protect: run.json, which holds the commit, the end codes and the fingerprints of the result files.
The tool cannot tell whether run.json was changed, or whether it was written without a run. The record prints the
SHA-256 of run.json, so that the signed paper shows which one it was made from.
"""
import argparse, collections, datetime, glob, hashlib, html, json, os, platform, re, shutil, subprocess, sys

HAND = "tools/validation_by_hand.json"
# Test scripts that are not Go or web tests, each with the requirements it proves. Each counts as one test.
SCRIPTS = {"tools/check_gaps.py": [], "tools/check_gaps_test.py": ["FR-CRT-04"],
           "tools/validation_record_test.py": ["FR-LAB-07"]}
# The two Go tests that are not in a normal run, by their build tag: the test, and the variable that says where its
# lines go. Each runs alone, because it takes the addresses of the demo and the load is measured.
ALONE = {"acceptance": ("TestAcceptance", "CMS_ACCEPTANCE_OUT", "acceptance.txt"),
         "loadtest": ("TestLoad", "LOAD_OUT", "load-test.txt")}
# A kind of entry in the hand-kept file, and the words the record prints for it.
KINDS = {"trial": "Tried by hand", "reading": "Checked by reading", "open": "Not yet done", "not_built": "Not built"}
REQUIREMENT = re.compile(r"^\| ((?:FR|NFR)-[A-Z]+-\d+) \| (.+) \| (P\d) \| ([^|]+) \|$", re.M)
# TestX_FR_AUD_13, TestX_FR_AUD_12_NFR_SEC_02 and TestX_FR_SIG_04_05.
IN_NAME = re.compile(r"_(N?FR)_([A-Z]+)((?:_\d+(?![^_]))+)")
IST = datetime.timezone(datetime.timedelta(hours=5, minutes=30))


def read(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def sha256(path):
    with open(path, "rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def out(root, *command):
    return subprocess.run(command, cwd=root, check=True, capture_output=True, text=True).stdout.strip()


def commit_of(root):
    """The commit of the folder, and whether there are changes that are not in it."""
    return out(root, "git", "rev-parse", "HEAD"), bool(out(root, "git", "status", "--porcelain"))


def tracked(root, pattern):
    return [p for p in out(root, "git", "ls-files", "--cached", "--others", "--exclude-standard").splitlines()
            if re.search(pattern, p)]


# ---- run


def postgres_version(url):
    psql = shutil.which("psql") or max(glob.glob("/usr/lib/postgresql/*/bin/psql"), default=None)
    if not (url and psql):
        return "not recorded"
    answer = subprocess.run([psql, url, "-XtAc", "show server_version"], capture_output=True, text=True)
    return answer.stdout.strip() if answer.returncode == 0 else "not recorded"


def run(root, folder, packages=None, draft=False):
    """Runs every test and keeps what each run said, with the commit they ran on."""
    commit, dirty = commit_of(root)
    draft = draft or bool(packages)
    if dirty and not draft:
        sys.exit("validation record: there are changes that are not committed. Commit them, or use --draft.")
    folder = os.path.abspath(folder)
    if os.path.isdir(folder) and os.listdir(folder):
        sys.exit(f"validation record: {folder} is not empty. Results are never written over.")
    os.makedirs(folder, exist_ok=True)
    codes = {}
    if not draft:
        os.environ["CMS_PERF_BLOCKS"] = "100000"  # the full size of NFR-PERF-02

    def keep(name, result_file, command, cwd, errors=subprocess.STDOUT):
        print("running:", " ".join(command), flush=True)
        with open(os.path.join(folder, result_file), "w", encoding="utf-8") as f:
            codes[name] = subprocess.run(command, cwd=cwd, stdout=f, stderr=errors).returncode

    keep("go", "go.jsonl", ["go", "test", "-json", "-count=1", "-timeout=60m", *(packages or ["./..."])],
         os.path.join(root, "server"), errors=None)
    if not packages:  # the web pages are built by the Makefile
        for tag, (test, variable, lines) in ALONE.items():
            os.environ[variable] = os.path.join(folder, lines)
            keep("go " + tag, f"go-{tag}.jsonl", ["go", "test", "-json", "-tags", tag, "-run", test, "-count=1",
                                                  "-timeout=120m", "./internal/demo"],
                 os.path.join(root, "server"), errors=None)
    keep("web", "web.log", ["npx", "--no-install", "vitest", "run", "--reporter=default", "--reporter=json",
                            "--outputFile=" + os.path.join(folder, "web.json")], os.path.join(root, "web"))
    for script in SCRIPTS:
        keep(script, os.path.basename(script) + ".log", [sys.executable, script], root)

    after, dirty_after = commit_of(root)
    if after != commit or (dirty_after and not draft):
        sys.exit("validation record: the files changed while the tests ran. Run again.")
    files = {n: sha256(os.path.join(folder, n)) for n in sorted(os.listdir(folder))}
    about = {"commit": commit, "draft": draft, "packages": packages or [], "codes": codes, "files": files,
             "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
             "computer": platform.platform(), "go": out(root, "go", "version"), "node": out(root, "node", "--version"),
             "postgresql": postgres_version(os.environ.get("CMS_TEST_DB_URL")),
             "perf_blocks": os.environ.get("CMS_PERF_BLOCKS", "")}
    with open(os.path.join(folder, "run.json"), "w", encoding="utf-8") as f:
        json.dump(about, f, indent=1)
    print(f"results kept in {folder}")


# ---- results

Test = collections.namedtuple("Test", "kind where name result ids")  # result: passed, failed, skipped, not run


def load_run(root, folder):
    """run.json, after checking that the results are of this commit and unchanged."""
    about = json.loads(read(os.path.join(folder, "run.json")))
    commit, dirty = commit_of(root)
    if about["commit"] != commit:
        sys.exit(f"validation record: refused. The results are of commit {about['commit']}, the files of {commit}.")
    if dirty and not about["draft"]:
        sys.exit("validation record: refused. There are changes that are not committed.")
    for name, digest in about["files"].items():
        if sha256(os.path.join(folder, name)) != digest:
            sys.exit(f"validation record: refused. {name} changed after the run.")
    needed = {"go.jsonl", "web.log", *(os.path.basename(s) + ".log" for s in SCRIPTS)}
    if needed - set(about["files"]):
        sys.exit(f"validation record: refused. The run has no {', '.join(sorted(needed - set(about['files'])))}.")
    return about


def ids_in_name(name):
    return sorted({f"{kind}-{group}-{int(n):02d}" for kind, group, numbers in IN_NAME.findall(name)
                   for n in numbers.strip("_").split("_")})


def go_tests(root, folder, files=("go.jsonl",)):
    """Every Go test of the source with its result, and the packages that failed. files are the result files that
    run.json lists."""
    module = re.search(r"^module (\S+)", read(os.path.join(root, "server/go.mod")), re.M).group(1)
    results, skipped_parts, failed_packages = {}, set(), []
    worst = ["passed", "skipped", "failed"].index
    for name in sorted(n for n in files if n.endswith(".jsonl")):
        for line in read(os.path.join(folder, name)).split("\n"):
            if not line.startswith("{"):
                continue  # what the compiler says is not JSON; the package then fails or has no results
            event = json.loads(line)
            action, package, test = event.get("Action"), event.get("Package"), event.get("Test")
            if action not in ("pass", "fail", "skip"):
                continue
            if not test:
                if action == "fail":
                    failed_packages.append(package)
            elif "/" in test:
                if action == "skip":
                    skipped_parts.add((package, test.split("/")[0]))
            else:  # one name can be that of two tests: one of the package and one of its _test package
                result = {"pass": "passed", "fail": "failed", "skip": "skipped"}[action]
                results[package, test] = max(result, results.get((package, test), "passed"), key=worst)
    tests = []
    for path in tracked(root, r"^server/.*_test\.go$"):
        if "/testdata/" in path:
            continue
        where = os.path.dirname(os.path.relpath(path, "server"))
        package = f"{module}/{where}" if where else module
        for name in re.findall(r"^func (Test\w*)\(\w+ \*testing\.T\)", read(os.path.join(root, path)), re.M):
            result = results.get((package, name), "not run")
            if result == "passed" and (package, name) in skipped_parts:
                result = "skipped"
            tests.append(Test("Go", where, name, result, ids_in_name(name)))
    return tests, failed_packages


def web_tests(root, folder, files):
    """Every web test of the report with its result. A test file that the report lacks is one test, not run.
    files are the result files that run.json lists: a report that is not one of them is not of this run."""
    path = os.path.join(folder, "web.json")
    report = json.loads(read(path)) if "web.json" in files else {"testResults": []}
    tests, seen = [], set()
    for suite in report["testResults"]:
        where = os.path.relpath(suite["name"], os.path.abspath(root)).replace(os.sep, "/")
        seen.add(where)
        for a in suite["assertionResults"]:
            name = " > ".join([*a["ancestorTitles"], a["title"]])
            result = {"passed": "passed", "failed": "failed"}.get(a["status"], "skipped")
            tests.append(Test("web", where, name, result, sorted(set(re.findall(r"N?FR-[A-Z]+-\d+", name)))))
        if suite["status"] != "passed" and not any(a["status"] == "failed" for a in suite["assertionResults"]):
            tests.append(Test("web", where, "the test file as a whole", "failed", []))
    for where in tracked(root, r"^web/.*\.(test|spec)\.[cm]?[tj]sx?$"):
        if where not in seen:
            tests.append(Test("web", where, "the test file as a whole", "not run", []))
    return tests


def script_tests(folder, codes):
    tests = []
    for script, ids in SCRIPTS.items():
        said = read(os.path.join(folder, os.path.basename(script) + ".log"))
        result = "passed" if codes[script] == 0 else "failed"
        if result == "passed" and re.search(r"^OK \(.*(skipped|expected)|^Ran 0 tests", said, re.M):
            result = "skipped"
        tests.append(Test("script", "tools", os.path.basename(script), result, ids))
    return tests


# ---- the record


def requirements(root):
    return {i: (text, phase, check.strip()) for i, text, phase, check in
            REQUIREMENT.findall(read(os.path.join(root, "docs/01-requirements/SRS.md")))}


def by_hand(root, known):
    hand = json.loads(read(os.path.join(root, HAND)))
    for e in hand["entries"]:
        missing = [k for k in ("ids", "kind", "date", "what", "where") if not e.get(k)]
        if missing:
            sys.exit(f"{HAND}: an entry lacks {', '.join(missing)}: {e}")
        datetime.date.fromisoformat(e["date"])
        if e["kind"] not in KINDS:
            sys.exit(f"{HAND}: unknown kind {e['kind']!r}")
        for i in e["ids"]:
            if i not in known:
                sys.exit(f"{HAND}: {i} is not in the SRS")
    return hand


def verdict(tests, entries):
    """What the record says of one requirement. Nothing but passed tests with no open part reads as Passed."""
    results, kinds = {t.result for t in tests}, {e["kind"] for e in entries}
    if "failed" in results:
        return "FAILED"
    if results - {"passed"}:
        return "Not complete: a test was skipped or not run"
    if "not_built" in kinds:  # record() allows this only without tests
        return "Not built"
    if tests:
        return "Tests passed; part of the check is still open" if "open" in kinds else "Passed"
    if "open" in kinds or not kinds:
        return "Not shown: no automated test"
    return "No automated test; " + ("tried by hand" if "trial" in kinds else "checked by reading")


def open_questions(root):
    """The titles of the questions not yet answered, from REVIEW.md."""
    section = re.search(r"(?ms)^## Critical questions.*?(?=^## )", read(os.path.join(root, "REVIEW.md")))
    if not section:
        sys.exit("validation record: REVIEW.md has no section of critical questions")
    return [re.sub(r"[*`]", "", q) for q in re.findall(r"^- \[ \] \*\*(.+?)\*\*", section.group(), re.M)]


def released(root, folder):
    """The fingerprints of the released programs, only when `make release` made them from this clean commit."""
    version, sums = os.path.join(folder, "VERSION"), os.path.join(folder, "SHA256SUMS")
    if not (os.path.exists(version) and os.path.exists(sums)):
        return None
    describe = out(root, "git", "describe", "--tags", "--always", "--dirty")
    if read(version).strip() != describe or describe.endswith("-dirty"):
        return None
    return [line.split(None, 1) for line in read(sums).splitlines() if line]


def table(head, rows):
    cells = lambda tag, row: "<tr>" + "".join(f"<{tag}>{html.escape(str(c))}</{tag}>" for c in row) + "</tr>"
    return "<table><thead>" + cells("th", head) + "</thead><tbody>" + "".join(cells("td", r) for r in rows) + \
        "</tbody></table>"


def items(lines):
    return "<ul>" + "".join(f"<li>{html.escape(x)}</li>" for x in lines) + "</ul>"


STYLE = """body{font:10.5pt/1.4 sans-serif;max-width:60em;margin:2em auto;padding:0 1em}
table{border-collapse:collapse;width:100%;margin:.6em 0}
th,td{border:1px solid #444;padding:.3em .5em;text-align:left;vertical-align:top;overflow-wrap:anywhere}
thead{display:table-header-group}tr{break-inside:avoid}.draft{border:3px solid #000;padding:.6em;font-weight:bold}
.sign td{height:3em}@media print{body{margin:0;max-width:none}}"""


def record(root, folder, release=None):
    """Writes the record as one page for printing. Returns the path and the number of things that did not pass."""
    about = load_run(root, folder)
    srs = requirements(root)
    hand = by_hand(root, srs)
    go, failed_packages = go_tests(root, folder, about["files"])
    tests = go + web_tests(root, folder, about["files"]) + script_tests(folder, about["codes"])
    carrying = collections.defaultdict(list)
    for t in tests:
        for i in t.ids:
            carrying[i].append(t)
    unknown = sorted(set(carrying) - set(srs))
    notes = {i: [e for e in hand["entries"] if i in e["ids"]] for i in srs}
    stale = sorted(i for i in srs if carrying[i] and any(e["kind"] == "not_built" for e in notes[i]))
    if stale:
        sys.exit(f"{HAND}: {', '.join(stale)} is marked not built, but tests name it. Correct the file.")
    verdicts = {i: verdict(carrying[i], notes[i]) for i in srs}
    bad = [t for t in tests if t.result != "passed"]
    # A run that ended with a failure is never passed over, even when no single test says so.
    faults = [f"The run of {n} ended with code {c}." for n, c in about["codes"].items() if c]
    faults += [f"The Go package {p} failed." for p in failed_packages]

    time = datetime.datetime.fromisoformat(about["time"]).astimezone(IST)
    body = ["<h1>Validation record</h1><h2>Tamper-Evident Case Management System</h2>"]
    if about["draft"]:
        only = f" Only these Go packages were run: {', '.join(about['packages'])}." if about["packages"] else ""
        body.append(f'<p class="draft">DRAFT. Not for signature.{html.escape(only)} '
                    "A record for signature is made from a clean commit with every test run.</p>")
    body.append(table(["What", "Value"], [
        ["Version of the software (commit)", about["commit"]],
        ["Tests run on", time.strftime("%d %B %Y, %H:%M IST")],
        ["Computer of the tests", about["computer"]], ["Go", about["go"]], ["Node.js", about["node"]],
        ["PostgreSQL", about["postgresql"]],
        ["Blocks in the speed test of the full check", about["perf_blocks"] or "the small number of a normal run"],
        ["List of checks by hand, last looked through on", hand["checked"]]]))

    body.append("<h2>1. Purpose</h2><p>This record shows what was checked before the system is used for casework, "
                "and with what result (ISO/IEC 17025:2017, clause 7.11). It lists each requirement of the system, "
                "the tests that name it and their results. It also says what was not checked. "
                "A new release of the software needs a new record.</p>")
    counts = collections.Counter(t.result for t in tests)
    body.append("<h2>2. Summary</h2>")
    body.append("<p><strong>" + ("Every test that is listed here passed." if not (bad or faults) else
                                 "NOT every test passed. See section 4.") + "</strong> "
                "This alone does not mean that every requirement is shown: see the table of results.</p>")
    body.append(table(["Tests", "Number"], [["Passed", counts["passed"]], ["Failed", counts["failed"]],
                                            ["Skipped", counts["skipped"]], ["Not run", counts["not run"]],
                                            ["Of all these, naming no requirement",
                                             sum(not t.ids for t in tests)]]))
    body.append(table(["Result for the requirements", "Number"],
                      sorted(collections.Counter(verdicts.values()).items())))

    body.append("<h2>3. What was checked and what was not</h2><p>The tests run on one computer, with software "
                "tokens in the place of DSC USB tokens, test certificates, a test database and invented case data.</p>")
    body.append("<h3>Not checked</h3>" + items(hand["not_validated"]))

    body.append("<h2>4. Tests that did not pass</h2>")
    if faults:
        body.append(items(faults))
    body.append(table(["Result", "Kind", "Where", "Test", "Requirements"],
                      [[t.result, t.kind, t.where, t.name, ", ".join(t.ids)] for t in bad])
                if bad else ("" if faults else "<p>None.</p>"))
    if unknown:
        body.append("<p>Tests name these IDs, which are not in the requirements: "
                    f"{html.escape(', '.join(unknown))}.</p>")

    body.append("<h2>5. Results for each requirement</h2><p>The text and the check are as written in the "
                "requirements document (SRS). P1 is the first release, P2 is court and pilot, P3 is retention. "
                "The names of the tests are in the annex.</p>")
    rows = []
    for i, (text, phase, check) in srs.items():
        c = collections.Counter(t.result for t in carrying[i])
        numbers = ", ".join(f"{n} {r}" for r, n in sorted(c.items())) or "none"
        hand_text = " ".join(f"{KINDS[e['kind']]} ({e['date']}): {e['what']} [{e['where']}]" for e in notes[i])
        rows.append([i, phase, text.replace("`", ""), check, verdicts[i], numbers, hand_text])
    body.append(table(["ID", "Phase", "Requirement", "Check asked for", "Result", "Tests", "By hand"], rows))

    body.append("<h2>6. Known limits</h2>" + items(hand["limits"]))
    body.append("<h2>7. Open questions</h2><p>Not yet answered when this record was made. "
                "The full text is in REVIEW.md.</p>" + items(open_questions(root)))

    body.append("<h2>8. Released programs</h2>")
    sums = released(root, release or os.path.join(root, "dist"))
    if sums:
        body.append("<p>SHA-256 of the files of <code>make release</code> of this commit. "
                    "Compare them with the files that are installed.</p>" +
                    table(["SHA-256", "File"], [[d, n.removeprefix("./")] for d, n in sums]))
    else:
        body.append("<p>No release of this commit was found. Write here the SHA-256 of the file SHA256SUMS of "
                    "the release that is installed: ____________________________________________</p>")

    kept = [*about["files"].items(), ("run.json", sha256(os.path.join(folder, "run.json")))]
    body.append("<h2>9. Result files</h2><p>Keep these files with this record. The tool refuses a result file that "
                "changed after the run. The tool cannot tell whether run.json was changed, or whether the files were "
                "made without a run: its fingerprint here shows which run.json this record was made from, and the "
                "signatures answer for the rest.</p>" + table(["SHA-256", "File"], [[d, n] for n, d in kept]))

    body.append("<h2>10. Decision and signatures</h2><p>Decision (tick one):</p>"
                "<p>[&nbsp;&nbsp;] Approved for casework.<br>[&nbsp;&nbsp;] Approved for casework with the "
                "conditions written below.<br>[&nbsp;&nbsp;] Not approved.</p>"
                "<p>Conditions or remarks:</p><p>&nbsp;</p><p>&nbsp;</p>")
    body.append('<div class="sign">' + table(["Part", "Name", "Designation", "Signature", "Date"], [
        ["Ran the tests and made this record", "", "", "", ""], ["Checked this record", "", "", "", ""],
        ["Approved for use in casework (Lab Manager)", "", "", "", ""]]) + "</div>")

    body.append("<h2>Annex: tests of each requirement</h2>")
    for i in srs:
        if carrying[i]:
            body.append(f"<h3>{i}</h3>" + table(["Result", "Kind", "Where", "Test"],
                        [[t.result, t.kind, t.where, t.name] for t in carrying[i]]))

    title = ("DRAFT " if about["draft"] else "") + "Validation record " + about["commit"][:12]
    path = os.path.join(folder, "validation-record.html")
    with open(path, "w", encoding="utf-8") as f:
        f.write(f'<!doctype html>\n<html lang="en"><meta charset="utf-8"><title>{title}</title>'
                f"<style>{STYLE}</style><body>\n" + "\n".join(body) + "\n</body></html>\n")
    return path, len(bad) + len(faults)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("action", choices=["run", "record"])
    parser.add_argument("folder")
    parser.add_argument("--draft", action="store_true")
    parser.add_argument("--go", nargs="+", metavar="PACKAGE")
    args = parser.parse_args()
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    if args.action == "run":
        run(root, args.folder, args.go, args.draft)
        return 0
    path, bad = record(root, args.folder)
    print(f"written: {path}")
    if bad:
        print(f"validation record: {bad} tests or runs did not pass; they are listed in section 4", file=sys.stderr)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
