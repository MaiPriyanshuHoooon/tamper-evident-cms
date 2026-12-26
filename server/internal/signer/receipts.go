package signer

// The receipts of what was signed (FR-SIG-04, SDS 11, ADR-013). Every record this program signs is put on a list.
// The program asks the Auditor server itself for its receipt, checks it with the installed key and against the
// exact bytes that were signed, and warns the officer when none has come after 5 minutes: a record that the main
// server never passed on, or changed on its way, is then seen by the person who signed it. Nothing the web page
// or the main server says takes an entry off the list.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const (
	receiptLimit = 5 * time.Minute // FR-SIG-04
	// listName is the list in the reports folder, so that closing the program does not forget it.
	listName    = ".cms-awaiting-receipts.json"
	listPattern = ".cms-list-*"
)

// Why there is no receipt, in the words of the warning.
const (
	noReceiptYet    = "The Auditor server has no receipt for it."
	auditorAway     = "The Auditor server could not be reached."
	certRefused     = "The Auditor server does not accept your certificate."
	receiptFalse    = "The answer of the Auditor server could not be trusted."
	receiptDiffers  = "The record that the Auditor holds is not what you signed."
	receiptNotAsked = "The program can ask only while your token is unlocked. Sign in with the same token."
	keyReplaced     = "The Auditor server's signing key was replaced. This computer needs the new key: ask for it to be set up."
)

// awaited is one signed record whose receipt has not been seen.
type awaited struct {
	ID      string    `json:"id"`      // the one-time ID in the signed content
	Content []byte    `json:"content"` // SHA-256 of the bytes that were signed
	Cert    []byte    `json:"cert"`    // SHA-256 of the certificate that signed them
	What    string    `json:"what"`
	Several bool      `json:"several"` // further officers sign after this one
	Signed  time.Time `json:"signed"`

	next    time.Time // when to ask again
	problem string    // the last answer
	wrong   bool      // the Auditor's answer contradicts what was signed or cannot be trusted
	told    bool      // the window has been opened for the warning
}

// warns reports whether the officer is to be warned about a.
func (a *awaited) warns(now time.Time) bool { return a.wrong || now.Sub(a.Signed) >= receiptLimit }

// loadList reads what an earlier run of the program left.
func (p *Program) loadList() error {
	path := filepath.Join(p.cfg.Auditor.Folder, listName)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &p.awaiting)
	}
	if err != nil {
		return fmt.Errorf("signer: the list of signed records %s cannot be read: %w", path, err)
	}
	return nil
}

// saveList writes the list whole, in place of the one before. A list that was not saved is tried again each second
// (CheckReceipts). p.mu is held.
func (p *Program) saveList() {
	err := p.writeList()
	if err != nil && !p.unsaved { // said once, not at every try
		slog.Error("signer: the list of signed records was not saved", "err", err)
	}
	p.unsaved = err != nil
}

func (p *Program) writeList() (err error) {
	folder := p.cfg.Auditor.Folder
	path := filepath.Join(folder, listName)
	if len(p.awaiting) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	raw, err := json.Marshal(p.awaiting)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, listPattern)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		err = errors.Join(err, os.Remove(f.Name()))
	}
	return err
}

// remember puts what was just signed with cert on the list. p.mu is held.
func (p *Program) remember(contents []signed, cert *x509.Certificate) {
	if p.cfg.Auditor == nil {
		return
	}
	now := p.cfg.Now()
	by := sha256.Sum256(cert.Raw)
	clear(p.received) // the window shows only the newest signature
	for _, c := range contents {
		hash := sha256.Sum256(c.raw)
		p.drop(c.id)
		p.awaiting = append(p.awaiting, &awaited{ID: c.id, Content: hash[:], Cert: by[:], What: c.what(),
			Several: c.severalSigners(), Signed: now, next: now.Add(2 * time.Second)})
	}
	p.saveList()
}

// drop takes the record of that ID off the list in memory. p.mu is held.
func (p *Program) drop(id string) {
	p.awaiting = slices.DeleteFunc(p.awaiting, func(a *awaited) bool { return a.ID == id })
}

// canAsk reports whether the token of the officer who signed a is there, unlocked. p.mu is held.
func (p *Program) canAsk(a *awaited) bool {
	if p.sitting == nil || !p.unlocked {
		return false
	}
	by := sha256.Sum256(p.sitting.cert.Raw)
	return bytes.Equal(a.Cert, by[:])
}

// CheckReceipts asks the Auditor for the receipts that are due and opens the window when a warning is new. Call it
// every second, apart from Tick: it waits for the Auditor. Asking is not use of the program.
func (p *Program) CheckReceipts() {
	if p.cfg.Auditor == nil {
		return
	}
	p.asking.Lock()
	defer p.asking.Unlock()

	p.enter()
	if p.unsaved {
		p.saveList()
	}
	now := p.cfg.Now()
	var due []*awaited
	for _, a := range p.awaiting {
		// One more question before the first warning, so that a receipt that has just come is not missed.
		if p.canAsk(a) && (!now.Before(a.next) || a.warns(now) && !a.told) {
			due = append(due, a)
		}
	}
	var chain []*x509.Certificate
	if len(due) > 0 {
		var err error
		if chain, err = p.cfg.Token.Chain(); err != nil || len(chain) == 0 || !chain[0].Equal(p.sitting.cert) {
			if err != nil {
				slog.Warn("signer: the token cannot be read to ask for receipts", "err", err)
			}
			due = nil // Tick ends the sitting of a token that is gone
		}
	}
	p.mu.Unlock()

	for _, a := range due {
		n, problem, wrong := p.askReceipt(a, chain) // only fields that never change are read
		p.enter()
		// It may have been dismissed, or signed again, while the Auditor was asked.
		if slices.Contains(p.awaiting, a) {
			now = p.cfg.Now()
			if problem == "" {
				p.drop(a.ID)
				if p.signed != nil && slices.ContainsFunc(p.signed.contents, func(c signed) bool { return c.id == a.ID }) {
					p.received[a.ID] = n
				}
				p.saveList()
			} else {
				a.problem, a.wrong = problem, wrong
				a.next = now.Add(askAgainIn(now.Sub(a.Signed)))
			}
		}
		p.mu.Unlock()
	}

	p.enter()
	now = p.cfg.Now()
	warn := false
	for _, a := range p.awaiting {
		if a.warns(now) && !a.told {
			a.told, warn = true, true
		}
	}
	p.mu.Unlock()
	if warn {
		if err := p.cfg.Open(p.windowAddress()); err != nil {
			// Not logged with err: it could name the address with the secret.
			slog.Error("signer: the window could not be opened to warn of a missing receipt")
		}
	}
}

// askAgainIn spaces the questions out: each is an entry in the Auditor's audit log.
func askAgainIn(age time.Duration) time.Duration {
	switch {
	case age < 20*time.Second:
		return 5 * time.Second
	case age < receiptLimit:
		return 30 * time.Second
	}
	return receiptLimit
}

// askReceipt asks for the receipt of one record. problem is empty when a good one was seen, of block n.
func (p *Program) askReceipt(a *awaited, chain []*x509.Certificate) (n int64, problem string, wrong bool) {
	status, body, tokenErr, err := p.call(http.MethodGet, "/receipts/"+url.PathEscape(a.ID), nil, chain)
	switch {
	case tokenErr != nil:
		slog.Warn("signer: the token did not sign the question for a receipt", "err", tokenErr)
		return 0, receiptNotAsked, false
	case err != nil:
		slog.Warn("signer: the Auditor was not reached for a receipt", "err", err)
		return 0, auditorAway, false
	case status == http.StatusNotFound:
		return 0, noReceiptYet, false
	case status == http.StatusForbidden:
		return 0, certRefused, false
	case status != http.StatusOK:
		return 0, auditorAway, false
	}
	keys, err := p.auditorKeys()
	var hash [32]byte
	if err == nil {
		n, hash, err = checkReceipt(body, keys)
	}
	if err != nil { // the Auditor may have changed its key
		var learned error
		if keys, learned = p.learnKeys(chain); learned == nil {
			n, hash, err = checkReceipt(body, keys)
		} else if errors.Is(learned, ledger.ErrNewKeyNeeded) {
			slog.Error("signer: the Auditor's key was replaced after a loss or theft", "err", learned)
			return 0, keyReplaced, true
		}
	}
	switch {
	case err != nil:
		slog.Error("signer: the Auditor's receipt was refused", "err", err)
		return 0, receiptFalse, true
	case !bytes.Equal(hash[:], a.Content):
		return 0, receiptDiffers, true
	}
	return n, "", false
}

// checkReceipt takes a block and its receipt and gives the block's number and the SHA-256 of what was signed.
func checkReceipt(body []byte, keys ledger.Keys) (int64, [32]byte, error) {
	var sent sentBlock
	if err := json.Unmarshal(body, &sent); err != nil {
		return 0, [32]byte{}, err
	}
	e, _, err := receipted(sent, keys.At(sent.Receipt.N))
	if err != nil {
		return 0, [32]byte{}, err
	}
	return e.N, sha256.Sum256(e.Content), nil
}

// receipted accepts a block only with a receipt of the Auditor's key for exactly these bytes.
func receipted(b sentBlock, key *ecdsa.PublicKey) (ledger.Envelope, ledger.Block, error) {
	if err := b.Receipt.Verify(key); err != nil {
		return ledger.Envelope{}, ledger.Block{}, err
	}
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		return ledger.Envelope{}, ledger.Block{}, err
	}
	block, err := ledger.NewBlock(e)
	if err != nil {
		return ledger.Envelope{}, ledger.Block{}, err
	}
	r := b.Receipt
	if block.Code != r.Code || !bytes.Equal(block.Envelope, b.Envelope) || r.N != e.N || r.CaseSeq != e.CaseSeq {
		return ledger.Envelope{}, ledger.Block{}, fmt.Errorf("block %d is not the block of its receipt", e.N)
	}
	return e, block, nil
}
