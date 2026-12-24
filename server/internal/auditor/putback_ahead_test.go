package auditor_test

// F9.5 (NFR-AVL-01): a database that is ahead of the Auditor. The refusal says what to do: blocks that the Auditor
// never received are sent by starting cms-server; a block that it gave a receipt for is an incident.

import (
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestPutBack_SaysWhatToDoWhenTheDatabaseIsAheadOfTheAuditor_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	file := s.copyOut(t)
	for name, tc := range map[string]struct {
		receipted bool
		want      []string
		never     string
	}{
		"never received": {false, []string{"no receipt", "has not run since the restore", "start cms-server"}, "went back"},
		"receipted":      {true, []string{"a receipt", "incident"}, "start cms-server"},
	} {
		t.Run(name, func(t *testing.T) {
			r := s.restoreTo(t, len(s.c.Blocks))
			c := *s.c
			c.Blocks = slices.Clone(s.c.Blocks)
			c.At = s.clk.Now()
			b := c.Push(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "only here"}))
			insertMainBlock(t, r.db, b)
			if tc.receipted {
				if _, err := r.db.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late)
					SELECT $1, alg, $2, received_at, sig, late FROM receipts ORDER BY n LIMIT 1`, b.N, b.Code[:]); err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.putBack(file)
			if err == nil {
				t.Fatal("PutBack = nil, want a refusal")
			}
			for _, w := range append(tc.want, "block "+itoa(int(b.N))) {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%v\nwant it to say %q", err, w)
				}
			}
			if strings.Contains(err.Error(), tc.never) {
				t.Errorf("%v\nmust not say %q", err, tc.never)
			}
		})
	}
}
