package api_test

// F5.9: actions with two or three signers (D-45; SDS 3.3, 3.6, 10.3; FR-WF-04, FR-WF-09, FR-WF-18,
// FR-LED-05, FR-LED-06, FR-AUTH-03).
//
// THE INTERFACE THESE TESTS ASSUME
//
//	POST /api/actions/prepare   as before; an action of several signers is no longer refused. The answer
//	                            also names them in order: "signers": [{user_id, name, role}].
//	POST /api/actions/commit    {actions:[{id, chain, signature}]}, one such action at a time. The signer whose
//	                            turn it is sends it. Not the last: {blocks: [], waiting: {id, expires_at,
//	                            signers: [{user_id, name, role, signed}]}}. The last: {blocks: [{block, code}]}.
//	GET  /api/waiting           {to_sign: [W], mine: [W], user_changes: [...]} with
//	                            W = {id, action, case_ref, content, started_by, expires_at, signers}.
//	                            to_sign: it is the caller's turn. mine: the caller started it and others are due.
//	POST /api/actions/{id}/refuse   the officer whose turn it is refuses, or the first one withdraws: 200 {}.
//
// The order is that of SDS 10.3 and of the block: the first officer, then the others, one after another.
// An officer who is not the one due gets the answer of an unknown action: 404 not_prepared.
// TIME: all sign one content with one time. The waiting action lives as long as any prepared action,
// 10 minutes from prepare; no signature extends it. The ledger's 11 minutes are unchanged.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type signerView struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Signed bool   `json:"signed"`
}

type waitingItem struct {
	ID        string       `json:"id"`
	Action    string       `json:"action"`
	CaseRef   string       `json:"case_ref"`
	Content   []byte       `json:"content"`
	StartedBy string       `json:"started_by"`
	ExpiresAt string       `json:"expires_at"`
	Signers   []signerView `json:"signers"`
}

type userChange struct {
	Proposal   string `json:"proposal"`
	UserID     string `json:"user_id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Cert       string `json:"cert_sha256"`
	Active     bool   `json:"active"`
	ProposedBy string `json:"proposed_by"`
}

type waitingList struct {
	ToSign      []waitingItem `json:"to_sign"`
	Mine        []waitingItem `json:"mine"`
	UserChanges []userChange  `json:"user_changes"`
}

type commitAnswer struct {
	Blocks  []savedBlock `json:"blocks"`
	Waiting *struct {
		ID        string       `json:"id"`
		ExpiresAt string       `json:"expires_at"`
		Signers   []signerView `json:"signers"`
	} `json:"waiting"`
}

func (w *world) waitingFor(who string) waitingList {
	w.t.Helper()
	var out waitingList
	w.get(who, "/api/waiting", "waiting list of "+who, &out)
	return out
}

// nothingToSign wants both lists of actions of who to be empty.
func (w *world) nothingToSign(who, what string) {
	w.t.Helper()
	if l := w.waitingFor(who); len(l.ToSign) != 0 || len(l.Mine) != 0 {
		w.t.Errorf("%s: %s has %d to sign and %d of his or her own, want none", what, who, len(l.ToSign), len(l.Mine))
	}
}

func signerIDs(s []signerView) (out []string) {
	for _, x := range s {
		out = append(out, x.UserID)
	}
	return out
}

func signedFlags(s []signerView) (out []bool) {
	for _, x := range s {
		out = append(out, x.Signed)
	}
	return out
}

// keptSignature wants an accepted signature that is not the last: no block, and the action waits.
func (w *world) keptSignature(who string, p prepared, what string) commitAnswer {
	w.t.Helper()
	n := w.blocks()
	var out commitAnswer
	w.json(w.commit(who, w.sig(who, p)), &out, what)
	if out.Blocks == nil || len(out.Blocks) != 0 || out.Waiting == nil || out.Waiting.ID != p.ID {
		w.t.Fatalf("%s: answer %+v, want no block and the action waiting", what, out)
	}
	if w.blocks() != n {
		w.t.Fatalf("%s: a block was saved before the last signature", what)
	}
	return out
}

func (w *world) lastSignature(who string, p prepared, what string) savedBlock {
	w.t.Helper()
	n := w.blocks()
	b := w.saved(w.commit(who, w.sig(who, p)), 1, what)[0]
	if w.blocks() != n+1 {
		w.t.Fatalf("%s: %d new blocks, want 1", what, w.blocks()-n)
	}
	return b
}

// start prepares the action and gives the first signature.
func (w *world) start(who, action, ref string, data any) prepared {
	w.t.Helper()
	p := w.prepare(who, action, ref, data)
	w.keptSignature(who, p, "first signature of "+action)
	return p
}

// checkBlock wants the block to hold the prepared bytes and one good signature of each signer, in order.
func (w *world) checkBlock(n int64, p prepared, signers ...string) {
	w.t.Helper()
	e := w.envelope(n)
	if !bytes.Equal(e.Content, p.Content) {
		w.t.Errorf("block %d does not hold the prepared bytes:\n%s\n%s", n, e.Content, p.Content)
	}
	if len(e.Signatures) != len(signers) || e.Session != 0 {
		w.t.Fatalf("block %d: %d signatures, session %d; want %d signatures", n, len(e.Signatures), e.Session, len(signers))
	}
	digest := sha256.Sum256(p.Content)
	for i, by := range signers {
		sig, err := base64.StdEncoding.DecodeString(e.Signatures[i].Sig)
		if err != nil || e.Signatures[i].By != by || !ecdsa.VerifyASN1(&w.officers[by].key.PublicKey, digest[:], sig) {
			w.t.Errorf("block %d: signature %d is not %s's signature over the prepared bytes (by %q)", n, i+1, by, e.Signatures[i].By)
		}
	}
}

// refusedNoBlock wants any refusal of a signature, and nothing saved.
func (w *world) refusedNoBlock(rec *httptest.ResponseRecorder, blocks int, what string) {
	w.t.Helper()
	switch rec.Code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
	default:
		w.t.Errorf("%s: status %d %q, want a refusal", what, rec.Code, rec.Body)
	}
	if w.blocks() != blocks {
		w.t.Errorf("%s: a block was saved", what)
	}
}

// changeUser is a two-person change of an officer's role or of whether the account is active.
func (w *world) changeUser(id string, role auth.Role, active bool) {
	w.t.Helper()
	rec := w.userRecord(id)
	high := w.officers[id].role == auth.LabManager || role == auth.LabManager
	rec["role"], rec["active"] = string(role), active
	p := w.userBlock("user.proposed", uSA, rec)
	confirmer := uLM
	if high {
		confirmer = uAU
	}
	w.userBlock("user.confirmed", confirmer, map[string]any{"proposal": p})
}

const newModel = "X9-CORRECTED-VALUE"

func ioChange() map[string]any {
	return map[string]any{"new_io": uIO2, "reason": "Transfer of the officer"}
}

func identityFix(block int64, value string) map[string]any {
	return map[string]any{"block": block, "reason": "Typing mistake", "lab_manager": uLM,
		"changes": []any{map[string]any{"field": "model", "mark": "M-1", "value": value}}}
}

func changeAnalyst(absent bool) map[string]any {
	d := map[string]any{"items": []any{"M-1"}, "analyst": uAN2}
	if absent {
		d["absent_reason"] = "On leave"
	}
	return d
}

// acceptedCase is case A, accepted. It returns the number of the registration block.
func acceptedCase(w *world) int64 {
	w.t.Helper()
	b := w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	return b.N
}

// receivedCase is case A with item M-1 received by u-an.
func receivedCase(w *world) {
	w.t.Helper()
	acceptedCase(w)
	w.assign(caseA, uAN, uAN)
	w.receive(caseA, "M-1", uAN)
}

type cosignCase struct {
	name, action string
	signers      []string
	setup        func(w *world) map[string]any // prepares the case and gives the data
}

func cosignCases() []cosignCase {
	return []cosignCase{
		{"change of IO", "case.io_changed", []string{uLM, uIO2}, func(w *world) map[string]any {
			acceptedCase(w)
			return ioChange()
		}},
		{"identity correction", "record.corrected", []string{uIO, uLM}, func(w *world) map[string]any {
			return identityFix(acceptedCase(w), newModel)
		}},
		{"change of analyst", "item.reassigned", []string{uTL, uAN, uAN2}, func(w *world) map[string]any {
			receivedCase(w)
			return changeAnalyst(false)
		}},
		{"change of an absent analyst", "item.reassigned", []string{uTL, uAN2}, func(w *world) map[string]any {
			receivedCase(w)
			return changeAnalyst(true)
		}},
	}
}

// ---------- the whole way ----------

func TestCosign_EverySignerSignsTheSameBytesInOrderAndTheLastOneSaves_FR_WF_09_FR_LED_06(t *testing.T) {
	for _, c := range cosignCases() {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			data := c.setup(w)
			before := w.blocks()

			var out struct {
				prepared
				Signers []signerView `json:"signers"`
			}
			w.json(w.tryPrepare(c.signers[0], c.action, caseA, data), &out, "prepare")
			p := out.prepared
			if !slices.Equal(signerIDs(out.Signers), c.signers) {
				t.Fatalf("prepare names the signers %v, want %v", signerIDs(out.Signers), c.signers)
			}
			for i, s := range out.Signers {
				o := w.officers[c.signers[i]]
				if s.Name != o.name || s.Role != string(o.role) {
					t.Errorf("signer %d: %q %q, want %q %q", i+1, s.Name, s.Role, o.name, o.role)
				}
			}
			// Nobody else sees it before the first officer has signed.
			for _, who := range c.signers[1:] {
				w.nothingToSign(who, "only prepared")
			}

			for i, who := range c.signers[:len(c.signers)-1] {
				got := w.keptSignature(who, p, "signature of "+who)
				want := make([]bool, len(c.signers))
				for j := 0; j <= i; j++ {
					want[j] = true
				}
				if !slices.Equal(signerIDs(got.Waiting.Signers), c.signers) || !slices.Equal(signedFlags(got.Waiting.Signers), want) {
					t.Errorf("after %s: signers %+v", who, got.Waiting.Signers)
				}

				next := c.signers[i+1]
				list := w.waitingFor(next)
				if len(list.ToSign) != 1 {
					t.Fatalf("%s has %d to sign, want 1", next, len(list.ToSign))
				}
				item := list.ToSign[0]
				if item.ID != p.ID || item.Action != c.action || item.CaseRef != caseA || !bytes.Equal(item.Content, p.Content) ||
					item.StartedBy != w.officers[c.signers[0]].name || !slices.Equal(signerIDs(item.Signers), c.signers) ||
					!slices.Equal(signedFlags(item.Signers), want) {
					t.Errorf("list of %s: %+v", next, item)
				}
				// The first officer sees it as waiting for others, and nothing to sign.
				mine := w.waitingFor(c.signers[0])
				if len(mine.Mine) != 1 || mine.Mine[0].ID != p.ID || len(mine.ToSign) != 0 {
					t.Errorf("list of the first officer: %+v", mine)
				}
				// A later signer does not see it before his or her turn.
				for _, later := range c.signers[i+2:] {
					w.nothingToSign(later, "not yet the turn")
				}
			}

			b := w.lastSignature(c.signers[len(c.signers)-1], p, "last signature")
			if w.blocks() != before+1 {
				t.Errorf("%d new blocks, want 1", w.blocks()-before)
			}
			w.checkBlock(b.Block, p, c.signers...)
			for _, who := range c.signers {
				w.nothingToSign(who, "after the block")
			}
			w.wantError(w.commit(c.signers[len(c.signers)-1], w.sig(c.signers[len(c.signers)-1], p)),
				http.StatusNotFound, "not_prepared", "sent again")
		})
	}
}

func TestCosign_ChangeOfIOTakesEffectOnlyWithTheNewIOsSignature_FR_WF_18(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	p := w.start(uLM, "case.io_changed", caseA, ioChange())
	timeline := "/api/cases/timeline" + q(caseA)
	// Being asked to sign gives no access to the case.
	w.wantError(w.call(uIO2, "GET", timeline, nil), http.StatusNotFound, "not_found", "new IO before signing")
	if w.call(uIO, "GET", timeline, nil).Code != http.StatusOK {
		t.Error("the old IO lost the case before the block")
	}
	w.lastSignature(uIO2, p, "new IO")
	w.wantError(w.call(uIO, "GET", timeline, nil), http.StatusNotFound, "not_found", "old IO afterwards")
	if rec := w.call(uIO2, "GET", timeline, nil); rec.Code != http.StatusOK {
		t.Errorf("new IO afterwards: %d %s", rec.Code, rec.Body)
	}
}

func TestCosign_ChangeOfAnalystChangesTheItemOnlyAtTheThirdSignature_FR_WF_04(t *testing.T) {
	w := newWorld(t)
	receivedCase(w)
	analyst := func() int {
		return w.count(`SELECT count(*) FROM items WHERE case_ref = $1 AND mark = 'M-1' AND analyst = $2`, caseA, uAN2)
	}
	p := w.start(uTL, "item.reassigned", caseA, changeAnalyst(false))
	w.keptSignature(uAN, p, "present analyst")
	if analyst() != 0 {
		t.Fatal("the item changed before the last signature")
	}
	w.lastSignature(uAN2, p, "new analyst")
	if analyst() != 1 {
		t.Error("the item was not given to the new analyst")
	}
}

func TestCosign_AnActionOfOneSignerStillSavesAtOnceAndIsNeverListed_FR_WF_09(t *testing.T) {
	w := newWorld(t)
	first := acceptedCase(w)
	p := w.prepare(uIO, "record.corrected", caseA, map[string]any{"block": first, "reason": "Typing mistake",
		"changes": []any{map[string]any{"field": "offence", "value": "Forgery"}}})
	w.nothingToSign(uIO, "prepared")
	w.lastSignature(uIO, p, "free text correction")
}

// ---------- who may see and sign ----------

func TestCosign_OnlyTheNamedOfficerSeesAndSigns_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	first := acceptedCase(w)
	p := w.start(uIO, "record.corrected", caseA, identityFix(first, newModel))
	n := w.blocks()
	for _, who := range []string{uIO2, uTL, uAN, uAN2, uAU} {
		rec := w.call(who, "GET", "/api/waiting", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", who, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), p.ID) || strings.Contains(rec.Body.String(), base64.StdEncoding.EncodeToString(p.Content)) {
			t.Errorf("%s is shown an action that is not his or hers: %s", who, rec.Body)
		}
		for _, list := range []string{`"to_sign":[]`, `"mine":[]`} {
			if !strings.Contains(strings.ReplaceAll(rec.Body.String(), " ", ""), list) {
				t.Errorf("%s: %s, want %s", who, rec.Body, list)
			}
		}
	}
	for _, who := range []string{uIO2, uTL, uAN, uAN2} {
		w.wantError(w.commit(who, w.sig(who, p)), http.StatusNotFound, "not_prepared", "signature of "+who)
	}
	for _, who := range []string{uSA, uAU} {
		if rec := w.commit(who, w.sig(who, p)); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", who, rec.Code)
		}
	}
	// The first officer cannot give the second signature as well.
	w.wantError(w.commit(uIO, w.sig(uIO, p)), http.StatusNotFound, "not_prepared", "the first officer again")
	w.wantError(w.commit(uIO, w.sig(uLM, p)), http.StatusNotFound, "not_prepared", "the second signature sent by the first officer")
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	w.lastSignature(uLM, p, "the named Lab Manager, after all of this")
}

func TestCosign_AnOfficerWhoHasSignedCannotSignForTheNext_FR_WF_04(t *testing.T) {
	w := newWorld(t)
	receivedCase(w)
	p := w.start(uTL, "item.reassigned", caseA, changeAnalyst(false))
	w.wantError(w.commit(uAN2, w.sig(uAN2, p)), http.StatusNotFound, "not_prepared", "the new analyst before the present one")
	w.keptSignature(uAN, p, "present analyst")
	w.wantError(w.commit(uAN, w.sig(uAN, p)), http.StatusNotFound, "not_prepared", "a second signature of the same officer")
	w.lastSignature(uAN2, p, "new analyst")
}

func TestCosign_ASignatureGoesAloneNotWithOtherActions_D_19(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	w.register(caseB, uIO2, caseOpts{offence: offenceB})
	p := w.start(uLM, "case.io_changed", caseA, ioChange())
	other := w.prepare(uIO2, "comment.added", caseB, comment("x"))
	n := w.blocks()
	w.wantError(w.commit(uIO2, w.sig(uIO2, p), w.sig(uIO2, other)), http.StatusUnprocessableEntity, "invalid",
		"a second signature together with another action")
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	w.lastSignature(uIO2, p, "alone")
}

func TestCosign_AWrongSignatureIsRefusedAndTheActionStays_FR_WF_09(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	p := w.prepare(uLM, "case.io_changed", caseA, ioChange())
	n := w.blocks()
	bad := w.sig(uLM, p)
	bad["signature"] = w.signature(uTL, p.Content)
	w.wantError(w.commit(uLM, bad), http.StatusUnprocessableEntity, "signature", "first signature with another's key")
	w.nothingToSign(uIO2, "after a refused first signature")
	w.keptSignature(uLM, p, "first signature, again")

	overOther := w.sig(uIO2, p)
	overOther["signature"] = w.signature(uIO2, append(slices.Clone(p.Content), ' '))
	anotherKey := w.sig(uIO2, p)
	anotherKey["signature"] = w.signature(uIO, p.Content)
	for name, entry := range map[string]map[string]any{
		"over other bytes":       overOther,
		"with another's key":     anotherKey,
		"with another's DSC":     {"id": p.ID, "chain": w.chain(uIO), "signature": w.signature(uIO, p.Content)},
		"the first one's copied": {"id": p.ID, "chain": w.chain(uLM), "signature": w.signature(uLM, p.Content)},
		"no signature at all":    {"id": p.ID},
	} {
		w.wantError(w.commit(uIO2, entry), http.StatusUnprocessableEntity, "signature", name)
	}
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	w.lastSignature(uIO2, p, "the right signature afterwards")
}

// ---------- changes between the signatures ----------

func TestCosign_ASignerWhoLostTheRoleOrTheAccountCannotCompleteIt_FR_WF_09(t *testing.T) {
	for _, c := range []struct {
		name  string
		which int // index in cosignCases
		sigs  int // signatures given before the change
		id    string
		role  auth.Role
		act   bool
	}{
		{"the named Lab Manager is a Team Lead now", 1, 1, uLM, auth.TeamLead, true},
		{"the named Lab Manager is inactive", 1, 1, uLM, auth.LabManager, false},
		{"the new IO is an analyst now", 0, 1, uIO2, auth.Analyst, true},
		{"the new IO is inactive", 0, 1, uIO2, auth.IO, false},
		{"the first officer is inactive", 0, 1, uLM, auth.LabManager, false},
		{"the present analyst, who has signed, is inactive", 2, 2, uAN, auth.Analyst, false},
		{"the present analyst, who has signed, is an IO now", 2, 2, uAN, auth.IO, true},
		{"the new analyst is a Team Lead now", 2, 2, uAN2, auth.TeamLead, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			cc := cosignCases()[c.which]
			p := w.start(cc.signers[0], cc.action, caseA, cc.setup(w))
			for _, who := range cc.signers[1:c.sigs] {
				w.keptSignature(who, p, "signature of "+who)
			}
			last := cc.signers[len(cc.signers)-1]
			w.as(last) // signed in before the change: a closed account cannot sign in
			w.changeUser(c.id, c.role, c.act)
			n := w.blocks()
			w.refusedNoBlock(w.commit(last, w.sig(last, p)), n, "the last signature")
		})
	}
}

func TestCosign_TheCaseMovedOnOrIsOnHold_FR_WF_01_FR_WF_10(t *testing.T) {
	for _, c := range cosignCases() {
		t.Run(c.name+", another block on the case", func(t *testing.T) {
			w := newWorld(t)
			p := w.start(c.signers[0], c.action, caseA, c.setup(w))
			w.advance(time.Minute)
			w.sessionBlock(caseA, "comment.added", uTL, comment("Meanwhile"))
			n := w.blocks()
			next := c.signers[1]
			w.wantError(w.commit(next, w.sig(next, p)), http.StatusConflict, "out_of_order", "next signature")
			if w.blocks() != n {
				t.Error("a block was saved")
			}
		})
		t.Run(c.name+", on hold", func(t *testing.T) {
			w := newWorld(t)
			p := w.start(c.signers[0], c.action, caseA, c.setup(w))
			w.hold(caseA)
			n := w.blocks()
			next := c.signers[1]
			w.wantError(w.commit(next, w.sig(next, p)), http.StatusConflict, "held", "next signature")
			if w.blocks() != n {
				t.Error("a block was saved")
			}
		})
	}
}

// ---------- time ----------

func TestCosign_TenMinutesFromPrepareForAllSignatures_FR_LED_06(t *testing.T) {
	t.Run("the last one at 9 minutes 59 seconds", func(t *testing.T) {
		w := newWorld(t)
		acceptedCase(w)
		start := w.now
		p := w.prepare(uLM, "case.io_changed", caseA, ioChange())
		w.advance(5 * time.Minute)
		got := w.keptSignature(uLM, p, "first signature after 5 minutes")
		want := start.Add(10 * time.Minute).UTC().Format("2006-01-02T15:04:05Z")
		if got.Waiting.ExpiresAt != want {
			t.Errorf("expires_at %q, want %q: 10 minutes from prepare", got.Waiting.ExpiresAt, want)
		}
		if l := w.waitingFor(uIO2).ToSign; len(l) != 1 || l[0].ExpiresAt != want {
			t.Errorf("list: %+v, want expires_at %s", l, want)
		}
		w.advance(4*time.Minute + 59*time.Second)
		b := w.lastSignature(uIO2, p, "just in time")
		if d := w.envelope(b.Block).SavedAt.Sub(start); d > 11*time.Minute {
			t.Errorf("saved %s after signing time", d)
		}
	})
	t.Run("the last one at 10 minutes", func(t *testing.T) {
		w := newWorld(t)
		acceptedCase(w)
		p := w.prepare(uLM, "case.io_changed", caseA, ioChange())
		w.advance(9 * time.Minute)
		w.keptSignature(uLM, p, "first signature late") // it gets no new ten minutes
		w.advance(time.Minute)
		n := w.blocks()
		w.wantError(w.commit(uIO2, w.sig(uIO2, p)), http.StatusNotFound, "not_prepared", "too late")
		w.nothingToSign(uIO2, "expired")
		w.nothingToSign(uLM, "expired")
		if w.blocks() != n {
			t.Error("a block was saved")
		}
	})
}

// ---------- refuse and withdraw ----------

func (w *world) refuse(who, id string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/actions/"+id+"/refuse", nil)
}

func (w *world) refused(who string, p prepared) {
	w.t.Helper()
	before := len(w.audit())
	var out map[string]any
	w.json(w.refuse(who, p.ID), &out, who+" refuses")
	ev := w.audit()
	if len(ev) != before+1 {
		w.t.Fatalf("%d audit events, want one more than %d", len(ev), before)
	}
	last := ev[len(ev)-1]
	if last["action"] != "signature.refused" || last["user_id"] != who || last["role"] != string(w.officers[who].role) ||
		last["target"] != p.ID || last["result"] != "ok" {
		w.t.Errorf("audit event %v", last)
	}
}

func TestCosign_TheOfficerDueRefusesOrTheFirstOneWithdraws_FR_LOG_01(t *testing.T) {
	for _, c := range []struct {
		name string
		by   string
	}{{"the second officer refuses", uIO2}, {"the first officer withdraws", uLM}} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			acceptedCase(w)
			p := w.start(uLM, "case.io_changed", caseA, ioChange())
			n := w.blocks()
			w.refused(c.by, p)
			w.nothingToSign(uIO2, "after")
			w.nothingToSign(uLM, "after")
			w.wantError(w.commit(uIO2, w.sig(uIO2, p)), http.StatusNotFound, "not_prepared", "sign after")
			w.wantError(w.refuse(c.by, p.ID), http.StatusNotFound, "not_prepared", "refuse twice")
			if w.blocks() != n {
				t.Error("a block was saved")
			}
		})
	}
}

func TestCosign_WithdrawAfterTwoOfThreeSignatures_FR_WF_04(t *testing.T) {
	w := newWorld(t)
	receivedCase(w)
	p := w.start(uTL, "item.reassigned", caseA, changeAnalyst(false))
	w.keptSignature(uAN, p, "present analyst")
	w.refused(uTL, p)
	n := w.blocks()
	w.wantError(w.commit(uAN2, w.sig(uAN2, p)), http.StatusNotFound, "not_prepared", "sign after")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

func TestCosign_OthersCannotRefuse_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	receivedCase(w)
	p := w.start(uTL, "item.reassigned", caseA, changeAnalyst(false))
	events := len(w.audit())
	for _, who := range []string{uLM, uIO, uIO2, uAN2 /* not yet due */} {
		w.wantError(w.refuse(who, p.ID), http.StatusNotFound, "not_prepared", who+" refuses")
	}
	for _, who := range []string{uSA, uAU} {
		if rec := w.refuse(who, p.ID); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", who, rec.Code)
		}
	}
	w.wantError(w.refuse(uTL, strings.Repeat("0", 32)), http.StatusNotFound, "not_prepared", "unknown id")
	// Each attempt is in the audit log as refused (FR-LOG-01); none says that the action was dropped.
	attempts := w.audit()[events:]
	if len(attempts) != 7 {
		t.Errorf("%d audit events, want one for each of the 7 attempts", len(attempts))
	}
	for _, e := range attempts {
		if !strings.HasPrefix(e["result"], "refused") {
			t.Errorf("audit event %v, want a refused attempt", e)
		}
	}
	w.keptSignature(uAN, p, "it still waits")
}

// ---------- at the same moment ----------

// atOnce sends the requests together and returns their status codes.
func (w *world) atOnce(reqs ...*http.Request) []int {
	codes := make([]int, len(reqs))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, r := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = w.serveReq(r).Code
		}()
	}
	close(start)
	wg.Wait()
	return codes
}

func (w *world) commitRequest(who string, p prepared) *http.Request {
	w.t.Helper()
	body, err := json.Marshal(map[string]any{"actions": []any{w.sig(who, p)}})
	if err != nil {
		w.t.Fatal(err)
	}
	return request(w.as(who), "POST", "/api/actions/commit", "application/json", bytes.NewReader(body))
}

func TestCosign_TwoLastSignaturesAtTheSameMomentSaveOneBlock_FR_LED_06(t *testing.T) {
	w := newWorld(t)
	acceptedCase(w)
	p := w.start(uLM, "case.io_changed", caseA, ioChange())
	n := w.blocks()
	var reqs []*http.Request
	for range 6 {
		reqs = append(reqs, w.commitRequest(uIO2, p))
	}
	codes := w.atOnce(reqs...)
	won := 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			won++
		case http.StatusNotFound, http.StatusConflict:
		default:
			t.Errorf("status %d", c)
		}
	}
	if won != 1 || w.blocks() != n+1 {
		t.Errorf("statuses %v, %d new blocks; want one success and one block", codes, w.blocks()-n)
	}
}

func TestCosign_WithdrawnWhileTheLastOneSignsIsEitherSavedOrNot_FR_LED_06(t *testing.T) {
	w := newWorld(t)
	first := acceptedCase(w)
	for i := range 8 {
		p := w.start(uIO, "record.corrected", caseA, identityFix(first, newModel+strings.Repeat("A", i+1)))
		n := w.blocks()
		refuse := request(w.as(uIO), "POST", "/api/actions/"+p.ID+"/refuse", "", nil)
		codes := w.atOnce(refuse, w.commitRequest(uLM, p))
		withdrawn, saved := codes[0] == http.StatusOK, codes[1] == http.StatusOK
		if withdrawn == saved || w.blocks()-n != map[bool]int{true: 1, false: 0}[saved] {
			t.Fatalf("round %d: withdraw %d, sign %d, %d new blocks: the officer was told something false",
				i, codes[0], codes[1], w.blocks()-n)
		}
	}
}

// ---------- the endpoints × every role ----------

// cosignRouteRows are the rows of the new endpoints for routeTable (matrix_test.go), which must get them
// too: its test fails for a route that it does not list.
func cosignRouteRows() []routeRow {
	officers := []auth.Role{auth.IO, auth.LabManager, auth.TeamLead, auth.Analyst}
	changers := []auth.Role{auth.SuperAdmin, auth.LabManager, auth.Auditor}
	// waitingOwn gives an action on case A in which who is the officer due, or the first one.
	waitingOwn := func(w *world, who string) prepared {
		switch w.officers[who].role {
		case auth.LabManager:
			return w.start(uLM, "case.io_changed", caseA, ioChange())
		case auth.IO:
			first := int64(w.count(`SELECT min(n) FROM ledger_blocks WHERE case_ref = $1`, caseA))
			return w.start(uIO, "record.corrected", caseA, identityFix(first, newModel))
		}
		return w.start(uTL, "item.reassigned", caseA, changeAnalyst(false)) // Team Lead first, then u-an
	}
	// userChangeOf prepares a change that who may make.
	userChangeOf := func(w *world, who string) prepared {
		switch who {
		case uSA:
			return w.prepareUser(uSA, propose(uTL, "Lead Thomas K.", auth.TeamLead, nil, true))
		case uLM:
			return w.prepareUser(uLM, propose(uSA, "Super Admin Sen K.", auth.SuperAdmin, nil, true))
		}
		p := w.prepareUser(uSA, propose(uLM, "Manager Meera K.", auth.LabManager, nil, true))
		w.userSaved(uSA, p)
		return w.prepareUser(uAU, confirm(p.ID))
	}
	return []routeRow{
		{route: "GET /api/waiting", roles: []auth.Role{auth.IO, auth.LabManager, auth.TeamLead, auth.Analyst, auth.Auditor},
			own: func(*world, string) shot { return get("/api/waiting") }},
		{route: "POST /api/actions/{id}/refuse", roles: officers,
			own: func(w *world, who string) shot {
				return shot{method: "POST", path: "/api/actions/" + waitingOwn(w, who).ID + "/refuse"}
			},
			other: func(w *world, who string) shot {
				// The Team Lead's change of analyst, or for the Team Lead the Lab Manager's change of IO.
				author, action, data := uTL, "item.reassigned", changeAnalyst(false)
				if who == uTL || who == uAN {
					author, action, data = uLM, "case.io_changed", ioChange()
				}
				return shot{method: "POST", path: "/api/actions/" + w.start(author, action, caseA, data).ID + "/refuse"}
			}},
		{route: "POST /api/users/changes/prepare", roles: changers,
			own: func(w *world, who string) shot {
				switch who {
				case uSA:
					return sendJSON(w.t, "POST", "/api/users/changes/prepare", propose(uTL, "Lead T.", auth.TeamLead, nil, true))
				case uLM:
					return sendJSON(w.t, "POST", "/api/users/changes/prepare", propose(uSA, "Admin S.", auth.SuperAdmin, nil, true))
				}
				p := w.prepareUser(uSA, propose(uLM, "Manager M.", auth.LabManager, nil, true))
				w.userSaved(uSA, p)
				return sendJSON(w.t, "POST", "/api/users/changes/prepare", confirm(p.ID))
			}},
		{route: "POST /api/users/changes/commit", roles: changers,
			own: func(w *world, who string) shot {
				p := userChangeOf(w, who)
				return sendJSON(w.t, "POST", "/api/users/changes/commit",
					map[string]any{"id": p.ID, "chain": w.chain(who), "signature": w.signature(who, p.Content)})
			},
			other: func(w *world, who string) shot {
				author, record := uSA, propose(uTL, "Lead Thomas L.", auth.TeamLead, nil, true)
				if who == uSA {
					author, record = uLM, propose(uSA, "Super Admin L.", auth.SuperAdmin, nil, true)
				}
				p := w.prepareUser(author, record)
				return sendJSON(w.t, "POST", "/api/users/changes/commit",
					map[string]any{"id": p.ID, "chain": w.chain(who), "signature": w.signature(who, p.Content)})
			}},
	}
}

func TestCosign_EveryNewRouteWithEveryRole_FR_AUTH_03_FR_AUTH_04(t *testing.T) {
	w := newWorld(t)
	w.matrixCases()
	for _, row := range cosignRouteRows() {
		t.Run(row.route, func(t *testing.T) {
			w.t = t
			method, path, _ := strings.Cut(row.route, " ")
			for _, role := range auth.Roles() {
				t.Run(string(role), func(t *testing.T) {
					w.t = t
					who, allowed := officerOf[role], has(row.roles, role)
					delete(w.logins, who)
					send := func(s shot, l *login, edit func(*http.Request)) (int, string) {
						var r *http.Request
						if s.body == nil {
							r = request(l, s.method, s.path, s.contentType, nil)
						} else {
							r = request(l, s.method, s.path, s.contentType, bytes.NewReader(s.body))
						}
						if s.method == "GET" {
							r.Header.Del("Origin")
						}
						if edit != nil {
							edit(r)
						}
						rec := w.serveReq(r)
						return rec.Code, rec.Body.String()
					}
					s := shot{method: method, path: strings.Replace(path, "{id}", strings.Repeat("0", 32), 1)}
					if allowed {
						s = row.own(w, who)
					}
					if code, _ := send(s, nil, nil); code != http.StatusUnauthorized {
						t.Errorf("no session: %d, want 401", code)
					}
					evil := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
					if code, _ := send(s, w.as(who), evil); code != http.StatusForbidden {
						t.Errorf("wrong origin: %d, want 403", code)
					}
					if isWrite(s.method) {
						noToken := func(r *http.Request) { r.Header.Del("X-CSRF-Token") }
						if code, _ := send(s, w.as(who), noToken); code != http.StatusForbidden {
							t.Errorf("no CSRF token: %d, want 403", code)
						}
					}
					if !allowed {
						if code, body := send(s, w.as(who), nil); code != http.StatusForbidden {
							t.Errorf("role not allowed: %d %q, want 403", code, body)
						}
						return
					}
					if code, body := send(s, w.as(who), nil); code != http.StatusOK {
						t.Errorf("own: %d %q, want 200", code, body)
					}
					if row.other != nil {
						if code, body := send(row.other(w, who), w.as(who), nil); code != http.StatusNotFound {
							t.Errorf("of somebody else: %d %q, want 404", code, body)
						}
					}
				})
			}
		})
	}
}
