package auth

// A new revocation list brought in from removable media (FR-SIG-03): what makes a list acceptable, and the
// judging of the officers who bring it in.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/asn1"
	"errors"
	"fmt"
	"slices"
	"strings"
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

// OldIssuers names the issuers whose newest stored list was issued more than OldAfter before now.
//
// limit: issuers are told apart by name, so that no list is read. A false list of the same name, which only
// someone who can write to the folder of lists can add, would hide the warning; it is never used for a signature.
func (r *RevocationLists) OldIssuers(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT issuer FROM revocation_lists GROUP BY issuer HAVING max(issued_on) < $1 ORDER BY issuer`, now.Add(-OldAfter).UTC())
	if err != nil {
		return nil, fmt.Errorf("%w: query: %w", ErrListStore, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var issuer string
		if err := rows.Scan(&issuer); err != nil {
			return nil, fmt.Errorf("%w: scan: %w", ErrListStore, err)
		}
		out = append(out, issuer)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: read: %w", ErrListStore, err)
	}
	return out, nil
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

// Latest returns the most recently issued stored list of each issuer name.
func (r *RevocationLists) Latest(ctx context.Context) ([]HeldList, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT DISTINCT ON (issuer) body FROM revocation_lists ORDER BY issuer, issued_on DESC`)
	if err != nil {
		return nil, fmt.Errorf("%w: query: %w", ErrListStore, err)
	}
	defer rows.Close()
	out := []HeldList{}
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, fmt.Errorf("%w: scan: %w", ErrListStore, err)
		}
		crl, err := x509.ParseRevocationList(body)
		if err != nil {
			return nil, fmt.Errorf("%w: a stored list: %w", ErrListStore, err)
		}
		out = append(out, HeldList{sha256.Sum256(body), crl})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: read: %w", ErrListStore, err)
	}
	return out, nil
}
