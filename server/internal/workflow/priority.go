package workflow

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// writeDecision writes the working rows of an accepted decision block n (FR-WF-03, FR-ITEM-06): the
// approved priority and the condition of each item on arrival for case.accepted, the status for
// case.rejected. Apply and Rebuild both use it, so a rebuild gives the rows the live writes gave.
// Other actions write nothing. When the case has no working row nothing is written: the working
// tables are a projection of the ledger and Rebuild recreates them from the block.
// For items.assigned it writes the analyst and status of each item and the case status, which is
// the state the block leads to (after). A receipt, an imaging and a mismatch write the status of the items they
// name and of the case, the same way.
// limit: only the decisions of F4.3 to F4.9 are written; each later workflow action that changes a
// working row needs its own case here, and so the same call in Apply and in Rebuild.
func writeDecision(ctx context.Context, tx *sql.Tx, c content, n int64, after State) error {
	switch c.Action {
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
	case "case.rejected":
		if _, err := tx.ExecContext(ctx, `UPDATE cases SET status = 'rejected', last_block = $2 WHERE case_ref = $1`, c.Case, n); err != nil {
			return fmt.Errorf("workflow: write case %s: %w", c.Case, err)
		}
	case "case.accepted":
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

// Rebuild fills empty cases, case_files and items tables from the ledger in one transaction: the
// registrations as cases.Rebuild does, then every case.accepted, case.rejected, items.assigned, items.received, item.imaged, item.mismatch, item.not_examined, report.signed, review.approved, review.returned, final.returned and report.released block in ledger
// order. Each decision must pass what Apply checked: the actor held the role and the certificate
// at that block (users.VerifiedHistory), the role may take the action, the data is valid for the
// case, and the signature is valid. Nothing is written if any check fails or a table is not empty.
// limit: later workflow actions that change working rows need the same hook here as in Apply.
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
		cur := states[b.CaseRef]
		if held, ok := holdStep(cur, c, e); ok { // a hold block writes no row
			states[b.CaseRef] = held
			history[b.CaseRef] = append(history[b.CaseRef], b)
			continue
		}
		a, err := c.action()
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		if cur.Held { // Apply would have refused this block; Next gives the reason
			_, err := Next(cur, a)
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		after, err := Next(cur, a) // first, as Apply does: a block out of order is refused as such
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", b.N, err)
		}
		decision := hasContentCheck(c.Action)
		if decision {
			if err := checkDecision(ctx, tx, b, e, c, cur, history[b.CaseRef], h, roots, lists); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
		}
		if decision {
			if err := writeDecision(ctx, tx, c, b.N, after); err != nil {
				return err
			}
		}
		states[b.CaseRef] = after
		history[b.CaseRef] = append(history[b.CaseRef], b)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("workflow: rebuild: commit: %w", err)
	}
	return nil
}

// hasContentCheck lists the actions that checkContent checks and writeDecision writes. A later
// action with a content check is added here, in checkContent and in writeDecision.
func hasContentCheck(action string) bool {
	switch action {
	case "case.accepted", "case.rejected", actionAssigned, actionNotExamined, actionReport,
		actionReviewApproved, actionReviewReturned, actionFinalReturned, actionReleased, actionResealed, actionKept, actionReturned,
		actionResealAssigned, actionIOChanged:
		return true
	}
	return isStep(action)
}

// checkDecision repeats for a stored decision block the checks Apply made when it was saved.
func checkDecision(ctx context.Context, tx *sql.Tx, b ledger.Block, e ledger.Envelope, c content, cur State, prior []ledger.Block,
	h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	if err := checkKind(c.Action, DSC, ledger.Signed{Content: e.Content, Signatures: e.Signatures, Session: e.Session}); err != nil {
		return fmt.Errorf("%w: %s", err, c.Action)
	}
	if err := checkSignerCount(c.Action, len(e.Signatures)); err != nil {
		return err
	}
	u, ok := h.At(b.N, c.Actor)
	if !ok || !u.Active || string(u.Role) != c.Role {
		return fmt.Errorf("%w: %s was not an active %s at this block", cases.ErrRefused, c.Actor, c.Role)
	}
	if err := CheckRole(c.Action, u.Role); err != nil {
		return err
	}
	if err := checkContent(ctx, tx, c, cur, prior, historyRoles(h, b.N)); err != nil {
		return err
	}
	certOf := func(id string) ([32]byte, error) {
		s, ok := h.At(b.N, id)
		if !ok || !s.Active {
			return [32]byte{}, fmt.Errorf("%s was not an active user at this block", id)
		}
		return s.CertSHA256, nil
	}
	if err := checkSignatures(ctx, lists, c, e, roots, e.SavedAt, certOf); err != nil {
		return fmt.Errorf("%w: %w", cases.ErrRefused, err)
	}
	return nil
}

// historyRoles looks users up as they were just before block n.
func historyRoles(h users.History, n int64) roleLookup {
	return func(_ context.Context, id string) (auth.Role, bool, error) {
		u, ok := h.At(n, id)
		return u.Role, ok && u.Active, nil
	}
}
