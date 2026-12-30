package courtpkg_test

// F8.2 and F8.3 (FR-CRT-01, FR-CRT-05, FR-ALR-05, FR-AUD-05, FR-AUD-06; SDS §3.6, §5.2). The interface is
// described in testdata/courttest (site.go: Export and Officer; package.go: the files of a package).
//
// RULES UNDER TEST
//   - Export is for the Lab Manager and for the IO who holds the case. Anyone else: workflow.ErrRole.
//   - It makes the checks of a release (SDS §5.2): released case only (workflow.ErrOutOfOrder), Auditor
//     reached (ErrNoAuditor), no hold (ErrHeld), every block receipted (ErrAwaitingReceipt), rows, blocks and
//     files unchanged (ErrCheckFailed).
//   - Every block of the case must be inside a signed checkpoint: courtpkg.ErrNoCheckpoint. A checkpoint is
//     only signed by the Auditor's check of its own copy.
//   - A refusal writes nothing to w. An export saves no ledger block (no action for it is in SDS §10.3) and
//     queues the audit event "case.export" (FR-LOG-01).

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const caseA, caseB = courttest.CaseA, courttest.CaseB

func refuse(t *testing.T, s *courttest.Site, by courtpkg.Officer, ref string, want error) {
	t.Helper()
	var out bytes.Buffer
	err := courtpkg.Export(context.Background(), s.Guard, by, ref, &out)
	if err == nil || want != nil && !errors.Is(err, want) {
		t.Errorf("Export of %s by %+v = %v, want %v", ref, by, err, want)
	}
	if out.Len() != 0 {
		t.Errorf("Export of %s by %+v was refused and still wrote %d bytes", ref, by, out.Len())
	}
}

func caseBlocks(s *courttest.Site, ref string) (out []ledger.Block) {
	for _, b := range s.Chain.Blocks {
		if b.CaseRef == ref {
			out = append(out, b)
		}
	}
	return out
}

func decode(t *testing.T, b64 string) []byte {
	t.Helper()
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func verifies(t *testing.T, key *ecdsa.PublicKey, msg, sig []byte, what string) {
	t.Helper()
	d := sha256.Sum256(msg)
	if !ecdsa.VerifyASN1(key, d[:], sig) {
		t.Errorf("%s is not signed with the Auditor's key", what)
	}
}

func TestExport_HasTheBlocksReceiptsProofsAndTheCheckpoint_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	f := courttest.Unzip(t, s.Export(t, caseA))
	blocks := caseBlocks(s, caseA)
	if got := len(f.Names("blocks/")); got != len(blocks) {
		t.Fatalf("%d block files, the case has %d blocks", got, len(blocks))
	}
	var codes [][32]byte
	for i, b := range blocks {
		name := fmt.Sprintf("%06d", i+1)
		if !bytes.Equal(f["blocks/"+name+".json"], b.Envelope) {
			t.Errorf("blocks/%s.json is not the envelope of block %d as stored", name, b.N)
		}
		r := f.Object(t, "receipts/"+name+".json")
		if r["code"] != hex.EncodeToString(b.Code[:]) || fmt.Sprint(r["n"]) != fmt.Sprint(b.N) {
			t.Errorf("receipts/%s.json is not the receipt of block %d: %v", name, b.N, r)
		}
		verifies(t, &s.Key.PublicKey, f["receipts/"+name+".json"], f["receipts/"+name+".sig"], "receipts/"+name)
		codes = append(codes, b.Code)
	}
	verifies(t, &s.Key.PublicKey, f["checkpoint.json"], f["checkpoint.sig"], "the checkpoint")
	ledgerCodes := s.Codes(t)
	root := courttest.Root(ledgerCodes)
	cp := f.Object(t, "checkpoint.json")
	if fmt.Sprint(cp["size"]) != fmt.Sprint(len(ledgerCodes)) || cp["root"] != hex.EncodeToString(root[:]) {
		t.Errorf("checkpoint %v, want %d blocks with root %x", cp, len(ledgerCodes), root)
	}
	if !bytes.Equal(f["auditor.pem"], courttest.PublicPEM(t, s.Key)) {
		t.Error("auditor.pem is not the Auditor's public key")
	}
	// Every proof, against an RFC 6962 of the test's own: resealing the untouched package changes nothing.
	again := f.Clone()
	again.Reseal(t, s.Key, ledgerCodes)
	if got := courttest.Canon(t, f.Object(t, "proofs.json")); !bytes.Equal(got, again["proofs.json"]) {
		t.Errorf("proofs.json is not RFC 6962:\n got  %s\n want %s", got, again["proofs.json"])
	}
}

func TestExport_TheAuditorSignsTheCountOfTheCaseAtTheMomentOfTheExport_FR_CRT_05(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Clock.T = audittest.Time.Add(time.Hour)
	f := courttest.Unzip(t, s.Export(t, caseA))
	verifies(t, &s.Key.PublicKey, f["statement.json"], f["statement.sig"], "the statement")
	if canon, err := ledger.Canonical(f["statement.json"]); err != nil || !bytes.Equal(canon, f["statement.json"]) {
		t.Errorf("statement.json is not canonical JSON: %v", err)
	}
	blocks := caseBlocks(s, caseA)
	st := f.Object(t, "statement.json")
	// The same tree on both servers: the Auditor's root is the root of the main server's blocks.
	root, _, err := courtpkg.CaseTree(caseA, blocks)
	if err != nil {
		t.Fatal(err)
	}
	last := blocks[len(blocks)-1].Code
	for key, want := range map[string]string{"alg": "SHA-256", "case": caseA, "count": fmt.Sprint(len(blocks)),
		"code": hex.EncodeToString(last[:]), "root": hex.EncodeToString(root[:]), "time": "2026-12-15T10:00:00Z"} {
		if fmt.Sprint(st[key]) != want {
			t.Errorf("statement %s = %v, want %s", key, st[key], want)
		}
	}
	if inc, ok := st["incidents"].([]any); ok && len(inc) != 0 {
		t.Errorf("incidents of a case that had none: %v", inc)
	}
	if txt := string(f["incidents.txt"]); !strings.Contains(strings.ToLower(txt), "no incident") {
		t.Errorf("incidents.txt does not say that there is none: %q", txt)
	}
}

func TestExport_HasTheReportsTheTimelineTheFingerprintsAndTheCertificates_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	f := courttest.Unzip(t, s.Export(t, caseA))
	want := []string{"files/" + audittest.RepSHA2, "files/" + audittest.RepSHA1}
	slices.Sort(want)
	if got := f.Names("files/"); !slices.Equal(got, want) {
		t.Errorf("files/ = %v, want the two released reports only", got)
	}
	if string(f["files/"+audittest.RepSHA1]) != courttest.ReportM1 || string(f["files/"+audittest.RepSHA2]) != courttest.ReportM2 {
		t.Error("a report is not the stored file")
	}
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA,
		audittest.RepSHA1, audittest.LogSHA1, audittest.RepSHA2, audittest.LogSHA2} {
		if !strings.Contains(string(f["fingerprints.txt"]), sha) {
			t.Errorf("fingerprints.txt lacks %s", sha)
		}
	}
	// Nobody but the analyst's computer read the image of an item (ADR-063).
	if !strings.Contains(string(f["fingerprints.txt"]), "was never received by this system") {
		t.Error("fingerprints.txt does not say that the image was never received")
	}
	// 09:00 UTC is 14:30 in India.
	timeline := string(f["timeline.txt"])
	for _, part := range []string{caseA, "14:30", "IST", audittest.IO.ID, audittest.LM.ID, audittest.TL.ID,
		audittest.AN.ID, audittest.AN2.ID} {
		if !strings.Contains(timeline, part) {
			t.Errorf("timeline.txt lacks %q", part)
		}
	}
	if len(f["README.txt"]) == 0 {
		t.Error("no README.txt")
	}
	// Each certificate and revocation list that a signature of the case carries or names, under its digest.
	for _, b := range caseBlocks(s, caseA) {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		for _, sig := range e.Signatures {
			for _, c := range sig.Certs {
				sum := sha256.Sum256(decode(t, c))
				if _, ok := f["certificates/"+hex.EncodeToString(sum[:])+".cer"]; !ok {
					t.Errorf("no certificate %x of %s", sum, sig.By)
				}
			}
			for _, h := range sig.CRLs {
				body, ok := f["crls/"+h+".crl"]
				if sum := sha256.Sum256(body); !ok || hex.EncodeToString(sum[:]) != h {
					t.Errorf("revocation list %s is missing or changed", h)
				}
			}
		}
	}
}

func TestExport_HasNoOtherCaseNoUnneededUserAndNoKey_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	f := courttest.Unzip(t, s.Export(t, caseA))
	for name, body := range f {
		for _, never := range []string{caseB, audittest.IO2.ID, "PRIVATE KEY"} {
			if strings.Contains(name, never) || bytes.Contains(body, []byte(never)) {
				t.Errorf("%s holds %q", name, never)
			}
		}
	}
	// Every user block in the package is about an officer who signed a block of the case.
	signers := map[string]bool{}
	for _, b := range caseBlocks(s, caseA) {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		for _, sig := range e.Signatures {
			signers[sig.By] = true
		}
	}
	proposals := map[string]string{} // one-time ID to the officer proposed
	for _, b := range s.Chain.Blocks {
		var c struct {
			Action, ID string
			Data       map[string]any
		}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(e.Content, &c); err != nil {
			t.Fatal(err)
		}
		if c.Action == "user.proposed" {
			proposals[c.ID] = fmt.Sprint(c.Data["user_id"])
		}
	}
	registered := map[string]bool{}
	for _, name := range f.Names("users/") {
		e, err := ledger.ParseEnvelope(f[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name != fmt.Sprintf("users/%06d.json", e.N) || !bytes.Equal(f[name], s.Chain.Blocks[e.N-1].Envelope) {
			t.Errorf("%s is not the stored user block of its number", name)
		}
		var c struct{ Data map[string]any }
		if err := json.Unmarshal(e.Content, &c); err != nil {
			t.Fatal(err)
		}
		about := fmt.Sprint(c.Data["user_id"])
		if p, ok := c.Data["proposal"].(string); ok {
			about = proposals[p]
		}
		if !signers[about] {
			t.Errorf("%s is about %s, who signed nothing of the case", name, about)
		}
		registered[about] = true
	}
	for who := range signers {
		if !registered[who] {
			t.Errorf("no user block registers the signer %s", who)
		}
	}
}

func TestExport_TheSameCaseGivesTheSameContent_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	one := courttest.Unzip(t, s.Export(t, caseA))
	two := courttest.Unzip(t, s.Export(t, caseA))
	if !slices.Equal(one.Names(""), two.Names("")) {
		t.Fatalf("other files: %v and %v", one.Names(""), two.Names(""))
	}
	for name := range one {
		// An ECDSA signature is different each time.
		if name != "statement.sig" && !bytes.Equal(one[name], two[name]) {
			t.Errorf("%s differs between two exports", name)
		}
	}
}

func TestExport_PrintsEveryIncidentAndHoldOfTheCase_FR_ALR_05(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	first := s.Hold(t, caseA)
	s.Release(t, first)
	// A hold of the whole ledger touches every case; a hold of another case does not.
	other := s.Hold(t, caseB)
	s.Release(t, other)
	if err := s.Auditor.Restored(context.Background()); err != nil {
		t.Fatal(err)
	}
	holds, err := s.Auditor.Holds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	whole := holds[len(holds)-1].Alert
	s.Release(t, whole)

	f := courttest.Unzip(t, s.Export(t, caseA))
	var st struct {
		Incidents []struct {
			Alert       int64  `json:"alert_no"`
			Account     string `json:"account"`
			Session     string `json:"session"`
			Cause       string `json:"cause"`
			Restoration string `json:"restoration"`
		} `json:"incidents"`
	}
	if err := json.Unmarshal(f["statement.json"], &st); err != nil {
		t.Fatal(err)
	}
	var alerts []int64
	for _, i := range st.Incidents {
		alerts = append(alerts, i.Alert)
		if i.Account != courttest.Record.Account || i.Session != courttest.Record.Session ||
			i.Cause != courttest.Record.Cause || i.Restoration != courttest.Record.Restoration {
			t.Errorf("incident %d does not carry its record: %+v", i.Alert, i)
		}
	}
	if !slices.Equal(alerts, []int64{first, whole}) {
		t.Errorf("incidents %v, want %v: the case's own hold and the hold of the whole ledger", alerts, []int64{first, whole})
	}
	verifies(t, &s.Key.PublicKey, f["statement.json"], f["statement.sig"], "the statement")
	text := string(f["incidents.txt"])
	for _, part := range []string{courttest.Record.Cause, courttest.Record.Restoration, courttest.Record.Account,
		courttest.Record.Session, "IST"} {
		if !strings.Contains(text, part) {
			t.Errorf("incidents.txt lacks %q", part)
		}
	}
	for name, body := range f {
		if bytes.Contains(body, []byte(caseB)) {
			t.Errorf("%s names the other case", name)
		}
	}
}

func TestExport_IsForTheLabManagerAndTheCasesOwnIO_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	var out bytes.Buffer
	if err := courtpkg.Export(context.Background(), s.Guard, courttest.IO, caseA, &out); err != nil || out.Len() == 0 {
		t.Errorf("the case's IO: %v, %d bytes", err, out.Len())
	}
	for _, by := range []courtpkg.Officer{
		{ID: audittest.IO2.ID, Role: auth.IO},
		{ID: audittest.TL.ID, Role: auth.TeamLead},
		{ID: audittest.AN.ID, Role: auth.Analyst},
		{ID: audittest.AU.ID, Role: auth.Auditor},
		{ID: audittest.SA.ID, Role: auth.SuperAdmin},
		{},
	} {
		refuse(t, s, by, caseA, workflow.ErrRole)
	}
	refuse(t, s, courttest.LM, "1/2026", nil) // no such case
}

func TestExport_IsRecordedAndSavesNoBlock_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	blocks := len(s.Codes(t))
	s.Export(t, caseA)
	if got := len(s.Codes(t)); got != blocks {
		t.Errorf("the export saved %d blocks", got-blocks)
	}
	var n int
	if err := s.Super.QueryRow(`SELECT count(*) FROM audit_queue WHERE convert_from(event, 'UTF8')::jsonb @> $1::jsonb`,
		`{"action":"case.export","target":"`+caseA+`","user_id":"`+audittest.LM.ID+`","result":"ok"}`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d audit events case.export, want 1", n)
	}
}

func TestExport_RefusedForACaseThatIsNotReleased_FR_CRT_01(t *testing.T) {
	t.Parallel()
	const ref = "41/2026"
	s := courttest.New(t, func(c *audittest.Chain) { c.Case(ref, audittest.FinalReview) })
	refuse(t, s, courttest.LM, ref, workflow.ErrOutOfOrder)
}

func TestExport_RefusedWhileAHoldLastsOrTheAuditorCannotAnswer_FR_AUD_06(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Down.Store(true)
	refuse(t, s, courttest.LM, caseA, workflow.ErrNoAuditor)
	s.Down.Store(false)
	s.Hold(t, caseA)
	refuse(t, s, courttest.LM, caseA, workflow.ErrHeld)
}

func TestExport_RefusedUntilEveryBlockIsReceiptedAndInACheckpoint_FR_CRT_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Comment(t, caseA, "Sent to court.")
	refuse(t, s, courttest.LM, caseA, workflow.ErrAwaitingReceipt)
	s.Deliver(t)
	refuse(t, s, courttest.LM, caseA, courtpkg.ErrNoCheckpoint)
	s.Check(t)
	f := courttest.Unzip(t, s.Export(t, caseA))
	if got, want := len(f.Names("blocks/")), len(caseBlocks(s, caseA)); got != want {
		t.Errorf("%d blocks, want %d", got, want)
	}
}

func TestExport_RefusedForAChangedRowFileOrBlock_FR_AUD_05(t *testing.T) {
	t.Parallel()
	for name, tamper := range map[string]func(t *testing.T, s *courttest.Site){
		"a row": func(t *testing.T, s *courttest.Site) {
			s.Tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
		},
		"a report file": func(t *testing.T, s *courttest.Site) {
			p := filepath.Join(s.Dir, audittest.RepSHA1)
			if err := os.Chmod(p, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("another report"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"the last block removed": func(t *testing.T, s *courttest.Site) {
			blocks := caseBlocks(s, caseA)
			n := blocks[len(blocks)-1].N
			s.Tamper(t, `DELETE FROM receipts WHERE n = $1`, n)
			s.Tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, n)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := courttest.New(t)
			tamper(t, s)
			refuse(t, s, courttest.LM, caseA, workflow.ErrCheckFailed)
		})
	}
}
