package auditor

// Changes of users that somebody has to look at (M2 audit S1, S2). The Super Admin and the Lab Manager together can
// change any record, the Auditor's too (FR-ADM-05), so the Auditor server says so when the block arrives.

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// AlertAuditorChanged is a change to the record of a user who is, or was, an Auditor.
const AlertAuditorChanged = "auditor_changed"

// userAlerts raises the alerts of block b, which tx has just stored, if it confirms a change of a user.
//
// limit: every block of no case is read again for each of them. They are few.
func (a *Auditor) userAlerts(ctx context.Context, tx *sql.Tx, b ledger.Block) error {
	if b.CaseRef != "" {
		return nil
	}
	blocks, err := storedBlocks(ctx, tx, `SELECT envelope FROM public.blocks WHERE case_ref IS NULL AND n <= $1 ORDER BY n`, b.N)
	if err != nil {
		return err
	}
	changes, err := users.Changes(blocks)
	if err != nil {
		return err
	}
	if len(changes) == 0 || changes[len(changes)-1].Block != b.N {
		return nil // the block confirms no change of a user
	}
	c, earlier := changes[len(changes)-1], changes[:len(changes)-1]
	auditor := string(auth.Auditor)
	// The first Auditor of a ledger is made at installation, before which there was nobody to take over.
	if (c.Role == auditor || c.WasRole == auditor) &&
		slices.ContainsFunc(earlier, func(e users.Change) bool { return e.Role == auditor }) {
		return a.changeAlert(ctx, tx, AlertAuditorChanged, c, "the record of an Auditor was changed")
	}
	return nil
}

// changeAlert stores one alert about the confirmed change c.
func (a *Auditor) changeAlert(ctx context.Context, tx *sql.Tx, kind string, c users.Change, what string) error {
	parts := []string{fmt.Sprintf("%s in block %d: user %s, role %s", what, c.Block, c.UserID, c.Role)}
	if c.WasRole == "" {
		parts = append(parts, "a new user")
	}
	if !c.Active {
		parts = append(parts, "deactivated")
	}
	if c.Reset != "" {
		parts = append(parts, "reset of "+c.Reset)
	}
	parts = append(parts, "proposed by "+c.ProposedBy, "confirmed by "+c.ConfirmedBy)
	reason := strings.Join(parts, ", ")
	if _, err := a.raise(ctx, tx, kind, nil, reason); err != nil {
		return err
	}
	log.Printf("cms-auditor: alert: %s", reason)
	return nil
}
