package api_test

// F5.16 (D-80): reminders inside the application. Computed when read, nothing stored.
//
//	GET /api/reminders   every signed-in role
//	200 {"due": [{"case_ref", "due_date", "overdue", "step"}],  soonest date first; step is one of "returned",
//	             "accept", "assign", "receive", "examine",
//	             "technical_review", "final_review"
//	     "seals": [{"case_ref", "mark", "description"}],         the Lab Manager only
//	     "certificates": [{"name", "until", "own"}]}            own; the Super Admin also those of all users

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

type dueReminder struct {
	CaseRef string `json:"case_ref"`
	DueDate string `json:"due_date"`
	Overdue bool   `json:"overdue"`
	Step    string `json:"step"`
}

type reminders struct {
	Due   []dueReminder `json:"due"`
	Seals []struct {
		CaseRef string `json:"case_ref"`
		Mark    string `json:"mark"`
	} `json:"seals"`
	Certificates []struct {
		Name  string `json:"name"`
		Until string `json:"until"`
		Own   bool   `json:"own"`
	} `json:"certificates"`
}

func (w *world) reminders(who string) (got reminders) {
	w.t.Helper()
	w.get(who, "/api/reminders", "reminders", &got)
	return got
}

// remindedOf checks the due cases each officer is reminded of; an officer who is not named is reminded of none.
func (w *world) remindedOf(what string, want map[string][]dueReminder) {
	w.t.Helper()
	for _, who := range []string{uSA, uLM, uAU, uIO, uIO2, uTL, uAN, uAN2} {
		got := w.reminders(who).Due
		if (len(got) > 0 || len(want[who]) > 0) && !reflect.DeepEqual(got, want[who]) {
			w.t.Errorf("%s: %s is reminded of %+v, want %+v", what, who, got, want[who])
		}
	}
}

func TestReminders_ADueCaseIsToldToTheOfficerWhoseStepItIs(t *testing.T) {
	w := newWorld(t)
	due := w.istDate(3)
	one := func(step string) []dueReminder { return []dueReminder{{caseA, due, false, step}} }
	w.register(caseA, uIO, caseOpts{due: due})
	w.register(caseB, uIO2, caseOpts{due: w.istDate(8), offence: offenceB}) // more than 7 days away
	w.remindedOf("submitted", map[string][]dueReminder{uLM: one("accept")})
	w.accept(caseA, "urgent")
	w.remindedOf("accepted", map[string][]dueReminder{uTL: one("assign")})
	w.assign(caseA, uAN, uAN)
	w.remindedOf("assigned", map[string][]dueReminder{uAN: one("receive")})
	w.receive(caseA, "M-1", uAN)
	w.receive(caseA, "M-2", uAN)
	w.remindedOf("received", map[string][]dueReminder{uAN: one("examine")})
	for _, mark := range []string{"M-1", "M-2"} {
		w.apply(caseA, "item.imaged", map[string]any{"items": []any{mark}, "imaged": photo(shaABC), "verified": photo(shaABC)}, uAN)
		w.apply(caseA, "report.signed", map[string]any{"items": []any{mark}, "reports": []any{map[string]any{
			"mark": mark, "report": photo(shaReport), "log": photo(shaABCD), "tool": "Cellebrite", "tool_version": "7.6"}}}, uAN)
	}
	w.remindedOf("technical review", map[string][]dueReminder{uTL: one("technical_review")})
	w.apply(caseA, "review.approved", releaseList(), uTL)
	w.remindedOf("final review", map[string][]dueReminder{uLM: one("final_review")})
	w.release(caseA)
	w.remindedOf("released", nil)
	w.reopen(caseA) // a reopened case is not reminded of
	w.remindedOf("reopened", nil)
}

func TestReminders_OverdueFromTheDayAfterInISTAndAHeldCaseIsLeftOut(t *testing.T) {
	w := newWorld(t)
	due := w.istDate(1)
	w.register(caseA, uIO, caseOpts{due: due})
	w.advance(24 * time.Hour)
	w.remindedOf("on the due date", map[string][]dueReminder{uLM: {{caseA, due, false, "accept"}}})
	w.advance(24 * time.Hour)
	w.remindedOf("the day after", map[string][]dueReminder{uLM: {{caseA, due, true, "accept"}}})
	w.hold(caseA)
	w.remindedOf("on hold", nil)
}

// Nobody is reminded of a review that the server would refuse to him or her (FR-WF-11), for work that the list of
// the items no longer shows.
func TestReminders_NoReviewForAnOfficerWhoMayNotTakeIt_FR_WF_11(t *testing.T) {
	w := newWorld(t)
	due := w.istDate(5)
	one := func(ref, step string) dueReminder { return dueReminder{ref, due, false, step} }
	// u-an received both items of case A, which u-an2 then examined. Nobody did that in case B.
	w.register(caseA, uIO, caseOpts{due: due})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	w.receive(caseA, "M-1", uAN)
	w.receive(caseA, "M-2", uAN)
	w.apply(caseA, "item.reassigned", map[string]any{"items": []any{"M-1", "M-2"}, "analyst": uAN2}, uTL, uAN, uAN2)
	w.examine(caseA, "M-1", uAN2)
	w.examine(caseA, "M-2", uAN2)
	w.register(caseB, uIO2, caseOpts{due: due, offence: offenceB})
	w.accept(caseB, "urgent")
	w.assign(caseB, uAN2, uAN2)
	w.examine(caseB, "M-1", uAN2)
	w.examine(caseB, "M-2", uAN2)

	w.appoint(uAN, uTL)
	from, _ := w.actingTimes(w.now)
	w.at(from)
	w.remindedOf("the former analyst acts as Team Lead", map[string][]dueReminder{
		uTL: {one(caseA, "technical_review"), one(caseB, "technical_review")},
		uAN: {one(caseB, "technical_review")},
	})

	// u-tl approved the technical review of case B and then acts as Lab Manager.
	w.at(from.AddDate(0, 0, 3)) // the first appointment is over
	w.apply(caseB, "review.approved", releaseList(), uTL)
	w.appoint(uTL, uLM)
	from, _ = w.actingTimes(w.now)
	w.at(from)
	w.remindedOf("the technical reviewer acts as Lab Manager", map[string][]dueReminder{
		uLM: {one(caseB, "final_review")},
		uTL: {one(caseA, "technical_review")},
	})
}

// In a reopened case whoever a change of analyst named was the analyst of the item (A1), and no reminder is sent.
func TestReminders_NoReviewForAReplacedAnalystOfAReopenedCase_FR_WF_11(t *testing.T) {
	w := newWorld(t)
	w.addAnalyst()
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.reopen(caseA)
	for _, p := range [][2]string{{uAN, uAN3}, {uAN3, uAN2}} {
		w.apply(caseA, "item.reassigned", map[string]any{"items": []any{"M-1"}, "analyst": p[1]}, uTL, p[0], p[1])
	}
	w.appoint(uAN3, uTL)
	w.during()
	w.remindedOf("the replaced analyst acts as Team Lead", map[string][]dueReminder{uAN3: {}})
	// The rule itself, which the reminders ask for every case that waits for a review.
	for who, want := range map[string]bool{uAN3: false, uTL: true} {
		tx, err := w.app.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		may, err := workflow.MayReview(t.Context(), tx, who, map[string]workflow.CaseState{caseA: workflow.CaseTechReview})
		if tx.Rollback(); err != nil || may[caseA] != want {
			t.Errorf("%s may review: %v %v, want %v", who, may[caseA], err, want)
		}
	}
}

// The finished cases of the past years are not read again on every first page.
func TestReminders_AFinishedCaseIsNotReadForItsDueDate(t *testing.T) {
	w := newWorld(t)
	due := w.istDate(1)
	w.toFinalReview(caseA, uIO) // two cases that the query must tell apart
	w.register(caseB, uIO, caseOpts{due: due, offence: offenceB})
	w.release(caseA)
	for _, ref := range []string{caseA, caseB} {
		if n := w.count(`SELECT count(*) FROM cases WHERE case_ref = $1 AND due_date IS NOT NULL`, ref); n != 1 {
			t.Fatalf("case %s has no due date", ref)
		}
	}
	soon := w.istDate(400)
	read := func(who string, role auth.Role) []string {
		tx, err := w.app.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		refs, err := api.Remindable(t.Context(), tx, who, role, soon)
		if err != nil {
			t.Fatal(err)
		}
		return refs
	}
	for _, status := range []string{"released", "resealed", "closed", "erased"} {
		if _, err := w.app.ExecContext(t.Context(), `UPDATE cases SET status = $1 WHERE case_ref = $2`, status, caseA); err != nil {
			t.Fatal(err)
		}
		for who, role := range map[string]auth.Role{uLM: auth.LabManager, uIO: auth.IO} {
			if got := read(who, role); !slices.Equal(got, []string{caseB}) {
				t.Errorf("%s case, %s: read %v, want %s only", status, who, got, caseB)
			}
		}
	}
}

func TestReminders_AReturnedCaseIsToldToItsIO(t *testing.T) {
	w := newWorld(t)
	due := w.istDate(2)
	w.register(caseA, uIO, caseOpts{due: due})
	w.apply(caseA, "case.rejected", map[string]any{"reason": "Seal photograph missing"}, uLM)
	w.remindedOf("returned", map[string][]dueReminder{uIO: {{caseA, due, false, "returned"}}})
}

func TestReminders_ABrokenSealWaitsForTheLabManager_F4_21(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	data := receiptOf("M-1")
	data["receipts"] = []any{map[string]any{"mark": "M-1", "seal": map[string]any{"intact": false,
		"seen": sealOf["M-1"], "registered": sealOf["M-1"], "note": "Tape cut", "photographs": []any{photo(shaABC)}}}}
	w.apply(caseA, "items.received", data, uAN)
	got := w.reminders(uLM)
	if len(got.Seals) != 1 || got.Seals[0].CaseRef != caseA || got.Seals[0].Mark != "M-1" {
		t.Errorf("the Lab Manager: %+v", got.Seals)
	}
	for _, who := range []string{uSA, uAU, uIO, uTL, uAN} {
		if s := w.reminders(who).Seals; len(s) > 0 {
			t.Errorf("%s is told of a broken seal: %+v", who, s)
		}
	}
}

// signInWithDSC signs who in as the sign-in page does, with the password, the code and the DSC token, and makes that
// the session of who. Only such a sign-in keeps the end date of a certificate (D-82, ADR-054).
func (w *world) signInWithDSC(who string) {
	w.t.Helper()
	const password = "a long password of the test"
	secret := bytes.Repeat([]byte{7}, 20)
	s := auth.Secrets{}
	if err := s.SetCredentials(w.ctx, w.app, who, password, secret); err != nil {
		w.t.Fatal(err)
	}
	var chain []*x509.Certificate
	for _, der := range w.chain(who) {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			w.t.Fatal(err)
		}
		chain = append(chain, c)
	}
	challenge := []byte("the challenge of one sign-in of " + who)
	token, sess, err := s.Authenticate(w.ctx, w.app, who, auth.Attempt{Password: password, Code: auth.TOTPCode(secret, w.now),
		Chain: chain, Challenge: challenge, ChallengeSig: w.signature(who, challenge)}, challenge, addrA, w.roots, w.now)
	if err != nil {
		w.t.Fatalf("sign in %s: %v", who, err)
	}
	w.logins[who] = &login{token, sess}
}

// The server holds the end date of a certificate from the sign-in with it.
func TestReminders_ADSCThatExpiresWithin30Days(t *testing.T) {
	w := newWorld(t) // every certificate ends in 1000 hours, about 41 days
	w.signInWithDSC(uSA)
	w.signInWithDSC(uLM)
	for _, who := range []string{uSA, uLM} {
		if c := w.reminders(who).Certificates; len(c) > 0 {
			t.Errorf("more than 30 days before, %s: %+v", who, c)
		}
	}
	w.advance(15 * 24 * time.Hour)
	w.logins = map[string]*login{}
	for _, who := range []string{uSA, uLM, uAU, uIO} {
		w.signInWithDSC(who)
	}
	until := w.ca.NotAfter.UTC().Format("2006-01-02T15:04:05Z")

	own := w.reminders(uLM).Certificates
	if len(own) != 1 || !own[0].Own || own[0].Name != "Manager Meera" || own[0].Until != until {
		t.Errorf("own: %+v", own)
	}
	if c := w.reminders(uIO).Certificates; len(c) != 1 || !c[0].Own || c[0].Until != until {
		t.Errorf("an officer who has signed nothing: %+v", c)
	}
	var names []string
	for _, c := range w.reminders(uSA).Certificates {
		names = append(names, c.Name)
		if c.Own != (c.Name == "Super Admin Sen") || c.Until != until {
			t.Errorf("super admin: %+v", c)
		}
	}
	for _, name := range []string{"Super Admin Sen", "Manager Meera", "Auditor Anand", "Inspector Sharma"} {
		if !slices.Contains(names, name) {
			t.Errorf("super admin is not told of %s: %v", name, names)
		}
	}
	if slices.Contains(names, "Inspector Iyer") {
		t.Errorf("a certificate of which the server has no sign-in is listed: %v", names)
	}
	// A sign-in with the certificate of before a renewal says nothing of the registered one.
	if _, err := w.app.ExecContext(w.ctx, `UPDATE users SET cert_sha256 = sha256('renewed') WHERE user_id = $1`, uLM); err != nil {
		t.Fatal(err)
	}
	for _, c := range w.reminders(uSA).Certificates {
		if c.Name == "Manager Meera" {
			t.Errorf("the certificate of before is told: %+v", c)
		}
	}
}

// The sign-in keeps the fingerprint and the end date of the DSC, and no certificate. The account of the server may
// add them and change neither.
func TestSignIn_KeepsTheEndDateOfTheDSC_D82(t *testing.T) {
	w := newWorld(t)
	w.signInWithDSC(uIO)
	der := w.chain(uIO)[0]
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	if n := w.count(`SELECT count(*) FROM sign_ins WHERE user_id = $1 AND cert_sha256 = $2 AND cert_not_after = $3`,
		uIO, sum[:], cert.NotAfter); n != 1 {
		t.Errorf("%d sign-ins with the certificate's fingerprint and end date", n)
	}
	for _, change := range []string{`UPDATE sign_ins SET cert_not_after = now()`, `UPDATE sign_ins SET cert_sha256 = NULL`} {
		if _, err := w.app.ExecContext(w.ctx, change); err == nil {
			t.Errorf("cms_app may run %s", change)
		}
	}
	if n := w.count(`SELECT count(*) FROM pg_indexes WHERE indexname = 'ledger_blocks_signer'`); n != 0 {
		t.Error("the index of the ledger's signers is still there")
	}
}

func TestReminders_NoSession(t *testing.T) {
	w := newWorld(t)
	if rec := w.call("", "GET", "/api/reminders", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("%d, want 401", rec.Code)
	}
}

// The second signatures that no other list told: a list of cancelled DSCs and the release of a hold.
func TestWaiting_AListOfCancelledDSCsAndAReleaseWaitForTheLabManager(t *testing.T) {
	type waiting struct {
		Lists []struct {
			StartedBy string `json:"started_by"`
		} `json:"lists"`
		Releases []struct {
			CaseRef string `json:"case_ref"`
		} `json:"releases"`
		Unknown bool `json:"releases_unknown"`
	}
	w := heldWorld(t)
	read := func(who string) (got waiting) {
		w.get(who, "/api/waiting", "waiting", &got)
		return got
	}
	if got := read(uLM); len(got.Releases) != 0 || len(got.Lists) != 0 || got.Unknown {
		t.Errorf("before the Auditor signed: %+v", got)
	}
	w.auditorSigns()
	w.firstSignature(w.prepareList(w.newer(2)))
	got := read(uLM)
	if len(got.Releases) != 1 || got.Releases[0].CaseRef != caseA || len(got.Lists) != 1 || got.Lists[0].StartedBy != "Super Admin Sen" {
		t.Errorf("the Lab Manager: %+v", got)
	}
	for _, who := range []string{uIO, uTL, uAN, uAU} {
		if got := read(who); len(got.Releases)+len(got.Lists) != 0 {
			t.Errorf("%s: %+v", who, got)
		}
	}
}
