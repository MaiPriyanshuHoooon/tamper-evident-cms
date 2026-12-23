#!/usr/bin/env python3
"""F8.5 (FR-CRT-04, gap G-08): tools/check_gaps.py finds an over-claim in every text that a court sees.

Usage: python3 tools/check_gaps_test.py      standard library only

INTERFACE UNDER TEST
  python3 tools/check_gaps.py, run from a copy of the repository: exit 1 and a FAIL line that names the file.
  The texts a court sees:
    server/internal/courtpkg/*.go and server/cmd/cms-verify/*.go (not *_test.go, not testdata): the package, the
      certificate and the verifier's output. Comment lines are not text anyone sees.
    docs/07-product/user-guide.md, section 8
    web/src/*.ts and *.tsx (not *.test.*), comment lines excepted
  Over-claims (any case of letters, also when a line break falls inside the words): tamper-proof / tamperproof /
  tamper proof, blockchain, cannot be changed / altered / tampered with, immutable, unalterable, impossible to
  alter. In these files no wording excuses a line: the documents that quote a word in order to forbid it are not
  among them.
"""
import os, shutil, subprocess, sys, tempfile, unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CLAIMS = ["tamper-proof", "Tamperproof", "tamper proof", "secured by Blockchain", "cannot be changed",
          "Cannot be altered", "cannot be tampered with", "immutable", "unalterable", "impossible to alter"]
GUIDE = "docs/07-product/user-guide.md"


class CheckGaps(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp()
        cls.copy = os.path.join(cls.tmp, "repo")
        shutil.copytree(ROOT, cls.copy, symlinks=True,
                        ignore=shutil.ignore_patterns(".git", ".claude", "node_modules", "dist", "graphify-out"))

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp)

    def run_check(self):
        p = subprocess.run([sys.executable, os.path.join(self.copy, "tools", "check_gaps.py")],
                           capture_output=True, text=True)
        return p.returncode, p.stdout + p.stderr

    def with_text(self, path, change):
        """Runs the check with the file changed by change(old text), then puts the file back."""
        full = os.path.join(self.copy, path)
        old = None
        if os.path.exists(full):
            with open(full, encoding="utf-8") as f:
                old = f.read()
        with open(full, "w", encoding="utf-8") as f:
            f.write(change(old or ""))
        try:
            return self.run_check()
        finally:
            if old is None:
                os.remove(full)
            else:
                with open(full, "w", encoding="utf-8") as f:
                    f.write(old)

    def found(self, path, change, what):
        code, out = self.with_text(path, change)
        self.assertEqual(code, 1, f"{what} in {path} was not found:\n{out}")
        self.assertTrue(any("FAIL" in line and path in line for line in out.splitlines()),
                        f"{what}: no FAIL line names {path}:\n{out}")

    def section8(self, text):
        def change(old):
            self.assertIn("\n## 9.", old)
            return old.replace("\n## 9.", f"\n{text}\n\n## 9.", 1)
        return change

    def test_the_repository_as_it_is_passes(self):
        code, out = self.run_check()
        self.assertEqual(code, 0, out)

    def test_every_claim_is_found_in_a_package_text(self):
        for claim in CLAIMS:
            with self.subTest(claim=claim):
                self.found("server/internal/courtpkg/text.go",
                           lambda old: old + f'\nconst zzClaim = "The record is {claim}."\n', claim)

    def test_every_claim_is_found_in_the_user_guide_for_courts(self):
        for claim in CLAIMS:
            with self.subTest(claim=claim):
                self.found(GUIDE, self.section8(f"The record is {claim}."), claim)

    def test_every_court_text_is_read(self):
        for path, line in {
            "server/internal/courtpkg/zz_new.go": 'package courtpkg\n\nconst zz = "It is tamper-proof."\n',
            "server/cmd/cms-verify/zz_new.go": 'package main\n\nconst zz = "PASS: the file is immutable"\n',
            "web/src/zz_new.tsx": "export const Zz = () => <p>This record cannot be changed.</p>;\n",
            "web/src/zz_new.ts": 'export const zz = "Blockchain secured";\n',
        }.items():
            with self.subTest(path=path):
                self.found(path, lambda old, line=line: line, "a claim")

    def test_a_claim_over_two_lines_is_found(self):
        self.found("server/internal/courtpkg/text.go",
                   lambda old: old + "\nconst zzClaim = `A record here cannot be\nchanged by anyone.`\n", "a split claim")
        self.found(GUIDE, self.section8("A record here cannot be\naltered by anyone."), "a split claim")

    def test_no_wording_excuses_a_court_text(self):
        for line in ["Never use any other word: the record is tamper-proof.",
                     "This is out of scope of doubt; the record is tamper-proof."]:
            with self.subTest(line=line):
                self.found(GUIDE, self.section8(line), "an excused claim")

    def test_comments_and_tests_are_not_texts_a_court_sees(self):
        for path, text in {
            "server/internal/courtpkg/zz_new_test.go": 'package courtpkg\n\nconst zz = "tamper-proof"\n',
            "server/internal/courtpkg/zz_new.go": "package courtpkg\n\n// Never write tamper-proof or blockchain.\n",
            "web/src/zz_new.test.tsx": 'export const zz = "blockchain";\n',
            "web/src/zz_new.tsx": "/** The number cannot be changed. */\n// not immutable\nexport const zz = 1;\n",
        }.items():
            with self.subTest(path=path):
                code, out = self.with_text(path, lambda old, text=text: text)
                self.assertEqual(code, 0, out)


if __name__ == "__main__":
    unittest.main()
