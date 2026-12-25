package main

// F9.6 (D-74): a package of a case whose hold ended by itself says that no release of the two officers followed,
// and the verifier says the same.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// restored loses the newest records, one of the case and one of another, as a restore does; puts them back and
// lets the holds end.
func restored(t *testing.T) *courttest.Site {
	t.Helper()
	s := courttest.New(t)
	lost := []ledger.Block{s.Comment(t, courttest.CaseA, "before the restore"),
		s.Comment(t, courttest.CaseB, "before the restore")}
	s.Deliver(t)
	codes, receipts := make([][]byte, len(lost)), make([]ledger.Receipt, len(lost))
	for i, b := range lost {
		r := &receipts[i]
		if err := s.Super.QueryRow(`SELECT n, alg, code, received_at, sig, late FROM receipts WHERE n = $1`, b.N).
			Scan(&r.N, &r.Alg, &codes[i], &r.Time, &r.Sig, &r.Late); err != nil {
			t.Fatal(err)
		}
	}
	s.Tamper(t, `DELETE FROM receipts WHERE n >= $1`, lost[0].N)
	s.Tamper(t, `DELETE FROM ledger_blocks WHERE n >= $1`, lost[0].N)
	if _, err := s.Auditor.Compare(t.Context(), s.RO); err != nil {
		t.Fatal(err)
	}
	for i, b := range lost {
		if _, err := s.Super.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, b.N, b.CaseRef, b.CaseSeq, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
			t.Fatal(err)
		}
		r := receipts[i]
		if _, err := s.Super.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)`,
			r.N, r.Alg, codes[i], r.Time, r.Sig, r.Late); err != nil {
			t.Fatal(err)
		}
	}
	s.Check(t)
	if _, err := s.Guard.SyncHolds(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Deliver(t)
	s.Check(t)
	return s
}

func TestVerify_AHoldThatEndedByItselfIsNotARelease_FR_ALR_04(t *testing.T) {
	x := fixtureOf(t, restored(t))
	for file, want := range map[string]string{
		courtpkg.TimelineFile:    "This is not a release by the two officers",
		courtpkg.CertificateFile: "it is not a release",
		courtpkg.IncidentsFile:   "Released:         not yet: the Auditor and the Lab Manager have not both signed",
	} {
		if got := string(x.f[file]); !strings.Contains(got, want) {
			t.Errorf("%s does not say %q:\n%s", file, want, got)
		}
	}
	code, out := x.check(x.f.Folder(t))
	if code != 0 || !strings.Contains(out, "the hold ended by itself and the two officers have not signed") {
		t.Fatalf("cms-verify = %d:\n%s", code, out)
	}
}
