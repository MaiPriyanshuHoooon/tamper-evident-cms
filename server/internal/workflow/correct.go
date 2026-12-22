package workflow

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// checkCorrection refuses record.corrected (FR-LED-05, SDS 3.5) unless the case is accepted and not released,
// the block it names can be corrected, the actor signed that block and still has the case, the changed data
// passes the parser of that block's action, and a Lab Manager is named exactly when an identity field changes.
// The signer, the IO and the values that count now come from prior, never from the working rows.
func checkCorrection(ctx context.Context, c content, cur State, prior []ledger.Block, who userLookup) error {
	// Next has refused a held or released case. Before acceptance a rejected case is resubmitted instead.
	if cur.Case == CaseSubmitted || cur.Case == CaseRejected {
		return fmt.Errorf("%w: %s in case state %q", ErrOutOfOrder, c.Action, cur.Case)
	}
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil {
		return invalid(err)
	}
	rec, ok, err := cases.Current(prior, corr.Block)
	if err != nil {
		return invalid(err)
	}
	if !ok {
		return fmt.Errorf("%w: block %d of the case cannot be corrected", ErrInvalid, corr.Block)
	}
	if c.Actor != rec.Actor || c.Role != rec.Role {
		return fmt.Errorf("%w: %w: %s did not sign block %d as %s", cases.ErrRefused, auth.ErrSigner, c.Actor, corr.Block, c.Role)
	}
	if rec.Action != actionAccepted {
		if err := checkIO(c.Actor, prior); err != nil {
			return err
		}
	}
	data, err := corr.Apply(rec.Action, rec.Data)
	if err != nil {
		return invalid(err)
	}
	// The new values pass the same checks as the first ones.
	if rec.Action == actionAccepted {
		_, err = ParseAcceptance(data)
	} else {
		_, err = cases.ParseData(data, rec.SavedAt)
	}
	if err != nil {
		return invalid(err)
	}
	if corr.Identity() != (corr.LabManager != "") {
		return fmt.Errorf("%w: lab_manager is given exactly when an identity field is changed", ErrInvalid)
	}
	if corr.LabManager != "" {
		return checkUserRole(ctx, who, corr.LabManager, auth.LabManager)
	}
	return nil
}

// correctionSigners is the officer and, when one is named, the Lab Manager.
func correctionSigners(c content) ([]string, error) {
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil || corr.LabManager == "" {
		return []string{c.Actor}, invalid(err)
	}
	return []string{c.Actor, corr.LabManager}, nil
}

// writeCorrection writes the new values to the columns the block n changes, and no other, and sets the last block
// of the case and of each changed item. The notes of the acceptance are in no row.
func writeCorrection(ctx context.Context, tx *sql.Tx, c content, n int64, prior []ledger.Block) error {
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil {
		return invalid(err)
	}
	rec, _, err := cases.Current(prior, corr.Block)
	if err != nil {
		return invalid(err)
	}
	for _, ch := range corr.Changes {
		// A field name is a column name. cases.Apply has passed only the names of its own list.
		set := ch.Field + " = $2"
		if ch.Field == "damage" {
			column := "condition_seized"
			if rec.Action == actionAccepted {
				column = "condition_arrived"
			}
			set = column + " = jsonb_set(" + column + ", '{damage}', to_jsonb($2::text))"
		}
		switch {
		case ch.Mark != "":
			_, err = tx.ExecContext(ctx, `UPDATE items SET `+set+`, last_block = $3 WHERE case_ref = $1 AND mark = $4`,
				c.Case, ch.Value, n, ch.Mark)
		case ch.Field != "notes":
			_, err = tx.ExecContext(ctx, `UPDATE cases SET `+set+` WHERE case_ref = $1`, c.Case, ch.Value)
		}
		if err != nil {
			return fmt.Errorf("workflow: write correction of %s in case %s: %w", ch.Field, c.Case, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cases SET last_block = $2 WHERE case_ref = $1`, c.Case, n); err != nil {
		return fmt.Errorf("workflow: write case %s: %w", c.Case, err)
	}
	return nil
}
