package auditor

// The copy of a checkpoint that is kept on removable media (FR-AUD-13). After this server was restored from a
// backup, it shows whether the records that were signed for are all here again, unchanged.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

// checkpointFile is a checkpoint as it is written to a file: what was signed, and the signature.
type checkpointFile struct {
	ledger.CheckpointBody
	Sig []byte `json:"signature"`
}

// ExportCheckpoint gives the newest checkpoint as the contents of a file, with its signature.
func (a *Auditor) ExportCheckpoint(ctx context.Context) ([]byte, Checkpoint, error) {
	all, err := a.Checkpoints(ctx)
	if err != nil {
		return nil, Checkpoint{}, err
	}
	if len(all) == 0 {
		return nil, Checkpoint{}, errors.New("auditor: no checkpoint has been made yet: the first full check makes one")
	}
	c := all[len(all)-1]
	file, err := json.Marshal(checkpointFile{CheckpointBody: c.body(), Sig: c.Sig})
	if err != nil {
		return nil, Checkpoint{}, fmt.Errorf("auditor: checkpoint: %w", err)
	}
	return append(file, '\n'), c, nil
}

// CompareCheckpoint checks a file that ExportCheckpoint wrote against this server's records: the signature is this
// server's, its first Size records still give the root, and the entry of the audit log that it names is still the
// same. Later records and entries change nothing.
func (a *Auditor) CompareCheckpoint(ctx context.Context, file []byte) (Checkpoint, error) {
	var f checkpointFile
	if err := json.Unmarshal(file, &f); err != nil {
		return Checkpoint{}, fmt.Errorf("auditor: this is not a checkpoint file: %w", err)
	}
	c := Checkpoint{Size: f.Size, Sig: f.Sig, AuditEntries: f.AuditEntries}
	var codeErr error
	c.AuditCode, codeErr = hex.DecodeString(f.AuditCode)
	root, err := hex.DecodeString(f.Root)
	if err == nil {
		c.Time, err = time.Parse(time.RFC3339, f.Time)
	}
	if err != nil || codeErr != nil || len(root) != len(c.Root) || f.Alg != ledger.Alg || f.Size < 0 {
		return Checkpoint{}, errors.New("auditor: this is not a checkpoint file")
	}
	copy(c.Root[:], root)
	msg, err := c.message()
	if err != nil {
		return c, fmt.Errorf("auditor: checkpoint: %w", err)
	}
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return c, err
	}
	if !keys.Signed(msg, c.Sig, c.Size, c.Time) {
		return c, errors.New("auditor: the signature of the file is not this server's: the file was changed, or the key is another one")
	}
	codes, err := a.codes(ctx, c.Size)
	if err != nil {
		return c, err
	}
	if int64(len(codes)) < c.Size {
		return c, fmt.Errorf("auditor: this server holds fewer records (%d) than the checkpoint covers (%d)", len(codes), c.Size)
	}
	if merkle.Root(codes) != c.Root {
		return c, fmt.Errorf("auditor: the first %d records here do not give the root of the checkpoint: they are not the same records", c.Size)
	}
	if c.AuditEntries > 0 {
		var code []byte
		err := a.conn.QueryRowContext(ctx, `SELECT code FROM public.audit_log ORDER BY event_no OFFSET $1 LIMIT 1`,
			c.AuditEntries-1).Scan(&code)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return c, fmt.Errorf("auditor: read the audit log: %w", err)
		}
		if !bytes.Equal(code, c.AuditCode) {
			return c, fmt.Errorf("auditor: entry %d of the audit log here is not the one of the checkpoint: the audit log is not all here", c.AuditEntries)
		}
	}
	return c, nil
}

// codes reads the block codes of the first size blocks, in order.
func (a *Auditor) codes(ctx context.Context, size int64) ([][]byte, error) {
	rows, err := a.conn.QueryContext(ctx, `SELECT code FROM public.blocks WHERE n <= $1 ORDER BY n`, size)
	if err != nil {
		return nil, fmt.Errorf("auditor: read the block codes: %w", err)
	}
	defer rows.Close()
	var codes [][]byte
	for rows.Next() {
		var code []byte
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("auditor: read the block codes: %w", err)
		}
		codes = append(codes, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auditor: read the block codes: %w", err)
	}
	return codes, nil
}
