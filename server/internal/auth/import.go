package auth

// A new revocation list brought in from removable media (FR-SIG-03): what makes a list acceptable, and the
// judging of the officers who bring it in.

import (
	"bytes"
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/asn1"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// MaxList is the largest revocation list taken, from a folder or by import. A list is held in memory while it
// is read.
const MaxList = 64 << 20

// OldAfter is the age, from its issue, above which the newest list of an issuer is warned about.
const OldAfter = 7 * 24 * time.Hour

// Why an imported list is not accepted.
var (
	ErrListUnreadable = errors.New("auth: not a revocation list")
	ErrListIssuer     = errors.New("auth: the list is not signed by a trusted authority")
	ErrListOld        = errors.New("auth: the list is not newer than the one held")
	ErrListDates      = errors.New("auth: the dates of the list are not right")
)

// deltaIndicator marks a list that names only what changed since a full list (RFC 5280, section 5.2.4).
var deltaIndicator = asn1.ObjectIdentifier{2, 5, 29, 27}

// ParseList reads a full revocation list, DER. A delta list is refused: taken as the newest list, it would make
// every certificate that the full list withdraws good again.
func ParseList(der []byte) (*x509.RevocationList, error) {
	crl, err := x509.ParseRevocationList(der)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(crl.Extensions, func(e pkix.Extension) bool { return e.Id.Equal(deltaIndicator) }) {
		return nil, errors.New("only the changes since another list (a delta list); a full list is needed")
	}
	return crl, nil
}

// JudgeList accepts a DER list for import: signed by the authority of issuer, which leads to one of roots;
// issued by now with its next update still to come; and newer, in number and in time of issue, than the newest
// one held of that authority. issuer is that authority's certificate, DER, with any intermediate ones after it.
func JudgeList(ctx context.Context, lists *RevocationLists, list, issuer []byte, roots *x509.CertPool, now time.Time) (*x509.RevocationList, error) {
	if len(list) > MaxList {
		return nil, fmt.Errorf("%w: too large", ErrListUnreadable)
	}
	crl, err := ParseList(list)
	if err != nil || crl.Number == nil {
		return nil, fmt.Errorf("%w: %v", ErrListUnreadable, err)
	}
	certs, err := x509.ParseCertificates(issuer)
	if err != nil || len(certs) == 0 {
		return nil, fmt.Errorf("%w: no certificate of the authority: %v", ErrListIssuer, err)
	}
	ca := certs[0]
	between := x509.NewCertPool()
	for _, c := range certs[1:] {
		between.AddCert(c)
	}
	if _, err := ca.Verify(x509.VerifyOptions{Roots: roots, Intermediates: between, CurrentTime: now,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrListIssuer, err)
	}
	// CheckSignatureFrom refuses a certificate that may not sign lists; the name is compared apart.
	if !ca.IsCA || !bytes.Equal(crl.RawIssuer, ca.RawSubject) {
		return nil, fmt.Errorf("%w: another authority's list", ErrListIssuer)
	}
	if err := crl.CheckSignatureFrom(ca); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrListIssuer, err)
	}
	if crl.ThisUpdate.After(now) || !crl.NextUpdate.After(now) {
		return nil, fmt.Errorf("%w: issued %s, next update %s", ErrListDates, crl.ThisUpdate, crl.NextUpdate)
	}
	_, held, err := lists.Newest(ctx, ca)
	switch {
	case errors.Is(err, ErrNoRevocationList):
	case err != nil:
		return nil, err
	case !crl.ThisUpdate.After(held.ThisUpdate) || held.Number != nil && crl.Number.Cmp(held.Number) <= 0:
		return nil, fmt.Errorf("%w: number %s of %s is held", ErrListOld, held.Number, held.ThisUpdate)
	}
	return crl, nil
}

// With returns a store that also holds crl, which JudgeList accepted and which is not stored yet.
func (r *RevocationLists) With(crl *x509.RevocationList) *RevocationLists {
	c := *r
	c.extra = crl
	return &c
}

// CheckImportSignature is CheckSignature for the signers of an import: judged by the lists held and also by the
// new one. A list held that is out of date does not stop the import, since the new list takes its place; what a
// list held withdraws still counts.
func CheckImportSignature(ctx context.Context, lists *RevocationLists, crl *x509.RevocationList, s ledger.Signature, msg []byte, roots *x509.CertPool, registered [32]byte, at time.Time) error {
	if err := CheckSignature(ctx, lists, s, msg, roots, registered, at); err != nil && !errors.Is(err, ErrNoCurrentList) {
		return err
	}
	return CheckSignature(ctx, lists.With(crl), s, msg, roots, registered, at)
}

// StoreList keeps a DER revocation list within tx.
func StoreList(ctx context.Context, tx *sql.Tx, der []byte) error {
	_, err := storeList(ctx, tx, der)
	return err
}

// authorityKeys remembers the key identifier of each stored list by the list's SHA-256, so that a list is read
// for it once. A list never changes.
var authorityKeys sync.Map // [32]byte to string

type newestList struct {
	sha256   [32]byte
	issuer   string
	issuedOn time.Time
}

// newest returns the most recently issued stored list of each authority, in the order of the names. An authority
// that takes a new key keeps its name, so the key identifier tells the two apart, as in the folder of lists.
func (r *RevocationLists) newest(ctx context.Context) ([]newestList, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT sha256, issuer, issued_on FROM revocation_lists ORDER BY issuer, issued_on DESC`)
	if err != nil {
		return nil, fmt.Errorf("%w: query: %w", ErrListStore, err)
	}
	defer rows.Close()
	var all []newestList
	for rows.Next() {
		var l newestList
		var hash []byte
		if err := rows.Scan(&hash, &l.issuer, &l.issuedOn); err != nil {
			return nil, fmt.Errorf("%w: scan: %w", ErrListStore, err)
		}
		copy(l.sha256[:], hash)
		all = append(all, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: read: %w", ErrListStore, err)
	}
	seen := map[[2]string]bool{}
	out := []newestList{}
	for _, l := range all {
		key, known := authorityKeys.Load(l.sha256)
		if !known {
			crl, err := r.Get(ctx, l.sha256)
			if err != nil {
				return nil, fmt.Errorf("%w: a stored list: %w", ErrListStore, err)
			}
			key = string(crl.AuthorityKeyId)
			authorityKeys.Store(l.sha256, key)
		}
		if authority := [2]string{l.issuer, key.(string)}; !seen[authority] {
			seen[authority] = true
			out = append(out, l)
		}
	}
	return out, nil
}

// OldIssuers names the issuers whose newest stored list was issued more than OldAfter before now.
//
// limit: after an authority changes its key, the list of the old key is warned about like any other, although no
// officer may have a certificate of it any more: the system keeps no officer's certificate to tell.
func (r *RevocationLists) OldIssuers(ctx context.Context, now time.Time) ([]string, error) {
	lists, err := r.newest(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range lists {
		if l.issuedOn.Before(now.Add(-OldAfter)) {
			out = append(out, l.issuer)
		}
	}
	return slices.Compact(out), nil
}

// OldListWords is the warning about the issuers that OldIssuers names.
func OldListWords(issuers []string) string {
	return "The newest list of cancelled certificates of " + strings.Join(issuers, "; ") +
		" is more than 7 days old. Bring in the new list."
}

// HeldList is the newest stored list of one issuer.
type HeldList struct {
	SHA256 [32]byte
	CRL    *x509.RevocationList
}

// Latest returns the most recently issued stored list of each authority.
func (r *RevocationLists) Latest(ctx context.Context) ([]HeldList, error) {
	lists, err := r.newest(ctx)
	if err != nil {
		return nil, err
	}
	out := []HeldList{}
	for _, l := range lists {
		crl, err := r.Get(ctx, l.sha256)
		if err != nil {
			return nil, fmt.Errorf("%w: a stored list: %w", ErrListStore, err)
		}
		out = append(out, HeldList{l.sha256, crl})
	}
	return out, nil
}
