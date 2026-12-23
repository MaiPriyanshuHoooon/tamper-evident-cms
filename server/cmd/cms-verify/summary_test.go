package main

// F8.7 (FR-VER-01, FR-CRT-05): the output itself says what was checked, so that a printed result cannot be taken
// for that of another case, of an older state of the case, or for more than it is.

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestVerify_SaysWhichCaseHowManyBlocksAndAsOfWhen_FR_VER_01(t *testing.T) {
	x := fixtureOf(t, courttest.New(t, func(c *audittest.Chain) {
		c.Push(c.Session(audittest.IO, courttest.CaseA, "comment.added", map[string]any{"text": "Report received."}))
	}))
	unsigned := 0
	for _, name := range x.f.Names("blocks/") {
		e, err := ledger.ParseEnvelope(x.f[name])
		if err != nil {
			t.Fatal(err)
		}
		if e.Session != 0 {
			unsigned++
		}
	}
	if unsigned == 0 {
		t.Fatal("the fixture has no step without a signature")
	}
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "the package")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	tail := strings.Join(lines[max(0, len(lines)-4):], "\n")
	at, err := time.Parse(time.RFC3339, x.f.Object(t, "statement.json")["time"].(string))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"CHECKED: case " + courttest.CaseA + ", " + strconv.Itoa(len(x.f.Names("blocks/"))) +
			" blocks, as the Auditor stated at " + at.Add(330*time.Minute).Format("2006-01-02 15:04:05") + " IST",
		"NOTE: " + strconv.Itoa(unsigned) + " of these steps carry no signature of an officer: they are tied to no person",
	} {
		if !strings.Contains(tail, want) {
			t.Errorf("before the result there is no %q:\n%s", want, out)
		}
	}

	// What is not signed by the Auditor is not repeated as the Auditor's word.
	f := x.f.Clone()
	v := f.Object(t, "statement.json")
	v["case"] = "1/1999"
	f["statement.json"] = courttest.Canon(t, v)
	code, out = x.check(f.Folder(t))
	failed(t, code, out, "a changed statement", "statement")
	if strings.Contains(out, "CHECKED:") {
		t.Errorf("an unsigned statement is repeated:\n%s", out)
	}
}
