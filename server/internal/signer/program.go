// Package signer is cms-signer, the signing program on the officer's computer
// (ADR-017; SDS 3.1, 3.7, 11). The CMS web page calls it on 127.0.0.1; the
// officer reads, picks files, types the PIN and clicks in the program's own
// window, a page that the program serves itself and the CMS page cannot read.
//
// It asks the Auditor server itself for the receipt of everything it signed
// (receipts.go) and, at step 10, for what was released, and checks the report
// received against it (report.go).
package signer

import (
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	idleLimit     = 30 * time.Minute // SDS 3.7
	requestExpiry = 10 * time.Minute // as the server's pending action (SDS 3.3)
	// faultLimit is how many ticks, about a second each, a driver may answer with an error before the sitting ends:
	// long enough to take a second token out again, short enough that a broken reader is not waited for.
	faultLimit = 30
)

// Token is the officer's DSC token; *token.Token is the real one.
type Token interface {
	Present() (bool, error)
	Unlock(pin []byte) error
	Lock() error
	Chain() ([]*x509.Certificate, error)
	Sign(msg []byte) ([]byte, error)
}

// Config is what the program needs. All of it is required but AuditorOrigin and Auditor.
type Config struct {
	Token  Token
	Origin string // the CMS web page, for example https://cms.lab.example
	// AuditorOrigin is the address of the Auditor server's pages, where the Auditor signs (FR-AUD-09). Empty on a
	// computer that does not use them.
	AuditorOrigin string
	Addr          string // the loopback address the program listens on, with its port
	Now           func() time.Time
	Open          func(url string) error // shows the program's window
	// Auditor is the Auditor server that receipts and reports are checked with. Without it no receipt is checked
	// and no report is taken.
	Auditor *AuditorLink
}

// Program is one running signing program. It is safe for concurrent use.
type Program struct {
	// learned is the Auditor's keys as far as a change of key was learned from it (keys.go).
	learned atomic.Pointer[ledger.Keys]

	cfg    Config
	secret string // in the window's address

	// click lets one click of the window run at a time, so that nothing is
	// signed twice. It is taken before mu, and mu is not held while a file is
	// read, so that the idle lock and sign-out keep working.
	click sync.Mutex
	// asking lets one CheckReceipts run at a time.
	asking sync.Mutex

	mu       sync.Mutex
	sitting  *sitting // nil when nobody is signed in
	unlocked bool     // the token was unlocked by us and not locked since
	removed  bool     // the last sitting ended because its token was taken out
	// faults counts the ticks in a row on which the driver answered with an error; unreadable says that the last
	// sitting ended because of it.
	faults     int
	unreadable bool
	lastUse    time.Time
	requests   []*request // oldest first
	signed     *request   // the last signature, shown in the window
	report     *request   // the last report asked for, shown in the window

	awaiting []*awaited       // signed records without a receipt, oldest first
	received map[string]int64 // one-time ID to the block number of the receipt seen
	unsaved  bool             // the list could not be written to the folder

	disk      func(io.Reader) io.Reader // what a picked file is read through: the file itself
	clickWait time.Duration
}

// sitting is one sign-in (FR-SIG-05).
type sitting struct {
	bearer string
	cert   *x509.Certificate // the signer of the whole sitting
	actor  string            // fixed by the first signature
}

// isOrigin tells whether origin is written as a browser sends it: it is compared as text, so lower case, no
// default port and nothing after the host.
func isOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.Port() != "443" &&
		origin == "https://"+u.Host && origin == strings.ToLower(origin)
}

// New checks the configuration. It refuses anything that would let another
// computer or another web page reach the program.
func New(cfg Config) (*Program, error) {
	if cfg.Token == nil || cfg.Now == nil || cfg.Open == nil {
		return nil, errors.New("signer: the token, the clock and the window opener are required")
	}
	if !isOrigin(cfg.Origin) {
		return nil, fmt.Errorf("signer: the CMS origin %q must look like https://cms.lab.example", cfg.Origin)
	}
	if cfg.AuditorOrigin != "" && !isOrigin(cfg.AuditorOrigin) {
		return nil, fmt.Errorf("signer: the Auditor origin %q must look like https://auditor.lab.example", cfg.AuditorOrigin)
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if n, e := strconv.Atoi(port); err != nil || e != nil || n < 1 || n > 65535 || host != "127.0.0.1" {
		return nil, fmt.Errorf("signer: the address %q must be 127.0.0.1 with a port", cfg.Addr)
	}
	p := &Program{cfg: cfg, secret: rand.Text(), received: map[string]int64{},
		disk: func(f io.Reader) io.Reader { return f }, clickWait: clickWait}
	if cfg.Auditor != nil {
		if err := cfg.Auditor.check(); err != nil {
			return nil, err
		}
		if err := p.loadList(); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Handler serves the page API under /v1/ and the program's own window at /.
func (p *Program) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/pair", p.askPair)
	api.HandleFunc("GET /v1/pair/{id}", p.pollPair)
	api.HandleFunc("POST /v1/sign", p.askSign)
	api.HandleFunc("GET /v1/sign/{id}", p.pollSign)
	api.HandleFunc("POST /v1/files", p.askFile)
	api.HandleFunc("GET /v1/files/{id}", p.pollFile)
	api.HandleFunc("GET /v1/files/{id}/content", p.fileContent)
	api.HandleFunc("POST /v1/reports", p.askReport)
	api.HandleFunc("GET /v1/reports/{id}", p.pollReport)
	api.HandleFunc("POST /v1/reports/{id}/file", p.receiveReport)
	api.HandleFunc("POST /v1/end", p.endSitting)
	api.HandleFunc("POST /v1/signout", p.signOut)
	api.HandleFunc("POST /v1/cancel/{id}", p.cancelRequest)
	api.HandleFunc("GET /v1/token", p.askToken)

	window := http.NewServeMux()
	window.HandleFunc("GET /{$}", p.showWindow)
	window.HandleFunc("POST /{$}", p.clickWindow)
	window.HandleFunc("GET /style.css", serveStyle)

	_, port, _ := net.SplitHostPort(p.cfg.Addr) // checked by New
	hosts := []string{p.cfg.Addr, "localhost:" + port}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		// Not no-referrer: with it a form post says "Origin: null".
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		// The Host check stops a web page that points its own name at
		// 127.0.0.1 (DNS rebinding).
		if !slices.Contains(hosts, r.Host) {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/v1/") {
			window.ServeHTTP(w, r)
			return
		}
		h.Set("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin != p.cfg.Origin && (p.cfg.AuditorOrigin == "" || origin != p.cfg.AuditorOrigin) {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		h.Set("Access-Control-Allow-Origin", origin)
		if r.Method == http.MethodOptions {
			h.Set("Access-Control-Allow-Methods", "GET, POST")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			// limit: current Chrome and Edge also ask the officer to let the
			// CMS page reach this computer. No header here answers that: it is
			// set for the CMS origin by browser policy at installation.
			if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
				h.Set("Access-Control-Allow-Private-Network", "true")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		api.ServeHTTP(w, r)
	})
}

// Tick applies what time and the token change: the idle lock, expired requests
// and the end of the sitting when the token is removed. Call it each second.
//
// Only a missing token ends the sitting at once. While the driver answers with another error the token is locked,
// so nothing is signed; only an error that lasts ends the sitting (FR-AUTH-05).
func (p *Program) Tick(time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	err := p.expire()
	if p.sitting == nil {
		return err
	}
	present, perr := p.cfg.Token.Present()
	switch {
	case perr != nil:
		p.faults++
		err = errors.Join(err, perr, p.lock())
		if p.faults >= faultLimit {
			p.unreadable = true
			err = errors.Join(err, p.end())
		}
	case !present:
		err = errors.Join(err, p.tokenGone())
	default:
		p.faults = 0
	}
	return err
}

// tokenThere checks the token before it is used. A missing one ends the sitting; while the driver answers with an
// error the token is locked and nothing may be signed. p.mu is held.
func (p *Program) tokenThere() (there bool, err error) {
	present, err := p.cfg.Token.Present()
	switch {
	case err != nil:
		return false, errors.Join(fmt.Errorf("the token cannot be read, so it is locked and nothing is signed: %w", err), p.lock())
	case !present:
		return false, p.tokenGone()
	}
	return true, nil
}

// tokenGone ends the sitting because its token is not there any more. p.mu is held.
func (p *Program) tokenGone() error {
	p.removed = true
	return p.end()
}

// expire locks an idle token and forgets old requests. Every entry point runs
// it, so that nothing depends on the moment of the last Tick. p.mu is held.
func (p *Program) expire() error {
	now := p.cfg.Now()
	p.requests = slices.DeleteFunc(p.requests, func(r *request) bool {
		// A picked file is kept for the sitting. A request does not expire while its file is read (D-66).
		old := now.Sub(r.at) > requestExpiry && !(r.kind == kindFile && r.state == done) && r.reading == nil
		if old && r.kind == kindReport {
			p.discard(r.report) // nothing unchecked stays on the disk
			if p.report == r && r.state == ready {
				p.report = nil
			}
		}
		return old
	})
	// limit: idle counts only what this program sees (sign and file requests,
	// clicks in its window), not work in the CMS page, so it can lock a little
	// earlier than SDS 3.7 says. The page would have to report use.
	// A clock that was set back would otherwise keep the token unlocked for longer; a small correction does not lock.
	if idle := now.Sub(p.lastUse); p.unlocked && (idle >= idleLimit || idle < -time.Minute) {
		return p.lock()
	}
	return nil
}

// lock locks the token. p.mu is held.
func (p *Program) lock() error {
	p.unlocked = false
	return p.cfg.Token.Lock()
}

// end ends the sitting: sign-out or token removal (FR-AUTH-05). p.mu is held.
func (p *Program) end() error {
	p.dropReports()
	p.release(nil)
	p.sitting, p.requests, p.signed = nil, nil, nil
	clear(p.received)
	return p.lock()
}

// release stops every reading and closes every kept file, but those of keep. p.mu is held.
func (p *Program) release(keep *request) {
	for _, q := range p.requests {
		if q != keep {
			q.release()
		}
	}
}
