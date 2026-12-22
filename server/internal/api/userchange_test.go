package api_test

// F5.9, user changes (FR-ADM-04, D-46, SDS 10.3): a proposal and its confirmation are two blocks, each with one
// signature, by two officers, each at his or her own computer.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	POST /api/users/changes/prepare  (Super Admin, Lab Manager, Auditor)
//	    {action: "user.proposed", record: {user_id, name, role, chain, active}}  chain may be left out for a
//	        user who exists: the registered certificate stays
//	    {action: "user.confirmed", proposal}
//	    -> {id, content}. The server puts name, role and cert_sha256 of the proposal into a confirmation.
//	POST /api/users/changes/commit   the same roles; {id, chain, signature} -> {block, code}
//	GET  /api/waiting                user_changes: the proposals the caller's role may confirm
//	A change the rules for users refuse: 422 user_rules, at prepare already.

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// newOfficer gives a person who is not yet a user a DSC of the test root.
func (w *world) newOfficer(id, name string, role auth.Role) {
	w.t.Helper()
	k := newKeyPair(w.t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(500), Subject: pkix.Name{CommonName: name},
		NotBefore: w.ca.NotBefore, NotAfter: w.ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tpl, w.ca, k.Public(), w.caKey)
	if err != nil {
		w.t.Fatal(err)
	}
	w.officers[id] = &officerID{id: id, name: name, role: role, key: k, der: der}
}

func (w *world) fingerprint(id string) string {
	s := sha256.Sum256(w.officers[id].der)
	return hex.EncodeToString(s[:])
}

func propose(id, name string, role auth.Role, chain [][]byte, active bool) map[string]any {
	record := map[string]any{"user_id": id, "name": name, "role": string(role), "active": active}
	if chain != nil {
		record["chain"] = chain
	}
	return map[string]any{"action": "user.proposed", "record": record}
}

func confirm(proposal string) map[string]any {
	return map[string]any{"action": "user.confirmed", "proposal": proposal}
}

func (w *world) tryPrepareUser(who string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/users/changes/prepare", body)
}

func (w *world) prepareUser(who string, body any) prepared {
	w.t.Helper()
	var p prepared
	w.json(w.tryPrepareUser(who, body), &p, "prepare a user change by "+who)
	if p.ID == "" || len(p.Content) == 0 {
		w.t.Fatalf("prepare a user change: no id or content")
	}
	return p
}

func (w *world) userCommit(who string, p prepared, signer string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/users/changes/commit",
		map[string]any{"id": p.ID, "chain": w.chain(signer), "signature": w.signature(signer, p.Content)})
}

func (w *world) userSaved(who string, p prepared) savedBlock {
	w.t.Helper()
	n := w.blocks()
	var out savedBlock
	w.json(w.userCommit(who, p, who), &out, "commit a user change by "+who)
	if w.blocks() != n+1 || out.Block == 0 || out.Code == "" {
		w.t.Fatalf("commit by %s: %d new blocks, answer %+v", who, w.blocks()-n, out)
	}
	return out
}

func dataOf(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var c struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(content, &c); err != nil {
		t.Fatal(err)
	}
	return c.Data
}

func TestUserChange_ProposedByOneAndConfirmedByAnotherWhoSeesWhatIsConfirmed_FR_ADM_04_D_46(t *testing.T) {
	w := newWorld(t)
	w.newOfficer("u-new", "Analyst Bose", auth.Analyst)
	p := w.prepareUser(uSA, propose("u-new", "Analyst Bose", auth.Analyst, w.chain("u-new"), true))
	if d := dataOf(t, p.Content); d["cert_sha256"] != w.fingerprint("u-new") {
		t.Errorf("the server did not take the fingerprint from the certificate: %v", d)
	}
	w.userSaved(uSA, p)
	if w.count(`SELECT count(*) FROM users WHERE user_id = 'u-new'`) != 0 {
		t.Fatal("a proposal alone made a user")
	}

	// The confirmation waits in the ledger: no time limit on it.
	w.advance(24 * time.Hour)
	delete(w.logins, uLM)
	list := w.waitingFor(uLM).UserChanges
	want := userChange{Proposal: p.ID, UserID: "u-new", Name: "Analyst Bose", Role: "analyst",
		Cert: w.fingerprint("u-new"), Active: true, ProposedBy: "Super Admin Sen"}
	if len(list) != 1 || list[0] != want {
		t.Fatalf("Lab Manager's list: %+v, want %+v", list, want)
	}
	if l := w.waitingFor(uAU).UserChanges; l == nil || len(l) != 0 {
		t.Errorf("the Auditor may not confirm this: %+v", l)
	}

	c := w.prepareUser(uLM, confirm(p.ID))
	d := dataOf(t, c.Content)
	if d["proposal"] != p.ID || d["name"] != "Analyst Bose" || d["role"] != "analyst" || d["cert_sha256"] != w.fingerprint("u-new") {
		t.Errorf("content of the confirmation %s: name, role and fingerprint must be those proposed", c.Content)
	}
	b := w.userSaved(uLM, c)
	if string(w.envelope(b.Block).Content) != string(c.Content) {
		t.Error("the block does not hold the prepared bytes")
	}
	if w.count(`SELECT count(*) FROM users WHERE user_id = 'u-new' AND active AND role = 'analyst'`) != 1 {
		t.Error("the confirmed user is not there")
	}
	if l := w.waitingFor(uLM).UserChanges; len(l) != 0 {
		t.Errorf("still waiting: %+v", l)
	}
}

func TestUserChange_ALabManagerIsConfirmedByTheAuditor_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	p := w.prepareUser(uSA, propose(uLM, "Manager Meera K.", auth.LabManager, nil, true))
	if d := dataOf(t, p.Content); d["cert_sha256"] != w.fingerprint(uLM) {
		t.Errorf("without a chain the registered certificate stays: %v", d)
	}
	w.userSaved(uSA, p)
	if l := w.waitingFor(uLM).UserChanges; len(l) != 0 {
		t.Errorf("the Lab Manager is offered the change of his or her own account: %+v", l)
	}
	w.wantError(w.tryPrepareUser(uLM, confirm(p.ID)), http.StatusUnprocessableEntity, "user_rules", "Lab Manager confirms own account")
	if l := w.waitingFor(uAU).UserChanges; len(l) != 1 || l[0].Proposal != p.ID {
		t.Fatalf("Auditor's list: %+v", l)
	}
	w.userSaved(uAU, w.prepareUser(uAU, confirm(p.ID)))
}

func TestUserChange_ADeactivationIsProposedWithoutTheOfficersToken_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	p := w.prepareUser(uSA, propose(uAN2, "Analyst Das", auth.Analyst, nil, false))
	w.userSaved(uSA, p)
	if l := w.waitingFor(uLM).UserChanges; len(l) != 1 || l[0].Active {
		t.Fatalf("the Lab Manager must see that the account is being closed: %+v", l)
	}
	w.userSaved(uLM, w.prepareUser(uLM, confirm(p.ID)))
	if w.count(`SELECT count(*) FROM users WHERE user_id = $1 AND NOT active`, uAN2) != 1 {
		t.Error("the account is still active")
	}
}

func TestUserChange_OnePersonAloneOrABrokenRuleIsRefused_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	w.newOfficer("u-new", "Analyst Bose", auth.Analyst)
	record := propose("u-new", "Analyst Bose", auth.Analyst, w.chain("u-new"), true)
	w.wantError(w.tryPrepareUser(uLM, record), http.StatusUnprocessableEntity, "user_rules", "Lab Manager proposes an analyst")
	w.wantError(w.tryPrepareUser(uAU, record), http.StatusUnprocessableEntity, "user_rules", "Auditor proposes")
	taken := propose("u-new", "Analyst Bose", auth.Analyst, w.chain(uAN), true)
	w.wantError(w.tryPrepareUser(uSA, taken), http.StatusUnprocessableEntity, "user_rules", "certificate of another user")

	p := w.prepareUser(uSA, record)
	second := w.prepareUser(uSA, propose("u-new", "Analyst B.", auth.Analyst, w.chain("u-new"), true))
	w.userSaved(uSA, p)
	w.userSaved(uSA, second)
	n := w.blocks()
	w.wantError(w.tryPrepareUser(uSA, confirm(p.ID)), http.StatusUnprocessableEntity, "user_rules", "the proposer confirms")
	w.wantError(w.tryPrepareUser(uLM, confirm(strings.Repeat("0", 32))), http.StatusUnprocessableEntity, "user_rules", "no such proposal")
	// Prepared while both were still open; the second is stale once the first is saved.
	one, two, three := w.prepareUser(uLM, confirm(p.ID)), w.prepareUser(uLM, confirm(second.ID)), w.prepareUser(uLM, confirm(p.ID))
	if w.blocks() != n {
		t.Fatal("prepare saved a block")
	}
	w.userSaved(uLM, one)
	n = w.blocks()
	events := len(w.audit())
	w.wantError(w.userCommit(uLM, two, uLM), http.StatusUnprocessableEntity, "user_rules", "stale proposal")
	w.wantError(w.userCommit(uLM, three, uLM), http.StatusUnprocessableEntity, "user_rules", "confirmed twice")
	if w.blocks() != n {
		t.Error("a refused change saved a block")
	}
	ev := w.audit()
	if len(ev) != events+2 {
		t.Fatalf("%d audit events for two refused changes, want 2", len(ev)-events)
	}
	for _, e := range ev[events:] {
		if e["action"] != "user.change" || e["user_id"] != uLM || !strings.HasPrefix(e["result"], "refused:") {
			t.Errorf("audit event %v", e)
		}
	}
}

func TestUserChange_WrongSignatureLateOrAnothersIsRefused_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	record := propose(uAN2, "Analyst Das K.", auth.Analyst, nil, true)
	p := w.prepareUser(uSA, record)
	n := w.blocks()
	w.wantError(w.userCommit(uSA, p, uLM), http.StatusUnprocessableEntity, "signature", "another officer's DSC")
	w.wantError(w.userCommit(uLM, p, uLM), http.StatusNotFound, "not_prepared", "another officer's prepared change")
	// The two sets of endpoints do not take each other's actions.
	if rec := w.commit(uLM, w.sig(uLM, p)); rec.Code == http.StatusOK {
		t.Errorf("a user change through the case endpoint: %d %s", rec.Code, rec.Body)
	}
	w.register(caseA, uIO, caseOpts{})
	n = w.blocks()
	comm := w.prepare(uLM, "comment.added", caseA, comment("x"))
	w.wantError(w.userCommit(uLM, comm, uLM), http.StatusNotFound, "not_prepared", "a case action through the user endpoint")
	w.advance(10 * time.Minute)
	w.wantError(w.userCommit(uSA, p, uSA), http.StatusNotFound, "not_prepared", "after 10 minutes")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
	w.userSaved(uSA, w.prepareUser(uSA, record))
}
