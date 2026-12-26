package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// FR-ITEM-05: no export holds the lock PIN, also after it was revealed (the reveal is a block of the case and
// goes into the package).
func TestCourtPackage_HoldsNoLockSecret_FR_ITEM_05(t *testing.T) {
	w := newWorld(t)
	log := captureLog(t)
	w.register(caseD, uIO, caseOpts{lock: true})
	w.accept(caseD, "urgent")
	w.assign(caseD, uAN, uAN)
	w.receive(caseD, "M-1", uAN)
	p := w.prepare(uAN, "secret.revealed", caseD, revealData)
	var revealed struct{ Secret []byte }
	w.json(w.reveal(uAN, p), &revealed, "reveal")
	if string(revealed.Secret) != devicePIN {
		t.Fatalf("secret %q: the test needs a case that really holds the PIN", revealed.Secret)
	}
	w.apply(caseD, "item.imaged", map[string]any{"items": []any{"M-1"}, "imaged": photo(shaABC), "verified": photo(shaABC)}, uAN)
	w.apply(caseD, "report.signed", map[string]any{"items": []any{"M-1"}, "reports": []any{map[string]any{
		"mark": "M-1", "report": photo(shaReport), "log": photo(shaABCD), "tool": "Cellebrite", "tool_version": "7.6"}}}, uAN)
	w.examine(caseD, "M-2", uAN)
	w.apply(caseD, "review.approved", releaseList(), uTL)
	w.release(caseD)
	c := withCourtAuditor(w)
	c.deliver()
	c.check()

	rec := c.call(uLM, "GET", courtPath+q(caseD), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("court package: %d %q", rec.Code, rec.Body)
	}
	f := courttest.Unzip(t, rec.Body.Bytes())
	sawReveal := false
	for _, name := range f.Names("") {
		noSecretIn(t, "the package's "+name, name+"\n"+string(f[name]), devicePIN)
		sawReveal = sawReveal || (strings.HasPrefix(name, "blocks/") && strings.Contains(string(f[name]), "secret.revealed"))
	}
	if !sawReveal {
		t.Error("the package has no reveal block, so the test proves less than it says")
	}
	print := c.call(uLM, "GET", certificatePath+q(caseD), nil)
	if print.Code != http.StatusOK {
		t.Fatalf("certificate print: %d %q", print.Code, print.Body)
	}
	noSecretIn(t, "the certificate print", print.Body.String(), devicePIN)
	noSecretIn(t, "the server's log", log.String(), devicePIN)
}
