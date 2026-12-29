package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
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

// The button of the demo's band gets a made-up file through the signing program's own window, and that window is not
// opened for it. A request without the name of one goes to the officer as ever.
func TestDemo_AMadeUpFileIsPickedWithoutAWindow(t *testing.T) {
	folder, tok := t.TempDir(), &tokens{}
	var quiet bool
	var click url.Values
	files := withFiles(tok, folder, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/files" {
			quiet, tok.window = tok.quiet, "http://"+signerAddr+"/?key=k"
			w.Write([]byte(`{"id":"r1"}`))
			return
		}
		if err := r.ParseForm(); err != nil || r.Header.Get("Origin") != "http://"+signerAddr || r.URL.Query().Get("key") != "k" {
			t.Errorf("the click is not one of the window: %v %v", r.URL, err)
		}
		click = r.PostForm
		w.WriteHeader(http.StatusSeeOther)
	}))
	for _, c := range []struct {
		query, picked string
	}{{"?demo=photograph-1", "photograph-1.pdf"}, {"", ""}, {"?demo=../../x", ""}} {
		click = nil
		answer := httptest.NewRecorder()
		files.ServeHTTP(answer, httptest.NewRequest("POST", "/v1/files"+c.query, nil))
		if answer.Code != http.StatusOK || answer.Body.String() != `{"id":"r1"}` {
			t.Errorf("%q: %d %s", c.query, answer.Code, answer.Body)
		}
		if quiet != (c.picked != "") || tok.quiet {
			t.Errorf("%q: the window is opened: %t, and after it: %t", c.query, !quiet, !tok.quiet)
		}
		if c.picked == "" {
			if click != nil {
				t.Errorf("%q: a file was picked: %v", c.query, click)
			}
			continue
		}
		path := filepath.Join(folder, c.picked)
		if click.Get("do") != "pick" || click.Get("request") != "r1" || click.Get("path") != path {
			t.Errorf("%q: the click is %v", c.query, click)
		}
		if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), "DEMO, made up") {
			t.Errorf("%q: %q %v", c.query, b, err)
		}
	}
}
