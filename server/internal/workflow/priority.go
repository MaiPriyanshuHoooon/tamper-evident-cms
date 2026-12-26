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
// state it leads to (after); prior are the blocks of the case before it. Apply and Rebuild both use it, so a
// rebuild gives the rows the live writes gave.
// An action that changes no row writes nothing. When the case has no working row nothing is written: the working
// tables are a projection of the ledger and Rebuild recreates them from the block.
// limit: a later action that changes a working row needs its own case here.
func writeDecision(ctx context.Context, tx *sql.Tx, c cases.Content, savedAt time.Time, n int64, prior *cases.Log,
	after State) error {
	switch c.Action {
	case actionCorrected:
		return writeCorrection(ctx, tx, c, n, prior, after)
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
	case actionReceived, actionImaged, actionMismatch, actionNotExamined, actionSealAccepted, actionReport, actionReviewReturned, actionFinalReturned, actionReturned, actionReopened:
		return writeStep(ctx, tx, c, n, after)
	case actionReviewApproved:
		return writeCase(ctx, tx, c.Case, n, after)
	case actionReleased:
		return writeRelease(ctx, tx, c, n, prior, after)
	case actionResealed:
		return writeReseal(ctx, tx, c, n, after)
	case actionKept:
		return writeKept(ctx, tx, c, n, after)
	case actionRetention, actionErasure: // the period and the order are read from the ledger
		return writeCase(ctx, tx, c.Case, n, after)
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
// by cases.RebuildRegistrations, then every other block of a case, in ledger order. Each must pass what Apply checked
// (checkBlock), with the users as at that block (users.VerifiedHistory); the hold blocks have their own rule
// (holdStep). Nothing is written if any check fails or a table is not empty.
func Rebuild(ctx context.Context, conn *sql.DB, roots *x509.CertPool, lists *auth.RevocationLists) error {
	tx, blocks, err := cases.BeginRebuild(ctx, conn)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit
	lists = lists.In(tx).ForSavedBlocks()
	if err := cases.RebuildRegistrations(ctx, tx, blocks, roots, lists); err != nil {
		return err
	}
	// RebuildRegistrations has checked the signature of every user block.
	h, err := users.HistoryOf(blocks)
	if err != nil {
		return fmt.Errorf("%w: users: %w", cases.ErrRefused, err)
	}
	states := map[string]State{}    // state of each case before the block being read
	logs := map[string]*cases.Log{} // the blocks of each case before the block being read
	for _, raw := range blocks {
		if raw.CaseRef == "" {
			if err := checkWholeHold(ctx, raw, h, roots, lists); err != nil {
				return fmt.Errorf("workflow: block %d: %w", raw.N, err)
			}
			continue
		}
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return fmt.Errorf("workflow: block %d: %w", raw.N, err)
		}
		c, e := b.Content, b.Envelope
		cur, prior := states[b.CaseRef], logs[b.CaseRef]
		if prior == nil {
			prior = &cases.Log{}
			logs[b.CaseRef] = prior
		}
		after, held := holdStep(cur, c, e) // a hold block writes no row
		switch {
		case held:
			if err := checkHold(ctx, c.Action, c.Actor, e, h, b.N, roots, lists); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
		case c.Action == actionRegistered: // its rows and checks are RebuildRegistrations'
			if after, _, err = advance(cur, b); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
		default:
			if after, err = checkBlock(ctx, dataRules(fileStore{tx: tx}), c, e, cur, prior, historyUsers(h, b.N), historyActing(h, b.N), roots, lists); err != nil {
				return fmt.Errorf("workflow: block %d: %w", b.N, err)
			}
			if err := writeDecision(ctx, tx, c, e.SavedAt, b.N, prior, after); err != nil {
				return err
			}
		}
		states[b.CaseRef] = after
		prior.Add(b)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("workflow: rebuild: commit: %w", err)
	}
	return nil
}

// CheckReceived judges the block next of a case on a server that holds only blocks: the Auditor (SDS §3.6
// checks 4 and 5). prior are the blocks of the case before it, which passed these checks when they were stored,
// and h is the user history before it. The checks are those of Rebuild; no file is looked for. A hold block is
// refused until the Auditor writes holds. An error that wraps ledger.ErrClockSkew or auth.ErrNoCurrentList is
// given only after every other check has passed.
func CheckReceived(ctx context.Context, next ledger.Block, earlier []ledger.Block, h users.History,
	roots *x509.CertPool, lists *auth.RevocationLists) error {
	c, err := ReadCaseSoFar(earlier)
	if err != nil {
		return err
	}
	return c.Check(ctx, next, h, roots, lists)
}

// CaseSoFar is the earlier blocks of one case, read once, so that the blocks that follow can be judged without
// reading them again. It is for one goroutine at a time.
type CaseSoFar struct {
	state State
	log   *cases.Log
}

// ReadCaseSoFar reads the stored blocks of one case, in order.
func ReadCaseSoFar(earlier []ledger.Block) (*CaseSoFar, error) {
	state, log, err := readCase(earlier)
	if err != nil {
		return nil, err
	}
	return &CaseSoFar{state, log}, nil
}

// Check is CheckReceived for the block that follows what c holds. It adds nothing.
func (c *CaseSoFar) Check(ctx context.Context, next ledger.Block, h users.History, roots *x509.CertPool,
	lists *auth.RevocationLists) error {
	b, err := cases.ReadBlock(next)
	if err != nil {
		return fmt.Errorf("workflow: %w", err)
	}
	_, err = checkStored(ctx, dataRules(fileStore{}), b, c.state, c.log, h, roots, lists)
	return err
}

// Add takes the block that follows into c, after it was judged and stored.
func (c *CaseSoFar) Add(next ledger.Block) error {
	b, err := cases.ReadBlock(next)
	if err != nil {
		return fmt.Errorf("workflow: %w", err)
	}
	state, _, err := advance(c.state, b)
	if err != nil {
		return fmt.Errorf("workflow: block %d: %w", next.N, err)
	}
	c.state = state
	c.log.Add(b)
	return nil
}

// checkStored is CheckReceived for a block and a case that are already read. It returns the state after the block.
func checkStored(ctx context.Context, content contentCheck, b cases.Block, cur State, prior *cases.Log, h users.History,
	roots *x509.CertPool, lists *auth.RevocationLists) (State, error) {
	c, e := b.Content, b.Envelope
	if c.Action != actionRegistered {
		return checkBlock(ctx, content, c, e, cur, prior, historyUsers(h, b.N), historyActing(h, b.N), roots, lists)
	}
	// A registration has its own checks, in package cases.
	if err := precheckKind(c.Action, ledger.Signed{Content: e.Content, Signatures: e.Signatures, Session: e.Session}); err != nil {
		return State{}, err
	}
	a, err := actionOf(c)
	if err != nil {
		return State{}, err
	}
	after, err := Next(cur, a)
	if err != nil {
		return State{}, err
	}
	return after, cases.CheckRegistration(ctx, b.Block, h, roots, lists)
}

// historyUsers looks users up as they were just before block n.
func historyUsers(h users.History, n int64) userLookup {
	return func(_ context.Context, id string) (user, error) {
		u, ok := h.At(n, id)
		return user{role: u.Role, cert: u.CertSHA256, active: ok && u.Active}, nil
	}
}
