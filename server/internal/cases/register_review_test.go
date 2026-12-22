package cases_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// Tests of the M3 review findings B1, B2, N2, N7 (docs/08-reviews/M3-intake.md).

var accept = func(context.Context, *sql.Tx, ledger.Block) error { return nil }

// rawBlock inserts, as cms_app and in plain SQL, the block that follows the head: the envelope is
// built from s, and the case_ref and case_seq COLUMNS are exactly colRef and colSeq (nil is NULL),
// whatever the envelope says. This is how a tampered database could hold a row.
func (e env) rawBlock(s ledger.Signed, envSeq int64, colRef, colSeq any) {
	e.t.Helper()
	var n int64
	var prev []byte
	if err := e.app.QueryRow(`SELECT n, code FROM ledger_blocks ORDER BY n DESC LIMIT 1`).Scan(&n, &prev); err != nil {
		e.t.Fatal(err)
	}
	env := ledger.Envelope{N: n + 1, Content: s.Content, SavedAt: now, Session: s.Session, Signatures: s.Signatures, CaseSeq: envSeq}
	copy(env.Prev[:], prev)
	b, err := ledger.NewBlock(env)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		b.N, colRef, colSeq, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
		e.t.Fatalf("raw insert: %v", err)
	}
}

func (e env) rebuildRefusedAndNothingWritten(name string) {
	e.t.Helper()
	err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists)
	if err == nil || !errors.Is(err, cases.ErrRefused) {
		e.t.Errorf("%s: rebuild = %v, want ErrRefused", name, err)
	}
	if n := e.count("cases") + e.count("items") + e.count("case_files"); n != 0 {
		e.t.Errorf("%s: %d rows written by a refused rebuild", name, n)
	}
}

func junkSignature(s ledger.Signed) ledger.Signed {
	s.Signatures[0].Sig = base64.StdEncoding.EncodeToString(make([]byte, 64))
	return s
}

// B1: a case.registered block with case_ref and case_seq NULL used to be filed as a user block, so its
// signature was never checked. Rebuild classifies by the parsed envelope.
func TestRebuild_RefusesForgedCaseBlockWithNullColumns_B1(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	dropRows(t, e.super)
	e.rawBlock(junkSignature(regSigned(t, io1, "5/2026", regData())), 1, nil, nil)
	e.rebuildRefusedAndNothingWritten("zero signature, NULL columns")
}

// The same row with a GOOD signature is still refused: its columns differ from its envelope.
func TestRebuild_RefusesCaseBlockWhoseColumnsDifferFromEnvelope_B1(t *testing.T) {
	tcs := []struct {
		name     string
		ref, seq any
	}{
		{"both columns NULL", nil, nil},
		{"other case_ref", "6/2026", int64(1)},
		{"other case_seq", "5/2026", int64(2)},
	}
	for _, c := range tcs {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.storeFiles()
			e.mustRegister(io1, "311/2026", regData())
			dropRows(t, e.super)
			e.rawBlock(regSigned(t, io1, "5/2026", regData()), 1, c.ref, c.seq)
			e.rebuildRefusedAndNothingWritten(c.name)
		})
	}
}

// The columns are checked for every block, not only registrations.
func TestRebuild_RefusesAnyBlockWhoseColumnsDifferFromEnvelope_B1(t *testing.T) {
	note := func(t *testing.T, e env, caseRef string) ledger.Signed {
		t.Helper()
		id, _ := ledger.NewID()
		content, err := ledger.Content{Action: "evidence.noted", Actor: io1.ID, Case: caseRef, Data: map[string]any{}, ID: id, Role: string(io1.Role), Time: now}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return ledger.Signed{Content: content, Session: 1}
	}
	t.Run("control: matching columns", func(t *testing.T) {
		e := newEnv(t)
		e.storeFiles()
		e.mustRegister(io1, "311/2026", regData())
		dropRows(t, e.super)
		if _, err := ledger.Append(e.ctx, e.app, note(t, e, "311/2026"), now); err != nil {
			t.Fatal(err)
		}
		if err := e.rebuildRegistrations(); err != nil {
			t.Fatalf("a ledger with a matching note block must rebuild: %v", err)
		}
	})
	t.Run("case block with NULL columns", func(t *testing.T) {
		e := newEnv(t)
		e.storeFiles()
		e.mustRegister(io1, "311/2026", regData())
		dropRows(t, e.super)
		e.rawBlock(note(t, e, "311/2026"), 2, nil, nil)
		e.rebuildRefusedAndNothingWritten("note with NULL columns")
	})
	t.Run("case_ref column on a block with no case", func(t *testing.T) {
		e := newEnv(t)
		e.storeFiles()
		e.mustRegister(io1, "311/2026", regData())
		dropRows(t, e.super)
		e.rawBlock(note(t, e, ""), 0, "9/2026", int64(1))
		e.rebuildRefusedAndNothingWritten("note without case but case_ref column")
	})
}

// B2: user blocks that Rebuild relies on must pass their signature check.
func TestRebuild_RefusesRegistrationByForgedIO_B2(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	an := actor{"u-an", auth.Analyst, 10}
	anIO := actor{"u-an", auth.IO, 10} // the same person and certificate, as a forged io record
	e.addUser(an, true)

	// A forged pair with junk signatures makes the analyst an active io. Project's rules accept it.
	sp, pid := userSigned(t, "user.proposed", sa, userRec(anIO, "Name u-an", true))
	sc, _ := userSigned(t, "user.confirmed", lm, map[string]any{"proposal": pid})
	for _, s := range []ledger.Signed{junkSignature(sp), junkSignature(sc)} {
		if _, err := ledger.AppendChecked(e.ctx, e.app, s, now, accept); err != nil {
			t.Fatal(err)
		}
	}
	// A case.registered genuinely signed by the analyst's real certificate.
	if _, err := ledger.AppendChecked(e.ctx, e.app, regSigned(t, anIO, "5/2026", regData()), now, accept); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Project(readBlocks(t, e.app)); err != nil {
		t.Fatalf("setup: users.Project must accept the forged pair: %v", err)
	}
	e.rebuildRefusedAndNothingWritten("forged io")
}

// N2: the "new case" rule looks at the ledger, not at the cases table.
func TestRegister_RefusesCaseRefAlreadyInTheLedger_N2(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	e.mustRegister(io1, "311/2026", regData())
	dropRows(t, e.super) // the working rows are gone; the ledger still holds the registration
	e.refused("case_ref already in the ledger", regSigned(t, io1, "311/2026", regData()))
}

func TestRegister_RefusesWhenAnotherBlockOfTheCaseCameFirst_N2(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	id, _ := ledger.NewID()
	content, err := ledger.Content{Action: "evidence.noted", Actor: io1.ID, Case: "311/2026", Data: map[string]any{}, ID: id, Role: string(io1.Role), Time: now}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Append(e.ctx, e.app, ledger.Signed{Content: content, Session: 1}, now); err != nil {
		t.Fatal(err)
	}
	e.refused("registration with case_seq 2", regSigned(t, io1, "311/2026", regData()))
}

// Project agrees: a registration whose envelope case_seq is not 1 is refused by parsing.
func TestProject_RefusesRegistrationWithCaseSeqNotOne_N2(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	id, _ := ledger.NewID()
	content, err := ledger.Content{Action: "evidence.noted", Actor: io1.ID, Case: "311/2026", Data: map[string]any{}, ID: id, Role: string(io1.Role), Time: now}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Append(e.ctx, e.app, ledger.Signed{Content: content, Session: 1}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.AppendChecked(e.ctx, e.app, regSigned(t, io1, "311/2026", regData()), now, accept); err != nil {
		t.Fatal(err)
	}
	if _, err := cases.Project(readBlocks(t, e.app)); err == nil || !errors.Is(err, cases.ErrRefused) {
		t.Fatalf("Project = %v, want ErrRefused", err)
	}
	e.rebuildRefusedAndNothingWritten("registration with case_seq 2")
}

// N7: a missing photograph is reported by item and as a photograph, not as documents[i].
func TestRegister_MissingPhotographNamesItemAndPhotographs_N7(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	d := regData()
	d["items"] = []any{regItem("M-1", "mobile", abcHex), regItem("M-2", "storage_media", absent)}
	d["documents"] = []any{}
	before := e.state()
	_, err := e.register(regSigned(t, io1, "311/2026", d))
	if err == nil || !errors.Is(err, cases.ErrRefused) {
		t.Fatalf("err = %v, want ErrRefused", err)
	}
	for _, want := range []string{"items[1]", "photographs", absent} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "documents[") {
		t.Errorf("error %q names documents[i] for a photograph", err)
	}
	if e.state() != before {
		t.Error("state changed")
	}
}

// rebuildRegistrations rebuilds the case tables from the registrations alone. The "evidence.noted" blocks of the
// ledger tests are no action of package workflow, so workflow.Rebuild cannot read a sound ledger that holds one.
func (e env) rebuildRegistrations() error {
	tx, blocks, err := cases.BeginRebuild(e.ctx, e.app)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit
	if err := cases.RebuildRegistrations(e.ctx, tx, blocks, pki().pool, e.lists); err != nil {
		return err
	}
	return tx.Commit()
}
