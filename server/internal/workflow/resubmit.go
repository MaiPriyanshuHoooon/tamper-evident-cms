package workflow

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// checkResubmission refuses case.resubmitted (FR-WF-02, SDS 3.5) unless the actor is the present IO of the case,
// the data passes the checks of a registration and no mark differs only in letter case from a mark of an earlier
// version. The order is: IO (ErrNotIO), shape and marks (ErrInvalid), stored files (ErrInvalid). Only the last
// needs a table. prior are the blocks of the case before this one. Apply and Rebuild both call it.
func checkResubmission(ctx context.Context, tx *sql.Tx, c content, savedAt time.Time, prior []ledger.Block) error {
	if err := checkIO(c.Actor, prior); err != nil {
		return err
	}
	d, err := cases.ParseData(c.Data, savedAt)
	if err != nil {
		return invalid(err)
	}
	earlier := map[string]string{} // lower case to the mark as an earlier version wrote it
	err = eachBlock(prior, func(n int64, p content) error {
		if p.Action != actionRegistered && p.Action != actionResubmitted {
			return nil
		}
		a, err := p.action()
		for _, m := range a.Items {
			earlier[strings.ToLower(m)] = m
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, it := range d.Items {
		if m, ok := earlier[strings.ToLower(it.Mark)]; ok && m != it.Mark {
			return fmt.Errorf("%w: mark %q differs from the earlier mark %q only in letter case", ErrInvalid, it.Mark, m)
		}
	}
	return invalid(d.CheckStored(ctx, tx))
}
