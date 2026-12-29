package main

// The signing program of the demo: package signer, as cms-signer runs it, with tokens that are keys in memory in
// place of a DSC token. cms-signer itself takes a PKCS#11 driver only and is not changed (ADR-048). The demo's own
// page puts one officer's token in at a time, as a person does with real tokens.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

// Not those of package token: it needs a C compiler and a PKCS#11 driver, and the demo neither.
var (
	errNoToken  = errors.New("no token is inserted: open the demo's page, http://" + deskAddr + ", and press \"Put this token in\" beside the officer")
	errWrongPIN = errors.New("wrong PIN")
	errLocked   = errors.New("the token is locked: enter the PIN")
)

// tokens is the reader of the demo with the tokens of all officers beside it. It is safe for concurrent use.
type tokens struct {
	root *x509.Certificate

	mu       sync.Mutex
	in, used *officer // the token that is in, and the one that was unlocked
	unlocked bool
	quiet    bool   // a made-up file is asked for: no window is opened
	window   string // the address of the newest window of the signing program
}

func (t *tokens) insert(o *officer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if o != t.in {
		t.in, t.unlocked = o, false
	}
}

// Present is false also when another token took the place of the one that was unlocked, as of a real token.
func (t *tokens) Present() (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.in != nil && (t.used == nil || t.used == t.in), nil
}

func (t *tokens) Unlock(pin []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.unlocked = false
	if t.in == nil {
		return errNoToken
	}
	if subtle.ConstantTimeCompare(pin, []byte(t.in.pin)) != 1 {
		return errWrongPIN
	}
	t.used, t.unlocked = t.in, true
	return nil
}

func (t *tokens) Lock() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.unlocked = false
	return nil
}

func (t *tokens) Chain() ([]*x509.Certificate, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.in == nil {
		return nil, errNoToken
	}
	return []*x509.Certificate{t.in.cert, t.root}, nil
}

func (t *tokens) Sign(msg []byte) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.in == nil:
		return nil, errNoToken
	case !t.unlocked || t.used != t.in:
		return nil, errLocked
	}
	digest := sha256.Sum256(msg)
	return ecdsa.SignASN1(rand.Reader, t.in.key, digest[:])
}

// open shows a window of the signing program. A computer without a browser to start has the link on the demo's page.
func (t *tokens) open(address string) error {
	t.mu.Lock()
	t.window = address
	quiet := t.quiet
	t.mu.Unlock()
	if quiet {
		return nil
	}
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, address)
	if err := cmd.Start(); err != nil {
		slog.Warn("demo: no browser was started; use the link on the demo's page", "err", err)
		return nil
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			slog.Warn("demo: no browser was started; use the link on the demo's page", "err", err)
		}
	}()
	return nil
}

// signingProgram serves the signing program and the demo's page until the demo stops.
func (in *installation) signingProgram(ctx context.Context, r *running, failed context.CancelCauseFunc) error {
	t := &tokens{root: in.dscRoot.cert}
	p, err := signer.New(signer.Config{Token: t, Origin: "https://" + mainAddr, AuditorOrigin: "https://" + auditorAddr,
		Addr: signerAddr, Now: func() time.Time { return time.Now().Round(0) }, Open: t.open,
		Auditor: &signer.AuditorLink{URL: "https://" + officersAddr, Fingerprint: in.auditorPin, Key: in.auditorKey,
			Folder: filepath.Join(r.dir, "reports")}})
	if err != nil {
		return err
	}
	for _, s := range []struct {
		address string
		handler http.Handler
	}{{signerAddr, withBand(withFiles(t, r.path("files"), p.Handler()))}, {deskAddr, desk(t, in.officers)}} {
		l, err := net.Listen("tcp4", s.address)
		if err != nil {
			return err
		}
		srv := &http.Server{Handler: s.handler, ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
				failed(err)
			}
		}()
		r.stops = append(r.stops, srv.Close)
	}
	r.stops = append(r.stops, func() error { p.Close(); return nil })
	go func() {
		every := time.NewTicker(time.Second)
		defer every.Stop()
		last := ""
		for {
			select {
			case now := <-every.C:
				msg := ""
				if err := p.Tick(now); err != nil {
					msg = err.Error()
				}
				if msg != "" && msg != last {
					slog.Error("demo: signing program", "err", msg)
				}
				last = msg
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		for pause(ctx, time.Second) == nil {
			p.CheckReceipts()
		}
	}()
	return nil
}

// madeUpName is what fill.js may call a file.
var madeUpName = regexp.MustCompile(`^[a-z0-9-]{1,60}$`)

// withFiles answers a request for a file that names a made-up one (fill.js): it writes that file into folder and
// picks it in the signing program's window, as the officer would. Every other request goes to the program as it is.
func withFiles(t *tokens, folder string, program http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("demo")
		if r.Method != http.MethodPost || r.URL.Path != "/v1/files" || !madeUpName.MatchString(name) {
			program.ServeHTTP(w, r)
			return
		}
		t.setQuiet(true)
		asked := &held{ResponseWriter: w, status: http.StatusOK}
		program.ServeHTTP(asked, r)
		t.setQuiet(false)
		if asked.status == http.StatusOK {
			if err := t.pick(program, folder, name, asked.body.Bytes()); err != nil {
				slog.Error("demo: the made-up file was not picked", "err", err)
				http.Error(w, "the demo could not pick its made-up file", http.StatusInternalServerError)
				return
			}
		}
		w.WriteHeader(asked.status)
		if _, err := w.Write(asked.body.Bytes()); err != nil {
			slog.Warn("demo: the answer did not reach the browser", "err", err)
		}
	})
}

func (t *tokens) setQuiet(quiet bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.quiet = quiet
}

// pick writes the made-up file and clicks Pick for the request of answer.
func (t *tokens) pick(program http.Handler, folder, name string, answer []byte) error {
	var asked struct{ ID string }
	if err := json.Unmarshal(answer, &asked); err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	path := filepath.Join(folder, name+".pdf")
	// The same name has the same content. A file that is there stays as it is: the program signs only what did not change.
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(path, []byte("%PDF-1.4\nDEMO, made up: "+name+"\n"), 0o600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	t.mu.Lock()
	window := t.window
	t.mu.Unlock()
	click, err := http.NewRequest(http.MethodPost, window,
		strings.NewReader(url.Values{"do": {"pick"}, "request": {asked.ID}, "path": {path}}.Encode()))
	if err != nil {
		return err
	}
	click.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	click.Header.Set("Origin", "http://"+signerAddr)
	clicked := &held{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
	program.ServeHTTP(clicked, click)
	if clicked.status != http.StatusSeeOther {
		return fmt.Errorf("the click was answered with %d", clicked.status)
	}
	return nil
}

// withBand puts the demo's band into the pages of the signing program's window, which cms-signer serves without it.
func withBand(program http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/" && r.URL.Path != "/style.css" {
			program.ServeHTTP(w, r)
			return
		}
		page := &held{ResponseWriter: w, status: http.StatusOK}
		program.ServeHTTP(page, r)
		body := page.body.Bytes()
		if r.URL.Path == "/style.css" {
			body = append(body, bandStyle...)
		} else {
			body = bytes.Replace(body, []byte("</body>"), []byte(`<div class="demo-band" role="note">`+bandWords+`</div></body>`), 1)
		}
		w.Header().Del("Content-Length")
		w.WriteHeader(page.status)
		if _, err := w.Write(body); err != nil {
			slog.Warn("demo: the window did not reach the browser", "err", err)
		}
	})
}

// held keeps an answer back until the band is in it. The program's windows and style are small.
type held struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (h *held) WriteHeader(status int)      { h.status = status }
func (h *held) Write(b []byte) (int, error) { return h.body.Write(b) }

var deskPage = template.Must(template.New("desk").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta http-equiv="refresh" content="{{.Reload}}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="darkreader-lock">
<title>DEMO desk</title><link rel="stylesheet" href="/desk.css"></head><body>
<div class="demo-band">` + bandWords + `</div>
<h1>Demo desk</h1>
<p>This page stands for the officers' desks: their DSC tokens and authenticator devices. An installation has no
such page.</p>
<p><a href="https://` + mainAddr + `" target="_blank" rel="noopener">Main server</a> ·
<a href="https://` + auditorAddr + `" target="_blank" rel="noopener">Auditor server</a>
{{if .Window}} · <a href="{{.Window}}" target="_blank" rel="noopener">Signing program window</a>{{end}}</p>
<ol><li>Press <strong>Put this token in</strong> beside the officer you want to be. Typing the PIN does not put it in.</li>
<li>Open the main server and give that officer's user ID, password and code.</li>
<li>Type that officer's token PIN in the signing program's window.</li></ol>
<p class="reader{{if .In}} in{{end}}" role="status"><strong>Token in the reader: {{if .In}}{{.In}}{{else}}none{{end}}.</strong>
{{if .In}}Taking it out, or putting another in, signs the officer out.{{else}}Nobody can sign in until you put one in (step 1).{{end}}</p>
<table><tr><th>Officer</th><th>User ID</th><th>Password</th><th>Token PIN</th><th>Code now</th><th>Code, Auditor server</th><th></th></tr>
{{range .Officers}}<tr{{if eq .Name $.In}} class="in"{{end}}><td>{{.Name}}</td><td><code>{{.ID}}</code></td><td><code>{{.Password}}</code></td>
<td><code>{{.PIN}}</code></td><td class="code">{{.Code}}</td><td class="code">{{.AuditorCode}}</td>
<td><form method="post" action="/token"><button name="officer" value="{{.ID}}">{{if eq .Name $.In}}This token is in{{else}}Put this token in{{end}}</button></form></td></tr>
{{end}}</table>
<form method="post" action="/token"><button name="officer" value="">Take the token out</button></form>
</body></html>
`))

const deskStyle = bandStyle + `:root{color-scheme:only light}body{font:15px/1.5 system-ui,sans-serif;margin:24px}table{border-collapse:collapse}
td,th{border:1px solid #ccc;padding:6px 10px;text-align:left}.code{font:700 18px monospace}button{padding:6px 12px;font-weight:600;cursor:pointer}
.reader{padding:10px 14px;border:2px solid #b3261e;background:#fdecea;color:#1a1c22}.reader.in,tr.in{background:#e3f4e6;color:#1a1c22}.reader.in{border-color:#1e7a34}
`

// limit: every account on this computer can open the page and read the made-up passwords and codes. The demo is
// for one person's computer and holds nothing real.
//
// desk is the demo's own page. It answers only under its own address, so that no other page reads it through a
// name of its own, and takes a form only from itself.
func desk(t *tokens, officers []*officer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desk.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		if _, err := w.Write([]byte(deskStyle)); err != nil {
			slog.Warn("demo: the style did not reach the page", "err", err)
		}
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		type row struct{ Name, ID, Password, PIN, Code, AuditorCode string }
		var page struct {
			In       string
			Window   string
			Officers []row
			Reload   int64 // seconds: when the codes change. More often, a reload could swallow a click.
		}
		t.mu.Lock()
		if t.in != nil {
			page.In = t.in.name
		}
		page.Window = t.window
		t.mu.Unlock()
		now := time.Now()
		page.Reload = 31 - now.Unix()%30
		code := func(key []byte) string {
			if key == nil {
				return ""
			}
			return auth.TOTPCode(key, now)
		}
		for _, o := range officers {
			page.Officers = append(page.Officers, row{o.name, o.id, o.password, o.pin, code(o.totp), code(o.auditorTOTP)})
		}
		if err := deskPage.Execute(w, page); err != nil {
			slog.Warn("demo: the page did not reach the browser", "err", err)
		}
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+deskAddr {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		var chosen *officer
		for _, o := range officers {
			if o.id == r.PostFormValue("officer") {
				chosen = o
			}
		}
		t.insert(chosen)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != deskAddr {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})
}

var totpText = base32.StdEncoding.WithPadding(base32.NoPadding)
