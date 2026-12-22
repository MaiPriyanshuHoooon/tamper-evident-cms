package workflow

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// writeDecision writes the working rows of an accepted block n (FR-WF-03, FR-ITEM-06), from its data and the
// state it leads to (after). Apply and Rebuild both use it, so a rebuild gives the rows the live writes gave.
// An action that changes no row writes nothing. When the case has no working row nothing is written: the working
// tables are a projection of the ledger and Rebuild recreates them from the block.
// limit: a later action that changes a working row needs its own case here.
func writeDecision(ctx context.Context, tx *sql.Tx, c content, savedAt time.Time, n int64, after State) error {
	switch c.Action {
	case actionResubmitted:
		d, err := cases.ParseData(c.Data, savedAt)
		if err != nil {
			return invalid(err)
		}
		return cases.WriteResubmission(ctx, tx, c.Case, c.Actor, n, d)
	case actionReassigned:
		return writeReassignment(ctx, tx, c, n, after)
	case actionAssigned:
		return writeAssignment(ctx, tx, c, n, after)
	case actionReceived, actionImaged, actionMismatch, actionNotExamined, actionReport, actionReviewReturned, actionFinalReturned, actionReturned:
		return writeStep(ctx, tx, c, n, after)
	case actionReviewApproved, actionReleased:
		return writeCase(ctx, tx, c.Case, n, after)
	case actionResealed:
		return writeReseal(ctx, tx, c, n, after)
	case actionKept:
		return writeKept(ctx, tx, c, n, after)
	case actionResealAssigned: // the analyst is read from the ledger; no row changes but the case's last block
		return writeCase(ctx, tx, c.Case, n, after)
	case actionIOChanged:
		_, newIO, err := parseIOChange(c.Data)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cases SET io = $2, last_block = $3 WHERE case_ref = $1`, c.Case, newIO, n); err != nil {
			return fmt.Errorf("workflow: write case %s: %w", c.Case, err)
		}
	case actionRejected:
		if _, err := tx.ExecContext(ctx, `UPDATE cases SET status = 'rejected', last_block = $2 WHERE case_ref = $1`, c.Case, n); err != nil {
			return fmt.Errorf("workflow: write case %s: %w", c.Case, err)
		}
	case actionAccepted:
		a, err := ParseAcceptance(c.Data)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE cases SET status = 'accepted', priority_approved = $2, last_block = $3 WHERE case_ref = $1`,
			c.Case, a.Priority, n); err != nil {
			return fmt.Errorf("workflow: write case %s: %w", c.Case, err)
		}
		for _, it := range a.Items {
			cond, err := json.Marshal(cases.ConditionJSON(it.Condition))
			if err != nil {
				return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, it.Mark, err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE items SET condition_arrived = $3::jsonb, last_block = $4 WHERE case_ref = $1 AND mark = $2`,
				c.Case, it.Mark, string(cond), n); err != nil {
				return fmt.Errorf("workflow: write item %s/%s: %w", c.Case, it.Mark, err)
			}
		}
	}
	return nil
}

// Rebuild fills empty cases, case_files and items tables from the ledger in one transaction: the registrations
// as cases.Rebuild does, then every other block of a case, in ledger order. Each must pass what Apply checked
// (checkBlock), with the users as at that block (users.VerifiedHistory); the hold blocks have their own rule
// (holdStep). Nothing is written if any check fails or a table is not empty.
func Rebuild(ctx context.Context, conn *sql.DB, roots *x509.CertPool, lists *auth.RevocationLists) error {
	tx, blocks, err := cases.BeginRebuild(ctx, conn)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit
	if err := cases.RebuildRegistrations(ctx, tx, blocks, roots, lists); err != nil {
		return err
	}
	h, err := users.VerifiedHistory(ctx, blocks, roots, lists)
	if err != nil {
		return fmt.Errorf("%w: users: %w", cases.ErrRefused, err)
	}
	states := map[string]State{}           // state of each case before the block being read
	history := map[string][]ledger.Block{} // the blocks of each case before the block being read
	for _, b := range blocks {
		if b.CaseRef == "" {
			continue
		}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		c, err := parseContent(e.Content)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		cur, prior := states[b.CaseRef], history[b.CaseRef]
		after, held := holdStep(cur, c, e) // a hold block writes no row
		switch {
		case held:
		case c.Action == actionRegistered: // its rows and checks are RebuildRegistrations'
			a, err := c.action()
			if err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
			if after, err = Next(cur, a); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
		default:
			if after, err = checkBlock(ctx, tx, c, e, cur, prior, historyUsers(h, b.N), roots, lists); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
			if err := writeDecision(ctx, tx, c, e.SavedAt, b.N, after); err != nil {
				return err
			}
		}
		states[b.CaseRef] = after
		history[b.CaseRef] = append(prior, b)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("workflow: rebuild: commit: %w", err)
	}
	return nil
}

// historyUsers looks users up as they were just before block n.
func historyUsers(h users.History, n int64) userLookup {
	return func(_ context.Context, id string) (user, error) {
		u, ok := h.At(n, id)
		return user{role: u.Role, cert: u.CertSHA256, active: ok && u.Active}, nil
	}
}
