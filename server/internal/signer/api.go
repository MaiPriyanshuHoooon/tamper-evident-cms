package signer

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"time"
)

type kind int

const (
	kindPair kind = iota
	kindSign
	kindFile
	kindReport
)

const (
	waiting   = "waiting"
	cancelled = "cancelled"
	done      = "done"
)

// request is one thing the page asked for and the officer answers.
type request struct {
	id      string
	kind    kind
	state   string
	at      time.Time // made, or answered
	problem string    // shown in the window after a click that did not work

	challenge []byte   // pair: what is signed
	contents  []signed // sign
	result    answer
	reading   *reading   // set while the file of this request is read
	file      pickedFile // file
	report    *download  // report
}

// answer is what the page reads back.
type answer struct {
	ID         string   `json:"id,omitempty"`
	State      string   `json:"state,omitempty"`
	Session    string   `json:"session,omitempty"`
	Chain      [][]byte `json:"chain,omitempty"`
	Signature  []byte   `json:"signature,omitempty"`
	Signatures [][]byte `json:"signatures,omitempty"`
	Name       string   `json:"name,omitempty"`
	Size       int64    `json:"size,omitempty"`
	SHA256     string   `json:"sha256,omitempty"`
	// Of a report request: why it was refused, what was released, and what was released as not examined.
	Reason      string       `json:"reason,omitempty"`
	Files       []reportFile `json:"files,omitempty"`
	NotExamined []string     `json:"not_examined,omitempty"`
	// Of a request whose file is being read (D-66): the bytes read, of so many.
	Reading bool  `json:"reading,omitempty"`
	Read    int64 `json:"read,omitempty"`
	Of      int64 `json:"of,omitempty"`
	// Of the question about the token.
	Removed    *bool `json:"removed,omitempty"`
	Unreadable bool  `json:"unreadable,omitempty"`
}

// The exact form of a sign-in challenge: its purpose, the server it is for, and
// random characters. It can never be read as ledger content, which starts with
// "{", so sign-in cannot be used to sign a record.
var challengeForm = regexp.MustCompile(`^cms-sign-in:v2:(sign-in|set-up):(https://[^/ ]+):[0-9a-f]{64}$`)

// oldChallengeForm is the form that named no server.
var oldChallengeForm = regexp.MustCompile(`^cms-sign-in:v1:[0-9a-f]{64}$`)

func reply(w http.ResponseWriter, a answer) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(a); err != nil {
		slog.Warn("signer: the answer did not reach the page", "err", err)
	}
}

// readJSON reads a request body of at most limit bytes.
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		http.Error(w, "the request is too large", http.StatusRequestEntityTooLarge)
	case err != nil:
		http.Error(w, "the request cannot be read", http.StatusBadRequest)
	}
	return err == nil
}

// enter locks the program and applies what time has changed. The caller unlocks.
func (p *Program) enter() {
	p.mu.Lock()
	if err := p.expire(); err != nil {
		slog.Error("signer: lock the idle token", "err", err)
	}
}

// signedIn reports whether the page holds the bearer of this sitting; if not,
// it answers 401. p.mu is held.
func (p *Program) signedIn(w http.ResponseWriter, r *http.Request) bool {
	if p.sitting != nil && subtle.ConstantTimeCompare(
		[]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.sitting.bearer)) == 1 {
		return true
	}
	http.Error(w, "not signed in to the signing program", http.StatusUnauthorized)
	return false
}

// add records a new request. p.mu is held.
func (p *Program) add(q *request) *request {
	q.id, q.state, q.at = rand.Text(), waiting, p.cfg.Now()
	p.requests = append(p.requests, q)
	return q
}

// find returns the request of that kind and ID, or nil. p.mu is held.
func (p *Program) find(k kind, id string) *request {
	for _, q := range p.requests {
		if q.kind == k && q.id == id {
			return q
		}
	}
	return nil
}

// pending returns the waiting request of that kind, or nil. p.mu is held.
func (p *Program) pending(k kind) *request {
	for _, q := range p.requests {
		if q.kind == k && q.state == waiting {
			return q
		}
	}
	return nil
}

// windowAddress is the address of the program's window, with its secret.
func (p *Program) windowAddress() string { return "http://" + p.cfg.Addr + "/?key=" + p.secret }

// show opens the window for a new request and tells the page its ID.
func (p *Program) show(w http.ResponseWriter, q *request) {
	if err := p.cfg.Open(p.windowAddress()); err != nil {
		// Not logged with err: it could name the address with the secret.
		slog.Error("signer: the window could not be opened")
		p.mu.Lock()
		p.requests = slices.DeleteFunc(p.requests, func(o *request) bool { return o == q })
		p.mu.Unlock()
		http.Error(w, "the signing program could not open its window", http.StatusInternalServerError)
		return
	}
	reply(w, answer{ID: q.id})
}

func (p *Program) askPair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Challenge []byte `json:"challenge"`
	}
	if !readJSON(w, r, 4<<10, &in) {
		return
	}
	m := challengeForm.FindSubmatch(in.Challenge)
	refusal := ""
	switch {
	case oldChallengeForm.Match(in.Challenge):
		refusal = "the server asks in an old form that does not name it: the server must be updated"
	case m == nil:
		refusal = "this is not a sign-in challenge"
	// The server that the challenge names must be the one whose page asks, or a server could pass on the
	// challenge of another and take the signature (M6 A6).
	case string(m[2]) != r.Header.Get("Origin"):
		refusal = fmt.Sprintf("this sign-in is for another server (%q), not for the page that asks", m[2])
	}
	if refusal != "" {
		http.Error(w, refusal, http.StatusUnprocessableEntity)
		return
	}
	p.enter()
	// Another token may be in since the last Tick. The sitting of the old one ends before this sign-in is kept:
	// ended later, it would drop this request too.
	if p.sitting != nil {
		if _, err := p.tokenThere(); err != nil {
			slog.Warn("signer: check the token", "err", err)
		}
	}
	// A sign-in that is tried again replaces the one still waiting.
	p.requests = slices.DeleteFunc(p.requests, func(q *request) bool { return q.kind == kindPair && q.state == waiting })
	q := p.add(&request{kind: kindPair, challenge: in.Challenge})
	p.mu.Unlock()
	p.show(w, q)
}

func (p *Program) pollPair(w http.ResponseWriter, r *http.Request) {
	p.poll(w, r, kindPair)
}

func (p *Program) pollSign(w http.ResponseWriter, r *http.Request) {
	p.poll(w, r, kindSign)
}

func (p *Program) pollFile(w http.ResponseWriter, r *http.Request) {
	p.poll(w, r, kindFile)
}

// poll answers the state of a request. Polling is not use of the program, so it
// does not restart the idle time.
func (p *Program) poll(w http.ResponseWriter, r *http.Request, k kind) {
	p.enter()
	defer p.mu.Unlock()
	// The sign-in has no bearer yet; its random ID is known to the asker only.
	if k != kindPair && !p.signedIn(w, r) {
		return
	}
	q := p.find(k, r.PathValue("id"))
	if q == nil {
		http.Error(w, "no such request", http.StatusNotFound)
		return
	}
	a := q.result
	a.State = q.state
	if q.reading != nil {
		a.Reading, a.Read, a.Of = true, q.reading.read.Load(), q.reading.of
	}
	if q.report != nil {
		reportAnswer(&a, q.report)
	}
	reply(w, a)
}

func (p *Program) askSign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Contents [][]byte `json:"contents"`
	}
	p.enter()
	ok := p.signedIn(w, r)
	p.mu.Unlock()
	if !ok || !readJSON(w, r, 4<<20, &in) {
		return
	}
	contents, err := readContents(in.Contents)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}

	p.enter()
	q, status, problem := (*request)(nil), 0, ""
	switch {
	case !p.signedIn(w, r):
		p.mu.Unlock()
		return
	case p.pending(kindSign) != nil:
		status, problem = http.StatusConflict, "another signature is waiting in the signing program"
	case p.sitting.actor != "" && contents[0].actor != p.sitting.actor && !contents[0].severalSigners():
		status, problem = http.StatusUnprocessableEntity, "this content is for another officer than the one who is signed in"
	default:
		if _, err := p.picksFor(contents); err != nil {
			status, problem = http.StatusUnprocessableEntity, err.Error()
			break
		}
		p.lastUse = p.cfg.Now()
		q = p.add(&request{kind: kindSign, contents: contents})
	}
	p.mu.Unlock()
	if q == nil {
		http.Error(w, problem, status)
		return
	}
	p.show(w, q)
}

func (p *Program) askFile(w http.ResponseWriter, r *http.Request) {
	// The body is not read: only the officer names a file, in the window.
	p.enter()
	if !p.signedIn(w, r) {
		p.mu.Unlock()
		return
	}
	if p.pending(kindFile) != nil {
		p.mu.Unlock()
		http.Error(w, "another file is waiting to be picked in the signing program", http.StatusConflict)
		return
	}
	p.lastUse = p.cfg.Now()
	q := p.add(&request{kind: kindFile})
	p.mu.Unlock()
	p.show(w, q)
}

func (p *Program) endSitting(w http.ResponseWriter, r *http.Request) {
	p.enter()
	defer p.mu.Unlock()
	if !p.signedIn(w, r) {
		return
	}
	p.ended(w, p.end())
}

// signOut ends the sitting for a page that does not hold its bearer: one that was loaded again, or a second tab
// (FR-AUTH-05). It needs none, because all it can do is lock the token and end the sitting, and only the pages of
// the configured addresses reach it. Without a sitting it locks only, so that a pairing that has just been asked
// for in another tab goes on.
func (p *Program) signOut(w http.ResponseWriter, _ *http.Request) {
	p.enter()
	defer p.mu.Unlock()
	end := p.lock
	if p.sitting != nil {
		end = p.end
	}
	p.ended(w, end())
}

// ended answers a request to end the sitting.
func (p *Program) ended(w http.ResponseWriter, err error) {
	if err != nil {
		slog.Error("signer: lock at sign-out", "err", err)
		http.Error(w, "the token could not be locked: remove it", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelRequest: the page no longer waits for a request, so nothing may be left that would unlock the token for
// nobody (FR-SIG-05). It needs no bearer: a sign-in has none yet, a browser's beacon carries none, and the random
// ID is known to the asker only.
func (p *Program) cancelRequest(w http.ResponseWriter, r *http.Request) {
	p.enter()
	defer p.mu.Unlock()
	var err error
	for _, q := range p.requests {
		if q.id != r.PathValue("id") {
			continue
		}
		switch {
		case q.report != nil && (q.state == waiting || q.state == ready):
			p.discard(q.report)
			q.state = cancelled
		case q.state == waiting:
			q.release() // a reading stops at once
			q.state = cancelled
		case q.kind == kindPair && q.state == done:
			err = p.end() // the page never collected this sitting
		}
		break
	}
	if err != nil {
		slog.Error("signer: lock for a page that left", "err", err)
		http.Error(w, "the token could not be locked: remove it", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// askToken tells a signed-in page whether the token of its sign-in was taken out, which ends the sign-in
// (FR-AUTH-05), or whether the sitting ended because the token could not be read for some time. It needs no
// bearer, which a page loses when it is loaded again. Asking is not use of the program.
func (p *Program) askToken(w http.ResponseWriter, _ *http.Request) {
	p.enter()
	defer p.mu.Unlock()
	present, err := p.cfg.Token.Present()
	gone := err == nil && !present
	switch {
	case err != nil:
		err = errors.Join(err, p.lock())
	case gone && p.sitting != nil:
		err = p.tokenGone()
	}
	if err != nil {
		slog.Warn("signer: check the token", "err", err)
	}
	reply(w, answer{Removed: new(gone || p.removed), Unreadable: p.unreadable})
}
