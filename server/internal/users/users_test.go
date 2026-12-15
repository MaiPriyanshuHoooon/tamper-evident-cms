package users_test

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

var t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// RULES UNDER TEST (D-9, tightened again by the M2 security audit S1, S8; the users tests below are the spec).
//
// Every user.* block (user.proposed, user.confirmed):
//   - carries exactly one DSC signature, Signatures[0].By == Content.Actor, no session;
//   - has an empty Content.Case (B2);
//   - is signed with the certificate registered for the actor: the SHA-256 of the
//     first certificate in Signatures[0].Certs (std base64 DER) equals the actor's
//     registered cert_sha256 (B1). Project checks this fingerprint; Save and
//     Rebuild also run auth.CheckSignature(ctx, lists, sig, content, roots,
//     registered, savedAt) at the block's saved_at (S2).
//
// INSTALLATION lasts from the start of the ledger until there is at least one
// active super_admin, one active lab_manager and one active auditor. During
// installation the bootstrap rules apply:
//   - the actor must be named by an installation user.proposed block, earlier
//     or the one being saved: a proposal whose record has user_id == Actor and
//     role == Content.Role. That proposal's cert_sha256 is the actor's registered
//     certificate for the signature check;
//   - an installation proposal may not name a user_id that an earlier
//     installation proposal already named (one name, one role, one certificate);
//   - a SELF-PROPOSAL (record user_id == Actor and role == Content.Role) is
//     accepted without the proposer role rule, but only for the roles
//     super_admin and lab_manager (S1a). A Super Admin target needs a Lab
//     Manager proposer and a Lab Manager target needs a Super Admin proposer,
//     so this is the only way the first two proposals can exist;
//   - any other proposal needs the normal proposer role rule;
//   - confirmations keep the normal confirmer role rule and proposer != confirmer;
//   - (a, R1) a user.proposed is accepted only when the proposed record's role is
//     super_admin, lab_manager or auditor. Any other role (analyst, team_lead)
//     is refused during installation, whoever proposes it;
//   - (b, R1) the confirmation that ENDS installation (after it an active
//     super_admin, lab_manager and auditor all exist) is refused if any record
//     confirmed during installation was proposed or confirmed by an actor who is
//     not an active user at that moment. So outsiders who only named themselves
//     cannot leave an account behind in a finished installation.
//
// AFTER installation, the actor must be an active projected user with
// role == Content.Role, and its registered certificate is its cert_sha256.
// Confirming ANY proposal (also one made during installation) needs its
// proposer, at confirmation time, to be an active projected user whose
// projected role is still a valid proposer role for that target: super_admin,
// or lab_manager when the target is or becomes a super_admin (S1b, S8, N4).
// There is no "installation proposals are exempt" rule.
//
// ONE CERTIFICATE, ONE USER: a proposal's cert_sha256 may not equal the
// certificate of another user_id, projected (active or not) or named by an
// earlier installation proposal. So one person cannot hold two accounts.
//
// Installation sequence used by every test (blocks 1-6; LastBlock sa 5, au 4, lm 6):
//   1 u-sa proposes u-sa (super_admin)   self-proposal
//   2 u-lm proposes u-lm (lab_manager)   self-proposal
//   3 u-sa proposes u-au (auditor)
//   4 u-lm confirms 3                    u-au active
//   5 u-au confirms 1                    u-sa active
//   6 u-au confirms 2                    u-lm active: all three roles active, installation ends

// actor is who signs a block: the content's Actor and Role, and the number of
// the officer certificate that signs.
type actor struct {
	ID   string
	Role auth.Role
	Cert byte
}

// The three installation users. Their certificate numbers match their records.
var (
	sa = actor{"u-sa", auth.SuperAdmin, 1}
	lm = actor{"u-lm", auth.LabManager, 2}
	au = actor{"u-au", auth.Auditor, 3}
)

// rec is the full new record carried by a user.proposed block.
type rec struct {
	ID     string
	Name   string
	Role   auth.Role
	Cert   byte // the registered certificate is officer certificate number Cert
	Active bool
}

// certOf is the SHA-256 fingerprint of officer certificate n.
func certOf(n byte) [32]byte { return sha256.Sum256(pki().officerCert(n).cert.Raw) }

func hexOf(c [32]byte) string { return hex.EncodeToString(c[:]) }

func (r rec) data() map[string]any {
	return map[string]any{
		"user_id": r.ID, "name": r.Name, "role": string(r.Role),
		"cert_sha256": hexOf(certOf(r.Cert)), "active": r.Active,
	}
}

func confirmData(proposal string) map[string]any { return map[string]any{"proposal": proposal} }

// selfRec is the record an installation actor proposes for itself.
func selfRec(a actor, name string) rec { return rec{a.ID, name, a.Role, a.Cert, true} }

// mk builds a finished user action, really signed by the actor's certificate
// over the content bytes. It returns the signed action and its one-time ID.
func mk(t testing.TB, action string, a actor, data map[string]any) (ledger.Signed, string) {
	t.Helper()
	return mkContent(t, a, ledger.Content{Action: action, Actor: a.ID, Data: data, Role: string(a.Role), Time: t0})
}

// mkContent signs c (its ID is filled in) with the actor's certificate.
func mkContent(t testing.TB, a actor, c ledger.Content) (ledger.Signed, string) {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	c.ID = id
	content, err := c.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{sign(t, a.Cert, a.ID, content)}}, id
}

var (
	analyst  = rec{"u-an", "Analyst One", auth.Analyst, 10, true}
	analyst2 = rec{"u-an2", "Analyst Two", auth.Analyst, 20, true}
)

// ---------- database tests: Save and Rebuild ----------

type env struct {
	t     *testing.T
	super *sql.DB
	app   *sql.DB
	lists *auth.RevocationLists
	ctx   context.Context
}

func newEnv(t *testing.T) env {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	if _, err := (&auth.RevocationLists{DB: super}).Store(context.Background(), pki().crl); err != nil {
		t.Fatal(err)
	}
	return env{t: t, super: super, app: app, lists: &auth.RevocationLists{DB: app}, ctx: context.Background()}
}

// rebuild runs Rebuild with the test PKI roots and revocation lists.
func (e env) rebuild(conn *sql.DB) error {
	return users.Rebuild(e.ctx, conn, pki().pool, e.lists)
}

func (e env) save(s ledger.Signed) (ledger.Block, error) {
	return users.Save(e.ctx, e.app, s, t0, pki().pool, e.lists)
}

func (e env) propose(a actor, r rec) (string, ledger.Block, error) {
	e.t.Helper()
	s, id := mk(e.t, "user.proposed", a, r.data())
	b, err := e.save(s)
	return id, b, err
}

func (e env) confirm(a actor, proposal string) (ledger.Block, error) {
	e.t.Helper()
	s, _ := mk(e.t, "user.confirmed", a, confirmData(proposal))
	return e.save(s)
}

func (e env) mustPropose(a actor, r rec) string {
	e.t.Helper()
	id, _, err := e.propose(a, r)
	if err != nil {
		e.t.Fatalf("propose %s: %v", r.ID, err)
	}
	return id
}

func (e env) mustConfirm(a actor, proposal string) ledger.Block {
	e.t.Helper()
	b, err := e.confirm(a, proposal)
	if err != nil {
		e.t.Fatalf("confirm by %s: %v", a.ID, err)
	}
	return b
}

// change proposes by p and confirms by c.
func (e env) change(p, c actor, r rec) ledger.Block {
	e.t.Helper()
	return e.mustConfirm(c, e.mustPropose(p, r))
}

// install adds the Super Admin, Lab Manager and Auditor (SDS 10.3, D-9), as
// described at the top of this file.
func (e env) install() {
	e.t.Helper()
	p1 := e.mustPropose(sa, selfRec(sa, "Super Admin"))
	p2 := e.mustPropose(lm, selfRec(lm, "Lab Manager"))
	p3 := e.mustPropose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	e.mustConfirm(lm, p3)
	e.mustConfirm(au, p1)
	e.mustConfirm(au, p2)
}

type row struct {
	UserID, Name, Role string
	Cert               []byte
	CertAlg            string
	Active             bool
	LastBlock          int64
}

func snapshot(t *testing.T, conn *sql.DB) []row {
	t.Helper()
	rows, err := conn.Query(`SELECT user_id, name, role, cert_sha256, cert_alg, active, last_block FROM users ORDER BY user_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.UserID, &r.Name, &r.Role, &r.Cert, &r.CertAlg, &r.Active, &r.LastBlock); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func blockCount(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM ledger_blocks`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func find(rows []row, id string) (row, bool) {
	for _, r := range rows {
		if r.UserID == id {
			return r, true
		}
	}
	return row{}, false
}

func TestSave_InstallationWritesUsersRows_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	got := snapshot(t, e.app)
	if len(got) != 3 {
		t.Fatalf("%d users, want 3", len(got))
	}
	c := certOf(1)
	want := row{"u-sa", "Super Admin", "super_admin", c[:], "SHA-256", true, 5}
	if r, _ := find(got, "u-sa"); !reflect.DeepEqual(r, want) {
		t.Fatalf("u-sa = %+v, want %+v", r, want)
	}
	if r, _ := find(got, "u-lm"); r.Role != "lab_manager" || r.LastBlock != 6 {
		t.Fatalf("u-lm = %+v", r)
	}
	if r, _ := find(got, "u-au"); r.Role != "auditor" || r.LastBlock != 4 {
		t.Fatalf("u-au = %+v", r)
	}
	if n := blockCount(t, e.app); n != 6 {
		t.Fatalf("%d blocks, want 6 (3 proposals, 3 confirmations)", n)
	}
}

func TestSave_ProposalAloneChangesNothing_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	before := snapshot(t, e.app)
	blocks := blockCount(t, e.app)
	_, b, err := e.propose(sa, analyst)
	if err != nil {
		t.Fatal(err)
	}
	if b.N != int64(blocks+1) || blockCount(t, e.app) != blocks+1 {
		t.Fatal("a proposal is one block")
	}
	if !reflect.DeepEqual(snapshot(t, e.app), before) {
		t.Fatal("users changed on a proposal alone")
	}
}

func TestSave_ConfirmByLabManagerAddsAnalyst_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	cb := e.change(sa, lm, analyst)
	r, ok := find(snapshot(t, e.app), "u-an")
	c := certOf(10)
	want := row{"u-an", "Analyst One", "analyst", c[:], "SHA-256", true, cb.N}
	if !ok || !reflect.DeepEqual(r, want) {
		t.Fatalf("u-an = %+v, want %+v", r, want)
	}
}

func TestSave_SameActorConfirmRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	p := e.mustPropose(sa, analyst)
	blocks, before := blockCount(t, e.app), snapshot(t, e.app)
	_, err := e.confirm(sa, p)
	if !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if blockCount(t, e.app) != blocks || !reflect.DeepEqual(snapshot(t, e.app), before) {
		t.Fatal("a refused confirmation must save nothing")
	}
}

func TestSave_LabManagerAccountNeedsAuditor_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	p := e.mustPropose(sa, rec{"u-lm", "Lab Manager Renamed", auth.LabManager, 2, true})
	blocks, before := blockCount(t, e.app), snapshot(t, e.app)
	if _, err := e.confirm(lm, p); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("lab manager confirming own account: want ErrRefused, got %v", err)
	}
	if blockCount(t, e.app) != blocks || !reflect.DeepEqual(snapshot(t, e.app), before) {
		t.Fatal("a refused confirmation must save nothing")
	}
	e.mustConfirm(au, p)
	if r, _ := find(snapshot(t, e.app), "u-lm"); r.Name != "Lab Manager Renamed" {
		t.Fatalf("name = %q after the auditor confirmed", r.Name)
	}
}

func TestSave_SuperAdminOwnRecordRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	blocks := blockCount(t, e.app)
	_, _, err := e.propose(sa, rec{"u-sa", "Super Admin Renamed", auth.SuperAdmin, 1, true})
	if !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if blockCount(t, e.app) != blocks {
		t.Fatal("a refused proposal must save nothing")
	}
	// The lab manager proposes it, the auditor confirms it.
	e.change(lm, au, rec{"u-sa", "Super Admin Renamed", auth.SuperAdmin, 1, true})
	if r, _ := find(snapshot(t, e.app), "u-sa"); r.Name != "Super Admin Renamed" {
		t.Fatalf("name = %q", r.Name)
	}
}

func TestSave_InactiveProposerRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(lm, au, rec{"u-sa2", "Second Super Admin", auth.SuperAdmin, 4, true})
	e.change(lm, au, rec{"u-sa2", "Second Super Admin", auth.SuperAdmin, 4, false})
	blocks := blockCount(t, e.app)
	_, _, err := e.propose(actor{"u-sa2", auth.SuperAdmin, 4}, analyst)
	if !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if blockCount(t, e.app) != blocks {
		t.Fatal("a refused proposal must save nothing")
	}
}

func TestSave_ConfirmTwiceRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	p := e.mustPropose(sa, analyst)
	e.mustConfirm(lm, p)
	blocks := blockCount(t, e.app)
	if _, err := e.confirm(lm, p); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if blockCount(t, e.app) != blocks {
		t.Fatal("a refused confirmation must save nothing")
	}
}

func TestSave_StaleProposalRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	e.change(sa, lm, analyst)
	p1 := e.mustPropose(sa, rec{"u-an", "Analyst One", auth.TeamLead, 10, true})
	p2 := e.mustPropose(sa, rec{"u-an", "Analyst One", auth.Analyst, 10, false})
	e.mustConfirm(lm, p1)
	before := snapshot(t, e.app)
	if _, err := e.confirm(lm, p2); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused for the stale proposal, got %v", err)
	}
	if !reflect.DeepEqual(snapshot(t, e.app), before) {
		t.Fatal("a stale proposal changed users")
	}
}

func TestSave_OnlyUserActionsAccepted_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	blocks := blockCount(t, e.app)
	s, _ := mk(t, "evidence.add", sa, map[string]any{})
	if _, err := e.save(s); err == nil {
		t.Fatal("Save accepted an action that is not user.proposed or user.confirmed")
	}
	if blockCount(t, e.app) != blocks {
		t.Fatal("nothing may be saved")
	}
}

func TestSave_SessionBlockRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	blocks := blockCount(t, e.app)
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures, s.Session = nil, 7
	if _, err := e.save(s); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused for a session block, got %v", err)
	}
	if blockCount(t, e.app) != blocks {
		t.Fatal("nothing may be saved")
	}
}

func TestSave_InvalidDataRefused_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	blocks := blockCount(t, e.app)
	d := analyst.data()
	d["role"] = "root"
	s, _ := mk(t, "user.proposed", sa, d)
	if _, err := e.save(s); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if blockCount(t, e.app) != blocks {
		t.Fatal("nothing may be saved")
	}
}

// ---------- exit test for FR-LED-04: the table is rebuilt from the ledger ----------

func buildHistory(e env) {
	e.install()
	an := e.change(sa, lm, analyst)
	_ = an
	e.change(sa, lm, analyst2)
	// change the analyst's role
	e.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 10, true})
	// deactivate someone
	e.change(sa, lm, rec{"u-an2", "Analyst Two", auth.Analyst, 20, false})
	// change a certificate
	e.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 99, true})
	// a change to the Lab Manager's account, confirmed by the auditor
	e.change(sa, au, rec{"u-lm", "Lab Manager", auth.LabManager, 77, true})
	// a proposal that is never confirmed
	e.mustPropose(sa, rec{"u-an", "Never Confirmed", auth.TeamLead, 99, true})
}

func TestRebuild_ReproducesUsersTable_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	buildHistory(e)
	before := snapshot(t, e.super)
	if len(before) != 5 {
		t.Fatalf("%d users before, want 5", len(before))
	}
	if r, _ := find(before, "u-an"); r.Role != "team_lead" || r.Name != "Analyst One" {
		t.Fatalf("u-an = %+v", r)
	}
	if r, _ := find(before, "u-an2"); r.Active {
		t.Fatal("u-an2 should be inactive")
	}

	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.super); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, e.super); !reflect.DeepEqual(before, after) {
		t.Fatalf("rebuilt table differs:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestRebuild_AsApplicationAccount_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	buildHistory(e)
	before := snapshot(t, e.super)
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, snapshot(t, e.super)) {
		t.Fatal("rebuilt table differs")
	}
}

func TestRebuild_RefusesWhenUsersNotEmpty_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	before := snapshot(t, e.app)
	if err := e.rebuild(e.app); err == nil {
		t.Fatal("Rebuild must refuse a table that is not empty")
	}
	if !reflect.DeepEqual(before, snapshot(t, e.app)) {
		t.Fatal("a refused rebuild changed the table")
	}
}

func TestRebuild_EmptyLedgerLeavesTableEmpty_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	if err := e.rebuild(e.app); err != nil {
		t.Fatal(err)
	}
	if n := len(snapshot(t, e.app)); n != 0 {
		t.Fatalf("%d users, want 0", n)
	}
}

func TestRebuild_RefusesLedgerThatBreaksTheRules_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	// A block that Save would refuse, put in the ledger directly by the
	// generic Append. Rebuild must not turn it into a user.
	// Only AppendChecked may write user.* blocks (N6), so use it with a check that accepts.
	s, _ := mk(t, "user.confirmed", sa, confirmData("00000000000000000000000000000000"))
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, t0, accept); err != nil {
		t.Fatal(err)
	}
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if n := len(snapshot(t, e.app)); n != 0 {
		t.Fatalf("%d users written from a broken ledger, want 0", n)
	}
}

// ---------- B1 and B2 at Save: the signature is really checked ----------

func (e env) refusedAndNothingSaved(s ledger.Signed, roots *x509.CertPool) {
	e.t.Helper()
	blocks, before := blockCount(e.t, e.app), snapshot(e.t, e.app)
	if _, err := users.Save(e.ctx, e.app, s, t0, roots, e.lists); err == nil {
		e.t.Fatal("Save accepted a block that must be refused")
	}
	if blockCount(e.t, e.app) != blocks || !reflect.DeepEqual(snapshot(e.t, e.app), before) {
		e.t.Fatal("a refused block must save nothing")
	}
}

func TestSave_JunkSignatureRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures[0].Sig = "CCCC"
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_SignatureOverOtherContentRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	other, _ := mk(t, "user.proposed", sa, analyst2.data())
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures = other.Signatures // a genuine signature, but over other bytes
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_ValidSignatureByUnregisteredCertificateRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mk(t, "user.proposed", actor{"u-sa", auth.SuperAdmin, 50}, analyst.data())
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_MismatchedByRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures[0].By = "u-au"
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_OnePersonSignsBothStepsRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	p := e.mustPropose(sa, rec{"u-lm", "Renamed", auth.LabManager, 2, true})
	// The Lab Manager (certificate 2) also signs the Auditor's confirmation.
	s, _ := mk(t, "user.confirmed", actor{"u-au", auth.Auditor, 2}, confirmData(p))
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_ChainToUntrustedRootRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	e.refusedAndNothingSaved(s, otherRoots(t))
}

func TestSave_NoRevocationListNamedRefused_B1(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures[0].CRLs = nil
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_InstallationBlocksAreSignatureChecked_B1(t *testing.T) {
	e := newEnv(t)
	s, _ := mk(t, "user.proposed", sa, selfRec(sa, "Super Admin").data())
	s.Signatures[0].Sig = "CCCC"
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_UserBlockWithCaseRefused_B2(t *testing.T) {
	e := newEnv(t)
	e.install()
	s, _ := mkContent(t, sa, ledger.Content{Action: "user.proposed", Actor: "u-sa", Case: "CASE-1",
		Data: analyst.data(), Role: "super_admin", Time: t0})
	e.refusedAndNothingSaved(s, pki().pool)
}

func TestSave_ProposerNoLongerActiveCannotBeConfirmed_N4(t *testing.T) {
	e := newEnv(t)
	e.install()
	p := e.mustPropose(sa, analyst)
	e.change(lm, au, rec{"u-sa", "Super Admin", auth.SuperAdmin, 1, false})
	s, _ := mk(t, "user.confirmed", lm, confirmData(p))
	e.refusedAndNothingSaved(s, pki().pool)
}

// S1: installation lasts until a super_admin, a lab_manager and an auditor are all active.
func TestSave_InstallationEndsWhenThreeRolesActive_D9(t *testing.T) {
	e := newEnv(t)
	p1 := e.mustPropose(sa, selfRec(sa, "Super Admin"))
	p2 := e.mustPropose(lm, selfRec(lm, "Lab Manager"))
	p3 := e.mustPropose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	e.mustConfirm(lm, p3)
	e.mustConfirm(au, p1)
	// u-lm is still only named: installation goes on, so a new Super Admin may self-propose.
	x := actor{"u-x", auth.SuperAdmin, 7}
	e.mustPropose(x, selfRec(x, "X"))
	e.mustConfirm(au, p2) // all three roles active: installation ends
	y := actor{"u-y", auth.SuperAdmin, 8}
	s, _ := mk(t, "user.proposed", y, selfRec(y, "Y").data())
	e.refusedAndNothingSaved(s, pki().pool)
}

// S1a at Save: an analyst may not self-propose during installation.
func TestSave_InstallationAnalystSelfProposalRefused_S1a(t *testing.T) {
	e := newEnv(t)
	an := actor{"u-an", auth.Analyst, 10}
	s, _ := mk(t, "user.proposed", an, selfRec(an, "Analyst One").data())
	e.refusedAndNothingSaved(s, pki().pool)
}

// ---------- S2: Rebuild verifies every user block's signature ----------

// A ledger whose user blocks have real certificates but junk signatures, put
// in by AppendChecked with an accepting check (which bypasses Save), must not
// become users.
func TestRebuild_JunkSignaturesRefused_S2(t *testing.T) {
	e := newEnv(t)
	e.install()
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	sp, pid := mk(t, "user.proposed", sa, analyst.data())
	sp.Signatures[0].Sig = "CCCC"
	if _, err := ledger.AppendChecked(e.ctx, e.app, sp, t0, accept); err != nil {
		t.Fatal(err)
	}
	sc, _ := mk(t, "user.confirmed", lm, confirmData(pid))
	sc.Signatures[0].Sig = "CCCC"
	if _, err := ledger.AppendChecked(e.ctx, e.app, sc, t0, accept); err != nil {
		t.Fatal(err)
	}
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := e.rebuild(e.app); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if n := len(snapshot(t, e.app)); n != 0 {
		t.Fatalf("%d users written from forged blocks, want 0", n)
	}
}

func TestRebuild_UntrustedRootRefused_S2(t *testing.T) {
	e := newEnv(t)
	buildHistory(e)
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := users.Rebuild(e.ctx, e.app, otherRoots(t), e.lists); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if n := len(snapshot(t, e.app)); n != 0 {
		t.Fatalf("%d users written, want 0", n)
	}
}

// R1 attack at Save: outsiders X and Y name themselves, X proposes an analyst. Refused, nothing saved.
func TestSave_InstallationOutsiderAnalystProposalRefused_R1a(t *testing.T) {
	e := newEnv(t)
	e.mustPropose(sa, selfRec(sa, "Super Admin"))
	e.mustPropose(lm, selfRec(lm, "Lab Manager"))
	x := actor{"u-x", auth.SuperAdmin, 7}
	y := actor{"u-y", auth.LabManager, 8}
	e.mustPropose(x, selfRec(x, "X"))
	e.mustPropose(y, selfRec(y, "Y"))
	s, _ := mk(t, "user.proposed", x, rec{"u-w", "W", auth.Analyst, 10, true}.data())
	e.refusedAndNothingSaved(s, pki().pool)
}

// R1 (b) at Save: the confirmation that would end installation is refused because
// the extra auditor was proposed and confirmed by outsiders; nothing is saved.
func TestSave_InstallationEndRefusedWhenOutsidersConfirmedAccount_R1b(t *testing.T) {
	e := newEnv(t)
	x := actor{"u-x", auth.SuperAdmin, 7}
	y := actor{"u-y", auth.LabManager, 8}
	p1 := e.mustPropose(sa, selfRec(sa, "Super Admin"))
	p2 := e.mustPropose(lm, selfRec(lm, "Lab Manager"))
	e.mustPropose(x, selfRec(x, "X"))
	e.mustPropose(y, selfRec(y, "Y"))
	px := e.mustPropose(x, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true})
	e.mustConfirm(y, px)
	p3 := e.mustPropose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	e.mustConfirm(lm, p3)
	e.mustConfirm(au, p1)
	s, _ := mk(t, "user.confirmed", au, confirmData(p2)) // would end installation
	e.refusedAndNothingSaved(s, pki().pool)
	if _, ok := find(snapshot(t, e.app), "u-lm"); ok {
		t.Fatal("u-lm must not be active: installation must not end")
	}
}

// R1 (b) at Save, positive: the plain sequence ends installation with all three active.
func TestSave_InstallationEndsWhenAllActorsBecameActive_R1b(t *testing.T) {
	e := newEnv(t)
	e.install()
	got := snapshot(t, e.app)
	for _, id := range []string{"u-sa", "u-lm", "u-au"} {
		if r, ok := find(got, id); !ok || !r.Active {
			t.Fatalf("%s must be active", id)
		}
	}
}
