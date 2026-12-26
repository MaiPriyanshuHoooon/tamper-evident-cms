package signer

// A change of the Auditor server's signing key (F6.21, ADR-049). This program has one key in its settings. When an
// answer is not signed with the key it knows, it asks the Auditor server for the changes of key, and follows from
// its own key only what that key itself signed: a planned change, or changes back from a newer key to older ones.
// After a key was lost or stolen it accepts nothing from the new one, and says that the computer needs it.
//
// limit: no root certificate is installed here, so the two officers' signatures of a change are checked with the
// certificates the block holds. What stops a key of another's making is the old key's signature.

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// auditorKeys is which of the Auditor's keys counts for what, as far as this program has learned.
func (p *Program) auditorKeys() (ledger.Keys, error) {
	if k := p.learned.Load(); k != nil {
		return *k, nil
	}
	return ledger.KeysFrom(p.cfg.Auditor.Key, nil, false)
}

// learnKeys asks the Auditor for the changes of key and keeps what follows from the installed key.
func (p *Program) learnKeys(chain []*x509.Certificate) (ledger.Keys, error) {
	var none ledger.Keys
	status, body, tokenErr, err := p.call(http.MethodGet, "/keys", nil, chain)
	if err := errors.Join(tokenErr, err); err != nil {
		return none, err
	}
	if status == http.StatusNoContent { // the key was never changed
		return ledger.KeysFrom(p.cfg.Auditor.Key, nil, false)
	}
	if status != http.StatusOK {
		return none, fmt.Errorf("the Auditor answered %d to the question for its keys", status)
	}
	keys, err := readKeys(body, p.cfg.Auditor.Key)
	if err != nil {
		return none, err
	}
	p.learned.Store(&keys)
	return keys, nil
}

// readKeys accepts a change only as a block with two officers' signatures and the new key's receipt of it.
func readKeys(body []byte, installed *ecdsa.PublicKey) (ledger.Keys, error) {
	var sent []sentBlock
	if err := json.Unmarshal(body, &sent); err != nil {
		return ledger.Keys{}, err
	}
	var changes []ledger.KeyChange
	for _, b := range sent {
		change, err := ledger.ReadKeyChange(b.Envelope)
		if err != nil {
			return ledger.Keys{}, err
		}
		e, _, err := receipted(b, change.New)
		if err != nil {
			return ledger.Keys{}, fmt.Errorf("a change of key: %w", err)
		}
		for _, s := range e.Signatures {
			if err := checkSignature(s, e.Content); err != nil {
				return ledger.Keys{}, fmt.Errorf("block %d: %w", e.N, err)
			}
		}
		changes = append(changes, change)
	}
	return ledger.KeysFrom(installed, changes, false)
}
