package auditor_test

// F6.2 (FR-AUD-11, FR-LED-06): a one-time ID is used once. The main server's
// database refuses a second block with the same ID, but a main server under
// someone else's control can send old signed content and signatures again in new
// blocks. The Auditor refuses such a block by check 5, from its own copy.

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// withID is the signed action s under the one-time ID of from, signed again.
func withID(t *testing.T, e env, s, from ledger.Signed, by audittest.Actor) ledger.Signed {
	t.Helper()
	var content, old map[string]any
	if err := json.Unmarshal(s.Content, &content); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(from.Content, &old); err != nil {
		t.Fatal(err)
	}
	content["id"] = old["id"]
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	if s.Content, err = ledger.Canonical(raw); err != nil {
		t.Fatal(err)
	}
	if s.Session == 0 {
		s.Signatures = []ledger.Signature{e.pki.Sign(by.Cert, by.ID, s.Content)}
	}
	return s
}

// A user is added and then switched off. Sending the first two blocks' signed
// content again must not switch the user on.
func TestReceive_ReplayedUserBlocksDoNotBringAUserBack_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	propose := c.DSC(audittest.SA, "", "user.proposed", c.UserData(audittest.IO2, "IO two", true))
	proposed := c.Push(propose)
	id := struct{ ID string }{}
	if err := json.Unmarshal(propose.Content, &id); err != nil {
		t.Fatal(err)
	}
	confirm := c.Confirmation(audittest.LM, id.ID)
	confirmed := c.Push(confirm)
	c.Confirm(audittest.LM, c.Propose(audittest.SA, audittest.IO2, "IO two", false))
	e.load(t, c)

	e.refusedAs(t, c.Make(propose), 5)
	e.refusedAs(t, c.Make(confirm), 5)
	// The same content with new signatures is the same action.
	again := propose
	again.Signatures = []ledger.Signature{e.pki.Sign(audittest.SA.Cert, audittest.SA.ID, propose.Content)}
	e.refusedAs(t, c.Make(again), 5)
	// Refused, not late: an old saving time or a wrong clock changes nothing.
	c.At = audittest.Time.Add(time.Hour)
	late := c.Make(propose)
	c.At = audittest.Time
	before := dump(t, e.admin)
	_, err := e.a.Receive(context.Background(), late.Envelope, time.Time{})
	var r *auditor.Refusal
	if !errors.As(err, &r) || r.Check != 5 {
		t.Fatalf("Receive = %v, want a refusal by check 5", err)
	}
	if len(dump(t, e.admin)) != len(before) {
		t.Fatal("a refused block was stored or receipted")
	}
	// The user stays off.
	e.refusedAs(t, c.Make(c.DSC(audittest.IO2, caseA, "case.registered", audittest.RegData())), 4)
	// Sending a stored block again under its own number is a resend, not a reuse.
	for _, b := range []ledger.Block{proposed, confirmed} {
		if got := e.receive(t, b); got.N != b.N || got.Code != b.Code {
			t.Fatalf("resent block %d: receipt %+v", b.N, got)
		}
	}
	// A correct block takes the number the refused ones asked for.
	c.Add("")
	e.load(t, c)
}

// The ID counts across the whole ledger: every kind of block, every case. Each
// block below would be accepted under a new ID.
func TestReceive_RefusesAUsedIDAnywhereInTheLedger_FR_AUD_11(t *testing.T) {
	t.Parallel()
	// stored is the signed content of the blocks the Auditor already holds.
	type stored struct{ userAdd, registration, otherCase, said, late ledger.Signed }
	comment := func(c *audittest.Chain, ref string) ledger.Signed {
		return c.Session(audittest.IO, ref, "comment.added", map[string]any{"text": "n"})
	}
	newUser := func(c *audittest.Chain) ledger.Signed {
		return c.DSC(audittest.SA, "", "user.proposed", c.UserData(audittest.AN, "An", true))
	}
	for name, reuse := range map[string]func(env, *audittest.Chain, stored) ledger.Signed{
		"session block again":  func(_ env, _ *audittest.Chain, s stored) ledger.Signed { return s.said },
		"block stored as late": func(_ env, _ *audittest.Chain, s stored) ledger.Signed { return s.late },
		"same content, another session": func(_ env, _ *audittest.Chain, s stored) ledger.Signed {
			return ledger.Signed{Content: s.said.Content, Session: 8}
		},
		"ID of this case's registration, for a session block": func(e env, c *audittest.Chain, s stored) ledger.Signed {
			return withID(t, e, comment(c, caseA), s.registration, audittest.IO)
		},
		"ID of another case's block": func(e env, c *audittest.Chain, s stored) ledger.Signed {
			return withID(t, e, comment(c, caseA), s.otherCase, audittest.IO)
		},
		"ID of a user block, in a case": func(e env, c *audittest.Chain, s stored) ledger.Signed {
			return withID(t, e, comment(c, caseA), s.userAdd, audittest.IO)
		},
		"ID of a case block, for a user": func(e env, c *audittest.Chain, s stored) ledger.Signed {
			return withID(t, e, newUser(c), s.said, audittest.SA)
		},
		"ID of a user block, another user": func(e env, c *audittest.Chain, s stored) ledger.Signed {
			return withID(t, e, newUser(c), s.userAdd, audittest.SA)
		},
		"registration under a used ID": func(e env, c *audittest.Chain, s stored) ledger.Signed {
			return withID(t, e, c.DSC(audittest.IO, "77/2026", "case.registered", audittest.RegData()), s.registration, audittest.IO)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			c := e.chain(t)
			s := stored{
				userAdd:      c.DSC(audittest.SA, "", "user.proposed", c.UserData(audittest.TL, "Team Lead", true)),
				registration: c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData()),
				otherCase:    c.DSC(audittest.IO, "9/2026", "case.registered", audittest.RegData()),
				said:         comment(c, caseA),
				late:         comment(c, caseA),
			}
			for _, v := range []ledger.Signed{s.userAdd, s.registration, s.otherCase, s.said} {
				c.Push(v)
			}
			e.load(t, c)
			e.deliver(t, c.Push(s.late), audittest.Time, time.Time{}, true)

			e.refusedAs(t, c.Make(reuse(e, c, s)), 5)
			c.Push(comment(c, caseA)) // the honest block with that number is still accepted
			e.load(t, c)
		})
	}
}

// Two blocks with one ID arrive at the same moment, at two Auditor processes: the
// first is stored, the one after it never is.
func TestReceive_SameIDAtTheSameMomentIsStoredOnce_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Add(caseA)
	e.load(t, c)
	second := e.restart(dbtest.As(t, e.url, "cms_auditor"))
	for range 10 {
		s := c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "n"})
		first := c.Push(s)
		reused := c.Make(s) // the number after first, the same content
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, v := range []struct {
			a *auditor.Auditor
			b ledger.Block
		}{{e.a, first}, {second, reused}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = v.a.Receive(context.Background(), v.b.Envelope, e.clock.T)
			}()
		}
		wg.Wait()
		if errs[0] != nil {
			t.Fatalf("the first block: %v", errs[0])
		}
		// Refused by check 1 when it came before the block it follows, else by check 5.
		if !errors.Is(errs[1], auditor.ErrRefused) {
			t.Fatalf("the reused ID: %v, want ErrRefused", errs[1])
		}
		e.refusedAs(t, reused, 5)
	}
	if count(t, e.admin, "blocks") != len(c.Blocks) || count(t, e.admin, "receipts") != len(c.Blocks) {
		t.Fatal("a block with a used ID was stored")
	}
}

// The Auditor's database itself holds one block for one ID. The row below is a
// stored row again with another number and code and no case: only the ID is used.
func TestAuditorDatabase_RefusesASecondRowWithTheSameID_FR_AUD_11(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	// Every column that can be written, whatever the columns are.
	var columns string
	if err := e.admin.QueryRow(`SELECT string_agg(quote_ident(attname), ', ') FROM pg_attribute
		WHERE attrelid = 'blocks'::regclass AND attnum > 0 AND NOT attisdropped AND attgenerated = ''`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	conn := dbtest.As(t, e.url, "cms_auditor")
	_, err := conn.Exec(`INSERT INTO blocks (` + columns + `)
		SELECT ` + columns + ` FROM (SELECT (jsonb_populate_record(b, jsonb_build_object('n', 1000,
			'case_ref', NULL, 'case_seq', NULL, 'code', '\x' || repeat('ab', 32)))).*
			FROM blocks b WHERE n = 1) copy`)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23505" { // unique_violation
		t.Fatalf("a second row with a used ID: %v, want a unique violation", err)
	}
}
