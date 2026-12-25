package users

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Save adds a user.proposed or user.confirmed block (SDS 10.3). The block is
// refused unless the whole user history with it passes Project and its
// signature passes auth.CheckSignature against the actor's registered
// certificate, with a signed time near savedAt. A confirmation writes the changed users row in the same
// transaction as the block.
// What each of also writes commits with the block.
func Save(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists, also ...ledger.CheckFunc) (ledger.Block, error) {
	return save(ctx, conn, s, savedAt, roots, lists, false, also...)
}

// Check judges a user action that nobody has signed yet by the rules of Project: everything that Save checks
// except the signature, the signed time and the chain. It writes nothing.
func Check(ctx context.Context, tx *sql.Tx, content []byte) error {
	blocks, err := readBlocks(ctx, tx)
	if err != nil {
		return err
	}
	if err := reserved(0, content); err != nil {
		return err
	}
	_, err = projectWith(blocks, content)
	return err
}

// ErrInstallationEnded means that the first users can no longer be made.
var ErrInstallationEnded = errors.New("users: installation has ended")

// SaveFirst is Save for installation (D-9), which needs no sign-in. It returns ErrInstallationEnded, under
// the ledger lock, unless installation is still open when the block is saved (see FirstUsers).
func SaveFirst(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists) (ledger.Block, error) {
	return save(ctx, conn, s, savedAt, roots, lists, true)
}

// Installation is the state of the first users (D-9), as the ledger tells it.
type Installation struct {
	Open      bool       // false for ever once it is false; the lists below are then empty
	Users     []User     // confirmed records
	Proposals []Proposal // not yet confirmed, oldest first
}

// Proposal is a user record that waits for its confirmation.
type Proposal struct {
	ID       string // the one-time ID of the user.proposed block
	Proposer string
	Record   User
}

// FirstUsers reads the state of installation from the ledger. It is open while the ledger holds nothing but
// user blocks and no block has ended installation. Who is active now does not open it again. While it is open,
// every block's signature is checked as VerifiedHistory checks it.
func FirstUsers(ctx context.Context, conn *sql.DB, roots *x509.CertPool, lists *auth.RevocationLists) (Installation, error) {
	blocks, err := allBlocks(ctx, conn)
	if err != nil {
		return Installation{}, err
	}
	p, err := project(blocks)
	if err != nil || !p.open() {
		return Installation{}, err
	}
	if p, err = verified(ctx, blocks, roots, lists); err != nil {
		return Installation{}, err
	}
	return Installation{Open: true, Users: p.users, Proposals: p.proposals}, nil
}

// Current returns the record of userID as the ledger holds it now, with the rules and every signature checked
// (VerifiedHistory). It is false when the ledger holds no such user. It does not read the users table.
//
// limit: every block is read, as in Save.
func Current(ctx context.Context, conn *sql.DB, userID string, roots *x509.CertPool, lists *auth.RevocationLists) (User, bool, error) {
	blocks, err := allBlocks(ctx, conn)
	if err != nil {
		return User{}, false, err
	}
	h, err := VerifiedHistory(ctx, blocks, roots, lists)
	if err != nil {
		return User{}, false, err
	}
	u, ok := h.At(math.MaxInt64, userID)
	return u, ok, nil
}

func allBlocks(ctx context.Context, conn *sql.DB) ([]ledger.Block, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("users: read blocks: begin: %w", err)
	}
	defer tx.Rollback() // nothing to commit
	return readBlocks(ctx, tx)
}

// SaveImport adds a revocation.imported block, with its two DSC signatures, and stores the list it names in the
// same transaction (FR-SIG-03). Under the ledger lock the list is judged again (auth.JudgeList), the block by
// the rules of Project, and both signatures by the lists held and by the new one (auth.CheckImportSignature).
func SaveImport(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists, list, issuer []byte, also ...ledger.CheckFunc) (ledger.Block, error) {
	return ledger.AppendChecked(ctx, conn, s, savedAt, ledger.Then(
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			lists := lists.In(tx)
			crl, err := auth.JudgeList(ctx, lists, list, issuer, roots, savedAt)
			if err != nil {
				return err
			}
			var c struct {
				Action string `json:"action"`
				Data   struct {
					SHA256 string `json:"sha256"`
				} `json:"data"`
			}
			if err := json.Unmarshal(s.Content, &c); err != nil {
				return fmt.Errorf("users: content: %w", err)
			}
			sum := sha256.Sum256(list)
			if c.Action != actionImported || c.Data.SHA256 != hex.EncodeToString(sum[:]) {
				return fmt.Errorf("%w: block %d does not name this list", ErrRefused, next.N)
			}
			blocks, err := readBlocks(ctx, tx)
			if err != nil {
				return err
			}
			blocks = append(blocks, next)
			if err := checkChain(blocks); err != nil {
				return err
			}
			// The lists held, which may be out of date, and then with the new one.
			if _, err := judgeLast(ctx, blocks, roots, lists); err != nil && !errors.Is(err, auth.ErrNoCurrentList) {
				return err
			}
			if _, err := judgeLast(ctx, blocks, roots, lists.With(crl)); err != nil {
				return err
			}
			_, err = auth.StoreList(ctx, tx, list)
			return err
		}, also...))
}

func save(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists, first bool, also ...ledger.CheckFunc) (ledger.Block, error) {
	var c struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal(s.Content, &c); err != nil {
		return ledger.Block{}, fmt.Errorf("users: content: %w", err)
	}
	if c.Action != actionProposed && c.Action != actionConfirmed && c.Action != actionActing {
		return ledger.Block{}, fmt.Errorf("users: %q is not a user action", c.Action)
	}
	return ledger.AppendChecked(ctx, conn, s, savedAt, ledger.Then(
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			// limit: every block is read (the chain check needs all) and projected on each Save, so the cost
			// grows with the ledger. Fine for about 50 users and a few hundred
			// user blocks. Upgrade path: project from the users table plus the
			// open proposals.
			blocks, err := readBlocks(ctx, tx)
			if err != nil {
				return err
			}
			if first {
				before, err := project(blocks)
				if err != nil {
					return err
				}
				if !before.open() {
					return ErrInstallationEnded
				}
			}
			blocks = append(blocks, next)
			if err := checkChain(blocks); err != nil {
				return err
			}
			p, err := judgeLast(ctx, blocks, roots, lists.In(tx))
			if err != nil {
				return err
			}
			if c.Action != actionConfirmed {
				return nil
			}
			for _, u := range p.users {
				if u.LastBlock != next.N {
					continue
				}
				// What was signed in before stops with this block when the certificate, the role or the activity
				// changes, and with a reset (FR-AUTH-05).
				was, known := p.asHistory().At(next.N, u.UserID)
				if u.Reset != "" || known && (was.CertSHA256 != u.CertSHA256 || was.Role != u.Role || was.Active != u.Active) {
					if err := auth.EndSignIns(ctx, tx, u.UserID); err != nil {
						return err
					}
				}
				return upsert(ctx, tx, u)
			}
			for _, a := range p.acting.proposals {
				if a.confirmed == next.N {
					return nil // an appointment changes no user
				}
			}
			return fmt.Errorf("users: block %d changed no user", next.N)
		}, also...))
}

// SaveRenewal adds an account.renewed block: the officer's own, signed with the registered certificate. What each
// of also writes, the new secrets of the account, commits with the block.
func SaveRenewal(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time, roots *x509.CertPool, lists *auth.RevocationLists, also ...ledger.CheckFunc) (ledger.Block, error) {
	return ledger.AppendChecked(ctx, conn, s, savedAt, ledger.Then(
		func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
			var c struct {
				Action string `json:"action"`
			}
			if err := json.Unmarshal(s.Content, &c); err != nil || c.Action != actionRenewed {
				return fmt.Errorf("%w: block %d is not a renewal", ErrRefused, next.N)
			}
			blocks, err := readBlocks(ctx, tx)
			if err != nil {
				return err
			}
			blocks = append(blocks, next)
			if err := checkChain(blocks); err != nil {
				return err
			}
			_, err = judgeLast(ctx, blocks, roots, lists.In(tx))
			return err
		}, also...))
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
	p, err := verified(ctx, blocks, roots, lists.In(tx))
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

// WriteRows writes into users the rows that stored blocks of no case give, without judging them again: the
// Auditor's expected rows (SDS §5.3). tx decides which table is written.
func WriteRows(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) error {
	p, err := project(blocks)
	if err != nil {
		return err
	}
	for _, u := range p.users {
		if err := upsert(ctx, tx, u); err != nil {
			return err
		}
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
