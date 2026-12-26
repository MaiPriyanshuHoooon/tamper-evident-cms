package courtpkg

// The changes of the Auditor's key in a court package (F6.21, ADR-049): each change block with the Auditor's
// receipt of it, so that the offline verifier can tell which key signed what. A package holds none until a key
// has been changed.

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// KeyName, KeyReceiptName and KeyReceiptSigName name the parts of the change saved as block n.
func KeyName(n int64) string           { return fmt.Sprintf("keys/%06d.json", n) }
func KeyReceiptName(n int64) string    { return fmt.Sprintf("keys/%06d.receipt", n) }
func KeyReceiptSigName(n int64) string { return fmt.Sprintf("keys/%06d.sig", n) }

// keyBlocks reads the changes of key as blocks.
func keyBlocks(ctx context.Context, conn *sql.DB) ([]ledger.Block, error) {
	rows, err := conn.QueryContext(ctx, ledger.MainKeys)
	if err != nil {
		return nil, fmt.Errorf("read the changes of key: %w", err)
	}
	defer rows.Close()
	var out []ledger.Block
	for rows.Next() {
		var envelope []byte
		if err := rows.Scan(&envelope); err != nil {
			return nil, fmt.Errorf("read the changes of key: %w", err)
		}
		b, err := ledger.FromEnvelope(envelope)
		if err != nil {
			return nil, fmt.Errorf("read the changes of key: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the changes of key: %w", err)
	}
	return out, nil
}

// keyChanges adds each change block with its receipt, which must be there and good.
func (p pack) keyChanges(ctx context.Context, conn *sql.DB, keys ledger.Keys) error {
	for _, c := range keys.Changes() {
		r := ledger.Receipt{N: c.N}
		var code, envelope []byte
		err := conn.QueryRowContext(ctx, `SELECT b.envelope, r.alg, r.code, r.received_at, r.sig, r.late
			FROM ledger_blocks b JOIN receipts r ON r.n = b.n WHERE b.n = $1`, c.N).
			Scan(&envelope, &r.Alg, &code, &r.Time, &r.Sig, &r.Late)
		if err != nil {
			return fmt.Errorf("the receipt of the change of key in block %d: %w", c.N, err)
		}
		copy(r.Code[:], code)
		if r.Code != ledger.Code(envelope) {
			return fmt.Errorf("block %d is not the block of its receipt", c.N)
		}
		body, err := r.Bytes()
		if err == nil {
			err = r.Verify(keys.At(c.N))
		}
		if err != nil {
			return fmt.Errorf("the receipt of the change of key in block %d: %w", c.N, err)
		}
		p.files[KeyName(c.N)], p.files[KeyReceiptName(c.N)], p.files[KeyReceiptSigName(c.N)] = envelope, body, r.Sig
	}
	return nil
}
