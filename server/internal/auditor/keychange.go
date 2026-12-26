package auditor

// The change of this server's signing key (F6.21, ADR-049). The new private key is made here and never leaves this
// server. It counts only after a block that an Auditor and then the Lab Manager sign, made here as the texts of a
// maintenance window are. Which key counts for which record is read from those blocks.

import (
	"context"
	"crypto/ecdsa"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// errNoKey means that the key that counts is not on this server: it was lost or stolen, and the change to the new
// one is not yet signed. Nothing is signed until it is; blocks are stored and wait for their receipts.
var errNoKey = errors.New("auditor: the signing key that counts is not on this server: sign the change of key")

// maxWaiting bounds the records that a change after a loss names one by one.
//
// limit: more than this wait only if receipts stopped for a long time; release the holds first.
const maxWaiting = 10_000

// trusted is the key that the changes of key are followed from: the oldest that the configuration names.
func (a *Auditor) trusted() *ecdsa.PublicKey {
	switch {
	case a.OldKey != nil:
		return a.OldKey.Public()
	case a.OldPublic != nil:
		return a.OldPublic
	}
	return a.key.Public()
}

// keys reads which key counts for what, from this server's own blocks. more are changes about to be stored.
func (a *Auditor) keys(ctx context.Context, q querier, more ...ledger.KeyChange) (ledger.Keys, error) {
	changes, err := ledger.ReadKeyChanges(ctx, q, ledger.AuditorKeys)
	if err == nil {
		var keys ledger.Keys
		if keys, err = ledger.KeysFrom(a.trusted(), append(changes, more...), true); err == nil {
			return keys, nil
		}
	}
	return ledger.Keys{}, fmt.Errorf("auditor: %w", err)
}

// private is the private half of public, or nil when this server does not have it.
func (a *Auditor) private(public *ecdsa.PublicKey) *Key {
	for _, k := range []*Key{a.key, a.OldKey} {
		if k != nil && k.Public().Equal(public) {
			return k
		}
	}
	return nil
}

// signer is the key that signs now.
func (a *Auditor) signer(ctx context.Context) (*Key, error) {
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	if k := a.private(keys.Last()); k != nil {
		return k, nil
	}
	return nil, errNoKey
}

// ownChange tells whether a change of key replaces the key that counts by one that this server's configuration
// names. A block from the main server can bring in no other key.
func (a *Auditor) ownChange(keys ledger.Keys, c ledger.KeyChange) error {
	used := c.New.Equal(a.trusted()) && len(keys.Changes()) > 0
	for _, earlier := range keys.Changes() {
		used = used || c.New.Equal(earlier.Old) || c.New.Equal(earlier.New)
	}
	mine := c.New.Equal(a.key.Public()) || a.private(c.New) != nil || a.OldPublic != nil && c.New.Equal(a.OldPublic)
	if used || !mine || !c.Old.Equal(keys.Last()) {
		return errors.New("the change of key does not bring in a new key of this server after the one that counts")
	}
	return nil
}

// CheckKeys is called before the server starts: the newest receipt must be of the key that the configuration and
// the stored changes give for it. Without the old key in the configuration, a restored database would be signed on
// with another key and its receipts not be known.
func (a *Auditor) CheckKeys(ctx context.Context) error {
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return err
	}
	var n int64
	if err := a.conn.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM public.receipts`).Scan(&n); err != nil {
		return fmt.Errorf("auditor: read the newest receipt: %w", err)
	}
	if n == 0 {
		return nil
	}
	r, err := storedReceipt(ctx, a.conn, n)
	if err != nil {
		return fmt.Errorf("auditor: read the newest receipt: %w", err)
	}
	if err := r.Verify(keys.At(n)); err != nil {
		return fmt.Errorf("auditor: the receipt of block %d is not of a key that the configuration names: give the earlier "+
			"key in old_signing_key or old_public_key: %w", n, err)
	}
	return nil
}

// unreceipted returns the number of the newest receipted block, and the blocks before it that have no receipt.
func unreceipted(ctx context.Context, q reader) (newest int64, waiting []int64, err error) {
	if err := q.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM public.receipts`).Scan(&newest); err != nil {
		return 0, nil, fmt.Errorf("auditor: read the newest receipt: %w", err)
	}
	err = each(ctx, q, func(rows *sql.Rows) error {
		var n int64
		err := rows.Scan(&n)
		waiting = append(waiting, n)
		return err
	}, `SELECT b.n FROM public.blocks b WHERE b.n < $1 AND NOT EXISTS (SELECT 1 FROM public.receipts r WHERE r.n = b.n)
		ORDER BY b.n`, newest)
	if err != nil {
		return 0, nil, fmt.Errorf("auditor: read the records that wait: %w", err)
	}
	return newest, waiting, nil
}

// ProposeKeyChange makes the text of the change to the new key, for the Auditor by to sign first. A new proposal
// takes the place of an earlier one.
func (a *Auditor) ProposeKeyChange(ctx context.Context, by, reason string) ([]byte, error) {
	u, err := a.officer(ctx, a.conn, by, auth.Auditor)
	if err != nil {
		return nil, err
	}
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	old, next := keys.Last(), a.key.Public()
	if err := a.ownChange(keys, ledger.KeyChange{Old: old, New: next}); err != nil {
		return nil, refusedf("there is no new key: make one with \"cms-auditor new-key\" and name it in signing_key")
	}
	newest, waiting, err := unreceipted(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	var from int64
	private := a.private(old)
	switch reason {
	case ledger.KeyPlanned:
		if private == nil {
			return nil, refusedf("a planned change needs the old key, in old_signing_key, to sign the new one")
		}
		if err := noneWaits(ctx, a.conn); err != nil {
			return nil, err
		}
		waiting = nil
	case ledger.KeyLost, ledger.KeyStolen:
		if private != nil {
			return nil, refusedf("take the old private key out of the configuration first: give its public half in old_public_key")
		}
		from = newest + 1
		if len(waiting) > maxWaiting {
			return nil, refusedf("%d records wait for receipts: release the holds first", len(waiting))
		}
	default:
		return nil, refusedf("the reason is planned, lost or stolen")
	}
	data, cross, err := ledger.KeyChangeData(old, next, reason, from, waiting)
	if err != nil {
		return nil, fmt.Errorf("auditor: change of key: %w", err)
	}
	if reason == ledger.KeyPlanned {
		sig, err := private.sign(cross)
		if err != nil {
			return nil, fmt.Errorf("auditor: change of key: %w", err)
		}
		data["old_sig"] = base64.StdEncoding.EncodeToString(sig)
	}
	_, content, err := a.prepare(ctx, a.conn, subject{}, ledger.ActionKeyChanged, string(u.UserID), string(u.Role), data)
	return content, err
}

// noneWaits refuses while any record has no receipt. After a planned change the old private key is destroyed, and a
// record of the old key that a hold kept waiting would then never get one.
func noneWaits(ctx context.Context, q reader) error {
	var waits bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks b
		WHERE NOT EXISTS (SELECT 1 FROM public.receipts r WHERE r.n = b.n))`).Scan(&waits); err != nil {
		return fmt.Errorf("auditor: read the records that wait: %w", err)
	}
	if waits {
		return refusedf("Records wait for their receipts. Release the holds first, then prepare the change.")
	}
	return nil
}

// stands tells whether a proposal still says what is so: the key it replaces, the new key of this server, after a
// loss the first record and those that wait, and for a planned change that no record waits.
func (a *Auditor) stands(ctx context.Context, q reader, p prepared) (ledger.KeyChange, error) {
	c, err := ledger.ReadKeyContent(p.content)
	if err != nil {
		return c, fmt.Errorf("auditor: %w", err)
	}
	keys, err := a.keys(ctx, q)
	if err != nil {
		return c, err
	}
	stale := refusedf("the records or the keys have changed since this was prepared; prepare it again")
	if a.ownChange(keys, c) != nil || !c.New.Equal(a.key.Public()) {
		return c, stale
	}
	if c.Reason == ledger.KeyPlanned {
		if err := noneWaits(ctx, q); err != nil {
			return c, err
		}
	} else {
		newest, waiting, err := unreceipted(ctx, q)
		if err != nil {
			return c, err
		}
		if c.From != newest+1 || !slices.Equal(c.Waiting, waiting) || a.private(c.Old) != nil {
			return c, stale
		}
	}
	return c, nil
}

// changeStands refuses a change of key that arrives as a block although what it says is no longer so. A change that
// was not made here (the database was restored from a backup) has no proposal to go by: check 4 judged it.
func (a *Auditor) changeStands(ctx context.Context, q reader, e ledger.Envelope) error {
	p, err := a.madeHere(ctx, q, e)
	var unknown *Refusal
	if errors.As(err, &unknown) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = a.stands(ctx, q, p)
	if errors.Is(err, ErrRefused) {
		return &Refusal{Check: 5, Err: err}
	}
	return err
}

// proposal is the newest proposal that still stands and has not arrived as a block.
func (a *Auditor) proposal(ctx context.Context) (p prepared, c ledger.KeyChange, found bool, err error) {
	p, found, err = a.readPrepared(ctx, a.conn, `action = $1 AND NOT EXISTS (SELECT 1 FROM public.blocks b
		WHERE b.action_id = prepared.action_id)`, ledger.ActionKeyChanged)
	if err != nil || !found {
		return p, c, false, err
	}
	c, err = a.stands(ctx, a.conn, p)
	if errors.Is(err, ErrRefused) {
		return p, c, false, nil
	}
	if err != nil {
		return p, c, false, err
	}
	err = a.signersStand(ctx, a.conn, p)
	if errors.Is(err, ErrRefused) {
		return p, c, false, nil
	}
	return p, c, err == nil, err
}

// signKeyChange takes the next signature of a change of key: an Auditor's, then the Lab Manager's.
func (a *Auditor) signKeyChange(ctx context.Context, p prepared, s ledger.Signature) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: sign the change of key: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	newest, _, err := a.readPrepared(ctx, tx, `action = $1`, ledger.ActionKeyChanged)
	if err != nil {
		return err
	}
	may := func() error {
		_, err := a.stands(ctx, tx, p)
		return err
	}
	if err := a.takeSignature(ctx, tx, p, newest, s, may); err != nil {
		return err
	}
	return tx.Commit()
}

// KeyChangeBlock is the change of key that both have signed and that has not arrived as a block, or nil.
func (a *Auditor) KeyChangeBlock(ctx context.Context) (*ledger.Signed, error) {
	p, _, found, err := a.proposal(ctx)
	if err != nil || !found || !p.complete() {
		return nil, err
	}
	return &ledger.Signed{Content: p.content, Signatures: p.signatures}, nil
}

// keyProposal is what the two servers' pages are told of the change that waits.
type keyProposal struct {
	Reason  string   `json:"reason"`
	OldKey  string   `json:"old_fingerprint"`
	NewKey  string   `json:"new_fingerprint"`
	From    int64    `json:"from"`
	Signers []string `json:"signers"`
	Content []byte   `json:"content,omitempty"`
}

// waitingKeyChange is nil when nobody has signed a proposal that stands. Content is there for the Lab Manager once
// the Auditor has signed.
func (a *Auditor) waitingKeyChange(ctx context.Context) (*keyProposal, error) {
	p, c, found, err := a.proposal(ctx)
	if err != nil || !found || len(p.signatures) == 0 {
		return nil, err
	}
	out := &keyProposal{Reason: c.Reason, OldKey: ledger.Fingerprint(c.Old), NewKey: ledger.Fingerprint(c.New), From: c.From,
		Signers: a.signersOfWindow(p)}
	if !p.complete() {
		out.Content = p.content
	}
	return out, nil
}
