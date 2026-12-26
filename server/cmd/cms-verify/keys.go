package main

// A court package of a system whose Auditor server has changed its key (F6.21, ADR-049). It holds each change
// block and the Auditor's receipt of it under keys/. The one key that the verifier trusts is the one given with
// -auditor: from it a planned change is followed forwards, as the old key signed it, and every change backwards,
// as the newer key is the trusted one. After a loss or theft an older fingerprint is not followed to the new key.

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"errors"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// keyChanges reads the change blocks of the package, in ledger order.
func (v *verifier) keyChanges() []ledger.KeyChange {
	var out []ledger.KeyChange
	for _, name := range v.pkg.names("keys/") {
		n, ok := numbered(name, courtpkg.KeyName)
		if !ok {
			continue // a receipt or its signature, or a name that texts lists
		}
		body, ok := v.read(name)
		if !ok {
			continue
		}
		b, err := ledger.FromEnvelope(body)
		var change ledger.KeyChange
		if err == nil && (b.N != n || b.CaseRef != "") {
			err = errors.New("not the block with that number")
		}
		if err == nil {
			change, err = ledger.ReadKeyChange(body)
		}
		if err != nil {
			v.fail(name, "not a change of the Auditor's key: %v", err)
			continue
		}
		v.keyBlocks = append(v.keyBlocks, b)
		out = append(out, change)
	}
	return out
}

// trust sets v.keys from the key with the SHA-256 want, among the key of auditor.pem and those of the changes.
func (v *verifier) trust(want [32]byte, last *ecdsa.PublicKey, changes []ledger.KeyChange) error {
	candidates := []*ecdsa.PublicKey{last}
	for _, c := range changes {
		candidates = append(candidates, c.Old, c.New)
	}
	for _, key := range candidates {
		der, err := x509.MarshalPKIXPublicKey(key)
		if err != nil || sha256.Sum256(der) != want {
			continue
		}
		keys, err := ledger.KeysFrom(key, changes, false)
		if errors.Is(err, ledger.ErrNewKeyNeeded) {
			return errors.New("the key given with -auditor was lost or stolen after it: give the fingerprint of the " +
				"new key, from the paper signed when it was changed")
		}
		if err != nil {
			return err
		}
		if !keys.Last().Equal(last) {
			return errors.New("the key in the package is not the newest key that the changes of key lead to")
		}
		v.keys = keys
		return nil
	}
	return errors.New("the key in the package is not the Auditor's key given with -auditor")
}

// keyReceipts checks the Auditor's receipt of each change block, which says where in the ledger it stands.
func (v *verifier) keyReceipts(used map[string]bool) {
	for _, b := range v.keyBlocks {
		name, sigName := courtpkg.KeyReceiptName(b.N), courtpkg.KeyReceiptSigName(b.N)
		used[courtpkg.KeyName(b.N)], used[name], used[sigName] = true, true, true
		v.receipt(courtpkg.KeyName(b.N), name, sigName, b)
	}
}
