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
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

var (
	ErrRevoked             = errors.New("auth: certificate is revoked")
	ErrBadRevocationList   = errors.New("auth: revocation list is not signed by the issuer")
	ErrNoRevocationList    = errors.New("auth: no usable revocation list")
	ErrStaleRevocationList = errors.New("auth: newest revocation list is past its next update")
	errNoIssuer            = errors.New("auth: signature chain has no issuer certificate")

	// ErrSigner is in the error of every signature that is not accepted.
	ErrSigner = errors.New("auth: the signer or the signature is not accepted")
	// ErrNoCurrentList is in the error of a signature that passes every check but one: no stored list of the
	// issuer was current at the time, or the block names a list that is not stored here (the other server got it
	// first), so a later withdrawal cannot be ruled out. It does not carry ErrSigner. The main server refuses
	// such a signature; the Auditor stores the block and marks it late (SDS §3.6).
	ErrNoCurrentList = errors.New("auth: no revocation list was current at the time")
	errListNotHeld   = errors.New("auth: the block names a revocation list that is not stored")
	// ErrListStore is in the error of a failed read of the stored lists: a fault, not a judgement.
	ErrListStore = errors.New("auth: the revocation lists could not be read")
)

// RevocationLists is the add-only store of certificate revocation lists.
type RevocationLists struct {
	DB *sql.DB
	// held is the copy made by Loaded; nil means that every look-up reads the database.
	held *heldLists
	// extra is a list that is being imported and is not stored yet (With).
	extra *x509.RevocationList
	// saved is set by ForSavedBlocks.
	saved bool
	// tx, when set by In, is where the look-ups read.
	tx *sql.Tx
}

// ForSavedBlocks returns the store for judging blocks that are already saved, on the main server: an officer's
// certificate is withdrawn only by the list that the block itself names, the one used when it was saved, and the
// authorities above are not judged again. A list loaded later,
// whatever date it carries, then locks nothing; the Auditor finds it and alerts (REVIEW.md D-62). Never use it to
// accept a new block, or on the Auditor.
func (r *RevocationLists) ForSavedBlocks() *RevocationLists {
	c := *r
	c.saved = true
	return &c
}

// In returns the store that reads in tx. A check made inside a transaction uses it: a second connection, taken
// while the first is held, can wait for ever when the pool is full.
func (r *RevocationLists) In(tx *sql.Tx) *RevocationLists {
	if r == nil || r.held != nil {
		return r
	}
	return &RevocationLists{DB: r.DB, tx: tx, extra: r.extra, saved: r.saved}
}

// reader is where a look-up reads.
func (r *RevocationLists) reader() interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
} {
	if r.tx != nil {
		return r.tx
	}
	return r.DB
}

type heldLists struct {
	lists   []heldList // newest first
	byHash  map[[32]byte]*x509.RevocationList
	checked sync.Map // checkedKey to bool: the signature of a list, checked once per issuer
}

type heldList struct {
	hash     [32]byte
	issuer   string
	issuedOn time.Time
	crl      *x509.RevocationList
	kinds    covers
}

type checkedKey struct {
	hash   [32]byte
	issuer string // the issuer's certificate, DER
}

// Loaded reads every stored list once and returns a store that answers from that copy, for one check of many
// signatures. It is safe for use by several goroutines. A list stored later is not seen.
func (r *RevocationLists) Loaded(ctx context.Context) (*RevocationLists, error) {
	rows, err := r.reader().QueryContext(ctx, `SELECT sha256, issuer, issued_on, body FROM revocation_lists ORDER BY issued_on DESC`)
	if err != nil {
		return nil, fmt.Errorf("%w: query: %w", ErrListStore, err)
	}
	defer rows.Close()
	h := &heldLists{byHash: map[[32]byte]*x509.RevocationList{}}
	for rows.Next() {
		var l heldList
		var hash, body []byte
		if err := rows.Scan(&hash, &l.issuer, &l.issuedOn, &body); err != nil {
			return nil, fmt.Errorf("%w: scan: %w", ErrListStore, err)
		}
		copy(l.hash[:], hash)
		if l.crl, err = x509.ParseRevocationList(body); err != nil {
			continue // as NewestAt does with a list it cannot read
		}
		h.byHash[l.hash] = l.crl // a signature may name it
		if _, l.kinds, err = scopeOf(l.crl); err == nil {
			h.lists = append(h.lists, l)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: read: %w", ErrListStore, err)
	}
	return &RevocationLists{DB: r.DB, held: h, saved: r.saved}, nil
}

// signedBy tells whether the list carries issuer's signature.
func (h *heldLists) signedBy(l heldList, issuer *x509.Certificate) bool {
	k := checkedKey{l.hash, string(issuer.Raw)}
	if ok, found := h.checked.Load(k); found {
		return ok.(bool)
	}
	ok := l.crl.CheckSignatureFrom(issuer) == nil
	h.checked.Store(k, ok)
	return ok
}

// Store keeps a DER revocation list and returns the SHA-256 of its bytes.
// Storing the same list again is not an error. A list that may be one part of a split list is not stored in the
// place of a list held (ErrListPart).
func (r *RevocationLists) Store(ctx context.Context, der []byte) ([32]byte, error) {
	return StoreList(ctx, r.DB, der)
}

// StoreList is Store on a database or on a transaction.
func StoreList(ctx context.Context, db listDB, der []byte) ([32]byte, error) {
	crl, err := ParseList(der)
	if err != nil {
		return [32]byte{}, fmt.Errorf("auth: parse revocation list: %w", err)
	}
	h := sha256.Sum256(der)
	if err := notAPart(ctx, db, h, crl); err != nil {
		return [32]byte{}, err
	}
	_, err = db.ExecContext(ctx,
		`INSERT INTO revocation_lists (sha256, alg, issuer, issued_on, body)
		 VALUES ($1, 'SHA-256', $2, $3, $4) ON CONFLICT (sha256) DO NOTHING`,
		h[:], crl.Issuer.String(), crl.ThisUpdate.UTC(), der)
	if err != nil {
		return [32]byte{}, fmt.Errorf("auth: store revocation list: %w", err)
	}
	return h, nil
}

// listDB is a database or a transaction.
type listDB interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// notAPart refuses crl with ErrListPart when it names a distribution point and the list held of its authority and
// key is of another one, or of none, for a kind of certificate that both speak of. A list that is stored already is
// not judged again.
//
// limit: the authority is told by its name and key identifier, as the signature cannot be checked without its
// certificate; newestFor judges the same again with the signatures checked.
func notAPart(ctx context.Context, db listDB, hash [32]byte, crl *x509.RevocationList) error {
	at, kinds, err := scopeOf(crl)
	if err != nil || at == "" {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT sha256, body FROM revocation_lists WHERE issuer = $1 ORDER BY issued_on DESC`,
		crl.Issuer.String())
	if err != nil {
		return fmt.Errorf("%w: query: %w", ErrListStore, err)
	}
	defer rows.Close()
	var all []pointed
	for rows.Next() {
		var h, body []byte
		if err := rows.Scan(&h, &body); err != nil {
			return fmt.Errorf("%w: scan: %w", ErrListStore, err)
		}
		if bytes.Equal(h, hash[:]) {
			return nil
		}
		held, err := x509.ParseRevocationList(body)
		if err != nil || !bytes.Equal(held.AuthorityKeyId, crl.AuthorityKeyId) {
			continue
		}
		if p, k, err := scopeOf(held); err == nil {
			all = append(all, pointed{p, k})
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: read: %w", ErrListStore, err)
	}
	for _, kind := range []covers{coversUsers, coversAuthorities} {
		if kinds&kind == 0 {
			continue
		}
		var points []string
		for _, l := range all {
			if l.kinds&kind != 0 && (len(points) == 0 || points[len(points)-1] != "") {
				points = append(points, l.point)
			}
		}
		if len(points) > 0 && points[counted(points)] != at {
			return ErrListPart
		}
	}
	return nil
}

// pointed is what the rule for split lists needs of one list.
type pointed struct {
	point string
	kinds covers
}

// Newest returns the most recently issued list for issuer whose signature
// checks against issuer's key, for the certificates of officers.
func (r *RevocationLists) Newest(ctx context.Context, issuer *x509.Certificate) ([32]byte, *x509.RevocationList, error) {
	return r.NewestAt(ctx, issuer, lastTime)
}

// NewestForAuthorities is Newest for the certificates of authorities that issuer issued.
func (r *RevocationLists) NewestForAuthorities(ctx context.Context, issuer *x509.Certificate) ([32]byte, *x509.RevocationList, error) {
	return r.newestFor(ctx, issuer, lastTime, coversAuthorities)
}

// lastTime is after every time of issue.
var lastTime = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// NewestAt is Newest limited to lists issued (ThisUpdate) at or before at.
func (r *RevocationLists) NewestAt(ctx context.Context, issuer *x509.Certificate, at time.Time) ([32]byte, *x509.RevocationList, error) {
	return r.newestFor(ctx, issuer, at, coversUsers)
}

// newestFor is NewestAt for one kind of certificate. A list of the other kind only is never returned.
func (r *RevocationLists) newestFor(ctx context.Context, issuer *x509.Certificate, at time.Time, kind covers) ([32]byte, *x509.RevocationList, error) {
	if x := r.extra; x != nil && !x.ThisUpdate.After(at) && x.CheckSignatureFrom(issuer) == nil {
		if _, kinds, err := scopeOf(x); err == nil && kinds&kind != 0 {
			return sha256.Sum256(x.Raw), x, nil
		}
	}
	// The lists of this issuer, newest first, up to the first that names no distribution point.
	var hashes [][32]byte
	var lists []*x509.RevocationList
	var points []string
	// take adds one list and tells whether no older one is needed.
	take := func(hash [32]byte, crl *x509.RevocationList, p string) bool {
		hashes, lists, points = append(hashes, hash), append(lists, crl), append(points, p)
		return p == ""
	}
	newest := func() ([32]byte, *x509.RevocationList, error) {
		if len(lists) == 0 {
			return [32]byte{}, nil, ErrNoRevocationList
		}
		i := counted(points)
		return hashes[i], lists[i], nil
	}
	if h := r.held; h != nil {
		name := issuer.Subject.String()
		for _, l := range h.lists {
			if l.issuer == name && l.kinds&kind != 0 && !l.issuedOn.After(at) && h.signedBy(l, issuer) && take(l.hash, l.crl, point(l.crl)) {
				break
			}
		}
		return newest()
	}
	rows, err := r.reader().QueryContext(ctx,
		`SELECT sha256, body FROM revocation_lists WHERE issuer = $1 AND issued_on <= $2 ORDER BY issued_on DESC`,
		issuer.Subject.String(), at.UTC())
	if err != nil {
		return [32]byte{}, nil, fmt.Errorf("%w: query: %w", ErrListStore, err)
	}
	defer rows.Close()
	// limit: scans every list for this issuer name until one verifies, so forged lists with the same name cost a
	// read; and an authority whose lists name a distribution point costs a read of all its lists. Upgrade by
	// keeping the issuer key and the point in columns.
	for rows.Next() {
		var h, body []byte
		if err := rows.Scan(&h, &body); err != nil {
			return [32]byte{}, nil, fmt.Errorf("%w: scan: %w", ErrListStore, err)
		}
		crl, err := x509.ParseRevocationList(body)
		if err != nil {
			continue
		}
		p, kinds, err := scopeOf(crl)
		if err != nil || kinds&kind == 0 || crl.CheckSignatureFrom(issuer) != nil {
			continue
		}
		var hash [32]byte
		copy(hash[:], h)
		if take(hash, crl, p) {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return [32]byte{}, nil, fmt.Errorf("%w: read: %w", ErrListStore, err)
	}
	return newest()
}

// Get returns the stored list with this SHA-256.
func (r *RevocationLists) Get(ctx context.Context, hash [32]byte) (*x509.RevocationList, error) {
	if h := r.held; h != nil {
		if crl, ok := h.byHash[hash]; ok {
			return crl, nil
		}
		return nil, fmt.Errorf("auth: get revocation list: %w", sql.ErrNoRows)
	}
	var body []byte
	if err := r.reader().QueryRowContext(ctx, `SELECT body FROM revocation_lists WHERE sha256 = $1`, hash[:]).Scan(&body); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("auth: get revocation list: %w", err)
		}
		return nil, fmt.Errorf("%w: get: %w", ErrListStore, err)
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

// CheckSignature verifies one ledger signature as it stood at receivedAt, the time of saving: the chain, the
// registered certificate, a stored revocation list from the signer's issuer, and the signature over msg.
// A refusal wraps ErrSigner. When no list of the issuer was current at receivedAt, or the signature names a list
// that is not stored, the other checks are still made, with the newest list held, and the error then wraps
// ErrNoCurrentList instead.
func CheckSignature(ctx context.Context, lists *RevocationLists, s ledger.Signature, msg []byte, roots *x509.CertPool, registered [32]byte, receivedAt time.Time) error {
	err := checkSignature(ctx, lists, s, msg, roots, registered, receivedAt, true)
	if err != nil && !errors.Is(err, ErrNoCurrentList) {
		return fmt.Errorf("%w: %w", ErrSigner, err)
	}
	return err
}

// CheckStoredSignature is CheckSignature for a signature that was accepted when its block was stored (SDS §8):
// the same tests as at the time of saving, with the newest list then issued. The lists the block itself names are
// not looked at: they were judged at receipt, and a block marked late may name one this server never held.
func CheckStoredSignature(ctx context.Context, lists *RevocationLists, s ledger.Signature, msg []byte, roots *x509.CertPool, registered [32]byte, savedAt time.Time) error {
	err := checkSignature(ctx, lists, s, msg, roots, registered, savedAt, false)
	if err != nil && !errors.Is(err, ErrNoCurrentList) {
		return fmt.Errorf("%w: %w", ErrSigner, err)
	}
	return err
}

// parseChain reads the certificates a signature carries.
func parseChain(s ledger.Signature) ([]*x509.Certificate, error) {
	chain := make([]*x509.Certificate, 0, len(s.Certs))
	for _, c := range s.Certs {
		der, err := base64.StdEncoding.DecodeString(c)
		if err != nil {
			return nil, fmt.Errorf("auth: decode certificate: %w", err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("auth: parse certificate: %w", err)
		}
		chain = append(chain, cert)
	}
	return chain, nil
}

// signerPath is the verified path of the signing certificate at time at: the certificate and its issuer first.
func signerPath(chain []*x509.Certificate, roots *x509.CertPool, registered [32]byte, at time.Time) ([]*x509.Certificate, error) {
	path, err := verifiedChain(chain, roots, registered, at)
	if err == nil && len(path) < 2 {
		err = errNoIssuer
	}
	return path, err
}

func checkSignature(ctx context.Context, lists *RevocationLists, s ledger.Signature, msg []byte, roots *x509.CertPool, registered [32]byte, receivedAt time.Time, named bool) error {
	chain, err := parseChain(s)
	if err != nil {
		return err
	}
	path, err := signerPath(chain, roots, registered, receivedAt)
	if err != nil {
		return err
	}
	leaf, issuer := path[0], path[1]

	// The newest list issued by then decides, whichever list the block names.
	var notCurrent error
	_, crl, err := lists.newestFor(ctx, issuer, receivedAt, kindOf(leaf))
	switch {
	case errors.Is(err, ErrNoRevocationList):
		notCurrent = err
	case err != nil:
		return err
	case !crl.NextUpdate.IsZero() && crl.NextUpdate.Before(receivedAt):
		notCurrent = ErrStaleRevocationList
	}
	// With no current list here, the block may name a newer one that this server does not hold.
	if notCurrent == nil && named {
		err := checkNamedLists(ctx, lists, s.CRLs, leaf, issuer, receivedAt)
		switch {
		case errors.Is(err, errListNotHeld):
			notCurrent = err
		case err != nil:
			return err
		}
	}
	sig, err := base64.StdEncoding.DecodeString(s.Sig)
	if err != nil {
		return fmt.Errorf("auth: decode signature: %w", err)
	}
	if err := VerifySignature(leaf, msg, sig); err != nil {
		return err
	}
	if lists.saved { // a saved block: the list it names says who was withdrawn, not one loaded since
		used, err := lists.namedList(ctx, s.CRLs, leaf, issuer, receivedAt)
		if err != nil {
			return err
		}
		if used != nil {
			crl = used
			// Nor does one loaded since, already run out at saving, make the list then used out of date.
			if errors.Is(notCurrent, ErrStaleRevocationList) && (used.NextUpdate.IsZero() || !used.NextUpdate.Before(receivedAt)) {
				notCurrent = nil
			}
		}
	}
	// Last of the refusals: ErrRevoked then says that the signature is good in every other way (REVIEW.md D-62).
	if crl != nil {
		if err := CheckNotRevoked(leaf, issuer, crl, receivedAt); err != nil {
			return err
		}
	}
	// A saved block names no list of the authorities above the issuer: what they cancel is judged only when new.
	if !lists.saved {
		switch err := authoritiesStand(ctx, lists, path[1:], receivedAt); {
		case errors.Is(err, ErrNoRevocationList):
			notCurrent = err
		case err != nil:
			return err
		}
	}
	if notCurrent != nil {
		return fmt.Errorf("%w: %w", ErrNoCurrentList, notCurrent)
	}
	return nil
}

// authoritiesStand refuses the path above a signer when the certificate of one authority in it is cancelled, at
// or before at, by a list of the authority above it. path is the authorities, the one that issued the signer's
// certificate first and the root last. Where the only list held of the authority above is for officers'
// certificates, the authority cannot be judged: the error then wraps ErrNoRevocationList, and nothing is revoked.
//
// limit: where no list of an authority is held, a cancellation by it is not noticed. Nobody is refused for that:
// a site need not have the lists of the root. The servers warn of it (crlfolder), and cms-verify notes it.
func authoritiesStand(ctx context.Context, lists *RevocationLists, path []*x509.Certificate, at time.Time) error {
	var unjudged error
	for i := 0; i+1 < len(path); i++ {
		_, crl, err := lists.newestFor(ctx, path[i+1], at, kindOf(path[i]))
		if errors.Is(err, ErrNoRevocationList) {
			_, _, other := lists.newestFor(ctx, path[i+1], at, coversAll&^kindOf(path[i]))
			switch {
			case errors.Is(other, ErrNoRevocationList):
			case other != nil:
				return other
			default:
				unjudged = fmt.Errorf("no list for the certificate of the authority %s: %w", path[i].Subject, err)
			}
			continue
		}
		if err == nil {
			err = CheckNotRevoked(path[i], path[i+1], crl, at)
		}
		if err != nil {
			return fmt.Errorf("the certificate of the authority %s: %w", path[i].Subject, err)
		}
	}
	return unjudged
}

// namedList is the newest stored list of issuer for cert among those that names gives, issued by at, or nil: a block saved
// without a current list may name none that is held here, and is then judged by the lists held.
func (r *RevocationLists) namedList(ctx context.Context, names []string, cert, issuer *x509.Certificate, at time.Time) (*x509.RevocationList, error) {
	var newest *x509.RevocationList
	for _, name := range names {
		raw, err := hex.DecodeString(name)
		if err != nil || len(raw) != sha256.Size {
			continue // checkNamedLists judges the names; this only reads them
		}
		crl, err := r.Get(ctx, [32]byte(raw))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if bytes.Equal(crl.RawIssuer, issuer.RawSubject) && !crl.ThisUpdate.After(at) && crl.CheckSignatureFrom(issuer) == nil &&
			ForCertificate(crl, cert) && (newest == nil || crl.ThisUpdate.After(newest.ThisUpdate)) {
			newest = crl
		}
	}
	return newest, nil
}

// checkNamedLists refuses names unless every one is a stored list and one is a list of issuer for cert, issued by at.
// When a name is a fingerprint of no stored list it gives errListNotHeld, after every name has been looked at.
func checkNamedLists(ctx context.Context, lists *RevocationLists, names []string, cert, issuer *x509.Certificate, at time.Time) error {
	named, notHeld := false, false
	for _, hexHash := range names {
		raw, err := hex.DecodeString(hexHash)
		if err != nil || len(raw) != sha256.Size {
			return fmt.Errorf("auth: bad revocation list hash %q", hexHash)
		}
		var h [32]byte
		copy(h[:], raw)
		crl, err := lists.Get(ctx, h)
		if errors.Is(err, sql.ErrNoRows) {
			notHeld = true
			continue
		}
		if err != nil {
			return err
		}
		if bytes.Equal(crl.RawIssuer, issuer.RawSubject) && !crl.ThisUpdate.After(at) && crl.CheckSignatureFrom(issuer) == nil &&
			ForCertificate(crl, cert) {
			named = true
		}
	}
	switch {
	case notHeld:
		return errListNotHeld
	case !named:
		return ErrNoRevocationList
	}
	return nil
}

// CheckEnded looks, at the later time at, at the certificate of a signature that passed CheckSignature at
// savedAt (SDS §3.6). ended is true when it has expired, or the newest stored list withdraws it, since savedAt.
// A certificate that the newest list withdraws at or before savedAt is refused (ErrSigner, ErrRevoked), even
// though that list was issued after savedAt.
func CheckEnded(ctx context.Context, lists *RevocationLists, s ledger.Signature, roots *x509.CertPool, savedAt, at time.Time) (ended bool, err error) {
	chain, err := parseChain(s)
	if err != nil {
		return false, err
	}
	if len(chain) == 0 {
		return false, fmt.Errorf("%w: no certificate", ErrSigner)
	}
	// CheckSignature has compared the certificate with the registered one.
	path, err := signerPath(chain, roots, sha256.Sum256(chain[0].Raw), savedAt)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrSigner, err)
	}
	leaf := path[0]
	ended = leaf.NotAfter.Before(at)
	// The signer's certificate, and each authority's above it, by the newest list of the one above.
	for i := 0; i+1 < len(path); i++ {
		cert, issuer := path[i], path[i+1]
		_, crl, err := lists.newestFor(ctx, issuer, lastTime, kindOf(cert))
		if errors.Is(err, ErrNoRevocationList) {
			continue // for the signer, CheckSignature has already said that no list was current
		}
		if err != nil {
			return false, err
		}
		if err := CheckNotRevoked(cert, issuer, crl, savedAt); err != nil {
			return false, fmt.Errorf("%w: %w", ErrSigner, err)
		}
		switch err := CheckNotRevoked(cert, issuer, crl, at); {
		case errors.Is(err, ErrRevoked):
			ended = true
		case err != nil:
			return false, err
		}
	}
	return ended, nil
}
