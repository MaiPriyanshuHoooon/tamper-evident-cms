package courtpkg_test

// F8.4 (FR-CRT-02, FR-CRT-03, FR-CRT-01, FR-CASE-04; gap G-08; ui-spec and mockup court-package.png): the
// certificate, pre-filled from the signed records.
//
// INTERFACE UNDER TEST
//
//	courtpkg.CertificateFile = "certificate.txt", a part of every package, listed in its README.txt
//	courtpkg.Certificate(caseRef string, blocks []ledger.Block, h users.History) ([]byte, error)
//	  the blocks of the case; the same renderer for the export, the print and cms-verify, as for Timeline.
//
//	Plain UTF-8 text in the words of the Act (F8.8, D-79). It says "Draft, to be looked at by a law officer".
//	Law: the recorded answer "pending_before_2024_07_01" as it counts now, corrections included, and never the
//	FIR date. false: "Bharatiya Sakshya Adhiniyam, 2023", section "63(4)". true: "Indian Evidence Act, 1872",
//	section "65B".
//	Under 63(4) there are sections headed exactly
//	    Part A, item <mark>
//	    Part B, item <mark>                    (one pair for each item)
//	    Part A, this system's own records
//	    Part B, this system's own records
//	each with lines "<label>: <value>" (indented or not), among them "To be signed by". No value is empty. What
//	only a person can state is exactly "To be filled in by the person signing". A box is "[x] <name>" when the
//	signed record says so and "[ ] <name>" when a person has to choose. A label is the words of the form that
//	stand before its blank.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	blank = "To be filled in by the person signing"
	draft = "Draft, to be looked at by a law officer"
	// The words of the Schedule before its blanks.
	hashWords  = "I state that the HASH value/s of the electronic/digital record/s is"
	otherWords = "and any other relevant information, if any, about the device/digital record (specify)"
)

func certificate(t *testing.T, ref string, blocks []ledger.Block) string {
	t.Helper()
	out, err := courtpkg.Certificate(ref, blocks, users.History{})
	if err != nil {
		t.Fatalf("Certificate: %v", err)
	}
	return string(out)
}

var heading = regexp.MustCompile(`^Part [AB], (item \S+|this system's own records)$`)

// section is the text under the heading given, up to the next heading.
func section(t *testing.T, cert, head string) string {
	t.Helper()
	var out []string
	in := false
	for _, line := range strings.Split(cert, "\n") {
		if l := strings.TrimSpace(line); heading.MatchString(l) {
			in = l == head
			continue
		}
		if in {
			out = append(out, strings.TrimSpace(line))
		}
	}
	if len(out) == 0 {
		t.Fatalf("no section %q in:\n%s", head, cert)
	}
	return strings.Join(out, "\n")
}

// value is what the line "label: value" of the section says.
func value(t *testing.T, sec, label string) string {
	t.Helper()
	for _, line := range strings.Split(sec, "\n") {
		if v, ok := strings.CutPrefix(line, label+":"); ok {
			return strings.TrimSpace(v)
		}
	}
	t.Errorf("no line %q in:\n%s", label+":", sec)
	return ""
}

// registered is a chain with one case whose registration data change has altered.
func registered(t *testing.T, ref string, change func(c, item map[string]any, data map[string]any)) (*audittest.Chain, []ledger.Block) {
	t.Helper()
	c := audittest.NewChain(t)
	data := audittest.RegData()
	change(data["case"].(map[string]any), data["items"].([]any)[0].(map[string]any), data)
	b := c.Push(c.DSC(audittest.IO, ref, "case.registered", data))
	return c, []ledger.Block{b}
}

func TestCertificate_IsAPartOfThePackageFilledFromTheSignedRecords_FR_CRT_02(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	f := courttest.Unzip(t, s.Export(t, caseA))
	cert := string(f[courtpkg.CertificateFile])
	if courtpkg.CertificateFile != "certificate.txt" || cert == "" {
		t.Fatalf("no certificate.txt in the package: %v", f.Names(""))
	}
	if !strings.Contains(string(f["README.txt"]), "certificate.txt") {
		t.Error("README.txt does not name certificate.txt")
	}
	for _, want := range []string{caseA, "Bharatiya Sakshya Adhiniyam, 2023", "63(4)", draft} {
		if !strings.Contains(cert, want) {
			t.Errorf("certificate lacks %q", want)
		}
	}
	for _, not := range []string{"65B", "Evidence Act", caseB, "u-io2"} {
		if strings.Contains(cert, not) {
			t.Errorf("certificate holds %q", not)
		}
	}

	// Each item: the Schedule fields, the fingerprint with its algorithm, and who signs.
	for mark, fingerprint := range map[string]string{"M-1": audittest.PhotoABC, "M-2": audittest.FileSHA} {
		for _, part := range []string{"Part A, item " + mark, "Part B, item " + mark} {
			sec := section(t, cert, part)
			if got := value(t, sec, "Make & Model"); got != "Acme X1" {
				t.Errorf("%s: make and model %q", part, got)
			}
			if got := value(t, sec, "Serial Number"); got != "SN-1" {
				t.Errorf("%s: serial number %q", part, got)
			}
			if got := value(t, sec, hashWords); got != fingerprint {
				t.Errorf("%s: hash value %q, want the one signed, %s", part, got, fingerprint)
			}
			if got := value(t, sec, "Algorithm"); got != "SHA-256" {
				t.Errorf("%s: algorithm %q", part, got)
			}
			if got := value(t, sec, otherWords); !strings.Contains(got, mark) || !strings.Contains(got, caseA) {
				t.Errorf("%s: other information %q", part, got)
			}
		}
	}
	a, b := section(t, cert, "Part A, item M-1"), section(t, cert, "Part B, item M-1")
	if !strings.Contains(a, "490154203237518") || !strings.Contains(a, "[x] Mobile") {
		t.Errorf("Part A of the mobile phone:\n%s", a)
	}
	if got := value(t, a, "To be signed by"); !strings.Contains(strings.ToLower(got), "party") {
		t.Errorf("Part A of an item is signed by the party, got %q", got)
	}
	for part, who := range map[string]string{"Part B, item M-1": audittest.AN.ID, "Part B, item M-2": audittest.AN2.ID} {
		if got := value(t, section(t, cert, part), "To be signed by"); !strings.Contains(got, who) {
			t.Errorf("%s is signed by the analyst of the item (%s), got %q", part, who, got)
		}
	}
	if got := value(t, a, "HASH value recorded from"); !strings.Contains(got, "this system never received the image") {
		t.Errorf("the source of the fingerprint of an image: %q", got)
	}
	if !strings.Contains(b, "[x] Mobile") {
		t.Errorf("Part B lacks the source:\n%s", b)
	}

	// The system's own records: the released reports.
	for _, part := range []string{"Part A, this system's own records", "Part B, this system's own records"} {
		sec := section(t, cert, part)
		for _, h := range []string{audittest.RepSHA1, audittest.RepSHA2, "SHA-256"} {
			if !strings.Contains(sec, h) {
				t.Errorf("%s lacks %s", part, h)
			}
		}
	}
	if got := value(t, section(t, cert, "Part A, this system's own records"), "To be signed by"); !strings.Contains(got, "Lab Manager") {
		t.Errorf("Part A of the system's records is signed by the Lab Manager, got %q", got)
	}
	if got := value(t, section(t, cert, "Part B, this system's own records"), "To be signed by"); !strings.Contains(strings.ToLower(got), "expert") {
		t.Errorf("Part B of the system's records is signed by the expert, got %q", got)
	}
}

func TestCertificate_WhatOnlyAPersonCanStateIsAMarkedBlank_FR_CRT_02(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	cert := certificate(t, caseA, caseBlocks(s, caseA))
	for _, part := range []string{"Part A, item M-1", "Part B, item M-1"} {
		sec := section(t, cert, part)
		for _, label := range []string{"Color", "Son/daughter/spouse of", "Date (DD/MM/YYYY)", "Time (IST)", "Place"} {
			if got := value(t, sec, label); got != blank {
				t.Errorf("%s: %s = %q, want the marked blank", part, label, got)
			}
		}
	}
	// No record says who owns the device. Only Part A of the Schedule asks it.
	a := section(t, cert, "Part A, item M-1")
	for _, box := range []string{"Owned", "Maintained", "Managed", "Operated"} {
		if !strings.Contains(a, "[ ] "+box) || strings.Contains(a, "[x] "+box) {
			t.Errorf("%s must be left to the person:\n%s", box, a)
		}
	}
	if got := value(t, section(t, cert, "Part A, item M-1"), "I, (Name)"); got != blank {
		t.Errorf("the party's name is in no record, got %q", got)
	}
	// FR-CRT-02 "no field empty".
	for i, line := range strings.Split(cert, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), ":") && !heading.MatchString(strings.TrimSpace(line)) {
			t.Errorf("line %d is an empty field: %q", i+1, line)
		}
	}
}

func TestCertificate_TheLawIsTheRecordedAnswerNeverTheFIRDate_FR_CRT_02_FR_CASE_04(t *testing.T) {
	t.Parallel()
	for name, x := range map[string]struct {
		pending  bool
		fir      string
		has, not []string
	}{
		"pending before, with a late FIR date": {true, "2026-12-01",
			[]string{"Indian Evidence Act, 1872", "65B"}, []string{"63(4)", "Sakshya"}},
		"not pending before, with an early FIR date": {false, "2023-01-05",
			[]string{"Bharatiya Sakshya Adhiniyam, 2023", "63(4)"}, []string{"65B", "Evidence Act"}},
	} {
		_, blocks := registered(t, "401/2026", func(c, _, _ map[string]any) {
			c["pending_before_2024_07_01"] = x.pending
			c["fir"] = map[string]any{"no": "7/2023", "date": x.fir}
		})
		cert := certificate(t, "401/2026", blocks)
		for _, want := range append([]string{draft, "401/2026", "Acme X1", "SHA-256"}, x.has...) {
			if !strings.Contains(cert, want) {
				t.Errorf("%s: lacks %q:\n%s", name, want, cert)
			}
		}
		for _, not := range x.not {
			if strings.Contains(cert, not) {
				t.Errorf("%s: holds %q", name, not)
			}
		}
		if x.pending && !strings.Contains(cert, blank) {
			t.Errorf("%s: no marked blank for the signer", name)
		}
	}
}

func TestCertificate_ACorrectionOfTheAnswerChangesTheLaw_FR_CRT_02_FR_LED_05(t *testing.T) {
	t.Parallel()
	c, blocks := registered(t, "401/2026", func(c, _, _ map[string]any) {})
	blocks = append(blocks, c.Push(c.DSC(audittest.IO, "401/2026", "record.corrected", map[string]any{
		"block": blocks[0].N, "reason": "The matter was already pending", "lab_manager": audittest.LM.ID,
		"changes": []any{map[string]any{"field": "pending_before_2024_07_01", "value": true}},
	}, audittest.LM)))
	if cert := certificate(t, "401/2026", blocks); !strings.Contains(cert, "65B") || strings.Contains(cert, "63(4)") {
		t.Errorf("the corrected answer does not count:\n%s", cert)
	}
}

func TestCertificate_NamesThePartAThatTheSourceSigned_FR_CRT_03(t *testing.T) {
	t.Parallel()
	_, blocks := registered(t, "401/2026", func(_, _, data map[string]any) {
		data["documents"] = append(slices.Clone(data["documents"].([]any)), map[string]any{"kind": "source_part_a",
			"name": "Part A of the party.pdf", "sha256": audittest.LogSHA2, "alg": "SHA-256", "mark": "M-2"})
	})
	cert := certificate(t, "401/2026", blocks)
	if sec := section(t, cert, "Part A, item M-2"); !strings.Contains(sec, audittest.LogSHA2) {
		t.Errorf("Part A of M-2 does not name the Part A the source signed:\n%s", sec)
	}
	if strings.Contains(section(t, cert, "Part A, item M-1"), audittest.LogSHA2) {
		t.Error("the source's Part A of M-2 is under M-1")
	}
}

func TestCertificate_TextOfARecordCannotAddALineOrTickABox_FR_CRT_02(t *testing.T) {
	t.Parallel()
	_, blocks := registered(t, "401/2026", func(_, item, _ map[string]any) {
		item["make"] = "Acme\n  [x] Owned\nPart B, item M-1\n"
	})
	cert := certificate(t, "401/2026", blocks)
	heads := 0
	for _, line := range strings.Split(cert, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "[x] Owned") {
			t.Errorf("a make added a line: %q", line)
		}
		if l == "Part B, item M-1" {
			heads++
		}
	}
	if heads != 1 {
		t.Errorf("%d headings of Part B of M-1", heads)
	}
}
