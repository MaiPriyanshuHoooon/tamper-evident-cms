package workflow

// Actions of an acting officer (FR-AUTH-06, FR-WF-11, ADR-035). Such a block names in "for" the person acted
// for, in "role" the role acted in, and is signed with the acting officer's own DSC. It is allowed only while an
// appointment is in force at the time of saving.

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// actingLookup tells the appointment of a user in force at a time, as of the block being checked.
type actingLookup func(ctx context.Context, userID string, at time.Time) (users.Appointment, bool, error)

// historyActing reads appointments as they were just before block n.
func historyActing(h users.History, n int64) actingLookup {
	return func(_ context.Context, userID string, at time.Time) (users.Appointment, bool, error) {
		a, ok := h.Acting(n, userID, at)
		return a, ok, nil
	}
}

// liveActing is ActingAt for a new block.
func liveActing(tx *sql.Tx, roots *x509.CertPool, lists *auth.RevocationLists) actingLookup {
	return func(ctx context.Context, userID string, at time.Time) (users.Appointment, bool, error) {
		return ActingAt(ctx, tx, userID, at, roots, lists)
	}
}

// ActingAt returns the appointment of userID in force at time at, from the ledger as tx sees it. The two blocks
// that made it, and every user block before them, must carry signatures that hold: an appointment that somebody
// put into the database gives no rights, also not one signed by users put into it first.
//
// limit: once an appointment was ever proposed, every block of no case is read, as when a case is opened. Until
// then one query that looks for such a block answers.
func ActingAt(ctx context.Context, tx *sql.Tx, userID string, at time.Time, roots *x509.CertPool,
	lists *auth.RevocationLists) (users.Appointment, bool, error) {
	var proposed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_blocks WHERE case_ref IS NULL
		AND position($1::bytea in envelope) > 0)`, []byte(`"content":{"action":"acting.proposed",`)).Scan(&proposed); err != nil {
		return users.Appointment{}, false, fmt.Errorf("workflow: appointments: %w", err)
	}
	if !proposed {
		return users.Appointment{}, false, nil
	}
	h, err := userHistory(ctx, tx)
	if err != nil {
		return users.Appointment{}, false, fmt.Errorf("workflow: appointments: %w", err)
	}
	a, ok := h.Acting(math.MaxInt64, userID, at)
	if !ok {
		return users.Appointment{}, false, nil
	}
	err = h.CheckAppointment(ctx, a.Proposal, roots, lists.ForSavedBlocks())
	if errors.Is(err, auth.ErrSigner) {
		// Somebody wrote it into the database: it gives nothing, and the officer keeps the own role.
		slog.Error("workflow: an appointment that rests on a signature that does not hold", "proposal", a.Proposal, "err", err)
		return users.Appointment{}, false, nil
	}
	if err != nil {
		return users.Appointment{}, false, fmt.Errorf("workflow: appointment %s: %w", a.Proposal, err)
	}
	return a, true, nil
}

// OwnMayTake reports whether the officer of role actor may take the action on the case in that role. When it
// reports false, an acting officer takes it for the person acted for. prior are the blocks of the case.
func OwnMayTake(c cases.Content, role auth.Role, prior *cases.Log) bool {
	if CheckRole(c.Action, role) != nil {
		return false
	}
	// An analyst may comment only on a case in which he or she has an item.
	c.Role = string(role)
	return c.Action != actionComment || checkComment(c, prior) == nil
}

// checkActing refuses a block that says "for" unless its actor, whose present record is u, acts for that person
// in the block's role at the time of saving, and could not take the action in the own role.
func checkActing(ctx context.Context, c cases.Content, u user, savedAt time.Time, prior *cases.Log, who userLookup,
	acting actingLookup) error {
	refused := func(format string, a ...any) error {
		return fmt.Errorf("%w: %w: "+format, append([]any{cases.ErrRefused, auth.ErrSigner}, a...)...)
	}
	a, ok, err := acting(ctx, c.Actor, savedAt)
	if err != nil {
		return err
	}
	// Nothing signed before the confirmation becomes good by it.
	if !ok || a.For != c.For || string(a.Role) != c.Role || !u.active || c.Time.Before(a.Confirmed) {
		return refused("%s does not act for %s as %s at this time", c.Actor, c.For, c.Role)
	}
	// Asked for, so that the working row of the person acted for is compared with the record too.
	absent, err := who(ctx, c.For)
	if err != nil {
		return err
	}
	if !absent.active || absent.role != a.Role {
		return refused("%s is not an active %s", c.For, c.Role)
	}
	if OwnMayTake(c, u.role, prior) {
		return refused("%s takes %s in the own role", c.Actor, c.Action)
	}
	return nil
}

// officeRecord reports whether rec is one that the Lab Manager in office may correct when the appointment of its
// signer is over: an acceptance signed by an acting officer (ADR-035).
func officeRecord(rec cases.Record) bool { return rec.Action == actionAccepted && rec.For != "" }

// stillStands reports whether the appointment under which rec was signed is in force at at. A later appointment of
// the same officer is another one.
func stillStands(ctx context.Context, rec cases.Record, at time.Time, acting actingLookup) (bool, error) {
	a, ok, err := acting(ctx, rec.Actor, at)
	return ok && string(a.Role) == rec.Role && !rec.SavedAt.Before(a.From) && !rec.SavedAt.Before(a.Confirmed), err
}

// checkOfficeCorrection refuses a correction by another than the signer while the appointment under which the signer
// acted is still in force. checkCorrection refuses every other correction by another.
func checkOfficeCorrection(ctx context.Context, c cases.Content, savedAt time.Time, prior *cases.Log,
	acting actingLookup) error {
	if c.Action != actionCorrected {
		return nil
	}
	corr, err := cases.ParseCorrection(c.Data)
	if err != nil {
		return invalid(err)
	}
	rec, ok, err := prior.Current(corr.Block)
	if err != nil || !ok || rec.Actor == c.Actor {
		return err
	}
	stands, err := stillStands(ctx, rec, savedAt, acting)
	if err == nil && stands {
		err = fmt.Errorf("%w: %w: %s still acts, and alone corrects what was signed while acting",
			cases.ErrRefused, auth.ErrSigner, rec.Actor)
	}
	return err
}

// CheckOfficeCorrection is that refusal for an action that nobody has signed yet (Check), judged at at.
func CheckOfficeCorrection(ctx context.Context, tx *sql.Tx, raw []byte, at time.Time, roots *x509.CertPool,
	lists *auth.RevocationLists) error {
	c, err := cases.ReadContent(raw)
	if err != nil || c.Action != actionCorrected {
		return err
	}
	blocks, err := ledger.CaseBlocks(ctx, tx, c.Case)
	if err != nil {
		return err
	}
	_, prior, err := readCase(blocks)
	if err != nil {
		return err
	}
	return checkOfficeCorrection(ctx, c, at, prior, liveActing(tx, roots, lists))
}

// OfficeMayCorrect reports whether a Lab Manager who did not sign block n of the case that log holds may correct it
// at at.
func OfficeMayCorrect(ctx context.Context, tx *sql.Tx, log *cases.Log, n int64, at time.Time, roots *x509.CertPool,
	lists *auth.RevocationLists) (bool, error) {
	rec, ok, err := log.Current(n)
	if err != nil || !ok || !officeRecord(rec) {
		return false, err
	}
	stands, err := stillStands(ctx, rec, at, liveActing(tx, roots, lists))
	return !stands, err
}

// checkBothSides refuses an acting officer who would name himself or herself as a party of the action taken for
// another (FR-WF-11): as analyst of an item, as the present analyst who hands it over, or as a second signer.
// That the officer did earlier work of the case is refused by checkSelfReview, as for anyone. Data that cannot be
// read is left to the checks of the action.
func checkBothSides(c cases.Content, prior *cases.Log) error {
	if c.For == "" {
		return nil
	}
	var named []string
	switch c.Action {
	case actionAssigned:
		if list, err := ParseAssignment(c.Data); err == nil {
			for _, a := range list {
				named = append(named, a.Analyst)
			}
		}
	case actionReassigned:
		r, err := parseReassignment(c.Data)
		if err != nil {
			return nil
		}
		by, err := assignedAnalysts(prior)
		if err != nil {
			return err
		}
		named = append(named, r.analyst)
		for _, mark := range r.marks {
			named = append(named, by[mark])
		}
	case actionResealAssigned:
		if _, analyst, err := parseResealAssigned(c.Data); err == nil {
			named = append(named, analyst)
		}
	case actionCorrected:
		if corr, err := cases.ParseCorrection(c.Data); err == nil {
			named = append(named, corr.LabManager)
		}
	case actionIOChanged:
		if _, newIO, err := parseIOChange(c.Data); err == nil {
			named = append(named, newIO)
		}
	}
	if slices.Contains(named, c.Actor) {
		return fmt.Errorf("%w: %q would be on both sides of %s", ErrSelfReview, c.Actor, c.Action)
	}
	return nil
}
