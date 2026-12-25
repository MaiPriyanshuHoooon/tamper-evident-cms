package api_test

// M2 audit S3 (FR-ADM-04, FR-AUTH-05): a confirmed change of certificate, role or activity ends the open sessions.

import (
	"net/http"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestSession_EndsWithAChangeOfCertificateRoleOrActivity_FR_AUTH_05(t *testing.T) {
	w := newWorld(t)
	alive := func(l *login) bool {
		t.Helper()
		switch code := w.serveReq(request(l, "GET", "/api/me", "", nil)).Code; code {
		case http.StatusOK:
			return true
		case http.StatusUnauthorized:
			return false
		default:
			t.Fatalf("GET /api/me: status %d", code)
			return false
		}
	}
	open := func() *login {
		delete(w.logins, uIO2)
		return w.as(uIO2)
	}

	before := open()
	w.officers[uIO2].name = "Inspector S. Iyer"
	w.changeUser(uIO2, auth.IO, true)
	if !alive(before) {
		t.Error("a change of the name ended the session")
	}

	before = open()
	w.newCertificate(uIO2)
	w.changeUser(uIO2, auth.IO, true)
	if alive(before) {
		t.Error("the session goes on after the certificate was replaced")
	}

	before = open()
	w.changeUser(uIO2, auth.Analyst, true)
	if alive(before) {
		t.Error("the session goes on after the role was changed")
	}

	before = open()
	w.changeUser(uIO2, auth.Analyst, false)
	w.changeUser(uIO2, auth.Analyst, true)
	if alive(before) {
		t.Error("the session of before a deactivation works again after the activation")
	}
}
