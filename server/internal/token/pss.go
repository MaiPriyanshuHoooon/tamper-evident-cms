package token

// RSA-PSS for TLS 1.3, which takes no PKCS#1 v1.5 signature from an RSA key. The signing program's connection to
// the Auditor server (FR-AUD-12) shows the officer's DSC certificate, so the token signs that handshake.

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"

	"github.com/miekg/pkcs11"
)

// ErrNoPSS means that the token offers neither way of making an RSA-PSS signature.
var ErrNoPSS = errors.New("this token cannot sign for the connection to the Auditor server: it offers no RSA-PSS signature")

var pssOptions = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}

// SignPSS signs the SHA-256 hash of msg with the RSA key of the signing certificate: RSASSA-PSS with MGF1 and
// SHA-256 and a salt of the length of the hash (RFC 8017, section 8.1). The token makes the padding where it can;
// where it offers only the raw RSA operation, the padding is made here. The signature is returned only if it
// verifies with the certificate.
func (t *Token) SignPSS(msg []byte) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cert, key, err := t.signingKey()
	if err != nil {
		return nil, err
	}
	public, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("token: RSA-PSS needs an RSA key")
	}
	offered, err := t.ctx.GetMechanismList(t.slot)
	if err != nil {
		return nil, t.failed("list what the token can do", err)
	}
	offers := func(mech uint) bool {
		return slices.ContainsFunc(offered, func(m *pkcs11.Mechanism) bool { return m.Mechanism == mech })
	}

	digest := sha256.Sum256(msg)
	var mech *pkcs11.Mechanism
	data := digest[:]
	switch {
	case offers(pkcs11.CKM_RSA_PKCS_PSS):
		mech = pkcs11.NewMechanism(pkcs11.CKM_RSA_PKCS_PSS,
			pkcs11.NewPSSParams(pkcs11.CKM_SHA256, pkcs11.CKG_MGF1_SHA256, sha256.Size))
	case offers(pkcs11.CKM_RSA_X_509):
		salt := make([]byte, sha256.Size)
		if _, err := rand.Read(salt); err != nil {
			return nil, fmt.Errorf("token: make the salt: %w", err)
		}
		if data, err = encodePSS(digest, salt, public.N.BitLen(), public.Size()); err != nil {
			return nil, err
		}
		mech = pkcs11.NewMechanism(pkcs11.CKM_RSA_X_509, nil)
	default:
		return nil, ErrNoPSS
	}
	sig, err := t.sign(mech, key, data)
	if err != nil {
		return nil, err
	}
	if err := rsa.VerifyPSS(public, crypto.SHA256, digest[:], sig, pssOptions); err != nil {
		return nil, fmt.Errorf("token: the signature does not match the certificate: %w", err)
	}
	return sig, nil
}

// encodePSS is EMSA-PSS-ENCODE of RFC 8017, section 9.1.1, with SHA-256, for a key of modBits bits. The result has
// the size bytes of the modulus, which the raw RSA operation takes.
func encodePSS(digest [sha256.Size]byte, salt []byte, modBits, size int) ([]byte, error) {
	emBits := modBits - 1
	emLen := (emBits + 7) / 8
	if emLen < sha256.Size+len(salt)+2 {
		return nil, errors.New("token: the RSA key is too short for RSA-PSS")
	}
	inner := sha256.Sum256(slices.Concat(make([]byte, 8), digest[:], salt))
	out := make([]byte, size)
	em := out[size-emLen:]
	db := em[:emLen-sha256.Size-1]
	db[len(db)-len(salt)-1] = 1
	copy(db[len(db)-len(salt):], salt)
	// MGF1: the mask is the hashes of the inner hash and a counter.
	var counter [4]byte
	for i := 0; i < len(db); counter[3]++ {
		mask := sha256.Sum256(slices.Concat(inner[:], counter[:]))
		for j := 0; j < len(mask) && i < len(db); i, j = i+1, j+1 {
			db[i] ^= mask[j]
		}
	}
	db[0] &= 0xff >> (8*emLen - emBits)
	copy(em[len(db):], inner[:])
	em[emLen-1] = 0xbc
	return out, nil
}
