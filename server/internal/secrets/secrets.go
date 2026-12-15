// Package secrets holds item lock secrets (PIN, password, pattern) as AES-256-GCM
// ciphertext (FR-ITEM-05). Only the assigned analyst can reveal one.
//
// The signed secret.revealed block is written by the caller through the M4 action
// pipeline; Reveal only checks the right and decrypts.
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

const maxSecret = 256

// Key is the 32-byte secrets key. Every print form shows the ID only.
type Key struct {
	ID string
	k  [32]byte
}

// Format prints the ID for every verb, so no verb can show key bytes.
func (k Key) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, k.ID) }

func (k Key) String() string   { return k.ID }
func (k Key) GoString() string { return k.ID }

// LoadKey reads a key file: a regular file (not a symlink), mode 0400 or 0600, exactly 32 bytes.
func LoadKey(path string) (Key, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return Key{}, fmt.Errorf("secrets: key file: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return Key{}, errors.New("secrets: key file must be a regular file, not a link")
	}
	if fi.Mode().Perm()&0o177 != 0 {
		return Key{}, errors.New("secrets: key file mode must be 0400 or 0600")
	}
	if fi.Size() != 32 {
		return Key{}, errors.New("secrets: key file must be exactly 32 bytes")
	}
	f, err := os.Open(path)
	if err != nil {
		return Key{}, fmt.Errorf("secrets: key file: %w", err)
	}
	defer f.Close()
	var key Key
	buf := make([]byte, 33) // one extra byte detects a file that grew after Lstat
	n, err := io.ReadFull(f, buf)
	defer clear(buf)
	if n != 32 || (err != nil && !errors.Is(err, io.ErrUnexpectedEOF)) {
		return Key{}, errors.New("secrets: key file must be exactly 32 bytes")
	}
	copy(key.k[:], buf[:32])
	sum := sha256.Sum256(key.k[:])
	key.ID = hex.EncodeToString(sum[:8])
	return key, nil
}

func (k Key) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(k.k[:])
	if err != nil {
		return nil, fmt.Errorf("secrets: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// aad binds a ciphertext to its item: length-prefixed case_ref and mark.
func aad(caseRef, mark string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(caseRef)))
	b = append(b, caseRef...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(mark)))
	return append(b, mark...)
}

// Seal encrypts secret (1 to 256 bytes) and stores it for the item. One secret per item.
func Seal(ctx context.Context, db *sql.DB, k Key, caseRef, mark string, secret []byte) error {
	if len(secret) == 0 || len(secret) > maxSecret {
		return fmt.Errorf("secrets: secret must be 1 to %d bytes", maxSecret)
	}
	g, err := k.gcm()
	if err != nil {
		return err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("secrets: nonce: %w", err)
	}
	ct := g.Seal(nil, nonce, secret, aad(caseRef, mark))
	if _, err := db.ExecContext(ctx, `INSERT INTO item_secrets (case_ref, mark, key_id, nonce, ciphertext)
		VALUES ($1, $2, $3, $4, $5)`, caseRef, mark, k.ID, nonce, ct); err != nil {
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
	var keyID string
	var nonce, ct []byte
	if err := db.QueryRowContext(ctx, `SELECT key_id, nonce, ciphertext FROM item_secrets WHERE case_ref = $1 AND mark = $2`,
		caseRef, mark).Scan(&keyID, &nonce, &ct); err != nil {
		return nil, fmt.Errorf("secrets: read: %w", err)
	}
	g, err := k.gcm()
	if err != nil {
		return nil, err
	}
	if len(nonce) != g.NonceSize() {
		return nil, errors.New("secrets: stored nonce has the wrong length")
	}
	plain, err := g.Open(nil, nonce, ct, aad(caseRef, mark))
	if err != nil {
		// The cause names no data. keyID helps an operator find the right key.
		return nil, fmt.Errorf("secrets: cannot decrypt (stored key %s, given key %s)", keyID, k.ID)
	}
	return plain, nil
}
