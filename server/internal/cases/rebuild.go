package cases

// Judging stored registrations and writing their rows again. workflow.Rebuild runs the whole rebuild.

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// WriteRegistration writes the rows of a stored case.registered block, without judging it (workflow.WriteRows).
func WriteRegistration(ctx context.Context, tx *sql.Tx, b ledger.Block) error {
	r, err := parseRegistration(b, false)
	if err != nil {
		return err
	}
	if r == nil {
		return refuse(b.N, "not a %s action", actionRegistered)
	}
	return insert(ctx, tx, r.tables(), false)
}

// BeginRebuild starts the transaction of a rebuild. It takes the ledger lock, so no block is added
// while the rows are rebuilt, refuses working tables that are not empty, and returns every block
// after ledger.CheckChain has passed. The caller must roll the transaction back or commit it.
func BeginRebuild(ctx context.Context, conn *sql.DB) (*sql.Tx, []ledger.Block, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("cases: rebuild: begin: %w", err)
	}
	blocks, err := beginRebuild(ctx, tx)
	if err != nil {
		tx.Rollback()
		return nil, nil, err
	}
	return tx, blocks, nil
}

func beginRebuild(ctx context.Context, tx *sql.Tx) ([]ledger.Block, error) {
	// Same lock as ledger saves, so no block is added while we read.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return nil, fmt.Errorf("cases: rebuild: lock: %w", err)
	}
	var found bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM cases) OR EXISTS (SELECT 1 FROM case_files) OR EXISTS (SELECT 1 FROM items)`).Scan(&found); err != nil {
		return nil, fmt.Errorf("cases: rebuild: %w", err)
	}
	if found {
		return nil, fmt.Errorf("%w: rebuild: the case tables are not empty", ErrRefused)
	}
	blocks, err := readBlocks(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := ledger.CheckChain(blocks); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return blocks, nil
}

// RebuildRegistrations writes the rows of every case.registered block into tx. It refuses a case block that the
// rules of Project refuse, and one whose signature fails auth.CheckSignature, at its saved_at, against the
// certificate registered for its actor as of that block. workflow.Rebuild calls it inside the transaction of
// BeginRebuild, and then writes each later version of a case at its own block.
func RebuildRegistrations(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) error {
	lists = lists.In(tx)
	t, regs, err := project(blocks, false)
	if err != nil {
		return err
	}
	if err := verifyAll(ctx, blocks, regs, roots, lists); err != nil {
		return err
	}
	return insert(ctx, tx, t, false)
}

// verifyAll checks each registration against the user history. users.VerifiedHistory has already checked every
// user block's own signature.
func verifyAll(ctx context.Context, blocks []ledger.Block, regs []*registration, roots *x509.CertPool, lists *auth.RevocationLists) error {
	h, err := users.VerifiedHistory(ctx, blocks, roots, lists)
	if err != nil {
		return fmt.Errorf("%w: users: %w", ErrRefused, err)
	}
	for _, r := range regs {
		if err := r.verify(ctx, h, roots, lists); err != nil {
			return err
		}
	}
	return nil
}

// verify judges a registration that is already saved, from the blocks alone: its actor was an active io at this
// block, with the certificate registered for it just before, the signature passes auth.CheckSignature, and the
// signed time is near the saving. An error that wraps auth.ErrNoCurrentList or ledger.ErrClockSkew means that
// only that check failed.
func (r *registration) verify(ctx context.Context, h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	u, ok := h.At(r.n, r.actor)
	if !ok || !u.Active || string(u.Role) != r.role {
		return fmt.Errorf("%w: %w", auth.ErrSigner, refuse(r.n, "%s was not an active io at this block", r.actor))
	}
	err := auth.CheckSignature(ctx, lists, r.signature, r.env.Content, roots, u.CertSHA256, r.env.SavedAt)
	if err != nil {
		err = fmt.Errorf("%w: block %d: signature: %w", ErrRefused, r.n, err)
		if !errors.Is(err, auth.ErrNoCurrentList) {
			return err
		}
	}
	if late := r.checkTime(); late != nil {
		return late
	}
	return err
}

// CheckRegistration judges one saved case.registered block, as a rebuild does (see verify). h is the user history
// before it. It does not look for the files the block names.
func CheckRegistration(ctx context.Context, b ledger.Block, h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	r, err := parseRegistration(b, false)
	if err != nil {
		return err
	}
	if r == nil {
		return refuse(b.N, "not a %s action", actionRegistered)
	}
	return r.verify(ctx, h, roots, lists)
}

func readBlocks(ctx context.Context, tx *sql.Tx) ([]ledger.Block, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n, coalesce(case_ref, ''), coalesce(case_seq, 0), action_id, alg, code, envelope FROM ledger_blocks ORDER BY n`)
	if err != nil {
		return nil, fmt.Errorf("cases: read blocks: %w", err)
	}
	defer rows.Close()
	var blocks []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			return nil, fmt.Errorf("cases: read blocks: %w", err)
		}
		copy(b.Code[:], code)
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("cases: read blocks: %w", err)
	}
	return blocks, nil
}
