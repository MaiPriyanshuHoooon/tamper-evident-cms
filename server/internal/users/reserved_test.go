package users_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// The Auditor server signs hold blocks under the name "auditor-server". No person may take it.
func TestTheNameOfTheAuditorServerIsRefusedForAUser_FR_ADM_04(t *testing.T) {
	e := newEnv(t)
	e.install()
	for _, id := range []string{"auditor-server", "Auditor-Server"} {
		r := rec{id, "A Person", auth.Analyst, 10, true}
		if _, _, err := e.propose(sa, r); !errors.Is(err, users.ErrRefused) {
			t.Errorf("save %s: %v, want ErrRefused", id, err)
		}
		s, _ := mk(t, "user.proposed", sa, r.data())
		tx, err := e.app.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := users.Check(context.Background(), tx, s.Content); !errors.Is(err, users.ErrRefused) {
			t.Errorf("check before signing %s: %v, want ErrRefused", id, err)
		}
		tx.Rollback()

		// The Auditor's judgement of a block that the main server saved all the same.
		c := &chain{t: t}
		c.install()
		next, _ := c.raw("user.proposed", sa, r.data())
		err = users.CheckNext(context.Background(), c.blocks[:len(c.blocks)-1], next, pki().pool, e.lists)
		if !errors.Is(err, users.ErrRefused) {
			t.Errorf("the Auditor, %s: %v, want ErrRefused", id, err)
		}
		// A record that an earlier version saved stays readable.
		if _, err := users.HistoryOf([]ledger.Block(c.blocks)); err != nil {
			t.Errorf("an earlier record of %s cannot be read: %v", id, err)
		}
	}
}
