package api

// Who may see and act on which case (FR-AUTH-03), in one place. It is judged from the blocks of the case, before
// anything else about it is read.

import (
	"context"
	"database/sql"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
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

// readTx runs f in one read-only transaction that sees the database as at one moment.
func readTx(ctx context.Context, db *sql.DB, f func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback() // a read only: nothing to commit
	return f(tx)
}
