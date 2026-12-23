package api_test

// A caller who hangs up must not lose the name in the audit log, and a request whose session could not be looked
// up does not get around the limit of the log (M7 security audit, A1; FR-LOG-01).

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
)

// waitFor polls until ok, at most ten seconds.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("never: %s", what)
		}
	}
}

func TestAuditLog_ACallerWhoHangsUpKeepsTheName_FR_LOG_01(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	l := w.as(uSA)
	srv := httptest.NewServer(w.h) // HTTP/1.1, as the server is
	defer srv.Close()
	before := len(w.audit())

	// The look-up of the session waits, so that the caller is gone while it runs.
	lock, err := w.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.Exec(`LOCK TABLE sessions IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(conn, "GET /api/users/changes/nothing HTTP/1.1\r\nHost: cms.test\r\nCookie: %s=%s\r\n\r\n",
		api.CookieName, l.token); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the look-up waits for the table", func() bool {
		return w.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
	})
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // for the server to see it
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the request is recorded", func() bool { return len(w.audit()) > before })
	e := w.audit()[before]
	if e["user_id"] != uSA || e["result"] != "refused:not_found" {
		t.Fatalf("entry %v, want the Super Admin's refused request by name", e)
	}
}

func TestAuditLog_RequestsWithoutASessionThatFailAreLimited_FR_LOG_01(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	l := w.as(uSA)
	before := len(w.audit())
	if _, err := w.super.Exec(`REVOKE UPDATE ON sessions FROM cms_app`); err != nil {
		t.Fatal(err)
	}
	for i := range 70 {
		path := "/api/me"
		if i%2 == 1 {
			path = "/api/nothing"
		}
		if rec := w.serveReq(request(l, "GET", path, "", nil)); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s: status %d, want 500", path, rec.Code)
		}
	}
	if got := len(w.audit()) - before; got != 61 {
		t.Fatalf("%d entries, want 60 and the notice of the limit", got)
	}
}
