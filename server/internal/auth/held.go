package auth

import (
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"slices"
)

// ListsFrom is a store of the revocation lists given, without a database: for the offline verifier. It answers as
// the store that Loaded returns. A list counts only where its issuer's signature checks.
func ListsFrom(ders ...[]byte) (*RevocationLists, error) {
	h := &heldLists{byHash: map[[32]byte]*x509.RevocationList{}}
	for _, der := range ders {
		crl, err := ParseList(der)
		var kinds covers
		if err == nil {
			_, kinds, err = scopeOf(crl)
		}
		if err != nil {
			return nil, fmt.Errorf("auth: parse revocation list: %w", err)
		}
		hash := sha256.Sum256(der)
		h.byHash[hash] = crl
		h.lists = append(h.lists, heldList{hash: hash, issuer: crl.Issuer.String(), issuedOn: crl.ThisUpdate, crl: crl, kinds: kinds})
	}
	slices.SortStableFunc(h.lists, func(a, b heldList) int { return b.issuedOn.Compare(a.issuedOn) })
	return &RevocationLists{held: h}, nil
}
