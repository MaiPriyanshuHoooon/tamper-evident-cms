package auth

// What a revocation list covers (RFC 5280, 5.2 and 6.3). The system keeps one list for each authority and key and
// takes the newest as the whole of what that authority has cancelled. So a list that covers only some certificates
// is refused, and a list that may be one part of a split list does not take the place of another.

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

// scopeOf refuses a list that does not count as a whole list of its authority. point is the distribution point the
// list names, as encoded, or "" when it names none.
func scopeOf(crl *x509.RevocationList) (point string, err error) {
	unknown := func(known []asn1.ObjectIdentifier, all []pkix.Extension) bool {
		return slices.ContainsFunc(all, func(e pkix.Extension) bool {
			return e.Critical && !slices.ContainsFunc(known, e.Id.Equal)
		})
	}
	for _, e := range crl.Extensions {
		switch {
		case e.Id.Equal(deltaIndicator):
			return "", fmt.Errorf("%w: only the changes since another list (a delta list); a full list is needed", ErrListLimited)
		case e.Id.Equal(issuingPoint):
			if point, err = pointOf(e.Value); err != nil {
				return "", err
			}
		case unknown(listExtensions, []pkix.Extension{e}):
			return "", errUnknownCritical
		}
	}
	for _, entry := range crl.RevokedCertificateEntries {
		if unknown(entryExtensions, entry.Extensions) {
			return "", errUnknownCritical
		}
	}
	return point, nil
}

// pointOf reads an Issuing Distribution Point (RFC 5280, 5.2.5): a distribution point [0] and no field that limits
// the list: only users [1], only authorities [2], only some reasons [3], indirect [4] or only attribute
// certificates [5].
func pointOf(der []byte) (string, error) {
	var fields []asn1.RawValue
	if rest, err := asn1.Unmarshal(der, &fields); err != nil || len(rest) != 0 {
		return "", fmt.Errorf("%w: its distribution point cannot be read", ErrListLimited)
	}
	point := ""
	for _, f := range fields {
		switch {
		case f.Class == asn1.ClassContextSpecific && f.Tag == 0 && point == "":
			point = string(f.FullBytes)
		case f.Class == asn1.ClassContextSpecific && (f.Tag == 1 || f.Tag == 2 || f.Tag == 4 || f.Tag == 5) &&
			!f.IsCompound && len(f.Bytes) == 1 && f.Bytes[0] == 0: // written out as "no", which limits nothing
		default:
			return "", fmt.Errorf("%w: it is limited to some certificates or reasons", ErrListLimited)
		}
	}
	return point, nil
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
