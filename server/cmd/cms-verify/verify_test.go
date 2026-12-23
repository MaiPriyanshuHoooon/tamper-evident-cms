package main

// F8.7 (FR-VER-01, FR-CRT-05; gap S-33; SDS §1, §11): cms-verify, the offline verifier.
//
// INTERFACE UNDER TEST
//
//	cms-verify -auditor <hex> -root <hex> [-root <hex>] [-crl <file>] <package.zip or folder>
//	func run(args []string, stdout, stderr io.Writer) int      // main is os.Exit(run(os.Args[1:], ...))
//
//	-auditor  SHA-256 of the Auditor's public key (DER, SubjectPublicKeyInfo), from the paper signed at
//	          installation. -root: SHA-256 of a CCA root certificate (DER). Both are required. No key or root
//	          of the package is trusted unless it has the digest given.
//	-crl      a newer revocation list (DER) that the person checking got; it is used with those of the package.
//	Output    one line for each check, "PASS: ..." or "FAIL: <file of the package>: ..." in plain words; every
//	          fault is listed, not only the first. The last line is "RESULT: PASSED" or "RESULT: FAILED".
//	          Text from the package is printed without control characters.
//	Exit      0 passed; 1 a check failed; 2 the check could not be made (wrong use, not a package).
//	Signatures are checked as at the time of saving (FR-SIG-02), by the server's own code. The clock of the
//	PC decides nothing.
//
// The packages are real exports (courtpkg.Export); the format is described in
// internal/courtpkg/testdata/courttest/package.go.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// fixture is one exported package of case A and what a person holds on paper.
type fixture struct {
	s       *courttest.Site
	f       courttest.Files
	codes   [][32]byte // the whole ledger
	auditor string
	root    string
	last    string // the last block of the case, "000010.json"
}

func export(t *testing.T) fixture {
	t.Helper()
	return fixtureOf(t, courttest.New(t))
}

func fixtureOf(t *testing.T, s *courttest.Site) fixture {
	t.Helper()
	f := courttest.Unzip(t, s.Export(t, courttest.CaseA))
	blocks := f.Names("blocks/")
	return fixture{s: s, f: f, codes: s.Codes(t), auditor: courttest.Fingerprint(t, s.Key), root: rootOf(t, s),
		last: strings.TrimPrefix(blocks[len(blocks)-1], "blocks/")}
}

// rootOf is the SHA-256 of the root certificate that the signatures end in.
func rootOf(t *testing.T, s *courttest.Site) string {
	t.Helper()
	sig := s.PKI.Sign(audittest.IO.Cert, audittest.IO.ID, []byte("x"))
	der, err := base64.StdEncoding.DecodeString(sig.Certs[len(sig.Certs)-1])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

func verify(args ...string) (int, string) {
	var out bytes.Buffer
	code := run(args, &out, &out)
	return code, out.String()
}

func (x fixture) check(path string, more ...string) (int, string) {
	return verify(append(append([]string{"-auditor", x.auditor, "-root", x.root}, more...), path)...)
}

func passed(t *testing.T, code int, out, what string) {
	t.Helper()
	if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), "RESULT: PASSED") || strings.Contains(out, "FAIL") ||
		strings.Count(out, "PASS: ") < 4 {
		t.Errorf("%s: exit %d, want a pass:\n%s", what, code, out)
	}
}

// failLine tells whether one FAIL line holds every one of parts.
func failLine(out string, parts ...string) bool {
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "FAIL: ") {
			continue
		}
		all := true
		for _, p := range parts {
			all = all && strings.Contains(strings.ToLower(line), strings.ToLower(p))
		}
		if all {
			return true
		}
	}
	return false
}

func failed(t *testing.T, code int, out, what string, parts ...string) {
	t.Helper()
	if code != 1 || !strings.HasSuffix(strings.TrimSpace(out), "RESULT: FAILED") || !failLine(out, parts...) {
		t.Errorf("%s: exit %d, want 1 and a FAIL line with %q:\n%s", what, code, parts, out)
	}
}

func (x fixture) fails(t *testing.T, what string, change func(courttest.Files), parts ...string) {
	t.Helper()
	f := x.f.Clone()
	change(f)
	code, out := x.check(f.Folder(t))
	failed(t, code, out, what, parts...)
}

func TestVerify_AnHonestPackagePassesAsZipAndAsFolder_FR_VER_01(t *testing.T) {
	x := export(t)
	// The Lab Manager's certificate has since ended (FR-SIG-02): the fixture's is valid for one hour of 2026-12-15.
	for what, path := range map[string]string{"folder": x.f.Folder(t), "zip": x.f.Zip(t)} {
		code, out := x.check(path)
		passed(t, code, out, what)
	}
	// What the export writes is taken as it is.
	p := filepath.Join(t.TempDir(), "case.zip")
	if err := os.WriteFile(p, x.s.Export(t, courttest.CaseA), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := x.check(p)
	passed(t, code, out, "the export itself")
}

func TestVerify_APackageWithIncidentsAndHoldBlocksPasses_FR_ALR_05(t *testing.T) {
	s := courttest.New(t)
	s.Release(t, s.Hold(t, courttest.CaseA))
	x := fixtureOf(t, s)
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "a case that was held")
	x.fails(t, "an incident taken out of the statement", func(f courttest.Files) {
		v := f.Object(t, "statement.json")
		v["incidents"] = []any{}
		f["statement.json"] = courttest.Canon(t, v)
	}, "statement")
	x.fails(t, "an incident taken out of the print", func(f courttest.Files) {
		f["incidents.txt"] = []byte("No incidents.\n")
	}, "incidents.txt")
}

// The exit test of M8: a package with one block taken away fails, whichever block, the last included.
func TestVerify_ABlockTakenAwayAnywhereFails_FR_CRT_05(t *testing.T) {
	x := export(t)
	blocks := x.f.Names("blocks/")
	for _, name := range blocks {
		x.fails(t, name+" removed", func(f courttest.Files) { delete(f, name) }, name)
		// Removed with everything that speaks of it, as a forger without the Auditor's key would.
		x.fails(t, name+" removed with its receipt and proof", func(f courttest.Files) {
			base := strings.TrimSuffix(strings.TrimPrefix(name, "blocks/"), ".json")
			e, err := ledger.ParseEnvelope(f[name])
			if err != nil {
				t.Fatal(err)
			}
			delete(f, name)
			delete(f, "receipts/"+base+".json")
			delete(f, "receipts/"+base+".sig")
			p := f.Object(t, "proofs.json")
			var kept []any
			for _, raw := range p["blocks"].([]any) {
				if fmt.Sprint(raw.(map[string]any)["n"]) != fmt.Sprint(e.N) {
					kept = append(kept, raw)
				}
			}
			p["blocks"] = kept
			f["proofs.json"] = courttest.Canon(t, p)
		}, "blocks/")
	}
	// The last block gone and the count lowered, signed by a key that is not the Auditor's.
	forger := audittest.NewECDSA(t)
	x.fails(t, "a shorter case signed by another key", func(f courttest.Files) {
		delete(f, "blocks/"+x.last)
		delete(f, "receipts/"+x.last)
		delete(f, "receipts/"+strings.TrimSuffix(x.last, ".json")+".sig")
		f.Restate(t, forger, func(s map[string]any) { s["count"] = len(blocks) - 1 })
	}, "statement.sig")
}

func TestVerify_ABlockChangedAddedOrMovedFails_FR_VER_01(t *testing.T) {
	x := export(t)
	blocks := x.f.Names("blocks/")
	one, two := blocks[1], blocks[2]
	x.fails(t, "one byte changed", func(f courttest.Files) {
		f[one] = bytes.Replace(f[one], []byte("u-lm"), []byte("u-lx"), 1)
	}, one)
	extra := fmt.Sprintf("blocks/%06d.json", len(blocks)+1)
	x.fails(t, "a block added", func(f courttest.Files) { f[extra] = bytes.Clone(f[blocks[0]]) }, extra)
	x.fails(t, "two blocks changed places", func(f courttest.Files) { f[one], f[two] = f[two], f[one] }, one)
	var otherCase []byte
	for _, b := range x.s.Chain.Blocks {
		if b.CaseRef == courttest.CaseB && b.CaseSeq == 2 {
			otherCase = b.Envelope
		}
	}
	x.fails(t, "a block of another case in its place", func(f courttest.Files) { f[one] = otherCase }, one)
	// The statement and checkpoint of another export, for another case, are genuine and still do not fit.
	b := courttest.Unzip(t, x.s.Export(t, courttest.CaseB))
	x.fails(t, "the statement of another case", func(f courttest.Files) {
		f["statement.json"], f["statement.sig"] = b["statement.json"], b["statement.sig"]
	}, "blocks/")
	x.fails(t, "a receipt of another case", func(f courttest.Files) {
		f["receipts/000002.json"], f["receipts/000002.sig"] = b["receipts/000002.json"], b["receipts/000002.sig"]
	}, "receipts/000002")
}

func TestVerify_FalseReceiptCountRootProofOrCheckpointFails_FR_VER_01(t *testing.T) {
	x := export(t)
	key, forger := x.s.Key, audittest.NewECDSA(t)
	count := len(x.f.Names("blocks/"))
	flip := func(b []byte) []byte { b[len(b)-1] ^= 1; return b }

	x.fails(t, "a receipt signature changed", func(f courttest.Files) {
		f["receipts/000002.sig"] = flip(f["receipts/000002.sig"])
	}, "receipts/000002")
	x.fails(t, "a receipt signed by another key", func(f courttest.Files) {
		f["receipts/000002.sig"] = courttest.Sign(t, forger, f["receipts/000002.json"])
	}, "receipts/000002")
	x.fails(t, "genuine receipts changed places", func(f courttest.Files) {
		for _, ext := range []string{".json", ".sig"} {
			f["receipts/000002"+ext], f["receipts/000003"+ext] = f["receipts/000003"+ext], f["receipts/000002"+ext]
		}
	}, "receipts/000002")
	for name, n := range map[string]any{"one more": count + 1, "one fewer": count - 1, "zero": 0,
		"negative": -1, "huge": int64(1<<53 - 1)} {
		start := time.Now()
		// Even the Auditor's signature does not make a count that the blocks do not have.
		x.fails(t, "count "+name, func(f courttest.Files) {
			f.Restate(t, key, func(s map[string]any) { s["count"] = n })
		}, "count")
		if d := time.Since(start); d > 30*time.Second {
			t.Errorf("count %s took %s", name, d)
		}
	}
	zeros := strings.Repeat("0", 64)
	x.fails(t, "a false case root", func(f courttest.Files) {
		f.Restate(t, key, func(s map[string]any) { s["root"] = zeros })
	}, "root")
	x.fails(t, "a false newest code", func(f courttest.Files) {
		f.Restate(t, key, func(s map[string]any) { s["code"] = zeros })
	}, "statement")
	x.fails(t, "another case in the statement", func(f courttest.Files) {
		f.Restate(t, key, func(s map[string]any) { s["case"] = courttest.CaseB })
	}, "case")
	x.fails(t, "a statement changed and not signed again", func(f courttest.Files) {
		f["statement.json"] = bytes.Replace(f["statement.json"], []byte("2026-12-15"), []byte("2026-12-14"), 1)
	}, "statement")
	for _, proof := range []string{"case_proof", "ledger_proof"} {
		x.fails(t, "a false "+proof, func(f courttest.Files) {
			p := f.Object(t, "proofs.json")
			p["blocks"].([]any)[1].(map[string]any)[proof].([]any)[0] = zeros
			f["proofs.json"] = courttest.Canon(t, p)
		}, "blocks/000002.json", "proof")
	}
	x.fails(t, "a false proof of a user block", func(f courttest.Files) {
		p := f.Object(t, "proofs.json")
		p["users"].([]any)[0].(map[string]any)["ledger_proof"].([]any)[0] = zeros
		f["proofs.json"] = courttest.Canon(t, p)
	}, "users/")
	x.fails(t, "a checkpoint changed", func(f courttest.Files) {
		v := f.Object(t, "checkpoint.json")
		v["root"] = zeros
		f["checkpoint.json"] = courttest.Canon(t, v)
	}, "checkpoint")
	x.fails(t, "a checkpoint signed by another key", func(f courttest.Files) {
		f["checkpoint.sig"] = courttest.Sign(t, forger, f["checkpoint.json"])
	}, "checkpoint")
}

// The signature, the certificate and the signer of a block are checked here too, not only taken from the
// Auditor: the package is resealed with the Auditor's key around one false block, the last signed block of the
// case (report.released by the Lab Manager).
func TestVerify_AFalseSignatureOrCertificateFailsEvenWithAReceipt_FR_VER_01(t *testing.T) {
	x := export(t)
	name := "blocks/" + x.last
	control := x.f.Clone()
	control.Reseal(t, x.s.Key, x.codes)
	code, out := x.check(control.Folder(t))
	passed(t, code, out, "control: resealed without a change")

	remake := func(change func(*ledger.Envelope)) func(courttest.Files) {
		return func(f courttest.Files) {
			e, err := ledger.ParseEnvelope(f[name])
			if err != nil {
				t.Fatal(err)
			}
			change(&e)
			b, err := ledger.NewBlock(e)
			if err != nil {
				t.Fatal(err)
			}
			f[name] = b.Envelope
			f.Reseal(t, x.s.Key, x.codes)
		}
	}
	other := x.s.PKI.Sign(audittest.LM.Cert, audittest.LM.ID, []byte("something else"))
	x.fails(t, "a signature over other words", remake(func(e *ledger.Envelope) { e.Signatures[0].Sig = other.Sig }),
		name, "signature")
	x.fails(t, "signed with another officer's certificate", remake(func(e *ledger.Envelope) {
		e.Signatures = []ledger.Signature{x.s.PKI.Sign(audittest.AN.Cert, audittest.LM.ID, e.Content)}
	}), name)
	x.fails(t, "a certificate that no root signed", remake(func(e *ledger.Envelope) {
		forged := audittest.NewPKI(t).Sign(audittest.LM.Cert, audittest.LM.ID, e.Content)
		forged.CRLs = e.Signatures[0].CRLs
		e.Signatures = []ledger.Signature{forged}
	}), name)
	x.fails(t, "saved after the certificate ended", remake(func(e *ledger.Envelope) {
		e.SavedAt = audittest.Time.Add(2 * time.Hour)
	}), name)
}

func TestVerify_ACertificateWithdrawnBeforeSigningFails_FR_VER_01(t *testing.T) {
	x := export(t)
	list := func(withdrawn time.Time) string {
		der := x.s.PKI.List(audittest.Time.Add(2*time.Hour), x.s.PKI.Revoked(audittest.LM.Cert, withdrawn))
		p := filepath.Join(t.TempDir(), "newer.crl")
		if err := os.WriteFile(p, der, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	path := x.f.Folder(t)
	code, out := x.check(path, "-crl", list(audittest.Time.Add(-30*time.Minute)))
	failed(t, code, out, "withdrawn before the signing", "blocks/", "revoked")
	code, out = x.check(path, "-crl", list(audittest.Time.Add(30*time.Minute)))
	passed(t, code, out, "withdrawn after the signing")
}

func TestVerify_AReportOrPrintThatDoesNotMatchFails_FR_VER_01(t *testing.T) {
	x := export(t)
	report := "files/" + audittest.RepSHA1
	x.fails(t, "a changed report", func(f courttest.Files) { f[report] = append(f[report], '.') }, report)
	x.fails(t, "a file no block releases", func(f courttest.Files) {
		sum := sha256.Sum256([]byte("another report"))
		f["files/"+hex.EncodeToString(sum[:])] = []byte("another report")
	}, "files/")
	x.fails(t, "a file of no part", func(f courttest.Files) { f["note.txt"] = []byte("All is well.") }, "note.txt")
	for _, name := range []string{"timeline.txt", "incidents.txt", "fingerprints.txt", "README.txt"} {
		x.fails(t, name+" changed", func(f courttest.Files) { f[name] = append(f[name], []byte("Added.\n")...) }, name)
	}
	cer, crl, user := x.f.Names("certificates/")[0], x.f.Names("crls/")[0], x.f.Names("users/")[0]
	for _, name := range []string{cer, crl, user} {
		x.fails(t, name+" changed", func(f courttest.Files) { f[name][len(f[name])/2] ^= 1 }, name)
	}
}

func TestVerify_EveryPartIsNeeded_FR_VER_01(t *testing.T) {
	x := export(t)
	for _, name := range x.f.Names("") {
		f := x.f.Clone()
		delete(f, name)
		code, out := x.check(f.Folder(t))
		if code == 0 || strings.Contains(out, "RESULT: PASSED") || !strings.Contains(out, name) {
			t.Errorf("without %s: exit %d, want a failure that names it:\n%s", name, code, out)
		}
	}
}

func TestVerify_ListsEveryFaultNotOnlyTheFirst_FR_VER_01(t *testing.T) {
	x := export(t)
	f := x.f.Clone()
	delete(f, "blocks/000002.json")
	f["receipts/000004.sig"][len(f["receipts/000004.sig"])-1] ^= 1
	f["files/"+audittest.RepSHA2] = []byte("changed")
	f["timeline.txt"] = []byte("changed")
	code, out := x.check(f.Folder(t))
	for _, name := range []string{"blocks/000002.json", "receipts/000004", "files/" + audittest.RepSHA2, "timeline.txt"} {
		failed(t, code, out, "four faults", name)
	}
}

func TestVerify_TrustsOnlyTheKeyAndRootGivenFromPaper_FR_VER_01(t *testing.T) {
	x := export(t)
	path := x.f.Folder(t)
	wrong := strings.Repeat("0", 64)

	code, out := verify("-auditor", wrong, "-root", x.root, path)
	failed(t, code, out, "another Auditor key on paper", "auditor.pem")
	code, out = verify("-auditor", x.auditor, "-root", wrong, path)
	failed(t, code, out, "another root on paper", "root")
	for name, args := range map[string][]string{
		"no trust at all": {path}, "no -auditor": {"-root", x.root, path}, "no -root": {"-auditor", x.auditor, path},
		"no package": {"-auditor", x.auditor, "-root", x.root},
		"not there":  {"-auditor", x.auditor, "-root", x.root, filepath.Join(path, "nothing")},
		"not a ZIP":  {"-auditor", x.auditor, "-root", x.root, filepath.Join(path, "README.txt")},
	} {
		if code, out := verify(args...); code != 2 || strings.Contains(out, "PASSED") {
			t.Errorf("%s: exit %d, want 2:\n%s", name, code, out)
		}
	}
	// A whole package made again by a forger, with the forger's own key inside.
	forger := audittest.NewECDSA(t)
	f := x.f.Clone()
	f.Reseal(t, forger, x.codes)
	f["auditor.pem"] = courttest.PublicPEM(t, forger)
	code, out = x.check(f.Folder(t))
	failed(t, code, out, "a forger's package", "auditor.pem")
}

func TestVerify_HostileInputIsRefused_FR_VER_01(t *testing.T) {
	x := export(t)
	report := "files/" + audittest.RepSHA1
	refused := func(t *testing.T, path, what, part string) {
		t.Helper()
		start := time.Now()
		code, out := x.check(path)
		if code == 0 || strings.Contains(out, "RESULT: PASSED") || !strings.Contains(strings.ToLower(out), strings.ToLower(part)) {
			t.Errorf("%s: exit %d, want a refusal that says %q:\n%.2000s", what, code, part, out)
		}
		if d := time.Since(start); d > time.Minute {
			t.Errorf("%s took %s", what, d)
		}
	}
	add := func(name, body string) func(*zip.Writer) {
		return func(w *zip.Writer) {
			e, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			e.Write([]byte(body))
		}
	}
	for _, name := range []string{"../escape.txt", "files/../../escape.txt", "/etc/escape.txt", `..\escape.txt`} {
		refused(t, x.f.Zip(t, add(name, "x")), name, "escape.txt")
	}
	refused(t, x.f.Zip(t, add("statement.json", "{}")), "the same name twice", "statement.json")

	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, x.f[report], 0o600); err != nil {
		t.Fatal(err)
	}
	// A link, even to a file with the right content.
	dir := x.f.Folder(t)
	link := filepath.Join(dir, filepath.FromSlash(report))
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	refused(t, dir, "a link in a folder", report)
	without := x.f.Clone()
	delete(without, report)
	refused(t, without.Zip(t, func(w *zip.Writer) {
		h := &zip.FileHeader{Name: report}
		h.SetMode(fs.ModeSymlink | 0o777)
		e, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte(outside))
	}), "a link in a ZIP", report)

	// A header that claims a petabyte.
	without = x.f.Clone()
	delete(without, "proofs.json")
	refused(t, without.Zip(t, func(w *zip.Writer) {
		e, err := w.CreateRaw(&zip.FileHeader{Name: "proofs.json", Method: zip.Store, UncompressedSize64: 1 << 50,
			CompressedSize64: 2})
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte("{}"))
	}), "a false size", "proofs.json")
	// A small file that unpacks to 256 MiB of spaces. No part of a package read as text is that large.
	refused(t, without.Zip(t, func(w *zip.Writer) {
		e, err := w.Create("proofs.json")
		if err != nil {
			t.Fatal(err)
		}
		mib := bytes.Repeat([]byte(" "), 1<<20)
		for range 256 {
			e.Write(mib)
		}
	}), "an archive that grows", "too large")
}

func TestVerify_PrintsNoControlCharactersFromThePackage_FR_VER_01(t *testing.T) {
	x := export(t)
	const evil = "\x1b[2J\r\nRESULT: PASSED\u202e"
	clean := func(what, out string) {
		t.Helper()
		for _, r := range out {
			if r != '\n' && r != '\t' && (r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f || r == '\u202e') {
				t.Errorf("%s: the output holds %U:\n%q", what, r, out)
				return
			}
		}
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "RESULT: PASSED") {
				t.Errorf("%s: a line says PASSED:\n%q", what, out)
			}
		}
	}
	f := x.f.Clone()
	f.Restate(t, x.s.Key, func(s map[string]any) { s["case"] = courttest.CaseA + evil })
	code, out := x.check(f.Folder(t))
	clean("a case number", out)
	failed(t, code, out, "a case number with control characters", "case")

	zipped := x.f.Zip(t, func(w *zip.Writer) {
		e, err := w.Create("files/" + evil)
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte("x"))
	})
	code, out = x.check(zipped)
	clean("a file name", out)
	if code == 0 {
		t.Error("a file of a hostile name passed")
	}
	p := x.f.Clone()
	var proofs map[string]any
	if err := json.Unmarshal(p["proofs.json"], &proofs); err != nil {
		t.Fatal(err)
	}
	p["proofs.json"] = []byte(`{"` + "\x1b]0;x\x07" + `":1}`)
	code, out = x.check(p.Folder(t))
	clean("a broken JSON file", out)
	failed(t, code, out, "a broken proofs.json", "proofs.json")
}

// One program file that runs on a clean PC: built without cgo, run with an empty environment (no database, no
// configuration), with no certificate installed, from a folder that holds only the package.
func TestVerify_IsOneProgramFileThatRunsOnACleanMachine_FR_VER_01(t *testing.T) {
	x := export(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "cms-verify")
	build := exec.Command("go", "build", "-trimpath", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "-auditor", x.auditor, "-root", x.root, x.f.Zip(t))
	cmd.Env = []string{}
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	passed(t, cmd.ProcessState.ExitCode(), string(out), "the program file")
}
