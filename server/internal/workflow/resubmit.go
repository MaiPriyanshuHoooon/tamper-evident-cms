package workflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// checkResubmission refuses case.resubmitted (FR-WF-02, SDS 3.5) unless the actor is the present IO of the case,
// the data passes the checks of a registration and no mark differs only in letter case from a mark of an earlier
// version. The order is: IO (ErrNotIO), shape and marks (ErrInvalid), stored files (ErrInvalid). Only the last
// needs a table. prior are the blocks of the case before this one. Apply and Rebuild both call it.
func checkResubmission(ctx context.Context, files fileStore, c cases.Content, savedAt time.Time, prior *cases.Log) error {
	if err := checkIO(c.Actor, prior); err != nil {
		return err
	}
	d, err := cases.ParseData(c.Data, savedAt)
	if err != nil {
		return invalid(err)
	}
	earlier := map[string]string{} // lower case to the mark as an earlier version wrote it
	for _, b := range prior.Blocks {
		if a := b.Content.Action; a != actionRegistered && a != actionResubmitted {
			continue
		}
		a, err := actionOf(b.Content)
		if err != nil {
			return damaged(b.N, err)
		}
		for _, m := range a.Items {
			earlier[strings.ToLower(m)] = m
		}
	}
	for _, it := range d.Items {
		if m, ok := earlier[strings.ToLower(it.Mark)]; ok && m != it.Mark {
			return fmt.Errorf("%w: mark %q differs from the earlier mark %q only in letter case", ErrInvalid, it.Mark, m)
		}
	}
	return invalid(files.checkData(ctx, d))
}
