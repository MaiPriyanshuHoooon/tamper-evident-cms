package api_test

// M2 review N3: the cause of a 500 at the session look-up is logged, and only there.

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type brokenAccounts struct{ api.Accounts }

func (brokenAccounts) Record(context.Context, auditlog.Event) error { return nil }

func (brokenAccounts) Cookie() string { return "c" }
func (brokenAccounts) Lookup(context.Context, string) (auth.Session, error) {
	return auth.Session{}, errors.New("the database is away")
}

func TestRouter_ASessionLookupThatFailsIsLogged_NFR_SEC_01(t *testing.T) {
	h, err := api.Serve([]api.Route{{Method: "GET", Path: "/api/x", Quiet: true, Roles: []auth.Role{auth.IO},
		Handle: func(http.ResponseWriter, *http.Request, *auth.Session) {}}}, brokenAccounts{})
	if err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	before, out := slog.Default(), log.Writer()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer func() { slog.SetDefault(before); log.SetOutput(out) }()

	r := httptest.NewRequest("GET", "/api/x", nil)
	r.AddCookie(&http.Cookie{Name: "c", Value: "the-secret-session-token"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "away") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := logged.String(); !strings.Contains(got, "the database is away") || strings.Contains(got, "the-secret-session-token") {
		t.Fatalf("logged: %q", got)
	}
}
