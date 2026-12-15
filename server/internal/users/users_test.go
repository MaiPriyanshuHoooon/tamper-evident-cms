package users_test

import (
	"context"
	"database/sql"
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

// actor is who signs a block: the content's Actor and Role.
type actor struct {
	ID   string
	Role auth.Role
}

// Installation actors: not in any table, accepted only while no user is active (D-9).
var (
	bootSA = actor{"boot-sa", auth.SuperAdmin}
	bootLM = actor{"boot-lm", auth.LabManager}
)

// Actors that exist after install().
var (
	sa = actor{"u-sa", auth.SuperAdmin}
	lm = actor{"u-lm", auth.LabManager}
	au = actor{"u-au", auth.Auditor}
)

// rec is the full new record carried by a user.proposed block.
type rec struct {
	ID     string
	Name   string
	Role   auth.Role
	Cert   byte // the certificate fingerprint is 32 bytes counting up from this
	Active bool
}

func certOf(b byte) [32]byte {
	var c [32]byte
	for i := range c {
		c[i] = b + byte(i)
	}
	return c
}

func hexOf(c [32]byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, 64)
	for _, b := range c {
		out = append(out, digits[b>>4], digits[b&15])
	}
	return string(out)
}

func (r rec) data() map[string]any {
	return map[string]any{
		"user_id": r.ID, "name": r.Name, "role": string(r.Role),
		"cert_sha256": hexOf(certOf(r.Cert)), "active": r.Active,
	}
}

func confirmData(proposal string) map[string]any { return map[string]any{"proposal": proposal} }

// mk builds a finished user action. It returns the signed action and its one-time ID.
func mk(t testing.TB, action string, a actor, data map[string]any) (ledger.Signed, string) {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{
		Action: action, Actor: a.ID, Data: data, ID: id, Role: string(a.Role), Time: t0,
	}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	// Placeholder signature: checking it is M3's job, not users'.
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{{
		By: a.ID, Certs: []string{"AAAA"}, CRLs: []string{"BBBB"}, Sig: "CCCC",
	}}}, id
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
	ctx   context.Context
}

func newEnv(t *testing.T) env {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	return env{t: t, super: super, app: dbtest.As(t, u, "cms_app"), ctx: context.Background()}
}

func (e env) save(s ledger.Signed) (ledger.Block, error) {
	return users.Save(e.ctx, e.app, s, t0)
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

// install adds the Super Admin, Lab Manager and Auditor (SDS 10.3, D-9).
func (e env) install() {
	e.t.Helper()
	p1 := e.mustPropose(bootLM, rec{"u-sa", "Super Admin", auth.SuperAdmin, 1, true})
	p2 := e.mustPropose(bootSA, rec{"u-lm", "Lab Manager", auth.LabManager, 2, true})
	p3 := e.mustPropose(bootSA, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	e.mustConfirm(bootLM, p3)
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
	_, _, err := e.propose(actor{"u-sa2", auth.SuperAdmin}, analyst)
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
	if err := users.Rebuild(e.ctx, e.super); err != nil {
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
	if err := users.Rebuild(e.ctx, e.app); err != nil {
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
	if err := users.Rebuild(e.ctx, e.app); err == nil {
		t.Fatal("Rebuild must refuse a table that is not empty")
	}
	if !reflect.DeepEqual(before, snapshot(t, e.app)) {
		t.Fatal("a refused rebuild changed the table")
	}
}

func TestRebuild_EmptyLedgerLeavesTableEmpty_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	if err := users.Rebuild(e.ctx, e.app); err != nil {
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
	s, _ := mk(t, "user.confirmed", sa, confirmData("00000000000000000000000000000000"))
	if _, err := ledger.Append(e.ctx, e.app, s, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.super.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if err := users.Rebuild(e.ctx, e.app); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if n := len(snapshot(t, e.app)); n != 0 {
		t.Fatalf("%d users written from a broken ledger, want 0", n)
	}
}
