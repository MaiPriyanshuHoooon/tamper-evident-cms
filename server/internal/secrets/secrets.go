// Package secrets holds item lock secrets (PIN, password, pattern) as AES-256-GCM
// ciphertext (FR-ITEM-05). Only the assigned analyst can reveal one.
//
// A secret belongs to one version of the registration of its case: only that of the
// latest version is ever shown. The signed secret.revealed block is written by
// workflow.RevealSecret, which then calls Reveal; Reveal only checks the right and
// decrypts.
//
// limit: Go cannot guarantee that memory is wiped. Buffers are zeroed where practical,
// but copies may remain in the runtime until they are overwritten.
package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Hidden is what screens show for a held secret.
const Hidden = "Held, hidden"

// Display returns the text shown for an item: Hidden when a secret is held, else empty.
func Display(held bool) string {
	if held {
		return Hidden
	}
	return ""
}

// ErrNotAllowed means the actor may not reveal this secret.
var ErrNotAllowed = errors.New("secrets: not allowed")

const (
	maxSecret = 256
	// Every secret is filled up to this length before encryption, so that the stored value does not show how long
	// it is: two bytes of length, the secret, then zeros.
	filledLen = 2 + maxSecret
)

// Key is the 32-byte secrets key. Every print form shows the ID only.
type Key struct {
	ID string
	k  [32]byte
}

// Format prints the ID for every verb, so no verb can show key bytes.
func (k Key) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, k.ID) }

func (k Key) String() string   { return k.ID }
func (k Key) GoString() string { return k.ID }

// LoadKey reads a key file (ReadKeyFile) as a secrets key.
func LoadKey(path string) (Key, error) {
	raw, err := ReadKeyFile(path)
	if err != nil {
		return Key{}, err
	}
	sum := sha256.Sum256(raw[:])
	return Key{ID: hex.EncodeToString(sum[:8]), k: raw}, nil
}

// ReadKeyFile reads a key file: a regular file (not a symlink), mode 0400 or 0600, exactly 32 bytes.
func ReadKeyFile(path string) (key [32]byte, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return key, fmt.Errorf("secrets: key file: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return key, errors.New("secrets: key file must be a regular file, not a link")
	}
	if fi.Mode().Perm()&0o177 != 0 {
		return key, errors.New("secrets: key file mode must be 0400 or 0600")
	}
	if fi.Size() != 32 {
		return key, errors.New("secrets: key file must be exactly 32 bytes")
	}
	f, err := os.Open(path)
	if err != nil {
		return key, fmt.Errorf("secrets: key file: %w", err)
	}
	defer f.Close()
	buf := make([]byte, 33) // one extra byte detects a file that grew after Lstat
	n, err := io.ReadFull(f, buf)
	defer clear(buf)
	if n != 32 || (err != nil && !errors.Is(err, io.ErrUnexpectedEOF)) {
		return key, errors.New("secrets: key file must be exactly 32 bytes")
	}
	copy(key[:], buf[:32])
	return key, nil
}

func (k Key) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(k.k[:])
	if err != nil {
		return nil, fmt.Errorf("secrets: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// aad binds a ciphertext to its item and version: length-prefixed case_ref and mark, then the number of the
// registration block.
func aad(caseRef, mark string, registration int64) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(caseRef)))
	b = append(b, caseRef...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(mark)))
	b = append(b, mark...)
	return binary.BigEndian.AppendUint64(b, uint64(registration))
}

// latestRegistration returns the block number of the latest registration of the case and, for each item that
// version lists, whether it holds a lock secret. An unknown case gives no items.
func latestRegistration(ctx context.Context, tx *sql.Tx, caseRef string) (int64, map[string]bool, error) {
	blocks, err := ledger.CaseBlocks(ctx, tx, caseRef)
	if err != nil {
		return 0, nil, fmt.Errorf("secrets: registration: %w", err)
	}
	t, err := cases.Project(blocks)
	if err != nil {
		return 0, nil, fmt.Errorf("secrets: registration: %w", err)
	}
	if len(t.Cases) == 0 {
		return 0, nil, nil
	}
	held := make(map[string]bool, len(t.Items))
	for _, r := range t.Items {
		held[r.Item.Mark] = r.Item.LockHeld
	}
	return t.Cases[0].LastBlock, held, nil
}

// Stored tells whether a secret is stored for the item under the latest registration of its case.
func Stored(ctx context.Context, tx *sql.Tx, caseRef, mark string) (bool, error) {
	n, _, err := latestRegistration(ctx, tx, caseRef)
	if err != nil {
		return false, err
	}
	var stored bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM item_secrets WHERE case_ref = $1 AND mark = $2 AND registration = $3)`,
		caseRef, mark, n).Scan(&stored); err != nil {
		return false, fmt.Errorf("secrets: read: %w", err)
	}
	return stored, nil
}

// Seal encrypts secret (1 to 256 bytes) and stores it for the item under registration, the block number of the
// latest registration of the case. It refuses any other number, an item that version does not list and an item
// for which that version says no lock is held. One secret per item and version.
func Seal(ctx context.Context, db *sql.DB, k Key, caseRef, mark string, registration int64, secret []byte) error {
	if len(secret) == 0 || len(secret) > maxSecret {
		return fmt.Errorf("secrets: secret must be 1 to %d bytes", maxSecret)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("secrets: store: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	latest, held, err := latestRegistration(ctx, tx, caseRef)
	if err != nil {
		return err
	}
	if held == nil || registration != latest {
		return fmt.Errorf("secrets: block %d is not the latest registration of case %s", registration, caseRef)
	}
	if !held[mark] {
		return fmt.Errorf("secrets: the latest registration of case %s holds no lock for item %q", caseRef, mark)
	}
	g, err := k.gcm()
	if err != nil {
		return err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("secrets: nonce: %w", err)
	}
	filled := make([]byte, filledLen)
	defer clear(filled)
	binary.BigEndian.PutUint16(filled, uint16(len(secret)))
	copy(filled[2:], secret)
	ct := g.Seal(nil, nonce, filled, aad(caseRef, mark, registration))
	if _, err := tx.ExecContext(ctx, `INSERT INTO item_secrets (case_ref, mark, registration, key_id, nonce, ciphertext)
		VALUES ($1, $2, $3, $4, $5, $6)`, caseRef, mark, registration, k.ID, nonce, ct); err != nil {
		return fmt.Errorf("secrets: store: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("secrets: store: %w", err)
	}
	return nil
}

// Reveal returns the secret to the analyst assigned to the item and to no one else.
// The right is checked before anything is read or decrypted. The caller records the
// signed secret.revealed block. The caller should zero the result when done.
func Reveal(ctx context.Context, db *sql.DB, k Key, caseRef, mark, actor string, role auth.Role) ([]byte, error) {
	if role != auth.Analyst {
		return nil, ErrNotAllowed
	}
	var assigned sql.NullBool // NULL when the item has no analyst
	err := db.QueryRowContext(ctx, `SELECT analyst = $3 FROM items WHERE case_ref = $1 AND mark = $2`,
		caseRef, mark, actor).Scan(&assigned)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !(assigned.Valid && assigned.Bool)) {
		return nil, ErrNotAllowed
	}
	if err != nil {
		return nil, fmt.Errorf("secrets: check right: %w", err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("secrets: read: %w", err)
	}
	defer tx.Rollback() // a read only: nothing to commit
	registration, _, err := latestRegistration(ctx, tx, caseRef)
	if err != nil {
		return nil, err
	}
	var keyID string
	var nonce, ct []byte
	if err := tx.QueryRowContext(ctx, `SELECT key_id, nonce, ciphertext FROM item_secrets
		WHERE case_ref = $1 AND mark = $2 AND registration = $3`,
		caseRef, mark, registration).Scan(&keyID, &nonce, &ct); err != nil {
		return nil, fmt.Errorf("secrets: read: %w", err)
	}
	g, err := k.gcm()
	if err != nil {
		return nil, err
	}
	if len(nonce) != g.NonceSize() {
		return nil, errors.New("secrets: stored nonce has the wrong length")
	}
	plain, err := g.Open(nil, nonce, ct, aad(caseRef, mark, registration))
	if err != nil {
		// The cause names no data. keyID helps an operator find the right key.
		return nil, fmt.Errorf("secrets: cannot decrypt (stored key %s, given key %s)", keyID, k.ID)
	}
	if len(plain) != filledLen || int(binary.BigEndian.Uint16(plain)) > maxSecret {
		clear(plain)
		return nil, errors.New("secrets: stored secret is not in the expected form")
	}
	return plain[2 : 2+binary.BigEndian.Uint16(plain)], nil
}
