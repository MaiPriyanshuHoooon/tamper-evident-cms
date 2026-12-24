package signer

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// maxClick is the largest form the window posts: a path and a PIN.
const maxClick = 64 << 10

// windowAllowed checks the secret in the window's address.
func (p *Program) windowAllowed(w http.ResponseWriter, r *http.Request) bool {
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("key")), []byte(p.secret)) == 1 {
		return true
	}
	http.Error(w, "open this window from the signing program", http.StatusForbidden)
	return false
}

// readClick reads the form of a click. The PIN is kept as bytes, which the
// caller wipes, and never becomes a string here.
//
// limit: the buffers of net/http and the string of the PKCS#11 binding still
// hold a copy until the memory is used again.
func readClick(body io.Reader) (form url.Values, pin []byte, err error) {
	buf := make([]byte, maxClick+1)
	defer clear(buf)
	n, err := io.ReadFull(body, buf)
	switch {
	case err == nil:
		return nil, nil, errTooLarge
	case !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF):
		return nil, nil, err
	}
	var rest [][]byte
	for _, part := range bytes.Split(buf[:n], []byte("&")) {
		if v, ok := bytes.CutPrefix(part, []byte("pin=")); ok {
			clear(pin)
			if pin, err = unescape(v); err != nil {
				return nil, nil, err
			}
			continue
		}
		rest = append(rest, part)
	}
	form, err = url.ParseQuery(string(bytes.Join(rest, []byte("&"))))
	if err != nil {
		clear(pin)
		return nil, nil, err
	}
	return form, pin, nil
}

var errTooLarge = errors.New("the form is too large")

// unescape decodes one form value into new bytes.
func unescape(v []byte) ([]byte, error) {
	out := make([]byte, 0, len(v))
	for i := 0; i < len(v); i++ {
		switch c := v[i]; c {
		case '+':
			out = append(out, ' ')
		case '%':
			var b byte
			if i+2 >= len(v) {
				return nil, errors.New("bad form value")
			}
			for _, h := range v[i+1 : i+3] {
				d := bytes.IndexByte([]byte("0123456789abcdef"), h|0x20)
				if d < 0 {
					return nil, errors.New("bad form value")
				}
				b = b<<4 | byte(d)
			}
			out, i = append(out, b), i+2
		default:
			out = append(out, c)
		}
	}
	return out, nil
}

// clickWindow is the officer's click: confirm, cancel or pick.
func (p *Program) clickWindow(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "http://"+p.cfg.Addr {
		http.Error(w, "wrong origin", http.StatusForbidden)
		return
	}
	if !p.windowAllowed(w, r) {
		return
	}
	form, pin, err := readClick(r.Body)
	switch {
	case errors.Is(err, errTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	case err != nil:
		http.Error(w, "the form cannot be read", http.StatusBadRequest)
		return
	}
	defer clear(pin)

	// Redirect, so that reloading the window never sends the form again.
	done := func() { http.Redirect(w, r, "/?key="+p.secret, http.StatusSeeOther) }
	if form.Get("do") == "cancel" {
		p.cancelClick(form.Get("request"))
		done()
		return
	}

	// limit: while files are read again for a signature, the next click but Cancel waits for it.
	p.click.Lock()
	defer p.click.Unlock()
	p.enter()
	defer p.mu.Unlock()

	if form.Get("do") == "dismiss" && slices.ContainsFunc(p.awaiting, func(a *awaited) bool {
		return a.ID == form.Get("request") && a.warns(p.cfg.Now()) && p.canDismiss(a)
	}) {
		p.lastUse = p.cfg.Now()
		p.drop(form.Get("request"))
		p.saveList()
	}

	// A click acts only on the request it was shown with, and only once.
	i := slices.IndexFunc(p.requests, func(q *request) bool {
		return q.id == form.Get("request") && q.state == waiting && q.reading == nil
	})
	if i >= 0 {
		q := p.requests[i]
		q.problem = ""
		switch do := form.Get("do"); {
		case do == "pick" && q.kind == kindFile:
			p.lastUse = p.cfg.Now()
			err = p.pick(q, form.Get("path"))
		case do == "confirm" && q.kind == kindPair:
			err = p.confirmPair(q, pin)
		case do == "confirm" && q.kind == kindSign:
			err = p.confirmSign(q, pin)
		case do == "confirm" && q.kind == kindReport:
			err = p.confirmReport(q, pin)
		}
		if err != nil {
			q.problem = err.Error()
		}
	}
	done()
}

// cancelClick is the officer's Cancel. It does not wait for a click that is being worked on, so that it stops a
// reading at once.
func (p *Program) cancelClick(id string) {
	p.enter()
	defer p.mu.Unlock()
	for _, q := range p.requests {
		if q.id == id && q.state == waiting {
			p.lastUse = p.cfg.Now()
			q.release()
			q.state, q.at, q.problem = cancelled, p.lastUse, ""
		}
	}
}

// withoutLock runs fn without p.mu, for reading files. It reports whether q is
// still waiting afterwards: it may have expired, or the sitting may have ended.
func (p *Program) withoutLock(q *request, fn func()) bool {
	p.mu.Unlock()
	fn()
	p.enter()
	return slices.Contains(p.requests, q) && q.state == waiting
}

// unlock logs in to the token with the officer's PIN. p.mu is held.
func (p *Program) unlock(pin []byte) error {
	if len(pin) == 0 {
		return errors.New("type the token PIN")
	}
	p.unlocked = false
	if err := p.cfg.Token.Unlock(pin); err != nil {
		return err
	}
	p.unlocked, p.lastUse = true, p.cfg.Now()
	return nil
}

// signWith signs the messages with the certificate of want, or of the token if
// want is nil. All are signed or none is returned. p.mu is held.
func (p *Program) signWith(want *x509.Certificate, msgs ...[]byte) (chain []*x509.Certificate, sigs [][]byte, err error) {
	if chain, err = p.cfg.Token.Chain(); err != nil {
		return nil, nil, err
	}
	if len(chain) == 0 {
		return nil, nil, errors.New("there is no signing certificate on the token")
	}
	if want != nil && !chain[0].Equal(want) {
		return nil, nil, errors.Join(errors.New("this is not the token of this sign-in: sign in again"), p.tokenGone())
	}
	for _, m := range msgs {
		sig, err := p.cfg.Token.Sign(m)
		if err != nil {
			// The token layer forgets the login of a token that was taken out.
			p.unlocked = false
			return nil, nil, errors.Join(err, p.cfg.Token.Lock())
		}
		sigs = append(sigs, sig)
	}
	return chain, sigs, nil
}

func der(chain []*x509.Certificate) (out [][]byte) {
	for _, c := range chain {
		out = append(out, c.Raw)
	}
	return out
}

// confirmPair signs the sign-in challenge and starts a new sitting. The PIN is
// always asked, also when the token is unlocked. p.mu is held.
func (p *Program) confirmPair(q *request, pin []byte) error {
	if err := p.unlock(pin); err != nil {
		return err
	}
	chain, sigs, err := p.signWith(nil, q.challenge)
	if err != nil {
		return err
	}
	// The new sitting keeps nothing of the one before it.
	p.dropReports()
	p.release(q)
	p.sitting = &sitting{bearer: rand.Text(), cert: chain[0]}
	p.requests, p.signed, p.removed = []*request{q}, nil, false
	p.faults, p.unreadable = 0, false
	// The questions for receipts are spaced out; an officer who signs in again does not wait for the next one.
	for _, a := range p.awaiting {
		a.next = time.Time{}
	}
	q.state, q.at = done, p.cfg.Now()
	q.result = answer{Session: p.sitting.bearer, Chain: der(chain), Signature: sigs[0]}
	return nil
}

// confirmSign signs what the window showed. p.mu is held.
func (p *Program) confirmSign(q *request, pin []byte) error {
	if p.sitting == nil {
		return nil
	}
	if there, err := p.tokenThere(); !there {
		return err
	}
	p.lastUse = p.cfg.Now()
	files, err := p.picksFor(q.contents)
	if err != nil {
		return err
	}
	still, err := p.unchanged(q, files)
	if !still {
		return nil
	}
	if err != nil {
		return err
	}
	if !p.unlocked {
		if err := p.unlock(pin); err != nil {
			return err
		}
	}
	msgs := make([][]byte, len(q.contents))
	for i, c := range q.contents {
		msgs[i] = c.raw
	}
	chain, sigs, err := p.signWith(p.sitting.cert, msgs...)
	if err != nil {
		return err
	}
	if !q.contents[0].severalSigners() {
		p.sitting.actor = q.contents[0].actor
	}
	p.lastUse = p.cfg.Now()
	p.remember(q.contents, chain[0])
	q.state, q.at, p.signed = done, p.lastUse, q
	q.result = answer{Signatures: sigs, Chain: der(chain)}
	return nil
}
