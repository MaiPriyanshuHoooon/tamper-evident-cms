package workflow

// The blocks that the Auditor makes, on the main server: those of a hold (FR-ALR-04, SDS §7) and of a
// maintenance window (FR-AUD-10, SDS §7.5). The Auditor makes them; the main server checks
// them, saves them as its next blocks and sends them back with the others.

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// maxHoldAhead is how far the time signed on a hold block may lie after the time of saving. It has no limit the
// other way: the second signature of a release may come days after the content was made.
const maxHoldAhead = time.Minute

// holdSigners is who signs each hold, window and clock record, in this order. hold.placed and hold.ended are not
// an officer's.
var holdSigners = map[string][]auth.Role{
	actionIncidentRestore: {auth.Auditor},
	actionClockCompared:   {auth.Auditor},
	actionHoldReleased:    {auth.Auditor, auth.LabManager},
	actionWindowOpened:    {auth.Auditor, auth.LabManager},
	actionWindowClosed:    {auth.Auditor, auth.LabManager},
	// The change of the Auditor server's key (F6.21, ADR-049): the same two persons.
	ledger.ActionKeyChanged: {auth.Auditor, auth.LabManager},
}

// HoldActions lists the actions of holdSigners, sorted.
func HoldActions() []string { return slices.Sorted(maps.Keys(holdSigners)) }

// checkHold checks who signed hold block n: incident.restored an Auditor; hold.released an Auditor and then the
// Lab Manager, each with the certificate they held then. hold.placed and hold.ended are signed with the Auditor
// server's key, which is checked where that key is at hand (serverSigned).
func checkHold(ctx context.Context, action, actor string, e ledger.Envelope, h users.History, n int64,
	roots *x509.CertPool, lists *auth.RevocationLists) error {
	if action == actionHoldPlaced {
		return nil
	}
	if action == actionHoldEnded {
		if len(e.Signatures) != 1 || actor != users.ServerName || e.Signatures[0].By != actor {
			return fmt.Errorf("%w: %s is made by the Auditor server alone", auth.ErrSigner, action)
		}
		return nil
	}
	roles, ok := holdSigners[action]
	if !ok {
		return fmt.Errorf("%w: %q is not a hold action", ErrWrongKind, action)
	}
	if len(e.Signatures) != len(roles) || e.Signatures[0].By != actor {
		return fmt.Errorf("%w: %s needs %d signatures, the first by its actor", ErrWrongKind, action, len(roles))
	}
	var signed struct {
		Time time.Time `json:"time"`
		For  string    `json:"for"`
	}
	if err := json.Unmarshal(e.Content, &signed); err != nil {
		return fmt.Errorf("workflow: %s: %w", action, err)
	}
	// An acting officer has no duty in a hold (ADR-035).
	if signed.For != "" {
		return fmt.Errorf("%w: %s is not taken for another", auth.ErrSigner, action)
	}
	if signed.Time.Sub(e.SavedAt) > maxHoldAhead {
		return fmt.Errorf("%w: signed %s, saved %s", ledger.ErrClockSkew, signed.Time, e.SavedAt)
	}
	for i, s := range e.Signatures {
		u, known := h.At(n, s.By)
		if !known || !u.Active || u.Role != roles[i] {
			return fmt.Errorf("%w: %s is not an active %s", ErrRole, s.By, roles[i])
		}
		if err := auth.CheckSignature(ctx, lists, s, e.Content, roots, u.CertSHA256, e.SavedAt); err != nil {
			return fmt.Errorf("workflow: %s: %w", action, err)
		}
	}
	return nil
}

// serverSigned tells the hold blocks that the Auditor server signs alone, with its own key.
func serverSigned(action string) bool { return action == actionHoldPlaced || action == actionHoldEnded }

// blockHead is what is read of a stored content to tell a hold block.
type blockHead struct {
	Action string `json:"action"`
	Actor  string `json:"actor"`
}

// checkWholeHold is checkHold for a block of no case; other blocks of no case pass.
func checkWholeHold(ctx context.Context, b ledger.Block, h users.History, roots *x509.CertPool, lists *auth.RevocationLists) error {
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		return err
	}
	var c blockHead
	if err := json.Unmarshal(e.Content, &c); err != nil {
		return err
	}
	switch c.Action {
	case actionHoldPlaced, actionHoldEnded, actionIncidentRestore, actionHoldReleased, actionWindowOpened, actionWindowClosed, actionClockCompared,
		ledger.ActionKeyChanged:
		return checkHold(ctx, c.Action, c.Actor, e, h, b.N, roots, lists)
	}
	return nil
}

// SyncHolds brings the holds up to date: it stores the Auditor's list, then saves each hold block that the
// Auditor offers and this ledger does not have, after the checks above. It returns the number of blocks saved.
// cms-server calls it regularly; it sends nothing.
func (g Guard) SyncHolds(ctx context.Context) (int, error) {
	fail := func(saved int, err error) (int, error) { return saved, fmt.Errorf("workflow: holds: %w", err) }
	// The texts of a maintenance window are saved inside it: they are not actions on a case.
	if _, err := g.Holds(ctx, ""); err != nil && !errors.Is(err, ErrWindow) {
		return fail(0, err)
	}
	blocks, err := g.Auditor.SystemBlocks(ctx)
	if err != nil {
		return fail(0, err)
	}
	if len(blocks) == 0 {
		return 0, nil
	}
	lists, err := g.Lists.Loaded(ctx)
	if err != nil {
		return fail(0, err)
	}
	saved := 0
	var failed []error
	stopped := map[holdKey]bool{}
	for _, s := range blocks {
		key, err := holdKeyOf(s.Content)
		if err != nil {
			return fail(saved, err)
		}
		// A later block of a hold or of a window stands on the earlier one; the others do not.
		if stopped[key] {
			continue
		}
		added, err := g.saveHoldBlock(ctx, lists, s)
		if err != nil {
			stopped[key] = true
			failed = append(failed, err)
		}
		if added {
			saved++
		}
	}
	if err := errors.Join(failed...); err != nil {
		return fail(saved, err)
	}
	return saved, nil
}

// checkKeyChange refuses a change of key that does not replace the key this server takes now. A planned change is
// also refused while an earlier record has no receipt: if the Auditor server then held that record, it would refuse
// the change, and nothing saved after the change could reach it, the release of the hold among it.
func (g Guard) checkKeyChange(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
	change, err := ledger.ReadKeyChange(next.Envelope)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWrongKind, err)
	}
	keys, err := g.Auditor.Keys(ctx)
	if err != nil {
		return err
	}
	if !change.Old.Equal(keys.Last()) {
		return fmt.Errorf("%w: the change of key does not replace the key that counts now", ErrWrongKind)
	}
	if change.Reason == ledger.KeyPlanned {
		var waits bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_blocks b
			WHERE NOT EXISTS (SELECT 1 FROM receipts r WHERE r.n = b.n))`).Scan(&waits); err != nil {
			return err
		}
		if waits {
			return fmt.Errorf("%w: a planned change of key waits while a record has no receipt of the Auditor", ErrWrongKind)
		}
	}
	return nil
}

// SyncKey saves the change of the Auditor's key that both have signed, if one waits (F6.21, ADR-049). It asks
// nothing that needs the Auditor's signature: after a loss or theft no answer of the new key is taken before this.
func (g Guard) SyncKey(ctx context.Context) (bool, error) {
	fail := func(err error) (bool, error) {
		return false, fmt.Errorf("workflow: change of the Auditor's key: %w", err)
	}
	change, err := g.Auditor.KeyChangeBlock(ctx)
	if err != nil {
		return fail(err)
	}
	if change == nil {
		return false, nil
	}
	lists, err := g.Lists.Loaded(ctx)
	if err != nil {
		return fail(err)
	}
	var head blockHead
	if err := json.Unmarshal(change.Content, &head); err != nil {
		return fail(err)
	}
	if head.Action != ledger.ActionKeyChanged {
		return fail(fmt.Errorf("%w: %q", ErrWrongKind, head.Action))
	}
	saved, err := g.saveHoldBlock(ctx, lists, *change)
	if err != nil {
		return fail(err)
	}
	return saved, nil
}

// holdKey names what a later block stands on: a hold, by the alert it came from and its case, empty for the whole
// ledger; or a maintenance window, whose closing stands on its opening. A text of neither stands alone, by its ID.
type holdKey struct {
	alert   int64
	caseRef string
	window  int64
	alone   string
}

func holdKeyOf(content []byte) (holdKey, error) {
	var c struct {
		Case string `json:"case"`
		ID   string `json:"id"`
		Data struct {
			Alert  int64 `json:"alert_no"`
			Window int64 `json:"window"`
		} `json:"data"`
	}
	if err := json.Unmarshal(content, &c); err != nil {
		return holdKey{}, err
	}
	key := holdKey{alert: c.Data.Alert, caseRef: c.Case, window: c.Data.Window}
	if key.alert == 0 && key.window == 0 {
		key.alone = c.ID
	}
	return key, nil
}

// saveHoldBlock checks and saves one system block. saved is false when it was saved before.
func (g Guard) saveHoldBlock(ctx context.Context, lists *auth.RevocationLists, s ledger.Signed) (saved bool, err error) {
	var c blockHead
	if err := json.Unmarshal(s.Content, &c); err != nil {
		return false, err
	}
	_, id, err := ledger.ReadContent(s.Content)
	if err != nil {
		return false, err
	}
	// Saved before and not yet with the Auditor.
	var there bool
	if err := g.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_blocks WHERE action_id = $1)`, id).
		Scan(&there); err != nil {
		return false, err
	}
	if there {
		return false, nil
	}
	check := func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		if _, err := cases.ReadBlock(next); next.CaseRef != "" && err != nil {
			return err
		}
		h, err := userHistory(ctx, tx)
		if err != nil {
			return err
		}
		e, err := ledger.ParseEnvelope(next.Envelope)
		if err != nil {
			return err
		}
		if serverSigned(c.Action) {
			signed := false
			if len(s.Signatures) == 1 {
				if signed, err = g.Auditor.SignedByAuditor(ctx, s.Content, s.Signatures[0], next.N); err != nil {
					return err
				}
			}
			if !signed {
				return fmt.Errorf("%w: %s is not signed by the Auditor server", auth.ErrSigner, c.Action)
			}
		}
		if c.Action == ledger.ActionKeyChanged {
			if err := g.checkKeyChange(ctx, tx, next); err != nil {
				return err
			}
		}
		// Also refuses every action that is not one of these.
		return checkHold(ctx, c.Action, c.Actor, e, h, next.N, g.Roots, lists)
	}
	_, err = ledger.AppendChecked(ctx, g.DB, s, g.Now().UTC().Truncate(time.Second), check)
	if errors.Is(err, ledger.ErrIDUsed) { // saved by another run meanwhile
		return false, nil
	}
	return err == nil, err
}
