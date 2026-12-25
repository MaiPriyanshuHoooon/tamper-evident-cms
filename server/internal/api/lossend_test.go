package api_test

// F9.6 (D-74, FR-ALR-04): after the lost records are back and match, the Lab Manager reads that work goes on and
// that the signatures are missing, and can still sign.

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestAlerts_AHoldThatEndedByItselfStaysAnOpenIncident_FR_ALR_04(t *testing.T) {
	a := newWorld(t)
	a.register(caseA, uIO, caseOpts{})
	w := withAuditor(a)
	lost := w.sessionBlock(caseA, "comment.added", uIO, comment("before the restore"))
	w.deliver()
	var r ledger.Receipt
	var code []byte
	if err := w.super.QueryRow(`SELECT alg, code, received_at, sig, late FROM receipts WHERE n = $1`, lost.N).
		Scan(&r.Alg, &code, &r.Time, &r.Sig, &r.Late); err != nil {
		t.Fatal(err)
	}
	asSuper := func(query string, args ...any) {
		t.Helper()
		tx, err := w.super.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	asSuper(`DELETE FROM receipts WHERE n = $1`, lost.N)
	asSuper(`DELETE FROM ledger_blocks WHERE n = $1`, lost.N)
	if _, err := w.aud.Compare(context.Background(), w.super); err != nil {
		t.Fatal(err)
	}
	asSuper(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, lost.N, lost.CaseRef, lost.CaseSeq, lost.ActionID, lost.Alg, lost.Code[:], lost.Envelope)
	asSuper(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)`,
		lost.N, r.Alg, code, r.Time, r.Sig, r.Late)
	w.advance(time.Minute)
	if _, err := w.aud.Check(context.Background(), w.super); err != nil {
		t.Fatal(err)
	}
	guard := workflow.Guard{DB: w.app, Auditor: w.sender, Roots: w.roots,
		Lists: &auth.RevocationLists{DB: w.app}, Now: func() time.Time { return w.now }}
	if _, err := guard.SyncHolds(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.deliver()

	var got struct {
		Incidents []struct {
			Ended *time.Time `json:"ended"`
		} `json:"incidents"`
	}
	w.get(uLM, "/api/alerts", "alerts", &got)
	if len(got.Incidents) != 1 || got.Incidents[0].Ended == nil {
		t.Fatalf("incidents %+v, want one that has ended", got.Incidents)
	}
	var dash struct {
		Alert *struct {
			Ended  bool   `json:"ended"`
			Detail string `json:"detail"`
		} `json:"alert"`
	}
	w.get(uLM, "/api/dashboard", "dashboard", &dash)
	if dash.Alert == nil || !dash.Alert.Ended || !strings.Contains(dash.Alert.Detail, "Work goes on, signatures missing") {
		t.Fatalf("dashboard alert %+v", dash.Alert)
	}
	if rec := w.call(uIO, http.MethodPost, "/api/actions/prepare", prepareBody("comment.added", caseA, comment("y"))); rec.Code != http.StatusOK {
		t.Fatalf("work after the hold ended: %d %s", rec.Code, rec.Body)
	}
}
