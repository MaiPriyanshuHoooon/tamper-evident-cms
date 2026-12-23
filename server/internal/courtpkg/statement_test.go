package courtpkg_test

// The Auditor's part of an export: what it records of the statement it signs, and the holds it states.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestExport_TheAuditorRecordsEachStatementItSigns_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Export(t, caseA)
	log, err := s.Auditor.AuditLog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var found []auditor.AuditEntry
	for _, e := range log {
		if e.Action == "case.statement" {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d entries of a statement, want 1: %+v", len(found), found)
	}
	e, blocks := found[0], caseBlocks(s, caseA)
	last := blocks[len(blocks)-1].Code
	want := "ok: 10 blocks, newest code " + hex.EncodeToString(last[:16])
	if len(blocks) != 10 || e.Target != caseA || e.UserID != courttest.LM.ID || e.Role != "lab_manager" || e.No != 0 ||
		e.Result != want || e.IP == "" || !e.Time.Equal(s.Clock.Now().UTC().Truncate(time.Second)) {
		t.Errorf("entry %+v, want the case, %q, the time and who asked", e, want)
	}
}

// A hold that is placed while the statement is made is not left out of it: there is then no statement.
func TestExport_AHoldPlacedWhileTheStatementIsMadeIsNotLeftOut_FR_ALR_05(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	armed, held := false, false
	// The clock of this Auditor is read when the statement is put together: the hold is placed then.
	clock := func() time.Time {
		if armed && !held {
			held = true
			s.Hold(t, caseA)
		}
		return s.Clock.Now()
	}
	a := auditor.New(s.AuditorDB, s.AuditorKey, clock, s.PKI.Pool)
	r := httptest.NewRequest(http.MethodPost, "/cases/"+url.PathEscape(caseA)+"/export", strings.NewReader(`{"blocks":[]}`))
	r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{{}}}
	w := httptest.NewRecorder()
	armed = true
	a.Handler().ServeHTTP(w, r)
	if !held {
		t.Fatal("the hold was not placed")
	}
	if w.Code != http.StatusLocked {
		t.Errorf("status %d, want 423 (held):\n%s", w.Code, w.Body)
	}
}
