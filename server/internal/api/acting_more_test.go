package api_test

// F10.1, what the tests of acting_test.go leave open: actions of several signers and session actions by an acting
// officer, what such an officer may read and when, accounts that change, and an appointment that somebody wrote
// into the database.

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const uAN3 = "u-an3"

// addAnalyst adds a third analyst.
func (w *world) addAnalyst() {
	w.t.Helper()
	w.newOfficer(uAN3, "Analyst Three", auth.Analyst)
	p := w.userBlock("user.proposed", uSA, w.userRecord(uAN3))
	w.userBlock("user.confirmed", uLM, map[string]any{"proposal": p})
}

// during moves the clock into the appointments of appoint and returns their first and last moments.
func (w *world) during() (from, until time.Time) {
	from, until = w.actingTimes(w.now)
	w.at(from.Add(time.Hour))
	return from, until
}

func (w *world) actingIn(content []byte) (role, absent string) {
	w.t.Helper()
	var c struct{ Role, For string }
	if err := json.Unmarshal(content, &c); err != nil {
		w.t.Fatal(err)
	}
	return c.Role, c.For
}

// stillAccepted opens case A, which judges every block of it again, each at its own time.
func (w *world) stillAccepted() {
	w.t.Helper()
	if rec := w.call(uLM, "GET", "/api/cases/timeline"+q(caseA), nil); rec.Code != http.StatusOK {
		w.t.Errorf("the case does not pass its check again: %d %s", rec.Code, rec.Body)
	}
}

func TestActing_ChangeOfAnalystByAnActingTeamLead_FR_AUTH_06_FR_WF_04_FR_WF_11(t *testing.T) {
	w := newWorld(t)
	w.addAnalyst()
	receivedCase(w) // u-an has received M-1
	w.appoint(uAN3, uTL)
	w.during()
	p := w.start(uAN3, "item.reassigned", caseA, changeAnalyst(false))
	if role, absent := w.actingIn(p.Content); role != "team_lead" || absent != uTL {
		t.Errorf("content: %s", p.Content)
	}
	w.keptSignature(uAN, p, "present analyst")
	b := w.lastSignature(uAN2, p, "new analyst")
	w.checkBlock(b.Block, p, uAN3, uAN, uAN2)
	w.stillAccepted()
}

func TestActing_AnActingTeamLeadNamesNeitherHimselfAsNewNorAsPresentAnalyst_FR_WF_11(t *testing.T) {
	for name, who := range map[string]string{"as the new analyst": uAN2, "as the present analyst": uAN} {
		w := newWorld(t)
		receivedCase(w)
		w.appoint(who, uTL)
		w.during()
		for _, absent := range []bool{false, true} {
			w.wantError(w.tryPrepare(who, "item.reassigned", caseA, changeAnalyst(absent)),
				http.StatusForbidden, "not_allowed", name)
		}
	}
}

func TestActing_ChangeOfIOByAnActingLabManager_FR_AUTH_06_FR_WF_01(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	w.appoint(uTL, uLM)
	w.during()
	p := w.start(uTL, "case.io_changed", caseA, ioChange())
	if role, absent := w.actingIn(p.Content); role != "lab_manager" || absent != uLM {
		t.Errorf("content: %s", p.Content)
	}
	b := w.lastSignature(uIO2, p, "new IO")
	w.checkBlock(b.Block, p, uTL, uIO2)
	w.stillAccepted()
}

// The acting officer corrects what he or she signed as acting. A second signature of the Lab Manager, on a
// correction by an IO, is given by the Lab Manager alone: a block names one person acted for, that of its actor.
func TestActing_CorrectionsAndTheSecondSignature_FR_AUTH_06_FR_LED_05(t *testing.T) {
	w := newWorld(t)
	b := w.register(caseA, uIO, caseOpts{})
	w.appoint(uTL, uLM)
	_, until := w.during()
	accepted := acceptance("urgent", shaABC)
	accepted["checks"].(map[string]any)["notes"] = "Seals see"
	accept := w.prepare(uTL, "case.accepted", caseA, accepted)
	w.saved(w.commit(uTL, w.sig(uTL, accept)), 1, "accept as acting Lab Manager")
	n := int64(w.count(`SELECT max(n) FROM ledger_blocks WHERE case_ref = $1`, caseA))

	notes := map[string]any{"block": n, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "notes", "value": "Seals seen"}}}
	p := w.prepare(uTL, "record.corrected", caseA, notes)
	if role, absent := w.actingIn(p.Content); role != "lab_manager" || absent != uLM {
		t.Errorf("content: %s", p.Content)
	}
	w.saved(w.commit(uTL, w.sig(uTL, p)), 1, "correct as acting Lab Manager")

	byTeamLead := identityFix(b.N, newModel)
	byTeamLead["lab_manager"] = uTL
	w.wantError(w.tryPrepare(uIO, "record.corrected", caseA, byTeamLead),
		http.StatusUnprocessableEntity, "invalid", "the acting officer as second signer")
	w.stillAccepted()

	w.at(until)
	w.wantError(w.tryPrepare(uTL, "record.corrected", caseA, notes), http.StatusForbidden, "not_allowed", "after the end")
}

func TestActing_AnAnalystReadsAndCommentsAsTeamLeadOnlyInTheDates_FR_AUTH_06_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	// The appointment begins in two seconds, not tomorrow: a session action is checked against the sign-in, whose use
	// the router notes by the real clock, so the server's clock here stays with the real one.
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent") // u-an2 has no item of case A
	from := w.now.Truncate(time.Second).Add(2 * time.Second)
	until := from.Add(48 * time.Hour)
	id := w.userBlock("acting.proposed", uSA, map[string]any{"user_id": uAN2, "for": uTL, "role": "team_lead",
		"from": from.UTC().Format(time.RFC3339), "until": until.UTC().Format(time.RFC3339)})
	w.userBlock("user.confirmed", uLM, map[string]any{"proposal": id})

	closed := func(when string) {
		t.Helper()
		for _, path := range []string{"/api/cases/timeline", "/api/cases/record"} {
			w.wantError(w.call(uAN2, "GET", path+q(caseA), nil), http.StatusNotFound, "not_found", when+": "+path)
		}
		w.wantError(w.tryPrepare(uAN2, "comment.added", caseA, comment("x")), http.StatusNotFound, "not_found", when+": comment")
	}
	closed("before")
	time.Sleep(time.Until(from))
	w.at(time.Now())
	for _, path := range []string{"/api/cases/timeline", "/api/cases/record"} {
		if rec := w.call(uAN2, "GET", path+q(caseA), nil); rec.Code != http.StatusOK {
			t.Errorf("during: %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	// The screens of an analyst stay those of the own items.
	w.wantError(w.call(uAN2, "GET", "/api/cases/receive"+q(caseA), nil), http.StatusNotFound, "not_found", "receiving another's items")

	p := w.prepare(uAN2, "comment.added", caseA, comment("Please send the list of seals."))
	if role, absent := w.actingIn(p.Content); role != "team_lead" || absent != uTL {
		t.Errorf("content: %s", p.Content)
	}
	saved := w.saved(w.commit(uAN2, map[string]any{"id": p.ID}), 1, "comment as acting Team Lead")[0]
	if e := w.envelope(saved.Block); e.Session == 0 || len(e.Signatures) != 0 {
		t.Errorf("a comment is a session action: %+v", e)
	}
	w.stillAccepted()
	w.at(until)
	closed("after")
}

func TestActing_AClosedOrChangedAccountEndsTheRights_FR_AUTH_06_FR_ADM_04(t *testing.T) {
	for name, change := range map[string]func(w *world){
		"the person acted for is closed":        func(w *world) { w.changeUser(uTL, auth.TeamLead, false) },
		"the person acted for has another role": func(w *world) { w.changeUser(uTL, auth.IO, true) },
		"the acting officer has another role":   func(w *world) { w.changeUser(uAN2, auth.IO, true) },
	} {
		w := newWorld(t)
		acceptedCase(w)
		w.appoint(uAN2, uTL)
		change(w)
		w.during()
		if a := w.me(uAN2).Acting; a != nil {
			t.Errorf("%s: me says acting %+v", name, a)
		}
		rec := w.assignCall(uAN2, uAN, uAN)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: assign: %d %s", name, rec.Code, rec.Body)
		}
	}
}

// Two blocks written past the checks, in the form of an appointment, with signatures that do not verify.
func TestActing_AnAppointmentWrittenIntoTheDatabaseGivesNothing_FR_AUTH_06_FR_AUD_03(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	forge := func(who, action string, data map[string]any) string {
		t.Helper()
		s := w.signed("", action, data, who)
		s.Signatures[0].Sig = base64.StdEncoding.EncodeToString(w.signature(uAN2, s.Content))
		if _, err := ledger.AppendChecked(context.Background(), w.app, s, w.now,
			func(context.Context, *sql.Tx, ledger.Block) error { return nil }); err != nil {
			t.Fatal(err)
		}
		_, id, err := ledger.ReadContent(s.Content)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	from := w.now.Add(time.Hour).UTC().Truncate(time.Second)
	p := forge(uSA, "acting.proposed", map[string]any{"user_id": uAN2, "for": uTL, "role": "team_lead",
		"from": from.Format(time.RFC3339), "until": from.Add(72 * time.Hour).Format(time.RFC3339)})
	forge(uLM, "user.confirmed", map[string]any{"proposal": p})
	w.at(from.Add(time.Hour))
	if a := w.me(uAN2).Acting; a != nil {
		t.Errorf("me says acting %+v", a)
	}
	w.wantError(w.assignCall(uAN2, uAN, uAN), http.StatusForbidden, "not_allowed", "assign")
}

// The matrix refuses an admin and the Auditor every case action; no appointment changes that, and the acting
// officer gets nothing that neither role may do.
func TestActing_NothingTheMatrixRefusesBothRoles_FR_AUTH_03_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	w.appoint(uTL, uLM)
	w.during()
	for _, action := range []string{"items.received", "items.returned", "case.registered", "report.downloaded"} {
		w.wantError(w.tryPrepare(uTL, action, caseA, map[string]any{}), http.StatusForbidden, "not_allowed", action)
	}
	for _, path := range []string{"/api/drafts", "/api/users", "/api/alerts"} {
		if rec := w.call(uTL, "GET", path, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}

func TestActing_AWaitingEarlyEndSaysThatItIsOne_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	id := w.appoint(uAN2, uTL)
	w.userSaved(uSA, w.prepareUser(uSA, endOf(id)))
	var waiting struct {
		UserChanges []struct {
			Acting *struct{ Ends bool }
		} `json:"user_changes"`
	}
	w.get(uLM, "/api/waiting", "waiting", &waiting)
	if len(waiting.UserChanges) != 1 || waiting.UserChanges[0].Acting == nil || !waiting.UserChanges[0].Acting.Ends {
		t.Errorf("waiting: %+v", waiting)
	}
}

func TestActing_TheActingTeamLeadIsNotOfferedAsAnalyst_FR_AUTH_06_FR_WF_03(t *testing.T) {
	w := newWorld(t)
	w.appoint(uAN2, uTL)
	offered := func(who, query string) (ids []string) {
		var d struct {
			Analysts []struct {
				UserID string `json:"user_id"`
			}
		}
		w.get(who, "/api/dashboard"+query, "dashboard", &d)
		for _, a := range d.Analysts {
			ids = append(ids, a.UserID)
		}
		return ids
	}
	all := offered(uTL, "")
	_, until := w.actingTimes(w.now)
	w.at(until.Add(-time.Hour))
	if got := offered(uAN2, "?as=team_lead"); slices.Contains(got, uAN2) || len(got) != len(all)-1 {
		t.Errorf("offered to the acting Team Lead: %v, to the Team Lead: %v", got, all)
	}
}
