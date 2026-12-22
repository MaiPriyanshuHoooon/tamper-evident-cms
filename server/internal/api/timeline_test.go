package api_test

// GET /api/cases/timeline (FR-DASH-02, FR-AUD-05, FR-LED-05, SDS 3.5 and
// 10.3): every block of the case in order, the check made every time a case is
// opened, and corrections shown with the old and the new value.
//
// api.ts has no field for a correction. The smallest one that says what FR-LED-05
// asks is proposed and tested here, on the step of the record.corrected block:
//
//	correction?: { corrects: number; reason: string;
//	               changes: { field: string; mark?: string; old: string; new: string }[] }
//
// A refusal of the check is 409 "check_failed" and an audit event on the case.

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type change struct {
	Field string `json:"field"`
	Mark  string `json:"mark"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type timeline struct {
	CaseRef    string `json:"case_ref"`
	Title      string `json:"title"`
	OnHold     bool   `json:"on_hold"`
	CaseBlocks struct {
		Count   int `json:"count"`
		Missing int `json:"missing"`
	} `json:"case_blocks"`
	Checks struct {
		Chain       string `json:"chain"`
		Tables      string `json:"tables"`
		AuditorCopy string `json:"auditor_copy"`
		Receipts    string `json:"receipts"`
		HourlyAt    string `json:"hourly_check_at"`
	} `json:"checks"`
	Steps []struct {
		CaseSeq     int64  `json:"case_seq"`
		Time        string `json:"time"`
		Step        string `json:"step"`
		Action      string `json:"action"`
		Officer     string `json:"officer"`
		Role        string `json:"role"`
		Signature   string `json:"signature"`
		LedgerBlock int64  `json:"ledger_block"`
		Receipt     bool   `json:"receipt"`
		Fingerprint string `json:"fingerprint"`
		Correction  *struct {
			Corrects int64    `json:"corrects"`
			Reason   string   `json:"reason"`
			Changes  []change `json:"changes"`
		} `json:"correction"`
	} `json:"steps"`
	Remaining []struct {
		Step   int    `json:"step"`
		Action string `json:"action"`
		State  string `json:"state"`
	} `json:"remaining"`
	Files []struct {
		Name   string `json:"name"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

func (w *world) timeline(who, ref string) timeline {
	w.t.Helper()
	var tl timeline
	w.get(who, "/api/cases/timeline"+q(ref), "timeline of "+ref, &tl)
	return tl
}

func (tl timeline) steps() []string {
	var out []string
	for _, s := range tl.Steps {
		out = append(out, s.Step)
	}
	return out
}

func (tl timeline) remaining(t *testing.T) []int {
	t.Helper()
	var out []int
	for _, r := range tl.Remaining {
		if r.Action == "" || (r.State != "awaiting" && r.State != "progress") {
			t.Errorf("remaining %+v", r)
		}
		out = append(out, r.Step)
	}
	return out
}

func TestTimeline_ShowsEveryBlockOfTheCaseInOrder_FR_DASH_02(t *testing.T) {
	w := newWorld(t)
	first := w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	w.receive(caseA, "M-1", uAN)
	w.sessionBlock(caseA, "comment.added", uTL, comment("Seen"))
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	tl := w.timeline(uIO, caseA)
	if tl.CaseRef != caseA || tl.Title != offenceA || tl.OnHold || tl.CaseBlocks.Count != 5 || tl.CaseBlocks.Missing != 0 {
		t.Errorf("head %+v %+v", tl.CaseRef, tl.CaseBlocks)
	}
	if got := tl.steps(); len(got) != 5 || !slices.Equal(got[:4], []string{"1–2", "3–4", "5", "6"}) {
		t.Fatalf("steps %v", got)
	}
	s := tl.Steps[0]
	if s.CaseSeq != 1 || s.LedgerBlock != first.N || s.Officer != "Inspector Sharma" || s.Role != "io" || s.Signature != "dsc" ||
		s.Time != w.now.Format("2006-01-02T15:04:05Z") || s.Receipt || s.Action == "" || s.Action == "case.registered" {
		t.Errorf("first step %+v", s)
	}
	if c := tl.Steps[4]; c.Signature != "session" || c.Officer != "Lead Thomas" || c.Role != "team_lead" || c.CaseSeq != 5 {
		t.Errorf("session step %+v", c)
	}
	rem := tl.remaining(t)
	if len(rem) == 0 || !slices.IsSorted(rem) || rem[0] < 6 || rem[len(rem)-1] != 12 {
		t.Errorf("remaining %v", rem)
	}
	files := map[string]string{}
	for _, f := range tl.Files {
		files[f.SHA256] = f.Name
	}
	if files[shaABC] == "" {
		t.Errorf("files %+v, want the request letter and its fingerprint", tl.Files)
	}
	if c := tl.Checks; c.Chain != "match" || c.Tables != "match" || c.AuditorCopy != "pending" || c.Receipts != "pending" || c.HourlyAt != "" {
		t.Errorf("checks %+v", c)
	}
}

func TestTimeline_AClosedCaseHasNoRemainingStep_FR_DASH_02(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseD, uIO)
	w.release(caseD)
	w.reseal(caseD, "M-1", "R-2001", uAN)
	w.reseal(caseD, "M-2", "R-2002", uAN)
	w.apply(caseD, "items.returned", map[string]any{"items": []any{"M-1", "M-2"}, "handed_over_by": map[string]any{"name": custodian},
		"returns": []any{map[string]any{"mark": "M-1", "seal_no": "R-2001"}, map[string]any{"mark": "M-2", "seal_no": "R-2002"}}}, uIO)
	tl := w.timeline(uLM, caseD)
	got := tl.steps()
	for _, s := range []string{"7", "8", "9", "11", "12"} {
		if !slices.Contains(got, s) {
			t.Errorf("steps %v lack %s", got, s)
		}
	}
	if len(tl.Remaining) != 0 {
		t.Errorf("remaining %+v", tl.Remaining)
	}
	if !slices.ContainsFunc(tl.Files, func(f struct {
		Name   string `json:"name"`
		SHA256 string `json:"sha256"`
	}) bool {
		return f.SHA256 == shaReport
	}) {
		t.Errorf("files %+v lack the report", tl.Files)
	}
}

func TestTimeline_ShowsTheValueThatCountsAndThatItWasCorrected_FR_LED_05_F1_7(t *testing.T) {
	w := newWorld(t)
	first := w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	correct := func(value, reason string) {
		w.apply(caseA, "record.corrected", map[string]any{"block": first.N, "reason": reason,
			"changes": []any{map[string]any{"field": "offence", "value": value}}}, uIO)
	}
	correct("Forgery", "Typing mistake")
	correct("Forgery of a deed", "More exact")
	tl := w.timeline(uIO, caseA)
	if tl.Title != "Forgery of a deed" || len(tl.Steps) != 4 {
		t.Fatalf("title %q, steps %v", tl.Title, tl.steps())
	}
	if tl.Steps[0].Correction != nil {
		t.Error("the first block is not a correction")
	}
	for i, want := range []struct{ reason, old, new string }{
		{"Typing mistake", offenceA, "Forgery"}, {"More exact", "Forgery", "Forgery of a deed"},
	} {
		c := tl.Steps[i+2].Correction
		if c == nil || c.Corrects != first.N || c.Reason != want.reason ||
			!slices.Equal(c.Changes, []change{{Field: "offence", Old: want.old, New: want.new}}) {
			t.Errorf("correction %d: %+v", i+1, c)
		}
	}
}

func TestTimeline_ACaseOnHoldSaysSo_FR_WF_10(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.hold(caseA)
	if !w.timeline(uIO, caseA).OnHold {
		t.Error("on_hold is false")
	}
}

// ---------- the Auditor's receipts ----------

func (w *world) receipt(n int64, key *ecdsa.PrivateKey) {
	w.t.Helper()
	b := w.block(n)
	if err := w.super.QueryRow(`SELECT case_ref, case_seq FROM ledger_blocks WHERE n = $1`, n).Scan(&b.CaseRef, &b.CaseSeq); err != nil {
		w.t.Fatal(err)
	}
	r := ledger.Receipt{N: n, Code: b.Code, Alg: ledger.Alg, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq, Time: w.now}
	raw, err := r.Bytes()
	if err != nil {
		w.t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	sig, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.app.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, 'SHA-256', $2, $3, $4, false)`,
		n, b.Code[:], w.now, sig); err != nil {
		w.t.Fatal(err)
	}
}

func TestTimeline_ReceiptsMatchWhenEveryBlockHasTheAuditorsReceipt_FR_DASH_02(t *testing.T) {
	w := newWorld(t)
	a := w.register(caseA, uIO, caseOpts{})
	b := w.accept(caseA, "urgent")
	w.receipt(a.N, w.auditor)
	tl := w.timeline(uIO, caseA)
	if !tl.Steps[0].Receipt || tl.Steps[1].Receipt || tl.Checks.Receipts != "pending" {
		t.Errorf("one receipt: %+v, %q", tl.Steps, tl.Checks.Receipts)
	}
	w.receipt(b.N, w.auditor)
	tl = w.timeline(uIO, caseA)
	if !tl.Steps[1].Receipt || tl.Checks.Receipts != "match" {
		t.Errorf("all receipts: %+v, %q", tl.Steps, tl.Checks.Receipts)
	}
}

func (w *world) refusedToOpen(who, ref, what string) {
	w.t.Helper()
	before := len(w.audit())
	rec := w.call(who, "GET", "/api/cases/timeline"+q(ref), nil)
	w.wantError(rec, http.StatusConflict, "check_failed", what)
	if strings.Contains(rec.Body.String(), offenceA) {
		w.t.Errorf("%s: the refusal shows the record", what)
	}
	ev := w.audit()
	if len(ev) <= before {
		w.t.Fatalf("%s: no audit event", what)
	}
	if last := ev[len(ev)-1]; last["target"] != ref || last["user_id"] != who || !strings.HasPrefix(last["result"], "refused") {
		w.t.Errorf("%s: event %v", what, last)
	}
}

func TestTimeline_AReceiptNotSignedByTheAuditorRefusesTheCase_FR_AUD_05(t *testing.T) {
	w := newWorld(t)
	a := w.register(caseA, uIO, caseOpts{})
	w.receipt(a.N, w.caKey)
	w.refusedToOpen(uIO, caseA, "forged receipt")
}

// ---------- tampering (FR-AUD-05) ----------

// asSuper changes a table behind the back of the add-only triggers.
func (w *world) asSuper(table, stmt string, args ...any) {
	w.t.Helper()
	for _, s := range []struct {
		q string
		a []any
	}{
		{`ALTER TABLE ` + table + ` DISABLE TRIGGER USER`, nil},
		{stmt, args},
		{`ALTER TABLE ` + table + ` ENABLE TRIGGER USER`, nil},
	} {
		res, err := w.super.Exec(s.q, s.a...)
		if err != nil {
			w.t.Fatal(err)
		}
		if s.a != nil {
			if n, _ := res.RowsAffected(); n != 1 {
				w.t.Fatalf("%s: %d rows", stmt, n)
			}
		}
	}
}

func TestTimeline_AChangedRecordRefusesTheCase_FR_AUD_05(t *testing.T) {
	for name, tamper := range map[string]func(w *world, last ledger.Block){
		"a changed case row": func(w *world, _ ledger.Block) {
			w.asSuper("cases", `UPDATE cases SET status = $1 WHERE case_ref = $2`, "accepted", caseA)
		},
		"a changed item row": func(w *world, _ ledger.Block) {
			w.asSuper("items", `UPDATE items SET status = $1 WHERE case_ref = $2 AND mark = 'M-1'`, "resealed", caseA)
		},
		"a changed block": func(w *world, last ledger.Block) {
			w.asSuper("ledger_blocks", `UPDATE ledger_blocks SET envelope = convert_to(replace(convert_from(envelope,'UTF8'),
				'Seal photograph missing', 'Seal photograph present'), 'UTF8') WHERE n = $1`, last.N)
		},
		// The last block of the ledger rewritten with its code: the chain holds, only the DSC signature tells.
		"a rewritten last block": func(w *world, last ledger.Block) {
			var env []byte
			if err := w.app.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, last.N).Scan(&env); err != nil && err != sql.ErrNoRows {
				w.t.Fatal(err)
			}
			changed := []byte(strings.Replace(string(env), "Seal photograph missing", "Seal photograph present", 1))
			code := ledger.Code(changed)
			w.asSuper("ledger_blocks", `UPDATE ledger_blocks SET envelope = $1, code = $2 WHERE n = $3`, changed, code[:], last.N)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.register(caseA, uIO, caseOpts{})
			last := w.apply(caseA, "case.rejected", map[string]any{"reason": "Seal photograph missing"}, uLM)
			w.timeline(uIO, caseA) // control: it opens before the change
			tamper(w, last)
			w.refusedToOpen(uIO, caseA, name)
		})
	}
}
