package api

// Who may see and act on which case (FR-AUTH-03), in one place. It is judged from the blocks of the case, before
// anything else about it is read.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// ownCase returns the blocks of the case if the user of sess has a part in it: the Lab Manager and the Team Lead
// in every case, an IO in the cases he or she has now, an analyst in those with an item assigned to him or her
// now. A case that is unknown and one that is another's give the same answer.
func ownCase(ctx context.Context, tx *sql.Tx, sess *auth.Session, caseRef string) ([]ledger.Block, error) {
	blocks, err := ledger.CaseBlocks(ctx, tx, caseRef)
	if err != nil {
		return nil, err
	}
	if len(blocks) == 0 {
		return nil, notFound
	}
	io, analysts, err := workflow.Officers(blocks)
	if err != nil {
		return nil, err
	}
	switch sess.Role {
	case auth.LabManager, auth.TeamLead:
		return blocks, nil
	case auth.IO:
		if io == sess.UserID {
			return blocks, nil
		}
	case auth.Analyst:
		for _, analyst := range analysts {
			if analyst == sess.UserID {
				return blocks, nil
			}
		}
	}
	return nil, notFound
}

// casesSeenBy is the rule of ownCase as a condition on the table cases, for the lists and the search: it picks
// the cases in which an officer of the role has a part. $1 is the user ID. The lists read the working rows.
func casesSeenBy(role auth.Role) (string, error) {
	switch role {
	case auth.LabManager, auth.TeamLead:
		return `$1::text <> ''`, nil
	case auth.IO:
		return `io = $1`, nil
	case auth.Analyst:
		return `case_ref IN (SELECT case_ref FROM items WHERE analyst = $1)`, nil
	}
	return "", notAllowed
}

// readTx runs f in one read-only transaction that sees the database as at one moment.
func readTx(ctx context.Context, db *sql.DB, f func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback() // a read only: nothing to commit
	return f(tx)
}

// namedIn is every fingerprint that the data of a block of the case names.
func namedIn(blocks []ledger.Block) (map[string]bool, error) {
	out := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			if s, ok := v["sha256"].(string); ok {
				out[s] = true
			}
			for _, e := range v {
				walk(e)
			}
		}
	}
	for _, b := range blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, err
		}
		var c struct {
			Data any `json:"data"`
		}
		if err := json.Unmarshal(e.Content, &c); err != nil {
			return nil, fmt.Errorf("block %d: %w", b.N, err)
		}
		walk(c.Data)
	}
	return out, nil
}

// mayName refuses the files of an action unless each was uploaded by this user or is already named by a block of
// the same case. blocks are those of the case.
func mayName(ctx context.Context, tx *sql.Tx, userID string, blocks []ledger.Block, docs []cases.Document) error {
	if len(docs) == 0 {
		return nil
	}
	inCase, err := namedIn(blocks)
	if err != nil {
		return err
	}
	var rest [][]byte
	for _, d := range docs {
		if !inCase[hex.EncodeToString(d.SHA256[:])] {
			rest = append(rest, d.SHA256[:])
		}
	}
	if len(rest) == 0 {
		return nil
	}
	var others bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM unnest($2::bytea[]) AS f (sha)
		WHERE NOT EXISTS (SELECT 1 FROM file_uploads u WHERE u.sha256 = f.sha AND u.user_id = $1))`,
		userID, rest).Scan(&others); err != nil {
		return fmt.Errorf("check the uploader of the files: %w", err)
	}
	if others {
		return notYourFile
	}
	return nil
}
