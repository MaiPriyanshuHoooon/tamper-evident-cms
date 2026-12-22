package api_test

// POST /api/actions/prepare, /commit and /{id}/reveal (SDS 3.1 to 3.3, 3.7, 9;
// FR-LED-06, FR-WF-09, FR-AUTH-03, FR-ITEM-05, D-19), and sign-out in the audit
// log (FR-AUTH-04, FR-LOG-01).
//
// The answers a refusal gives (status, Cms-Error):
//
//	400 bad_request       not one JSON object of the known fields
//	413 too_large         a body over 1 MiB (audit S11)
//	403 not_allowed       the role may not take the action
//	404 not_found         a case that is unknown or not the caller's: the same answer
//	404 not_prepared      no prepared action of this caller with this ID: unknown, another's, used or expired
//	409 out_of_order      the case is not in a state for the action
//	409 held              the case is on hold
//	409 second_signature  the action needs a second officer (not built: see the report of F5.7)
//	409 not_available     report.released and report.downloaded wait for F6.8 (audit S12)
//	409 use_reveal        a reveal sent to the general commit
//	422 unknown_action, invalid, signature

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type prepared struct {
	ID      string `json:"id"`
	Content []byte `json:"content"`
}

func prepareBody(action, caseRef string, data any) map[string]any {
	return map[string]any{"action": action, "case_ref": caseRef, "data": data}
}

func (w *world) tryPrepare(who, action, caseRef string, data any) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/actions/prepare", prepareBody(action, caseRef, data))
}

func (w *world) prepare(who, action, caseRef string, data any) prepared {
	w.t.Helper()
	var p prepared
	w.json(w.tryPrepare(who, action, caseRef, data), &p, "prepare "+action+" "+caseRef+" by "+who)
	if p.ID == "" || len(p.Content) == 0 {
		w.t.Fatalf("prepare %s: no id or content: %+v", action, p)
	}
	return p
}

// sig is one entry of the commit list, signed by the officer's token.
func (w *world) sig(who string, p prepared) map[string]any {
	return map[string]any{"id": p.ID, "chain": w.chain(who), "signature": w.signature(who, p.Content)}
}

func (w *world) commit(who string, actions ...map[string]any) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/actions/commit", map[string]any{"actions": actions})
}

type savedBlock struct {
	Block int64  `json:"block"`
	Code  string `json:"code"`
}

// saved wants a successful commit and checks that each answer names a stored block and its code.
func (w *world) saved(rec *httptest.ResponseRecorder, want int, what string) []savedBlock {
	w.t.Helper()
	var out struct{ Blocks []savedBlock }
	w.json(rec, &out, what)
	if len(out.Blocks) != want {
		w.t.Fatalf("%s: %d blocks in the answer, want %d", what, len(out.Blocks), want)
	}
	for _, b := range out.Blocks {
		code := w.block(b.Block).Code
		if got := hex.EncodeToString(code[:]); got != b.Code {
			w.t.Fatalf("%s: code of block %d is %s, the answer says %s", what, b.Block, got, b.Code)
		}
	}
	return out.Blocks
}

func (w *world) block(n int64) ledger.Block {
	w.t.Helper()
	var raw []byte
	if err := w.app.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, n).Scan(&raw); err != nil {
		w.t.Fatalf("block %d: %v", n, err)
	}
	b, err := ledger.FromEnvelope(raw)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *world) envelope(n int64) ledger.Envelope {
	w.t.Helper()
	e, err := ledger.ParseEnvelope(w.block(n).Envelope)
	if err != nil {
		w.t.Fatal(err)
	}
	return e
}

func (w *world) pending() int { return w.count(`SELECT count(*) FROM pending_actions`) }

func comment(text string) map[string]any { return map[string]any{"text": text} }

// ---------- prepare ----------

func TestPrepare_ServerMakesTheExactBytesWithItsOwnTimeCallerAndID_FR_LED_06(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	before := w.blocks()
	w.advance(90 * time.Second)

	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "Seal photograph missing"})
	if _, id, err := ledger.ReadContent(p.Content); err != nil || id != p.ID {
		t.Fatalf("content is not ledger content with the returned id: id %q, err %v", id, err)
	}
	var c struct {
		Action, Actor, Case, Role, ID, Time string
		Data                                map[string]any
	}
	if err := json.Unmarshal(p.Content, &c); err != nil {
		t.Fatal(err)
	}
	if c.Action != "case.rejected" || c.Actor != uLM || c.Case != caseA || c.Role != "lab_manager" ||
		c.Time != w.now.Format("2006-01-02T15:04:05Z") || c.Data["reason"] != "Seal photograph missing" || len(c.Data) != 1 {
		t.Errorf("content %s", p.Content)
	}
	if again := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "Seal photograph missing"}); again.ID == p.ID {
		t.Error("two prepared actions have one ID")
	}
	if w.blocks() != before {
		t.Error("prepare saved a block")
	}
}

func TestPrepare_CallerCannotChooseActorRoleTimeIDOrSession_FR_LED_06(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	for field, v := range map[string]any{"actor": uIO, "role": "io", "time": "2020-01-01T00:00:00Z",
		"id": strings.Repeat("0", 32), "session": 1} {
		body := prepareBody("comment.added", caseA, comment("x"))
		body[field] = v
		w.wantError(w.call(uLM, "POST", "/api/actions/prepare", body), http.StatusBadRequest, "bad_request", "field "+field)
	}
	for _, raw := range []string{`[]`, `{"action":"comment.added"} {}`, `not json`, ``} {
		w.wantError(w.call(uLM, "POST", "/api/actions/prepare", []byte(raw)), http.StatusBadRequest, "bad_request", "body "+raw)
	}
	if w.pending() != 0 {
		t.Error("a refused request kept an action")
	}
}

func TestPrepare_RefusesEarlyWhatTheCallerMayNotDo_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN)
	before := w.blocks()
	for _, c := range []struct {
		who, action, ref string
		data             any
		status           int
		code             string
	}{
		{uAN, "case.accepted", caseB, acceptance("urgent", shaABC), 403, "not_allowed"},
		{uIO, "items.assigned", caseA, assignment(uAN, uAN), 403, "not_allowed"},
		{uTL, "report.signed", caseA, map[string]any{}, 403, "not_allowed"},
		{uIO, "comment.added", caseB, comment("x"), 404, "not_found"},
		{uAN, "comment.added", caseB, comment("x"), 404, "not_found"},
		{uAN2, "items.received", caseA, receiptOf("M-1"), 404, "not_found"},
		{uLM, "case.accepted", caseA, acceptance("urgent", shaABC), 409, "out_of_order"},
		{uLM, "case.shredded", caseA, map[string]any{}, 422, "unknown_action"},
		{uLM, "hold.released", caseA, map[string]any{}, 422, "unknown_action"},
		{uLM, "user.confirmed", "", map[string]any{}, 422, "unknown_action"},
	} {
		w.wantError(w.tryPrepare(c.who, c.action, c.ref, c.data), c.status, c.code, c.action+" on "+c.ref+" by "+c.who)
	}
	if w.pending() != 0 || w.blocks() != before {
		t.Error("a refused prepare kept an action or saved a block")
	}
}

func TestPrepare_UnknownAndAnothersCaseGiveTheSameAnswer_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	w.accept(caseB, "urgent")
	w.assign(caseB, uAN2, uAN2)
	for _, c := range []struct {
		who, action string
		data        any
	}{
		{uIO, "comment.added", comment("x")},
		{uIO, "items.returned", map[string]any{}},
		{uAN, "comment.added", comment("x")},
		{uAN, "items.received", receiptOf("M-1")},
		{uAN, "secret.revealed", map[string]any{"items": []any{"M-1"}}},
	} {
		theirs, none := w.tryPrepare(c.who, c.action, caseB, c.data), w.tryPrepare(c.who, c.action, noCase, c.data)
		w.wantError(theirs, http.StatusNotFound, "not_found", c.action+" on another's case")
		if theirs.Code != none.Code || theirs.Body.String() != none.Body.String() ||
			theirs.Header().Get("Cms-Error") != none.Header().Get("Cms-Error") {
			t.Errorf("%s by %s: another's case %d %q, unknown case %d %q; want one answer",
				c.action, c.who, theirs.Code, theirs.Body, none.Code, none.Body)
		}
	}
}

// limit of this ticket: no screen, endpoint or signing-program rule lets a second
// officer sign the same content yet. The co-signing ticket replaces this test.
func TestPrepare_ActionNeedingASecondSignerIsRefusedForNow_FR_WF_09(t *testing.T) {
	w := newWorld(t)
	first := w.register(caseA, uIO, caseOpts{})
	w.wantError(w.tryPrepare(uLM, "case.io_changed", caseA, map[string]any{"new_io": uIO2, "reason": "Transfer"}),
		http.StatusConflict, "second_signature", "change of IO")
	w.accept(caseA, "urgent")
	w.wantError(w.tryPrepare(uIO, "record.corrected", caseA, map[string]any{"block": first.N, "reason": "Typing mistake",
		"lab_manager": uLM, "changes": []any{map[string]any{"field": "model", "mark": "M-1", "value": "X9"}}}),
		http.StatusConflict, "second_signature", "identity correction")
	w.assign(caseA, uAN, uAN)
	w.receive(caseA, "M-1", uAN)
	w.wantError(w.tryPrepare(uTL, "item.reassigned", caseA, map[string]any{"items": []any{"M-1"}, "analyst": uAN2}),
		http.StatusConflict, "second_signature", "change of analyst after receipt")

	// The same actions with one signer work.
	p := w.prepare(uTL, "item.reassigned", caseA, map[string]any{"items": []any{"M-2"}, "analyst": uAN2})
	w.saved(w.commit(uTL, w.sig(uTL, p)), 1, "change of analyst before receipt")
	p = w.prepare(uIO, "record.corrected", caseA, map[string]any{"block": first.N, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "offence", "value": "Forgery"}}})
	w.saved(w.commit(uIO, w.sig(uIO, p)), 1, "free text correction")
}

func TestActions_ABodyOverOneMegabyteIsRefused_S11(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	big := comment(strings.Repeat("a", 1<<20))
	w.wantError(w.tryPrepare(uLM, "comment.added", caseA, big), http.StatusRequestEntityTooLarge, "too_large", "prepare")
	w.wantError(w.commit(uLM, map[string]any{"id": strings.Repeat("a", 1<<20)}), http.StatusRequestEntityTooLarge, "too_large", "commit")
}

// ---------- commit ----------

func TestCommit_SavesOneSignedBlockOverThePreparedBytes_FR_WF_09(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	before := w.blocks()
	p := w.prepare(uLM, "case.accepted", caseA, acceptance("critical", shaABC))
	w.advance(time.Minute)
	b := w.saved(w.commit(uLM, w.sig(uLM, p)), 1, "accept")[0]
	e := w.envelope(b.Block)
	if !bytes.Equal(e.Content, p.Content) {
		t.Errorf("the block holds %s, the officer signed %s", e.Content, p.Content)
	}
	if !e.SavedAt.Equal(w.now) || e.Session != 0 || len(e.Signatures) != 1 || e.Signatures[0].By != uLM {
		t.Fatalf("envelope %+v", e)
	}
	if e.Signatures[0].Certs[0] != base64.StdEncoding.EncodeToString(w.officers[uLM].der) || len(e.Signatures[0].CRLs) == 0 {
		t.Error("the block must hold the certificate chain and the revocation lists used")
	}
	// The check the Auditor and every later reader make, over the stored bytes.
	if err := auth.CheckSignature(w.ctx, w.lists, e.Signatures[0], e.Content, w.roots,
		sha256.Sum256(w.officers[uLM].der), e.SavedAt); err != nil {
		t.Errorf("the stored signature does not verify: %v", err)
	}
	if w.blocks() != before+1 || w.pending() != 0 ||
		w.count(`SELECT count(*) FROM cases WHERE status = 'accepted' AND priority_approved = 'critical'`) != 1 {
		t.Error("want one block, the pending action gone and the working row written")
	}
}

func TestCommit_AUsedActionCannotBeSentAgain_FR_LED_06(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "Seal photograph missing"})
	entry := w.sig(uLM, p)
	w.saved(w.commit(uLM, entry), 1, "first")
	n := w.blocks()
	w.wantError(w.commit(uLM, entry), http.StatusNotFound, "not_prepared", "replay")
	if w.blocks() != n {
		t.Error("the replay saved a block")
	}
}

func TestCommit_AnotherUsersActionIsRefusedLikeAnUnknownOne_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	n := w.blocks()
	theirs := w.commit(uTL, w.sig(uLM, p)) // even with the owner's own signature
	w.wantError(theirs, http.StatusNotFound, "not_prepared", "another's")
	unknown := w.commit(uTL, map[string]any{"id": strings.Repeat("0", 32), "chain": w.chain(uTL), "signature": []byte("x")})
	if theirs.Body.String() != unknown.Body.String() {
		t.Errorf("another's %q, unknown %q: want one answer", theirs.Body, unknown.Body)
	}
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	w.saved(w.commit(uLM, w.sig(uLM, p)), 1, "the owner afterwards")
}

func TestCommit_WrongSignatureSavesNothingAndMayBeTriedAgain_FR_SIG_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	n := w.blocks()
	changed := bytes.Replace(p.Content, []byte(`"r"`), []byte(`"s"`), 1)
	for name, entry := range map[string]map[string]any{
		"signature over changed bytes":    {"id": p.ID, "chain": w.chain(uLM), "signature": w.signature(uLM, changed)},
		"another officer's key":           {"id": p.ID, "chain": w.chain(uLM), "signature": w.signature(uTL, p.Content)},
		"another officer's own DSC":       w.sig(uTL, p),
		"no signature":                    {"id": p.ID},
		"a certificate that is not a DSC": {"id": p.ID, "chain": [][]byte{[]byte("junk")}, "signature": w.signature(uLM, p.Content)},
		"signature without its chain":     {"id": p.ID, "signature": w.signature(uLM, p.Content)},
	} {
		w.wantError(w.commit(uLM, entry), http.StatusUnprocessableEntity, "signature", name)
	}
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	w.saved(w.commit(uLM, w.sig(uLM, p)), 1, "the right signature")
}

// The signing program sends the officer's certificate alone; the server then finds the issuer among its own roots.
func TestCommit_CertificateWithoutItsIssuer_FR_SIG_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	alone := func(by string) map[string]any {
		return map[string]any{"id": p.ID, "chain": w.chain(by)[:1], "signature": w.signature(by, p.Content)}
	}
	w.wantError(w.commit(uLM, alone(uTL)), http.StatusUnprocessableEntity, "signature", "another officer's certificate alone")
	w.saved(w.commit(uLM, alone(uLM)), 1, "the officer's certificate alone")
}

func TestCommit_PreparedContentLastsTenMinutes_SDS_3_3(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	late := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	intime := w.prepare(uLM, "case.rejected", caseB, map[string]any{"reason": "r"})
	w.advance(10*time.Minute - time.Second)
	w.saved(w.commit(uLM, w.sig(uLM, intime)), 1, "after 9 min 59 s")
	w.advance(2 * time.Second)
	n := w.blocks()
	// Still within the 11 minutes that the ledger allows, so only the expiry can refuse it.
	w.wantError(w.commit(uLM, w.sig(uLM, late)), http.StatusNotFound, "not_prepared", "after 10 min 1 s")
	if w.blocks() != n {
		t.Error("an expired action was saved")
	}
}

func TestCommit_ACaseThatChangedMeanwhileIsRefused_SDS_3_3(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	accept := w.prepare(uLM, "case.accepted", caseA, acceptance("urgent", shaABC))
	reject := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	w.saved(w.commit(uLM, w.sig(uLM, accept)), 1, "accept")
	n := w.blocks()
	w.wantError(w.commit(uLM, w.sig(uLM, reject)), http.StatusConflict, "out_of_order", "reject after accept")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

func TestCommit_DataTheWorkflowRefusesSavesNothing_FR_WF_02(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	n := w.blocks()
	rec := w.tryPrepare(uLM, "case.rejected", caseA, map[string]any{"why": "x"})
	if rec.Code == http.StatusOK { // prepare may check the data, or leave it to commit
		var p prepared
		w.json(rec, &p, "prepare")
		rec = w.commit(uLM, w.sig(uLM, p))
	}
	w.wantError(rec, http.StatusUnprocessableEntity, "invalid", "a rejection with no reason")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

func TestCommit_AssignmentsOfSeveralCasesAreAllOrNone_D_19(t *testing.T) {
	w := newWorld(t)
	for ref, io := range map[string]string{caseA: uIO, caseB: uIO2} {
		w.register(ref, io, caseOpts{})
		w.accept(ref, "urgent")
	}
	a := w.prepare(uTL, "items.assigned", caseA, assignment(uAN, uAN))
	b := w.prepare(uTL, "items.assigned", caseB, assignment(uAN2, uAN2))
	n := w.blocks()
	bad := w.sig(uTL, b)
	bad["signature"] = w.signature(uTL, a.Content)
	w.wantError(w.commit(uTL, w.sig(uTL, a), bad), http.StatusUnprocessableEntity, "signature", "one bad of two")
	unknown := w.sig(uTL, b)
	unknown["id"] = strings.Repeat("0", 32)
	w.wantError(w.commit(uTL, w.sig(uTL, a), unknown), http.StatusNotFound, "not_prepared", "one unknown of two")
	w.wantError(w.commit(uTL, w.sig(uTL, a), w.sig(uTL, a)), http.StatusUnprocessableEntity, "invalid", "one action twice")
	if w.blocks() != n || w.count(`SELECT count(*) FROM items WHERE analyst IS NOT NULL`) != 0 {
		t.Fatal("a refused click saved something")
	}
	got := w.saved(w.commit(uTL, w.sig(uTL, a), w.sig(uTL, b)), 2, "both")
	if got[1].Block != got[0].Block+1 || w.count(`SELECT count(*) FROM items WHERE analyst IS NOT NULL`) != 4 {
		t.Errorf("blocks %v", got)
	}
}

func TestCommit_OnlyAssignmentsGoTogether_AndAnEmptyListIsRefused_D_19(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	a := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	b := w.prepare(uLM, "case.rejected", caseB, map[string]any{"reason": "r"})
	n := w.blocks()
	w.wantError(w.commit(uLM, w.sig(uLM, a), w.sig(uLM, b)), http.StatusUnprocessableEntity, "invalid", "two rejections")
	w.wantError(w.commit(uLM), http.StatusBadRequest, "bad_request", "empty list")
	w.wantError(w.call(uLM, "POST", "/api/actions/commit", map[string]any{}), http.StatusBadRequest, "bad_request", "no list")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

// ---------- session actions (audit S6) ----------

func TestCommit_SessionActionCarriesTheServersSignInNumber_ADR_014(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uIO, "comment.added", caseA, comment("Seal checked"))
	l := w.as(uIO)
	n := w.blocks()
	w.wantError(w.call(uIO, "POST", "/api/actions/commit",
		map[string]any{"actions": []any{map[string]any{"id": p.ID, "session": 999}}}),
		http.StatusBadRequest, "bad_request", "a session number from the caller")
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	// api.ts sends chain and signature; a session action has none.
	b := w.saved(w.commit(uIO, map[string]any{"id": p.ID, "chain": []any{}, "signature": ""}), 1, "comment")[0]
	if e := w.envelope(b.Block); e.Session != l.sess.SignInNo || len(e.Signatures) != 0 {
		t.Errorf("session %d with %d signatures, want sign-in %d and none", e.Session, len(e.Signatures), l.sess.SignInNo)
	}

	// Committed after a new sign-in: the number is that of the sign-in that sends it.
	p = w.prepare(uIO, "comment.added", caseA, comment("Again"))
	delete(w.logins, uIO)
	second := w.as(uIO)
	b = w.saved(w.commit(uIO, map[string]any{"id": p.ID}), 1, "comment")[0]
	if e := w.envelope(b.Block); e.Session != second.sess.SignInNo || e.Session == l.sess.SignInNo {
		t.Errorf("session %d, want %d", e.Session, second.sess.SignInNo)
	}
}

// ---------- hold ----------

func TestActions_ACaseOnHoldRefusesPrepareAndCommit_FR_WF_10(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	w.hold(caseA)
	n := w.blocks()
	w.wantError(w.commit(uLM, w.sig(uLM, p)), http.StatusConflict, "held", "commit")
	w.wantError(w.tryPrepare(uIO, "comment.added", caseA, comment("x")), http.StatusConflict, "held", "prepare")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

// ---------- release and download wait for F6.8 (audit S12) ----------

// F6.8 (recalculate the file fingerprints before a release or a download)
// replaces this test.
func TestCommit_ReleaseAndDownloadAreRefusedUntilF6_8_S12(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.wantError(w.tryPrepare(uLM, "report.released", caseA, releaseList()), http.StatusConflict, "not_available", "prepare release")

	// A prepared row made anyway, with the columns of SDS 2.4: commit still refuses it.
	plant := func(who, action string, data map[string]any) prepared {
		t.Helper()
		c := w.content(who, caseA, action, data)
		_, id, err := ledger.ReadContent(c)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.app.Exec(`INSERT INTO pending_actions (id, user_id, content, expires_at) VALUES ($1, $2, $3, $4)`,
			id, who, c, w.now.Add(10*time.Minute)); err != nil {
			t.Fatal(err)
		}
		return prepared{ID: id, Content: c}
	}
	p := plant(uLM, "report.released", releaseList())
	n := w.blocks()
	w.wantError(w.commit(uLM, w.sig(uLM, p)), http.StatusConflict, "not_available", "commit release")
	if w.blocks() != n {
		t.Fatal("a release was saved")
	}

	w.release(caseA)
	w.wantError(w.tryPrepare(uIO, "report.downloaded", caseA, releaseList()), http.StatusConflict, "not_available", "prepare download")
	p = plant(uIO, "report.downloaded", releaseList())
	n = w.blocks()
	w.wantError(w.commit(uIO, map[string]any{"id": p.ID}), http.StatusConflict, "not_available", "commit download")
	if w.blocks() != n {
		t.Error("a download was saved")
	}
}

// ---------- reveal ----------

// lockedCase is case A with a lock PIN on M-1, received by u-an; M-2 is u-an2's.
func (w *world) lockedCase() {
	w.t.Helper()
	w.register(caseA, uIO, caseOpts{lock: true})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	w.receive(caseA, "M-1", uAN)
}

var revealData = map[string]any{"items": []any{"M-1"}}

func (w *world) reveal(who string, p prepared) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/actions/"+p.ID+"/reveal",
		map[string]any{"chain": w.chain(who), "signature": w.signature(who, p.Content)})
}

// captureLog collects everything the server logs during the test.
func captureLog(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

// noPlaintext fails if the value is in any column of any table, in text, hex or base64.
func (w *world) noPlaintext(value string) {
	w.t.Helper()
	rows, err := w.super.Query(`SELECT quote_ident(table_name) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	if err != nil {
		w.t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			w.t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	forms := []string{value, hex.EncodeToString([]byte(value)), base64.StdEncoding.EncodeToString([]byte(value))}
	for _, table := range tables {
		for _, f := range forms {
			// A bytea column prints as hex, so text kept as bytes is found by its hex form.
			if n := w.count(`SELECT count(*) FROM `+table+` r WHERE strpos(r::text, $1) > 0`, f); n != 0 {
				w.t.Errorf("table %s holds the secret", table)
			}
		}
	}
}

func noSecretIn(t *testing.T, where, text, value string) {
	t.Helper()
	for _, f := range []string{value, hex.EncodeToString([]byte(value)), base64.StdEncoding.EncodeToString([]byte(value))} {
		if strings.Contains(text, f) {
			t.Errorf("%s holds the lock secret", where)
		}
	}
}

func TestReveal_SavesTheSignedBlockThenShowsTheSecretOnce_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	log := captureLog(t)
	w.lockedCase()
	p := w.prepare(uAN, "secret.revealed", caseA, revealData)
	noSecretIn(t, "the content to sign", string(p.Content), devicePIN)
	n := w.blocks()
	rec := w.reveal(uAN, p)
	var out struct {
		Block  int64
		Code   string
		Secret []byte
	}
	w.json(rec, &out, "reveal")
	if string(out.Secret) != devicePIN {
		t.Fatalf("secret %q", out.Secret)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the answer may be cached")
	}
	code := w.block(out.Block).Code
	if w.blocks() != n+1 || hex.EncodeToString(code[:]) != out.Code {
		t.Fatal("want one block, named in the answer")
	}
	if e := w.envelope(out.Block); !bytes.Equal(e.Content, p.Content) || len(e.Signatures) != 1 || e.Signatures[0].By != uAN {
		t.Errorf("block %s", e.Content)
	}
	w.wantError(w.reveal(uAN, p), http.StatusNotFound, "not_prepared", "a second time")
	if w.blocks() != n+1 {
		t.Error("the second call saved a block")
	}
	w.noPlaintext(devicePIN)
	noSecretIn(t, "the server's log", log.String(), devicePIN)
}

func TestReveal_SavedButNotReadableAnswers200WithoutTheSecret_D_33(t *testing.T) {
	w := newWorld(t)
	w.lockedCase()
	cfg := w.config()
	cfg.LockKey = lockKeyFile(t) // not the key that sealed the PIN
	w.serve(cfg)
	p := w.prepare(uAN, "secret.revealed", caseA, revealData)
	n := w.blocks()
	var out map[string]any
	w.json(w.reveal(uAN, p), &out, "reveal")
	if _, has := out["secret"]; has || len(out) != 2 || out["block"] == nil || out["code"] == nil {
		t.Errorf("answer %v, want block and code only", out)
	}
	if w.blocks() != n+1 {
		t.Error("the reveal block must stay")
	}
}

func TestReveal_RefusalsSaveNothingAndShowNothing_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	w.lockedCase()
	w.wantError(w.tryPrepare(uAN2, "secret.revealed", caseA, revealData), http.StatusForbidden, "not_allowed",
		"the analyst of the other item")
	p := w.prepare(uAN, "secret.revealed", caseA, revealData)
	other := w.prepare(uAN, "comment.added", caseA, comment("x"))
	n := w.blocks()
	w.wantError(w.commit(uAN, w.sig(uAN, p)), http.StatusConflict, "use_reveal", "through the general commit")
	w.wantError(w.reveal(uAN2, p), http.StatusNotFound, "not_prepared", "another's")
	w.wantError(w.reveal(uAN, other), http.StatusNotFound, "not_prepared", "an action that is no reveal")
	rec := w.call(uAN, "POST", "/api/actions/"+p.ID+"/reveal",
		map[string]any{"chain": w.chain(uAN), "signature": w.signature(uAN2, p.Content)})
	w.wantError(rec, http.StatusUnprocessableEntity, "signature", "a wrong signature")
	noSecretIn(t, "a refusal", rec.Body.String(), devicePIN)
	w.advance(10*time.Minute + time.Second)
	w.wantError(w.reveal(uAN, p), http.StatusNotFound, "not_prepared", "expired")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

// ---------- sign-out ----------

func TestSignOut_IsWrittenToTheAuditLog_FR_LOG_01(t *testing.T) {
	w := newWorld(t)
	before := len(w.audit())
	if rec := w.call(uTL, "POST", "/api/sign-out", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("sign-out = %d", rec.Code)
	}
	ev := w.audit()
	if len(ev) != before+1 {
		t.Fatalf("%d new audit events, want 1", len(ev)-before)
	}
	got := ev[len(ev)-1]
	want := map[string]string{"action": "signout", "result": "ok", "user_id": uTL, "role": "team_lead",
		"ip": addrA, "time": w.now.Format("2006-01-02T15:04:05Z")}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("event %s = %q, want %q", k, got[k], v)
		}
	}
}
