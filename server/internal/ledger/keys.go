package ledger

// The Auditor server's signing keys over the years (F6.21, ADR-049). A new key becomes known only by a block of
// the ledger that an Auditor and the Lab Manager sign. Every program that checks a signature of the Auditor reads
// these blocks and takes the key that counted at the record number.

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ActionKeyChanged is the action of the block that brings in a new key.
const ActionKeyChanged = "auditor.key_changed"

// Why a key is changed.
const (
	KeyPlanned = "planned"
	KeyLost    = "lost"
	KeyStolen  = "stolen"
)

var (
	// ErrNewKeyNeeded means that the trusted key was lost or stolen, so it cannot vouch for the one after it: the
	// new key must be given to the program.
	ErrNewKeyNeeded = errors.New("ledger: the Auditor's key was replaced after a loss or theft: the new key must be installed")
	// ErrUnknownKey means that the trusted key is in none of the changes.
	ErrUnknownKey = errors.New("ledger: the Auditor's key that is installed is not one that the changes of key name")
)

// KeyChange is one change of key.
type KeyChange struct {
	N      int64     // the number of the block
	Time   time.Time // when the block was saved
	Reason string
	// From is the first record that the new key counts for; 0 means from N. Only a lost or stolen key has one, and
	// Waiting: the records before From that had no receipt then, which the new key counts for too.
	From    int64
	Waiting []int64
	Old     *ecdsa.PublicKey
	New     *ecdsa.PublicKey
}

func (c KeyChange) first() int64 {
	if c.From > 0 {
		return c.From
	}
	return c.N
}

// Keys is which key counted when.
type Keys struct {
	first   *ecdsa.PublicKey
	changes []KeyChange
}

// KeysFrom follows the changes, in ledger order, from the key that a program trusts. Back to earlier keys the
// officers' signatures are enough. Forward, a lost or stolen key is followed only with trustLost: by the servers,
// which read the block from their own ledger.
func KeysFrom(trusted *ecdsa.PublicKey, changes []KeyChange, trustLost bool) (Keys, error) {
	if len(changes) == 0 {
		return Keys{first: trusted}, nil
	}
	after := -1 // the first change that replaces the trusted key or a later one
	if trusted.Equal(changes[0].Old) {
		after = 0
	}
	for i, c := range changes {
		if i > 0 && !c.Old.Equal(changes[i-1].New) {
			return Keys{}, fmt.Errorf("ledger: the change of key in block %d does not replace the key before it", c.N)
		}
		if trusted.Equal(c.New) {
			after = i + 1
		}
	}
	if after < 0 {
		return Keys{}, ErrUnknownKey
	}
	for _, c := range changes[after:] {
		if !trustLost && c.Reason != KeyPlanned {
			return Keys{}, ErrNewKeyNeeded
		}
	}
	return Keys{first: changes[0].Old, changes: changes}, nil
}

// At is the key that counts for record number n: the only one whose receipt of it is taken.
func (k Keys) At(n int64) *ecdsa.PublicKey {
	for _, c := range slices.Backward(k.changes) {
		if n >= c.first() || slices.Contains(c.Waiting, n) {
			return c.New
		}
	}
	if len(k.changes) > 0 {
		return k.changes[0].Old
	}
	return k.first
}

// Last is the newest key.
func (k Keys) Last() *ecdsa.PublicKey {
	if len(k.changes) > 0 {
		return k.changes[len(k.changes)-1].New
	}
	return k.first
}

// Changes are the changes of key, in ledger order.
func (k Keys) Changes() []KeyChange { return k.changes }

// Signed tells whether sig is the signature over msg of the key that counts at record number n, or of an earlier
// one that had not yet been replaced at t, the time that msg states. It is for what is not a receipt: a
// checkpoint, a signed answer, a hold.placed block. Whoever holds an old key can still put an old time on such a
// text (ADR-049).
func (k Keys) Signed(msg, sig []byte, n int64, t time.Time) bool {
	if VerifyECDSA(k.At(n), msg, sig) {
		return true
	}
	for _, c := range slices.Backward(k.changes) {
		if t.After(c.Time) {
			break
		}
		if VerifyECDSA(c.Old, msg, sig) {
			return true
		}
	}
	return false
}

// KeyRange is one key and the records it counts for.
type KeyRange struct {
	Fingerprint string     `json:"fingerprint"`      // SHA-256 of the public key, as cms-verify takes it
	From        int64      `json:"from"`             // the first record
	Until       int64      `json:"until,omitempty"`  // the last; 0 for the key that counts now
	Reason      string     `json:"reason,omitempty"` // why the key before it was replaced
	Since       *time.Time `json:"since,omitempty"`
	Block       int64      `json:"block,omitempty"` // the block of the change
}

// Ranges lists the keys, the first first.
func (k Keys) Ranges() []KeyRange {
	out := []KeyRange{{Fingerprint: Fingerprint(k.At(0)), From: 1}}
	for _, c := range k.changes {
		out[len(out)-1].Until = c.first() - 1
		out = append(out, KeyRange{Fingerprint: Fingerprint(c.New), From: c.first(), Reason: c.Reason, Since: &c.Time, Block: c.N})
	}
	return out
}

// Fingerprint is the SHA-256 of a public key as cms-verify takes it.
func Fingerprint(public *ecdsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "" // a P-256 key always marshals
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// SignedBy is Signed for the signature of a block, as on hold.placed.
func (k Keys) SignedBy(content []byte, s Signature, n int64) bool {
	var said struct {
		Time time.Time `json:"time"`
	}
	raw, err := base64.StdEncoding.DecodeString(s.Sig)
	return err == nil && json.Unmarshal(content, &said) == nil && k.Signed(content, raw, n, said.Time)
}

// KeyChangeData is the data of a change of key, and the text that the old key signs in a planned change (the data
// takes it as "old_sig").
func KeyChangeData(old, new *ecdsa.PublicKey, reason string, from int64, waiting []int64) (data map[string]any,
	signedByOld []byte, err error) {
	oldDER, err := x509.MarshalPKIXPublicKey(old)
	if err != nil {
		return nil, nil, fmt.Errorf("ledger: old key: %w", err)
	}
	newDER, err := x509.MarshalPKIXPublicKey(new)
	if err != nil {
		return nil, nil, fmt.Errorf("ledger: new key: %w", err)
	}
	list := []any{}
	for _, n := range waiting {
		list = append(list, n)
	}
	data = map[string]any{"old_key": base64.StdEncoding.EncodeToString(oldDER),
		"new_key": base64.StdEncoding.EncodeToString(newDER), "reason": reason, "from": from, "waiting": list}
	signedByOld, err = crossText(data["old_key"].(string), data["new_key"].(string), reason)
	return data, signedByOld, err
}

func crossText(old, new, reason string) ([]byte, error) {
	raw, err := json.Marshal(map[string]string{"kind": "auditor key change", "old_key": old, "new_key": new, "reason": reason})
	if err != nil {
		return nil, fmt.Errorf("ledger: change of key: %w", err)
	}
	return Canonical(raw)
}

func publicKey(text string) (*ecdsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("not an ECDSA key")
	}
	return key, nil
}

// ReadKeyContent reads the signed content of a change of key and checks its form, and in a planned change the old
// key's signature. It does not check the officers' signatures: each program does that where it has the block.
func ReadKeyContent(content []byte) (KeyChange, error) {
	var c struct {
		Action string `json:"action"`
		Case   string `json:"case"`
		Data   struct {
			Old     string  `json:"old_key"`
			New     string  `json:"new_key"`
			Reason  string  `json:"reason"`
			From    int64   `json:"from"`
			Waiting []int64 `json:"waiting"`
			OldSig  []byte  `json:"old_sig"`
		} `json:"data"`
	}
	fail := func(err error) (KeyChange, error) { return KeyChange{}, fmt.Errorf("ledger: change of key: %w", err) }
	if err := json.Unmarshal(content, &c); err != nil {
		return fail(err)
	}
	if c.Action != ActionKeyChanged || c.Case != "" {
		return fail(errors.New("this is no change of key"))
	}
	d := c.Data
	out := KeyChange{Reason: d.Reason, From: d.From, Waiting: d.Waiting}
	var err error
	if out.Old, err = publicKey(d.Old); err != nil {
		return fail(fmt.Errorf("old key: %w", err))
	}
	if out.New, err = publicKey(d.New); err != nil {
		return fail(fmt.Errorf("new key: %w", err))
	}
	if out.Old.Equal(out.New) {
		return fail(errors.New("the new key is the old one"))
	}
	switch d.Reason {
	case KeyPlanned:
		cross, err := crossText(d.Old, d.New, d.Reason)
		if err != nil {
			return fail(err)
		}
		if d.From != 0 || len(d.Waiting) != 0 || !VerifyECDSA(out.Old, cross, d.OldSig) {
			return fail(errors.New("a planned change must be signed by the old key"))
		}
	case KeyLost, KeyStolen:
		if d.From < 1 || slices.ContainsFunc(d.Waiting, func(n int64) bool { return n < 1 || n >= d.From }) {
			return fail(errors.New("the first record of the new key is not stated"))
		}
	default:
		return fail(fmt.Errorf("%q is no reason", d.Reason))
	}
	return out, nil
}

// ReadKeyChange is ReadKeyContent of a stored block, which must carry two signatures of different persons.
func ReadKeyChange(envelope []byte) (KeyChange, error) {
	e, err := ParseEnvelope(envelope)
	if err != nil {
		return KeyChange{}, err
	}
	c, err := ReadKeyContent(e.Content)
	if err != nil {
		return KeyChange{}, fmt.Errorf("block %d: %w", e.N, err)
	}
	if len(e.Signatures) != 2 || e.Signatures[0].By == e.Signatures[1].By || c.From > e.N {
		return KeyChange{}, fmt.Errorf("ledger: block %d: a change of key needs the signatures of two persons", e.N)
	}
	c.N, c.Time = e.N, e.SavedAt
	return c, nil
}

// The changes of key in each table of blocks: the main server's ledger and the Auditor's copy. An envelope is
// canonical JSON, so these bytes stand in every such block.
//
// limit: every block of no case is looked at (found by the unique index of case_ref), a few for each user and
// hold. An index on the envelope would tie its column's type, which the checks must be able to find changed. A
// system with very many users would keep the numbers of the change blocks in a table.
const selectKeyChanges = ` WHERE case_ref IS NULL AND position('"content":{"action":"auditor.key_changed"'::bytea in envelope) > 0 ORDER BY n`

// The two tables of blocks.
const (
	MainKeys    = `SELECT envelope FROM public.ledger_blocks` + selectKeyChanges
	AuditorKeys = `SELECT envelope FROM public.blocks` + selectKeyChanges
)

type rowsQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// ReadKeyChanges reads the changes of key with query, which is MainKeys or AuditorKeys.
func ReadKeyChanges(ctx context.Context, q rowsQuerier, query string) ([]KeyChange, error) {
	fail := func(err error) ([]KeyChange, error) {
		return nil, fmt.Errorf("ledger: read the changes of key: %w", err)
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return fail(err)
	}
	defer rows.Close()
	var out []KeyChange
	for rows.Next() {
		var envelope []byte
		if err := rows.Scan(&envelope); err != nil {
			return fail(err)
		}
		c, err := ReadKeyChange(envelope)
		if err != nil {
			return fail(err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	return out, nil
}
