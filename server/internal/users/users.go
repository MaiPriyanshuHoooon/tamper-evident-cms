package users

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Save adds a user.proposed or user.confirmed block (SDS 10.3). The block is
// refused unless the whole user history with it passes Project and its
// signature passes auth.CheckSignature against the actor's registered
// certificate. A confirmation writes the changed users row in the same
// transaction as the block.
func Save(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error) {
	var c struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal(s.Content, &c); err != nil {
		return ledger.Block{}, fmt.Errorf("users: content: %w", err)
	}
	if c.Action != actionProposed && c.Action != actionConfirmed {
		return ledger.Block{}, fmt.Errorf("users: %q is not a user action", c.Action)
	}
	return ledger.AppendChecked(ctx, conn, s, savedAt,
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			// limit: every block is read (the chain check needs all) and projected on each Save, so the cost
			// grows with the ledger. Fine for about 50 users and a few hundred
			// user blocks. Upgrade path: project from the users table plus the
			// open proposals.
			blocks, err := readBlocks(ctx, tx)
			if err != nil {
				return err
			}
			blocks = append(blocks, next)
			if err := checkChain(blocks); err != nil {
				return err
			}
			p, err := project(blocks)
			if err != nil {
				return err
			}
			if err := p.checked[len(p.checked)-1].verify(ctx, lists, roots); err != nil { // the last user block is next
				return err
			}
			if c.Action != actionConfirmed {
				return nil
			}
			for _, u := range p.users {
				if u.LastBlock == next.N {
					return upsert(ctx, tx, u)
				}
			}
			return fmt.Errorf("users: block %d changed no user", next.N)
		})
}

// Rebuild fills an empty users table from the ledger. It refuses a ledger that
// Project refuses, a user block whose signature fails auth.CheckSignature at
// its saved_at (S2), and a table that is not empty. Nothing is written then.
func Rebuild(ctx context.Context, conn *sql.DB, roots *x509.CertPool, lists *auth.RevocationLists) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("users: rebuild: begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	// Same lock as ledger saves, so no block is added while we read.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return fmt.Errorf("users: rebuild: lock: %w", err)
	}
	var found bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&found); err != nil {
		return fmt.Errorf("users: rebuild: %w", err)
	}
	if found {
		return fmt.Errorf("users: rebuild: the users table is not empty")
	}
	blocks, err := readBlocks(ctx, tx)
	if err != nil {
		return err
	}
	p, err := verified(ctx, blocks, roots, lists)
	if err != nil {
		return err
	}
	for _, u := range p.users {
		if err := upsert(ctx, tx, u); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("users: rebuild: commit: %w", err)
	}
	return nil
}

func readBlocks(ctx context.Context, tx *sql.Tx) ([]ledger.Block, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n, action_id, alg, code, envelope, case_ref, case_seq FROM ledger_blocks ORDER BY n`)
	if err != nil {
		return nil, fmt.Errorf("users: read blocks: %w", err)
	}
	defer rows.Close()
	var blocks []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		var caseRef sql.NullString
		var caseSeq sql.NullInt64
		if err := rows.Scan(&b.N, &b.ActionID, &b.Alg, &code, &b.Envelope, &caseRef, &caseSeq); err != nil {
			return nil, fmt.Errorf("users: read blocks: %w", err)
		}
		copy(b.Code[:], code)
		b.CaseRef, b.CaseSeq = caseRef.String, caseSeq.Int64
		blocks = append(blocks, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("users: read blocks: %w", err)
	}
	return blocks, nil
}

func upsert(ctx context.Context, tx *sql.Tx, u User) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO users (user_id, name, role, cert_sha256, cert_alg, active, last_block)
		 VALUES ($1, $2, $3, $4, 'SHA-256', $5, $6)
		 ON CONFLICT (user_id) DO UPDATE SET
		   name = EXCLUDED.name, role = EXCLUDED.role, cert_sha256 = EXCLUDED.cert_sha256,
		   cert_alg = EXCLUDED.cert_alg, active = EXCLUDED.active, last_block = EXCLUDED.last_block`,
		u.UserID, u.Name, string(u.Role), u.CertSHA256[:], u.Active, u.LastBlock)
	if err != nil {
		return fmt.Errorf("users: write %s: %w", u.UserID, err)
	}
	return nil
}

// ErrNotActive means the user does not exist or is not active.
var ErrNotActive = errors.New("users: not an active user")

// ActiveCert returns the role and the registered certificate fingerprint of an active
// user. Cases and workflow check a signature against this certificate.
func ActiveCert(ctx context.Context, tx *sql.Tx, userID string) (auth.Role, [32]byte, error) {
	var role string
	var active bool
	var cert []byte
	err := tx.QueryRowContext(ctx, `SELECT role, active, cert_sha256 FROM users WHERE user_id = $1`, userID).Scan(&role, &active, &cert)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return "", [32]byte{}, ErrNotActive
	}
	if err != nil {
		return "", [32]byte{}, fmt.Errorf("users: read %s: %w", userID, err)
	}
	return auth.Role(role), [32]byte(cert), nil
}
