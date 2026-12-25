package api_test

// FR-RET-02 (M11 audit S6): the folder of a disk that is not mounted holds no file either. The page must not take it
// for a store from which every file of the case is gone.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

func TestErasure_TheFilesAreNotCountedInAFolderThatIsNotTheStore_FR_RET_02(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.apply(caseA, "item.kept", map[string]any{"items": []any{"M-1", "M-2"}, "reasons": []any{
		map[string]any{"mark": "M-1", "reason": "Kept by court order."},
		map[string]any{"mark": "M-2", "reason": "Kept by court order."}}}, uLM)
	if _, err := w.store.Put(context.Background(), strings.NewReader(textOrder), "application/pdf", 1<<20, w.now); err != nil {
		t.Fatal(err)
	}
	w.apply(caseA, "erasure.ordered", map[string]any{"ground": "court_order", "reason": "The court ordered it.",
		"method": "destroy", "media_by": "Storage officer R. Singh", "team_lead": uTL, "order_no": "CJM/45/2027",
		"order": photo(shaOrder)}, uLM, uTL)
	record := func() map[string]any {
		t.Helper()
		var r struct {
			Erasure map[string]any `json:"erasure"`
		}
		w.get(uLM, "/api/cases/record"+q(caseA), "record", &r)
		if r.Erasure == nil {
			t.Fatal("no erasure on the record")
		}
		return r.Erasure
	}

	mounted := w.store.Dir
	w.store.Dir = t.TempDir() // the disk is not mounted
	if left, said := record()["files_remaining"]; said {
		t.Errorf("the page counts %v files in a folder that is not the store", left)
	}
	// The store itself, from which every file of the case is gone: it has its mark.
	if err := os.WriteFile(filepath.Join(w.store.Dir, storage.MarkName), []byte("a store"), 0o444); err != nil {
		t.Fatal(err)
	}
	if left := record()["files_remaining"]; left != float64(0) {
		t.Errorf("files remaining %v in the empty store, want 0", left)
	}
	w.store.Dir = mounted
	if left, _ := record()["files_remaining"].(float64); left == 0 {
		t.Errorf("files remaining %v with the files there", left)
	}
}
