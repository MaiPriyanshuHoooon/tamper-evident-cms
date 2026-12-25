package main

// The lists given with -crl: ones that the person checking obtained. Each is judged by itself (FR-SIG-02).

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
)

// suspended is the reason "certificateHold" (RFC 5280, 5.3.1): a cancellation that can be taken back.
const suspended = 6

type givenList struct {
	path string
	der  []byte
	crl  *x509.RevocationList
}

// signerPath is the certificates that one signature of a block carries: the signer's first, then the authorities.
type signerPath struct {
	x     signedBlock
	by    string
	certs []*x509.Certificate
}

func signerPaths(blocks []signedBlock) []signerPath {
	var out []signerPath
	for _, x := range blocks {
		for _, s := range x.e.Signatures {
			p := signerPath{x: x, by: s.By}
			for _, c := range s.Certs {
				der, err := base64.StdEncoding.DecodeString(c)
				if err != nil {
					break // already a fault of the block
				}
				cert, err := x509.ParseCertificate(der)
				if err != nil {
					break
				}
				p.certs = append(p.certs, cert)
			}
			out = append(out, p)
		}
	}
	return out
}

// entryFor is the entry of the list that names the certificate, or nil.
func entryFor(crl *x509.RevocationList, serial *big.Int) *x509.RevocationListEntry {
	i := slices.IndexFunc(crl.RevokedCertificateEntries, func(e x509.RevocationListEntry) bool { return e.SerialNumber.Cmp(serial) == 0 })
	if i < 0 {
		return nil
	}
	return &crl.RevokedCertificateEntries[i]
}

// givenLists holds every certificate of every signature to every list given. inside are the lists of the package.
// A list that does not take the place of the one inside, because it is older or may be a part, still counts for a
// cancellation that it names, unless that is a suspension.
func (v *verifier) givenLists(ctx context.Context, given []givenList, inside [][]byte, blocks []signedBlock) {
	paths := signerPaths(blocks)
	v.rootLists(given, inside, paths)
	for _, g := range given {
		var issuer *x509.Certificate
		for _, p := range paths {
			if i := slices.IndexFunc(p.certs, func(c *x509.Certificate) bool { return c.IsCA && g.crl.CheckSignatureFrom(c) == nil }); i >= 0 {
				issuer = p.certs[i]
				break
			}
		}
		if issuer == nil {
			v.line("NOTE: the list %s given with -crl is from no issuer of these certificates; it changes nothing", g.path)
			continue
		}
		newest, err := takesThePlace(ctx, g, inside, issuer)
		if err != nil {
			v.fail("crls/", "%v", err)
			continue
		}
		if newest != "" {
			v.line("NOTE: the list %s given with -crl %s; only a cancellation that it names counts", g.path, newest)
		}
		said, applied := map[string]bool{}, false
		for _, p := range paths {
			for i := 0; i+1 < len(p.certs); i++ {
				cert := p.certs[i]
				if g.crl.CheckSignatureFrom(p.certs[i+1]) != nil || !auth.ForCertificate(g.crl, cert) {
					continue
				}
				applied = true
				e := entryFor(g.crl, cert.SerialNumber)
				switch {
				case e != nil && !e.RevocationTime.After(p.x.e.SavedAt) && (newest == "" || e.ReasonCode != suspended):
					who := p.by
					if i > 0 {
						who = "the authority " + cert.Subject.String() + " above the certificate of " + p.by
					}
					v.fail(p.x.name, "the certificate of %s is not accepted: %v (list %s)", who, auth.ErrRevoked, g.path)
				case e == nil && i == 0 && !said[string(cert.Raw)] && cert.NotAfter.Before(g.crl.ThisUpdate) &&
					!slices.ContainsFunc(given, func(o givenList) bool {
						return !o.crl.ThisUpdate.After(cert.NotAfter) && auth.ForCertificate(o.crl, cert) &&
							o.crl.CheckSignatureFrom(p.certs[1]) == nil
					}):
					said[string(cert.Raw)] = true
					v.line("NOTE: the certificate of %s had expired when the list %s was issued, and an authority may leave "+
						"an expired certificate out; to know of a later cancellation, get a list from before %s",
						p.by, g.path, courtpkg.WhenIST(cert.NotAfter.UTC().Format(timeForm)))
				}
			}
		}
		if !applied && auth.KindWords(g.crl) != "" {
			v.line("NOTE: the list %s given with -crl is not for the certificates looked at here%s; it changes nothing",
				g.path, auth.KindWords(g.crl))
		}
	}
}

const timeForm = "2006-01-02T15:04:05Z07:00"

// takesThePlace says why the list does not stand for its authority in place of the one in the package, or "".
// Lists are compared for one kind of certificate: officers', or authorities' for a list that is for those only.
func takesThePlace(ctx context.Context, g givenList, inside [][]byte, issuer *x509.Certificate) (string, error) {
	held, err := auth.ListsFrom(inside...)
	if err != nil {
		return "", err
	}
	newestOf := (*auth.RevocationLists).Newest
	if !auth.ForCertificate(g.crl, &x509.Certificate{}) { // not for an officer
		newestOf = (*auth.RevocationLists).NewestForAuthorities
	}
	_, old, err := newestOf(held, ctx, issuer)
	if err != nil {
		return "", nil // the package has no list of this authority
	}
	switch {
	case bytes.Equal(old.Raw, g.der):
		return "", nil
	case g.crl.ThisUpdate.Before(old.ThisUpdate):
		return "is older than the one in the package", nil
	}
	both, err := auth.ListsFrom(append(slices.Clip(inside), g.der)...)
	if err != nil {
		return "", err
	}
	_, newest, err := newestOf(both, ctx, issuer)
	if err != nil || !bytes.Equal(newest.Raw, g.der) {
		return "may be only one part of the list of its authority", nil
	}
	return "", nil
}

// rootLists says which authority above an officer's own has no list here: the package holds the lists of the
// issuing authorities only, so a cancellation of one of them by the root is noticed only from a list given with
// -crl.
func (v *verifier) rootLists(given []givenList, inside [][]byte, paths []signerPath) {
	var held []*x509.RevocationList
	for _, g := range given {
		held = append(held, g.crl)
	}
	for _, der := range inside {
		if crl, err := auth.ParseList(der); err == nil {
			held = append(held, crl)
		}
	}
	said := map[string]bool{}
	for _, p := range paths {
		for i := 2; i < len(p.certs); i++ {
			above := p.certs[i]
			if said[string(above.Raw)] || slices.ContainsFunc(held, func(l *x509.RevocationList) bool {
				return auth.ForCertificate(l, p.certs[i-1]) && l.CheckSignatureFrom(above) == nil
			}) {
				continue
			}
			said[string(above.Raw)] = true
			v.line("NOTE: no list of cancelled certificates of %s was looked at, so it is not known whether it has "+
				"cancelled %s; give its list with -crl", above.Subject, p.certs[i-1].Subject)
		}
	}
}
