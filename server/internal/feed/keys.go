package feed

// Which key of the Auditor this server takes (F6.21, ADR-049): the installed one, and those that the changes of
// key in its own ledger lead to from it. Every change was checked, two signatures and roles, before it was saved.

import (
	"context"
	"crypto/ecdsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Keys reads which key of the Auditor counts for what.
func (s *Sender) Keys(ctx context.Context) (ledger.Keys, error) {
	if s.conn == nil {
		return ledger.KeysFrom(s.auditorKey, nil, true)
	}
	return s.keysIn(ctx, s.conn)
}

// keysIn is Keys read by q, the transaction that reads what is checked.
//
// limit: read again at every check; see ledger.MainKeys for what that costs.
func (s *Sender) keysIn(ctx context.Context, q querier) (ledger.Keys, error) {
	changes, err := ledger.ReadKeyChanges(ctx, q, ledger.MainKeys)
	if err != nil {
		return ledger.Keys{}, fmt.Errorf("feed: %w", err)
	}
	keys, err := ledger.KeysFrom(s.auditorKey, changes, true)
	if err != nil {
		return ledger.Keys{}, fmt.Errorf("feed: %w", err)
	}
	return keys, nil
}

// OfflineOn is Offline for a program that has this server's database: it takes the changes of key from it.
func OfflineOn(conn *sql.DB, s *Sender) *Sender {
	s.conn = conn
	return s
}

// verifyNow checks an answer just given: with the newest key, or with the one before while the Auditor has not yet
// taken the change, which its receipt of the block would show.
func (s *Sender) verifyNow(ctx context.Context, verify func(*ecdsa.PublicKey) error) error {
	keys, err := s.Keys(ctx)
	if err != nil {
		return err
	}
	err = verify(keys.Last())
	changes := keys.Changes()
	if err == nil || len(changes) == 0 {
		return err
	}
	newest := changes[len(changes)-1]
	var taken bool
	if qerr := s.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM receipts WHERE n = $1)`, newest.N).Scan(&taken); qerr != nil {
		return fmt.Errorf("feed: read the receipt of block %d: %w", newest.N, qerr)
	}
	if taken {
		return err
	}
	return verify(newest.Old)
}

// KeyChange is the change of key that the Auditor proposes. Content is the text for the Lab Manager to sign, once
// the Auditor has; Signers are those who signed.
type KeyChange struct {
	Reason  string   `json:"reason"`
	OldKey  string   `json:"old_fingerprint"`
	NewKey  string   `json:"new_fingerprint"`
	From    int64    `json:"from"`
	Signers []string `json:"signers"`
	Content []byte   `json:"content,omitempty"`
}

// ProposedKeyChange asks for the change of key that waits; nil when there is none.
func (s *Sender) ProposedKeyChange(ctx context.Context) (*KeyChange, error) {
	var out struct {
		Change *KeyChange `json:"change"`
	}
	if err := s.get(ctx, &out, "key-change"); err != nil {
		return nil, fmt.Errorf("feed: change of key: %w", err)
	}
	return out.Change, nil
}

// KeyChangeBlock asks for the change of key that both have signed and that the Auditor does not yet hold as a
// block. The caller checks it before it saves it. It is nil when there is none.
func (s *Sender) KeyChangeBlock(ctx context.Context) (*ledger.Signed, error) {
	status, answer, err := s.ask(ctx, http.MethodGet, "", nil, "key-change", "block")
	if err != nil {
		return nil, fmt.Errorf("feed: change of key: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("feed: change of key: the Auditor answered status %d: %.300q", status, answer)
	}
	var out struct {
		Content    []byte             `json:"content"`
		Signatures []ledger.Signature `json:"signatures"`
	}
	if err := json.Unmarshal(answer, &out); err != nil {
		return nil, fmt.Errorf("feed: change of key: %w", err)
	}
	if out.Content == nil {
		return nil, nil
	}
	return &ledger.Signed{Content: out.Content, Signatures: out.Signatures}, nil
}
