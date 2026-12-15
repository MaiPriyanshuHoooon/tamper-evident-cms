package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

var (
	ErrRevoked             = errors.New("auth: certificate is revoked")
	ErrBadRevocationList   = errors.New("auth: revocation list is not signed by the issuer")
	ErrNoRevocationList    = errors.New("auth: no usable revocation list")
	ErrStaleRevocationList = errors.New("auth: newest revocation list is past its next update")
	errNoIssuer            = errors.New("auth: signature chain has no issuer certificate")
)

// RevocationLists is the add-only store of certificate revocation lists.
type RevocationLists struct{ DB *sql.DB }

// Store keeps a DER revocation list and returns the SHA-256 of its bytes.
// Storing the same list again is not an error.
func (r *RevocationLists) Store(ctx context.Context, der []byte) ([32]byte, error) {
	crl, err := x509.ParseRevocationList(der)
	if err != nil {
		return [32]byte{}, fmt.Errorf("auth: parse revocation list: %w", err)
	}
	h := sha256.Sum256(der)
	_, err = r.DB.ExecContext(ctx,
		`INSERT INTO revocation_lists (sha256, alg, issuer, issued_on, body)
		 VALUES ($1, 'SHA-256', $2, $3, $4) ON CONFLICT (sha256) DO NOTHING`,
		h[:], crl.Issuer.String(), crl.ThisUpdate.UTC(), der)
	if err != nil {
		return [32]byte{}, fmt.Errorf("auth: store revocation list: %w", err)
	}
	return h, nil
}

// Newest returns the most recently issued list for issuer whose signature
// checks against issuer's key.
func (r *RevocationLists) Newest(ctx context.Context, issuer *x509.Certificate) ([32]byte, *x509.RevocationList, error) {
	return r.NewestAt(ctx, issuer, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
}

// NewestAt is Newest limited to lists issued (ThisUpdate) at or before at.
func (r *RevocationLists) NewestAt(ctx context.Context, issuer *x509.Certificate, at time.Time) ([32]byte, *x509.RevocationList, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT sha256, body FROM revocation_lists WHERE issuer = $1 AND issued_on <= $2 ORDER BY issued_on DESC`,
		issuer.Subject.String(), at.UTC())
	if err != nil {
		return [32]byte{}, nil, fmt.Errorf("auth: query revocation lists: %w", err)
	}
	defer rows.Close()
	// limit: scans every list for this issuer name until one verifies, so
	// forged lists with the same name cost a read; upgrade by indexing on the
	// issuer key id if the table grows large.
	for rows.Next() {
		var h, body []byte
		if err := rows.Scan(&h, &body); err != nil {
			return [32]byte{}, nil, fmt.Errorf("auth: scan revocation list: %w", err)
		}
		crl, err := x509.ParseRevocationList(body)
		if err != nil || crl.CheckSignatureFrom(issuer) != nil {
			continue
		}
		var out [32]byte
		copy(out[:], h)
		return out, crl, nil
	}
	if err := rows.Err(); err != nil {
		return [32]byte{}, nil, fmt.Errorf("auth: read revocation lists: %w", err)
	}
	return [32]byte{}, nil, ErrNoRevocationList
}

// Get returns the stored list with this SHA-256.
func (r *RevocationLists) Get(ctx context.Context, hash [32]byte) (*x509.RevocationList, error) {
	var body []byte
	if err := r.DB.QueryRowContext(ctx, `SELECT body FROM revocation_lists WHERE sha256 = $1`, hash[:]).Scan(&body); err != nil {
		return nil, fmt.Errorf("auth: get revocation list: %w", err)
	}
	return x509.ParseRevocationList(body)
}

// CheckNotRevoked refuses cert if crl, signed by issuer, revoked it at or
// before at. A revocation dated after at does not affect an earlier signature.
func CheckNotRevoked(cert, issuer *x509.Certificate, crl *x509.RevocationList, at time.Time) error {
	if crl == nil {
		return ErrNoRevocationList
	}
	if err := crl.CheckSignatureFrom(issuer); err != nil {
		return fmt.Errorf("%w: %v", ErrBadRevocationList, err)
	}
	for _, e := range crl.RevokedCertificateEntries {
		if e.SerialNumber.Cmp(cert.SerialNumber) == 0 && !e.RevocationTime.After(at) {
			return ErrRevoked
		}
	}
	return nil
}

// CheckSignature verifies one ledger signature as it stood when the Auditor
// received it at receivedAt: the chain, the registered certificate, a stored
// revocation list from the signer's issuer, and the signature over msg.
func CheckSignature(ctx context.Context, lists *RevocationLists, s ledger.Signature, msg []byte, roots *x509.CertPool, registered [32]byte, receivedAt time.Time) error {
	chain := make([]*x509.Certificate, 0, len(s.Certs))
	for _, c := range s.Certs {
		der, err := base64.StdEncoding.DecodeString(c)
		if err != nil {
			return fmt.Errorf("auth: decode certificate: %w", err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return fmt.Errorf("auth: parse certificate: %w", err)
		}
		chain = append(chain, cert)
	}
	path, err := verifiedChain(chain, roots, registered, receivedAt)
	if err != nil {
		return err
	}
	if len(path) < 2 {
		return errNoIssuer
	}
	leaf, issuer := path[0], path[1]

	named := false
	for _, hexHash := range s.CRLs {
		raw, err := hex.DecodeString(hexHash)
		if err != nil || len(raw) != sha256.Size {
			return fmt.Errorf("auth: bad revocation list hash %q", hexHash)
		}
		var h [32]byte
		copy(h[:], raw)
		crl, err := lists.Get(ctx, h)
		if err != nil {
			return err
		}
		if bytes.Equal(crl.RawIssuer, issuer.RawSubject) && !crl.ThisUpdate.After(receivedAt) && crl.CheckSignatureFrom(issuer) == nil {
			named = true
		}
	}
	if !named {
		return ErrNoRevocationList
	}
	// The newest list issued by then decides, whichever list the block names.
	_, crl, err := lists.NewestAt(ctx, issuer, receivedAt)
	if err != nil {
		return err
	}
	if !crl.NextUpdate.IsZero() && crl.NextUpdate.Before(receivedAt) {
		return ErrStaleRevocationList
	}
	if err := CheckNotRevoked(leaf, issuer, crl, receivedAt); err != nil {
		return err
	}

	sig, err := base64.StdEncoding.DecodeString(s.Sig)
	if err != nil {
		return fmt.Errorf("auth: decode signature: %w", err)
	}
	return VerifySignature(leaf, msg, sig)
}
