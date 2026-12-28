package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDesk_SaysWhetherATokenIsIn(t *testing.T) {
	io := &officer{id: "demo-io", name: "Demo Investigating Officer", totp: []byte("k"), pin: "1"}
	reader := &tokens{}
	page := func() string {
		r := httptest.NewRequest("GET", "http://"+deskAddr+"/", nil)
		w := httptest.NewRecorder()
		desk(reader, []*officer{io, {id: "demo-lead", name: "Demo Team Lead", totp: []byte("k")}}).ServeHTTP(w, r)
		return w.Body.String()
	}
	if got := page(); !strings.Contains(got, "Nobody can sign in until you put one in") || strings.Contains(got, "This token is in") {
		t.Errorf("no token is in:\n%s", got)
	}
	// The window of the signing program says where the token is put in.
	if err := reader.Unlock([]byte("1")); err == nil || !strings.Contains(err.Error(), "http://"+deskAddr) {
		t.Errorf("without a token: %v", err)
	}
	reader.insert(io)
	if got := page(); strings.Count(got, "This token is in") != 1 || strings.Contains(got, "Nobody can sign in") {
		t.Errorf("a token is in:\n%s", got)
	}
}
