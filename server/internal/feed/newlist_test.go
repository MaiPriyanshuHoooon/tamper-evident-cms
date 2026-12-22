package feed_test

// D-43 (second security audit of M4, T1): the main server gets a new list of
// cancelled DSCs before the Auditor does. The block that names it is stored and
// marked late, and the blocks behind it are not held up.

import (
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestSend_GoesOnWhenTheMainServerHasANewerRevocationList_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026")
	a := newAudit(t, m)
	s := m.sender(t, a.ts.URL, a.cert, a.key.Public())
	const before = audittest.Preamble + 1
	send(t, s, before)

	newer := m.chain.PKI.List(audittest.Time.Add(-time.Minute))
	audittest.StoreList(t, m.app, newer) // the main server only
	analyst := audittest.Actor{ID: "u-new", Role: audittest.AN.Role, Cert: 120}
	p := m.chain.DSC(audittest.SA, "", "user.proposed", m.chain.UserData(analyst, "New Analyst", true))
	p.Signatures[0].CRLs = []string{audittest.ListHash(newer)}
	m.save(t, m.chain.Push(p))
	m.append(t, "318/2026") // a session block
	m.append(t, "")         // names the older list

	send(t, s, 3)
	if got := m.receipted(t); !slices.Equal(got, upTo(before+3)) {
		t.Fatalf("receipts for %v", got)
	}
	rows, err := m.admin.Query(`SELECT n FROM receipts WHERE late ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var late []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		late = append(late, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(late, []int64{before + 1}) {
		t.Fatalf("late blocks = %v, want only block %d", late, before+1)
	}
}
