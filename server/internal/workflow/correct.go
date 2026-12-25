package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// checkCorrection refuses record.corrected (FR-LED-05, SDS 3.5) unless the block it names can be corrected, the
// actor signed that block (or is the Lab Manager and an acting officer signed the acceptance) and still has the case, the changed data passes the parser of that block's action, and
// a Lab Manager is named exactly when an identity field changes. Next has refused it before acceptance, after
// release and on a held case.
// The signer, the IO and the values that count now come from prior, never from the working rows.
func checkCorrection(ctx context.Context, c cases.Content, prior *cases.Log, who userLookup) error {
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil {
		return invalid(err)
	}
	rec, ok, err := prior.Current(corr.Block)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: block %d of the case cannot be corrected", ErrInvalid, corr.Block)
	}
	switch {
	case c.Actor == rec.Actor && c.Role == rec.Role:
	case officeRecord(rec) && c.For == "" && c.Role == string(auth.LabManager):
		// The Lab Manager in office, who must be one who could have accepted the case (FR-WF-11). checkBlock
		// judges that the appointment of the signer is over.
		if err := checkSelfReview(c, prior); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: %w: %s did not sign block %d as %s", cases.ErrRefused, auth.ErrSigner, c.Actor, corr.Block, c.Role)
	}
	if rec.Action != actionAccepted {
		if err := checkIO(c.Actor, prior); err != nil {
			return err
		}
	}
	// The data as it counts now is read first, so that a fault in it is not taken for one of the changes.
	read := func(data json.RawMessage) (err error) {
		if rec.Action == actionAccepted {
			_, err = ParseAcceptance(data)
		} else {
			_, err = cases.ParseData(data, rec.SavedAt)
		}
		return err
	}
	if err := read(rec.Data); err != nil {
		return damaged(corr.Block, err)
	}
	data, err := corr.Apply(rec.Action, rec.Data)
	if err != nil {
		return invalid(err)
	}
	// The new values pass the same checks as the first ones.
	if err := read(data); err != nil {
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
func correctionSigners(c cases.Content) ([]string, error) {
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil || corr.LabManager == "" {
		return []string{c.Actor}, invalid(err)
	}
	return []string{c.Actor, corr.LabManager}, nil
}

// writeCorrection writes the new values to the columns the block n changes, and no other, and sets the last block
// of the case and of each changed item. The notes of the acceptance are in no row.
func writeCorrection(ctx context.Context, tx *sql.Tx, c cases.Content, n int64, prior *cases.Log) error {
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil {
		return invalid(err)
	}
	rec, _, err := prior.Current(corr.Block)
	if err != nil {
		return err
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
			value := ch.Value
			if list, ok := value.([]any); ok { // the sections of law, a text[] column
				sections := make([]string, len(list))
				for i, s := range list {
					sections[i], _ = s.(string) // ParseCorrection read each as text
				}
				value = sections
			}
			_, err = tx.ExecContext(ctx, `UPDATE cases SET `+set+` WHERE case_ref = $1`, c.Case, value)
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
