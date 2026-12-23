package main

// F8.7 (FR-VER-01, ADR-028): the package names its officers as the Auditor's record of users had them at each
// signature. An older record of the same officer is a true block of the ledger too, so the Auditor says which
// records are the right ones.

import (
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

func TestVerify_AnOfficersOlderNameCannotTakeThePlaceOfTheNewer_FR_VER_01(t *testing.T) {
	const newName = "Analyst, New Name"
	// The analyst signs, is renamed, and signs again.
	x := fixtureOf(t, courttest.New(t, func(c *audittest.Chain) {
		c.Confirm(audittest.LM, c.Propose(audittest.SA, audittest.AN, newName, true))
		c.Push(c.DSC(audittest.AN, courttest.CaseA, "items.resealed", map[string]any{"items": []any{"M-1"},
			"reseals": []any{map[string]any{"mark": "M-1", "new_seal_no": "S-2001",
				"seal_impression":    map[string]any{"alg": "SHA-256", "sha256": audittest.PhotoABCDBC},
				"condition_resealed": audittest.Condition(audittest.PhotoABC)}}}))
	}))
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "the package")
	if !strings.Contains(string(x.f["timeline.txt"]), newName) {
		t.Fatal("the timeline does not give the new name")
	}

	// The two blocks of the newer record are taken out, and the texts written again from what is left.
	users_ := x.f.Names("users/")
	var renamed []string
	for _, name := range users_ {
		if strings.Contains(string(x.f[name]), newName) {
			e, err := ledger.ParseEnvelope(x.f[name])
			if err != nil {
				t.Fatal(err)
			}
			// The proposal, and the confirmation that follows it in the ledger.
			renamed = append(renamed, name, courtpkg.UserName(e.N+1))
		}
	}
	if len(renamed) != 2 || !slices.Contains(users_, renamed[1]) {
		t.Fatalf("the fixture: %v of %v", renamed, users_)
	}
	f := x.f.Clone()
	var left, caseBlocks []ledger.Block
	for _, name := range renamed {
		delete(f, name)
	}
	for _, name := range f.Names("users/") {
		b, err := ledger.FromEnvelope(f[name])
		if err != nil {
			t.Fatal(err)
		}
		left = append(left, b)
	}
	slices.SortFunc(left, func(a, b ledger.Block) int { return int(a.N - b.N) })
	for _, name := range f.Names("blocks/") {
		b, err := ledger.FromEnvelope(f[name])
		if err != nil {
			t.Fatal(err)
		}
		caseBlocks = append(caseBlocks, b)
	}
	history, _, err := users.PartialHistory(left)
	if err != nil {
		t.Fatal(err)
	}
	if f["timeline.txt"], err = courtpkg.Timeline(courttest.CaseA, caseBlocks, history); err != nil {
		t.Fatal(err)
	}
	if f["certificate.txt"], err = courtpkg.Certificate(courttest.CaseA, caseBlocks, history); err != nil {
		t.Fatal(err)
	}
	proofs := f.Object(t, "proofs.json")
	proofs["users"] = slices.DeleteFunc(proofs["users"].([]any), func(p any) bool {
		n, err := p.(map[string]any)["n"].(interface{ Int64() (int64, error) }).Int64()
		return err != nil || slices.Contains(renamed, courtpkg.UserName(n))
	})
	f["proofs.json"] = courttest.Canon(t, proofs)

	code, out = x.check(f.Folder(t))
	failed(t, code, out, "the older name", renamed[1], "statement")
}
