#!/usr/bin/env python3
"""F10.4 (FR-LAB-07): the validation record shows no test as passed that did not pass, and takes only the results
of the commit it describes.

Usage: python3 tools/validation_record_test.py      standard library and git only
The test names end in FR_LAB_07 by the way the record counts this whole script for that requirement.
"""
import json, os, re, shutil, subprocess, sys, tempfile, unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import validation_record as v

SRS = """| ID | The system shall | Phase | Check |
|---|---|---|---|
| FR-AAA-01 | Do <the> first thing | P1 | Test |
| FR-AAA-02 | Do the second thing | P1 | Test |
| FR-AAA-03 | Do the third thing | P1 | Test |
| FR-AAA-04 | Do the fourth thing | P2 | Load test |
| NFR-BBB-01 | Be quick | P1 | UI review |
"""
GO = """package a
func TestOne_FR_AAA_01(t *testing.T) {}
func TestTwo_FR_AAA_02(t *testing.T) {}
func TestPart_FR_AAA_03_04(t *testing.T) {}
func TestGone_FR_AAA_01_NFR_BBB_01(t *testing.T) {}
func TestMain(m *testing.M) {}
"""


def event(action, test=None):
    return json.dumps({"Action": action, "Package": "m/a", **({"Test": test} if test else {})})


class Record(unittest.TestCase):
    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root)
        self.folder = os.path.join(self.root, "validation", "r")
        self.hand = {"checked": "2026-01-02", "not_validated": ["A real token"], "limits": ["A limit"],
                     "entries": [{"ids": ["NFR-BBB-01"], "kind": "trial", "date": "2026-01-02",
                                  "what": "Looked at", "where": "REVIEW.md"}]}
        self.write("docs/01-requirements/SRS.md", SRS)
        self.write("REVIEW.md", "## Critical questions for X\n- [ ] **Q1 · Who signs?** More.\n"
                                "- [x] **Q2 · Answered.**\n\n## Next\n")
        self.write(".gitignore", "validation/\n/dist/\n")
        self.write("server/go.mod", "module m\n")
        self.write("server/a/a_test.go", GO)
        self.write("web/src/a.test.ts", "")
        self.write("web/src/b.test.ts", "")
        self.write(v.HAND, json.dumps(self.hand))
        self.git("init", "-q")
        self.commit("first")

    def write(self, path, text):
        full = os.path.join(self.root, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "w", encoding="utf-8") as f:
            f.write(text)

    def git(self, *args):
        subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t", "-c", "commit.gpgsign=false", *args],
                       cwd=self.root, check=True, capture_output=True)

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", message)

    def results(self, go=None, web="passed", codes=None, draft=False):
        """Result files as `run` leaves them, for the present commit."""
        go = [event("pass", "TestOne_FR_AAA_01"), event("skip", "TestTwo_FR_AAA_02"),
              event("skip", "TestPart_FR_AAA_03_04/one"), event("pass", "TestPart_FR_AAA_03_04")] if go is None else go
        files = {"go.jsonl": "\n".join(go) + "\n", "web.log": "",
                 "web.json": json.dumps({"testResults": [{
                     "name": os.path.join(self.root, "web/src/a.test.ts"), "status": web,
                     "assertionResults": [{"ancestorTitles": ["page (FR-AAA-01)"], "title": "shows", "status": web}]}]})}
        files.update({os.path.basename(s) + ".log": "Ran 1 test\n\nOK\n" for s in v.SCRIPTS})
        for name, text in files.items():
            self.write(f"validation/r/{name}", text)
        about = {"commit": v.commit_of(self.root)[0], "draft": draft, "packages": [],
                 "codes": {"go": 0, "web": 0, **{s: 0 for s in v.SCRIPTS}, **(codes or {})},
                 "files": {n: v.sha256(os.path.join(self.folder, n)) for n in files},
                 "time": "2026-01-02T03:04:05+00:00", "computer": "c", "go": "g", "node": "n",
                 "postgresql": "p", "perf_blocks": ""}
        self.write("validation/r/run.json", json.dumps(about))

    def make(self):
        path, bad = v.record(self.root, self.folder)
        with open(path, encoding="utf-8") as f:
            return f.read(), bad

    def row(self, page, requirement):
        return page.split(f"<tr><td>{requirement}</td>")[1].split("</tr>")[0]

    def test_skipped_and_not_run_are_never_passed_FR_LAB_07(self):
        self.results()
        page, bad = self.make()
        # TestTwo skipped, TestPart partly skipped, TestGone not run, b.test.ts not run.
        self.assertEqual(bad, 4)
        for requirement in ("FR-AAA-01", "FR-AAA-02", "FR-AAA-03", "FR-AAA-04"):
            self.assertIn("Not complete", self.row(page, requirement))
            self.assertNotIn(">Passed<", self.row(page, requirement))
        self.assertIn("1 not run, 2 passed", self.row(page, "FR-AAA-01"))
        self.assertIn("NOT every test passed", page)
        self.assertIn("web/src/b.test.ts", page)
        self.assertIn("Do &lt;the&gt; first thing", page)
        self.assertIn("Q1 · Who signs?", page)
        self.assertNotIn("Answered", page)
        self.assertNotIn("DRAFT", page)

    def test_results_of_the_tests_FR_LAB_07(self):
        go = [event("pass", n) for n in ("TestOne_FR_AAA_01", "TestPart_FR_AAA_03_04",
                                         "TestGone_FR_AAA_01_NFR_BBB_01")]
        os.remove(os.path.join(self.root, "web/src/b.test.ts"))
        self.commit("one web file")
        self.results(go=go + [event("fail", "TestTwo_FR_AAA_02"), event("fail")], codes={"go": 1})
        page, bad = self.make()
        self.assertIn(">Passed<", self.row(page, "FR-AAA-01"))
        self.assertIn(">FAILED<", self.row(page, "FR-AAA-02"))
        self.assertIn(">Passed<", self.row(page, "FR-AAA-04"))  # the second number of TestPart_FR_AAA_03_04
        self.assertIn("The run of go ended with code 1.", page)
        self.assertIn("The Go package m/a failed.", page)
        self.assertEqual(bad, 3)

    def test_a_test_that_runs_on_its_own_counts_from_its_own_result_file_FR_LAB_07(self):
        self.results()
        with open(os.path.join(self.folder, "go.jsonl"), encoding="utf-8") as f:
            self.assertNotIn("TestGone", f.read())
        gone = event("pass", "TestGone_FR_AAA_01_NFR_BBB_01") + "\n"
        self.write("validation/r/go-acceptance.jsonl", gone)
        page, bad = self.make()
        self.assertIn("Not complete", self.row(page, "FR-AAA-01"))  # run.json does not list the file
        self.assertEqual(bad, 4)
        about = json.loads(v.read(os.path.join(self.folder, "run.json")))
        about["files"]["go-acceptance.jsonl"] = v.sha256(os.path.join(self.folder, "go-acceptance.jsonl"))
        self.write("validation/r/run.json", json.dumps(about))
        page, bad = self.make()
        self.assertIn(">Passed<", self.row(page, "FR-AAA-01"))
        self.assertEqual(bad, 3)
        self.write("validation/r/go-acceptance.jsonl", gone.replace("pass", "fail"))
        about["files"]["go-acceptance.jsonl"] = v.sha256(os.path.join(self.folder, "go-acceptance.jsonl"))
        self.write("validation/r/run.json", json.dumps(about))
        self.assertIn(">FAILED<", self.row(self.make()[0], "FR-AAA-01"))

    def test_an_open_part_is_not_passed_FR_LAB_07(self):
        self.hand["entries"] += [{"ids": ["FR-AAA-01"], "kind": "open", "date": "2026-01-02", "what": "w", "where": "x"}]
        self.write(v.HAND, json.dumps(self.hand))
        self.commit("open")
        self.results()
        passed = [v.Test("Go", "a", "T", "passed", ["FR-AAA-01"])]
        self.assertEqual(v.verdict(passed, self.hand["entries"][1:]), "Tests passed; part of the check is still open")
        self.assertEqual(v.verdict([], []), "Not shown: no automated test")
        self.assertEqual(v.verdict([], self.hand["entries"][:1]), "No automated test; tried by hand")
        self.assertEqual(v.verdict(passed, [{"kind": "not_built"}]), "Not built")

    def test_results_of_another_commit_are_refused_FR_LAB_07(self):
        self.results()
        self.write("server/a/b.go", "package a\n")
        self.commit("second")
        with self.assertRaisesRegex(SystemExit, "refused.*commit"):
            self.make()

    def test_a_changed_result_file_or_source_is_refused_FR_LAB_07(self):
        self.results()
        self.write("validation/r/go.jsonl", event("pass", "TestTwo_FR_AAA_02"))
        with self.assertRaisesRegex(SystemExit, "go.jsonl changed"):
            self.make()
        self.results()
        self.write("server/a/a_test.go", GO + "// more\n")
        with self.assertRaisesRegex(SystemExit, "not committed"):
            self.make()
        with self.assertRaisesRegex(SystemExit, "not committed"):
            v.run(self.root, os.path.join(self.root, "validation", "new"))

    def test_the_record_prints_the_fingerprint_of_run_json_and_says_what_it_does_not_show_FR_LAB_07(self):
        self.results()
        page, _ = self.make()
        section = page.split("9. Result files")[1].split("10. Decision")[0]
        self.assertIn(f"<tr><td>{v.sha256(os.path.join(self.folder, 'run.json'))}</td><td>run.json</td></tr>", section)
        self.assertIn("The tool cannot tell whether run.json was changed", section)

    def test_web_results_that_the_run_did_not_list_are_not_believed_FR_LAB_07(self):
        self.results()
        about = json.loads(v.read(os.path.join(self.folder, "run.json")))
        del about["files"]["web.json"]  # the web run wrote none; the file on the disk is from elsewhere
        self.write("validation/r/run.json", json.dumps(about))
        page, _ = self.make()
        self.assertNotIn("page (FR-AAA-01)", page)
        self.assertIn("<tr><td>not run</td><td>web</td><td>web/src/a.test.ts</td>", page)

    def test_the_worst_result_of_tests_with_one_name_counts_FR_LAB_07(self):
        # A package and its _test package may each have a test of one name.
        self.write("server/a/x_test.go", "package a_test\nfunc TestOne_FR_AAA_01(t *testing.T) {}\n")
        self.commit("the same name twice")
        for first, second, worst in (("skip", "pass", "skipped"), ("fail", "pass", "failed"),
                                     ("fail", "skip", "failed"), ("pass", "skip", "skipped")):
            shutil.rmtree(self.folder, ignore_errors=True)
            self.results(go=[event(first, "TestOne_FR_AAA_01"), event(second, "TestOne_FR_AAA_01")])
            tests, _ = v.go_tests(self.root, self.folder)
            self.assertEqual({t.result for t in tests if t.name == "TestOne_FR_AAA_01"}, {worst}, (first, second))

    def test_a_draft_is_marked_FR_LAB_07(self):
        self.results(draft=True)
        self.assertIn("DRAFT. Not for signature.", self.make()[0])

    def test_fingerprints_only_of_a_release_of_this_commit_FR_LAB_07(self):
        self.write("dist/VERSION", "0000000\n")
        self.write("dist/SHA256SUMS", "ab12  ./cms-server\n")
        self.results()
        self.assertIn("No release of this commit", self.make()[0])
        self.write("dist/VERSION", v.out(self.root, "git", "describe", "--tags", "--always", "--dirty") + "\n")
        self.assertIn("<td>ab12</td><td>cms-server</td>", self.make()[0])

    def test_not_built_with_tests_is_refused_FR_LAB_07(self):
        self.hand["entries"][0].update(ids=["FR-AAA-01"], kind="not_built")
        self.write(v.HAND, json.dumps(self.hand))
        self.commit("stale")
        self.results()
        with self.assertRaisesRegex(SystemExit, "FR-AAA-01 is marked not built"):
            self.make()

    def test_the_file_of_checks_by_hand_names_known_requirements_FR_LAB_07(self):
        self.hand["entries"][0]["ids"] = ["FR-ZZZ-09"]
        self.write(v.HAND, json.dumps(self.hand))
        self.commit("unknown")
        self.results()
        with self.assertRaisesRegex(SystemExit, "not in the SRS"):
            self.make()


class TheRepository(unittest.TestCase):
    def test_the_real_file_of_checks_by_hand_is_sound_FR_LAB_07(self):
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        known = v.requirements(root)
        self.assertGreater(len(known), 90)
        v.by_hand(root, known)

    def test_a_check_by_UI_test_is_carried_by_a_web_test_of_the_page_FR_LAB_07(self):
        """Without it the record can say "Passed" from the server's tests alone, while no page was tested."""
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        named = set()
        for path in v.tracked(root, r"^web/.*\.(test|spec)\.[cm]?[tj]sx?$"):
            for title in re.findall(r'\b(?:describe|it|test)\("([^"]*)"', v.read(os.path.join(root, path))):
                named.update(re.findall(r"N?FR-[A-Z]+-\d+", title))
        for i, (_, _, check) in v.requirements(root).items():
            if check == "UI test":
                self.assertIn(i, named, f"{i} asks for a UI test, and no web test names it")

    def test_every_id_in_the_name_of_a_go_test_is_a_requirement_FR_LAB_07(self):
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        known, unknown = v.requirements(root), []
        for path in v.tracked(root, r"_test\.go$"):
            for name in re.findall(r"^func (Test\w+)", v.read(os.path.join(root, path)), re.M):
                unknown += [f"{path}: {name}: {i}" for i in v.ids_in_name(name) if i not in known]
        self.assertEqual(unknown, [])


if __name__ == "__main__":
    unittest.main()
