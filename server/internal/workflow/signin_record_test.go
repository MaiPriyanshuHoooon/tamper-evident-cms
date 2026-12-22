package workflow_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// sessPlaceholder is the number sess() writes; signedIn replaces it with a real one.
const sessPlaceholder = 7

// signedIn gives a session block of sess() the number of a sign-in of its actor, live at at. An actor who
// cannot sign in (not an active user) keeps the placeholder: Apply refuses him for that first.
func (e env) signedIn(s ledger.Signed, at time.Time) ledger.Signed {
	e.t.Helper()
	if s.Session != sessPlaceholder {
		return s
	}
	var c struct {
		Actor string `json:"actor"`
	}
	if err := json.Unmarshal(s.Content, &c); err != nil {
		e.t.Error(err)
		return s
	}
	_, sess, err := auth.Sessions{DB: e.app}.Create(e.ctx, c.Actor, "10.0.0.5", at)
	if errors.Is(err, auth.ErrNoSession) {
		return s
	}
	if err != nil {
		e.t.Error(err)
		return s
	}
	s.Session = sess.SignInNo
	return s
}

// S6: under the ledger lock, Apply asks auth.CheckSignIn whether the number in a session block is a sign-in of
// the actor that is live at the time of saving. Rebuild has no sign-in table and only needs a number.
func TestApply_SessionActionNeedsALiveSignInOfTheActor_FR_AUTH_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	sessions := auth.Sessions{DB: e.app}
	signIn := func(user string, at time.Time) (string, int64) {
		t.Helper()
		token, sess, err := sessions.Create(e.ctx, user, "10.0.0.5", at)
		if err != nil {
			t.Fatal(err)
		}
		return token, sess.SignInNo
	}
	_, others := signIn(lm.ID, now)
	outToken, signedOut := signIn(io.ID, now)
	if err := sessions.End(e.ctx, outToken); err != nil {
		t.Fatal(err)
	}
	_, idle := signIn(io.ID, now.Add(-auth.SessionIdle-time.Second))
	token, live := signIn(io.ID, now)

	block := func(no int64) ledger.Signed {
		s := sess(t, io, recvA, "comment.added", comment("note"))
		s.Session = no
		return s
	}
	for name, no := range map[string]int64{"no such sign-in": 999999, "another user's": others, "signed out": signedOut, "idle too long": idle} {
		t.Run(name, func(t *testing.T) {
			if no == sessPlaceholder {
				t.Fatal("fixture: the number is the placeholder")
			}
			e := e
			e.t = t
			e.refusedRows(block(no), auth.ErrNoSignIn)
		})
	}
	if live == sessPlaceholder {
		t.Fatal("fixture: the live number is the placeholder")
	}
	b := e.mustApply(block(live))
	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil || env.Session != live {
		t.Fatalf("block holds number %d (err %v), want %d", env.Session, err, live)
	}
	if err := sessions.End(e.ctx, token); err != nil {
		t.Fatal(err)
	}
	e.rebuildsAsLive()
}
