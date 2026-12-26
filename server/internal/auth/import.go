package auth

// A new revocation list brought in from removable media (FR-SIG-03): what makes a list acceptable, and the
// judging of the officers who bring it in.

import (
	"bytes"
	"context"
	"crypto/x509"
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

// ParseList reads a revocation list, DER, that is full for officers' certificates, for those of authorities, or
// for both. A list that covers only some certificates of a kind, such as a delta list, is refused (scope.go): taken
// as the newest list, it would make every certificate that it leaves out good again.
func ParseList(der []byte) (*x509.RevocationList, error) {
	crl, err := x509.ParseRevocationList(der)
	if err != nil {
		return nil, err
	}
	if _, _, err := scopeOf(crl); err != nil {
		return nil, err
	}
	return crl, nil
}

// JudgeList accepts a DER list for import: signed by the authority of issuer, which leads to one of roots;
// issued by now with its next update still to come; and, for each kind of certificate that it speaks of, newer in
// time of issue than the newest one held of that authority for the kind, newer in number where both speak of the
// same kinds and both have a number (each scope has its own numbers, RFC 5280, 5.2.3; the CCA's guidelines make
// the number optional), and not one part of a split list in the place of it. issuer is that authority's certificate, DER, with any intermediate ones after it.
func JudgeList(ctx context.Context, lists *RevocationLists, list, issuer []byte, roots *x509.CertPool, now time.Time) (*x509.RevocationList, error) {
	if len(list) > MaxList {
		return nil, fmt.Errorf("%w: too large", ErrListUnreadable)
	}
	crl, err := ParseList(list)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrListUnreadable, err)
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
	paths, err := ca.Verify(x509.VerifyOptions{Roots: roots, Intermediates: between, CurrentTime: now,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrListIssuer, err)
	}
	switch err := authoritiesStand(ctx, lists, paths[0], now); {
	case errors.Is(err, ErrRevoked), errors.Is(err, ErrNoRevocationList):
		return nil, fmt.Errorf("%w: %w", ErrListIssuer, err)
	case err != nil:
		return nil, err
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
	at, kinds, err := scopeOf(crl)
	if err != nil {
		return nil, err
	}
	for _, kind := range []covers{coversUsers, coversAuthorities} {
		if kinds&kind == 0 {
			continue
		}
		_, held, err := lists.newestFor(ctx, ca, lastTime, kind)
		if errors.Is(err, ErrNoRevocationList) {
			continue
		}
		if err != nil {
			return nil, err
		}
		heldAt, heldKinds, err := scopeOf(held)
		if err != nil {
			return nil, err
		}
		named := "a list without a number"
		if held.Number != nil {
			named = "number " + held.Number.String()
		}
		numbered := kinds == heldKinds && held.Number != nil && crl.Number != nil
		switch {
		case !crl.ThisUpdate.After(held.ThisUpdate) || numbered && crl.Number.Cmp(held.Number) <= 0:
			return nil, fmt.Errorf("%w: %s of %s is held", ErrListOld, named, held.ThisUpdate)
		case at != "" && at != heldAt:
			return nil, fmt.Errorf("%w: %s of %s is held", ErrListPart, named, held.ThisUpdate)
		}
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

// point is the distribution point of a list that ParseList takes.
func point(crl *x509.RevocationList) string {
	p, _, _ := scopeOf(crl) // a list that is held has passed
	return p
}

// authorityKeys remembers what each stored list is by the list's SHA-256, so that a list is read for it once. A
// list never changes.
var authorityKeys sync.Map // [32]byte to listKind

type listKind struct {
	key, point string
	kinds      covers // none when ParseList refuses it: stored by an earlier version
}

type newestList struct {
	sha256   [32]byte
	issuer   string
	issuedOn time.Time
}

// newest returns the lists that stand for each authority, in the order of the names: the one for officers'
// certificates and, where it is another one, the one for authorities'. An authority that takes a new key keeps its
// name, so the key identifier tells the two apart, as in the folder of lists.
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
	type authority struct {
		lists []newestList
		kinds []listKind
	}
	found := map[[2]string]*authority{}
	var order []*authority
	for _, l := range all {
		kind, known := authorityKeys.Load(l.sha256)
		if !known {
			crl, err := r.Get(ctx, l.sha256)
			if err != nil {
				return nil, fmt.Errorf("%w: a stored list: %w", ErrListStore, err)
			}
			p, kinds, scopeErr := scopeOf(crl)
			if scopeErr != nil {
				kinds = 0
			}
			kind = listKind{key: string(crl.AuthorityKeyId), point: p, kinds: kinds}
			authorityKeys.Store(l.sha256, kind)
		}
		k := kind.(listKind)
		if k.kinds == 0 {
			continue
		}
		name := [2]string{l.issuer, k.key}
		a := found[name]
		if a == nil {
			a = &authority{}
			found[name], order = a, append(order, a)
		}
		a.lists, a.kinds = append(a.lists, l), append(a.kinds, k)
	}
	out := []newestList{}
	for _, a := range order {
		for _, kind := range []covers{coversUsers, coversAuthorities} {
			var lists []newestList
			var points []string
			for i, k := range a.kinds {
				if k.kinds&kind != 0 && (len(points) == 0 || points[len(points)-1] != "") {
					lists, points = append(lists, a.lists[i]), append(points, k.point)
				}
			}
			if len(lists) == 0 {
				continue
			}
			if l := lists[counted(points)]; !slices.ContainsFunc(out, func(o newestList) bool { return o.sha256 == l.sha256 }) {
				out = append(out, l)
			}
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

// Latest returns the most recently issued stored list of each authority, for each kind of certificate.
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
