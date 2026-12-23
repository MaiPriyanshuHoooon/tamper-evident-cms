package courttest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// A released case closed and erased on a court order (FR-RET-02), made with the server's own workflow.
const (
	Order = "Court order: erase the files of the case."
	// printf '%s' 'Court order: erase the files of the case.' | sha256sum
	OrderSHA = "3524a60ed168f6e6626c6f2ef5b0a302fe81af0660b9c4056ca444abcb6a62dd"
	OrderNo  = "CJM/45/2027"
)

// Erased are the files that cases A and B name; both cases name the same ones.
var Erased = []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA, audittest.RepSHA1,
	audittest.LogSHA1, audittest.RepSHA2, audittest.LogSHA2}

// OrderErasure keeps both items of the released case, which closes it, and orders its erasure with the signatures
// of the Lab Manager and the Team Lead. No file is removed. The block is sent to the Auditor.
func (s *Site) OrderErasure(t testing.TB, ref string) {
	t.Helper()
	s.apply(t, audittest.LM, ref, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}})
	if _, err := s.Guard.Files.Put(context.Background(), strings.NewReader(Order), "application/pdf", 1<<20, audittest.Time); err != nil {
		t.Fatal(err)
	}
	s.apply(t, audittest.LM, ref, "erasure.ordered", map[string]any{"ground": "court_order", "reason": "The court ordered it.",
		"method": "destroy", "media_by": "Storage officer R. Singh", "team_lead": audittest.TL.ID, "order_no": OrderNo,
		"order": sha(OrderSHA)}, audittest.TL)
	s.Deliver(t)
	s.Check(t)
}

// RemoveErased takes the files of the two cases out of the store.
func (s *Site) RemoveErased(t testing.TB) {
	t.Helper()
	for _, h := range Erased {
		if err := os.Remove(filepath.Join(s.Dir, h)); err != nil {
			t.Fatal(err)
		}
	}
}
