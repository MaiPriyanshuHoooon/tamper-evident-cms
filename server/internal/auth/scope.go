package auth

// What a revocation list covers (RFC 5280, 5.2 and 6.3). The system takes the newest list of an authority and key
// as the whole of what that authority has cancelled, separately for the certificates of officers (users) and for
// those of authorities. An authority may give a list for one of the two kinds only, and it counts for that kind
// and never for the other. Every other limit refuses a list, and a list that may be one part of a split list does
// not take the place of another.

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"fmt"
	"slices"
)

var (
	// ErrListLimited is a list that does not cover every certificate of its authority, or says something that
	// this system cannot read and must not pass over.
	ErrListLimited = errors.New("auth: the list does not cover all the certificates of its authority")
	// ErrListPart is a list of one distribution point where the list held is not of that point.
	ErrListPart = errors.New("auth: the list may be one part of a split list")
)

var (
	// deltaIndicator marks a list that names only what changed since a full list (RFC 5280, section 5.2.4).
	deltaIndicator     = asn1.ObjectIdentifier{2, 5, 29, 27}
	issuingPoint       = asn1.ObjectIdentifier{2, 5, 29, 28}
	listExtensions     = []asn1.ObjectIdentifier{{2, 5, 29, 20}, {2, 5, 29, 35}} // number, authority key
	entryExtensions    = []asn1.ObjectIdentifier{{2, 5, 29, 21}, {2, 5, 29, 24}} // reason, invalid since
	errUnknownCritical = fmt.Errorf("%w: it has a critical field that is not known", ErrListLimited)
)

// covers is the kinds of certificate that a list speaks of.
type covers uint8

const (
	coversUsers covers = 1 << iota
	coversAuthorities
	coversAll = coversUsers | coversAuthorities
)

// kindOf is the kind that the certificate is (RFC 5280, 6.3.3 (b)(2): an authority's by its basic constraints).
func kindOf(cert *x509.Certificate) covers {
	if cert.IsCA {
		return coversAuthorities
	}
	return coversUsers
}

// ForCertificate tells whether the list, one that ParseList takes, may be used to judge the certificate.
func ForCertificate(crl *x509.RevocationList, cert *x509.Certificate) bool {
	_, kinds, err := scopeOf(crl)
	return err == nil && kinds&kindOf(cert) != 0
}

// KindWords is what is added to the name of a list that is for one kind of certificate only; "" for a full list.
func KindWords(crl *x509.RevocationList) string {
	switch _, kinds, _ := scopeOf(crl); kinds {
	case coversUsers:
		return " (officers' certificates only)"
	case coversAuthorities:
		return " (certificates of authorities only)"
	}
	return ""
}

// scopeOf refuses a list that does not count as a whole list of its authority for at least one kind of
// certificate. point is the distribution point the list names, as encoded, or "" when it names none.
func scopeOf(crl *x509.RevocationList) (point string, kinds covers, err error) {
	unknown := func(known []asn1.ObjectIdentifier, all []pkix.Extension) bool {
		return slices.ContainsFunc(all, func(e pkix.Extension) bool {
			return e.Critical && !slices.ContainsFunc(known, e.Id.Equal)
		})
	}
	kinds = coversAll
	for _, e := range crl.Extensions {
		switch {
		case e.Id.Equal(deltaIndicator):
			return "", 0, fmt.Errorf("%w: only the changes since another list (a delta list); a full list is needed", ErrListLimited)
		case e.Id.Equal(issuingPoint):
			if point, kinds, err = pointOf(e.Value); err != nil {
				return "", 0, err
			}
		case unknown(listExtensions, []pkix.Extension{e}):
			return "", 0, errUnknownCritical
		}
	}
	for _, entry := range crl.RevokedCertificateEntries {
		if unknown(entryExtensions, entry.Extensions) {
			return "", 0, errUnknownCritical
		}
	}
	return point, kinds, nil
}

// pointOf reads an Issuing Distribution Point (RFC 5280, 5.2.5): a distribution point [0], and of the fields that
// limit a list only users [1] or only authorities [2], not both. Only some reasons [3], indirect [4] and only
// attribute certificates [5] refuse the list.
func pointOf(der []byte) (point string, kinds covers, err error) {
	var fields []asn1.RawValue
	if rest, err := asn1.Unmarshal(der, &fields); err != nil || len(rest) != 0 {
		return "", 0, fmt.Errorf("%w: its distribution point cannot be read", ErrListLimited)
	}
	kinds = coversAll
	for _, f := range fields {
		boolean := f.Class == asn1.ClassContextSpecific && !f.IsCompound && len(f.Bytes) == 1
		switch {
		case f.Class == asn1.ClassContextSpecific && f.Tag == 0 && point == "":
			point = string(f.FullBytes)
		case boolean && (f.Tag == 1 || f.Tag == 2 || f.Tag == 4 || f.Tag == 5) && f.Bytes[0] == 0:
			// written out as "no", which limits nothing
		case boolean && f.Tag == 1 && f.Bytes[0] == 0xff && kinds == coversAll:
			kinds = coversUsers
		case boolean && f.Tag == 2 && f.Bytes[0] == 0xff && kinds == coversAll:
			kinds = coversAuthorities
		default:
			return "", 0, fmt.Errorf("%w: it is limited to some certificates or reasons", ErrListLimited)
		}
	}
	return point, kinds, nil
}

// counted tells which list of one authority and key stands for it. points are the distribution points of its
// lists, newest first, up to and with the first that names none, if one does. A list that names a point counts
// only as the first one, or after a list of that point.
func counted(points []string) int {
	held := len(points) - 1
	for i := held - 1; i >= 0; i-- {
		if points[i] == "" || points[i] == points[held] {
			held = i
		}
	}
	return held
}
