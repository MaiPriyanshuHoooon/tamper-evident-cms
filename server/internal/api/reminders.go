package api

// GET /api/reminders (F5.16): what waits for the signed-in officer and that he or she can act on: cases that are due,
// broken seals for the Lab Manager, and DSCs that end soon. Worked out on every read, with a fixed number of
// queries; nothing is stored. Admin and Auditor accounts get no case data.

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	dueWithin = 7  // days before the legal due date from which a case is told
	dscWithin = 30 // days before a DSC ends from which it is told
)

type dueCase struct {
	CaseRef string `json:"case_ref"`
	DueDate string `json:"due_date"`
	Overdue bool   `json:"overdue"`
	Step    string `json:"step"`
}

type sealWaiting struct {
	CaseRef     string `json:"case_ref"`
	Mark        string `json:"mark"`
	Description string `json:"description"`
}

type endingCertificate struct {
	Name  string `json:"name"`
	Until string `json:"until"`
	Own   bool   `json:"own"`
}

func (l *lists) reminders(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	acted, err := l.cfg.actedIn(r.Context(), sess)
	if err != nil {
		refuse(w, err)
		return
	}
	roles := []auth.Role{sess.Role, acted}
	now := l.cfg.Now()
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		due, seals := []dueCase{}, []sealWaiting{}
		if slices.ContainsFunc(roles, func(r auth.Role) bool { return slices.Contains(officers, r) }) {
			due, seals, err = caseReminders(ctx, tx, sess.UserID, roles, now.In(ist))
			if err != nil {
				return nil, err
			}
		}
		certificates, err := endingCertificates(ctx, tx, sess, now)
		if err != nil {
			return nil, err
		}
		return m{"due": due, "seals": seals, "certificates": certificates}, nil
	})
}

// caseReminders reads the cases that are due or hold a broken seal. roles are the officer's own and the one acted in.
func caseReminders(ctx context.Context, tx *sql.Tx, userID string, roles []auth.Role, today time.Time) ([]dueCase, []sealWaiting, error) {
	soon := today.AddDate(0, 0, dueWithin).Format(time.DateOnly)
	list, err := remindable(ctx, tx, userID, roles, soon)
	if err != nil {
		return nil, nil, err
	}
	due, seals, pending := []dueCase{}, []sealWaiting{}, []*listedCase{}
	reviews := map[string]workflow.CaseState{} // the cases of pending that wait for a review this role takes
	for _, c := range list {
		if c.onHold { // no step can be taken
			continue
		}
		if slices.Contains(roles, auth.LabManager) {
			for _, i := range c.items {
				if i.status == string(workflow.ItemSealBroken) {
					seals = append(seals, sealWaiting{c.ref, i.mark, i.description})
				}
			}
		}
		// A reopened case has its report released already.
		if c.due == "" || c.due > soon || c.reopened != nil {
			continue
		}
		pending = append(pending, c)
		switch state := workflow.CaseState(c.status); {
		case state == workflow.CaseTechReview && slices.Contains(roles, auth.TeamLead),
			state == workflow.CaseFinalReview && slices.Contains(roles, auth.LabManager):
			reviews[c.ref] = state
		}
	}
	mayReview, err := workflow.MayReview(ctx, tx, userID, reviews)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range pending {
		if step := stepOf(c, userID, roles, mayReview[c.ref]); step != "" {
			due = append(due, dueCase{c.ref, c.due, c.due < today.Format(time.DateOnly), step})
		}
	}
	slices.SortStableFunc(due, func(a, b dueCase) int { return strings.Compare(a.DueDate, b.DueDate) })
	return due, seals, nil
}

// remindable reads the cases that can give the officer a reminder: those with a due date up to soon whose report
// is still to be released and, but for an IO, those with a broken seal. The finished cases of the past years are
// not read for their dates.
func remindable(ctx context.Context, tx *sql.Tx, userID string, roles []auth.Role, soon string) ([]*listedCase, error) {
	const due = `due_date <= $1 AND status NOT IN ('released', 'resealed', 'closed', 'erased')`
	if roles[0] == auth.IO {
		return readCases(ctx, tx, `io = $2 AND `+due, soon, userID)
	}
	return readCases(ctx, tx, `(`+due+`) OR case_ref IN (SELECT case_ref FROM items WHERE status = 'seal_broken')`, soon)
}

// stepOf is the step on a case that is this officer's to take, "" for none. A case whose report is released has none.
// mayReview says that the case waits for a review that the officer may take (FR-WF-11).
func stepOf(c *listedCase, userID string, roles []auth.Role, mayReview bool) string {
	has := func(r auth.Role) bool { return slices.Contains(roles, r) }
	switch workflow.CaseState(c.status) {
	case workflow.CaseRejected:
		if has(auth.IO) {
			return "returned"
		}
	case workflow.CaseSubmitted:
		if has(auth.LabManager) {
			return "accept"
		}
	case workflow.CaseAccepted:
		if has(auth.TeamLead) {
			return "assign"
		}
	case workflow.CaseAssigned, workflow.CaseInExamination:
		step := ""
		for _, i := range c.items {
			if i.analyst != userID || !openItem(c, i) || !analystCanWork(c, i) {
				continue
			}
			if accepts(c, i, "items.received") {
				return "receive"
			}
			step = "examine"
		}
		return step
	case workflow.CaseTechReview:
		if mayReview {
			return "technical_review"
		}
	case workflow.CaseFinalReview:
		if mayReview {
			return "final_review"
		}
	}
	return ""
}

// endingCertificates are the DSCs that end within 30 days: the officer's own, and for the Super Admin those of every
// active account. The server keeps no certificate, so the end date is that of the newest sign-in made with the
// registered one (ADR-054).
//
// limit: a certificate with which its officer has not signed in yet is not known here.
func endingCertificates(ctx context.Context, tx *sql.Tx, sess *auth.Session, now time.Time) ([]endingCertificate, error) {
	out := []endingCertificate{}
	err := rows(ctx, tx, func(r *sql.Rows) error {
		var id, name string
		var until time.Time
		if err := r.Scan(&id, &name, &until); err != nil {
			return err
		}
		out = append(out, endingCertificate{name, until.UTC().Format(stamp), id == sess.UserID})
		return nil
	}, `SELECT u.user_id, u.name, s.cert_not_after FROM users u CROSS JOIN LATERAL (
			SELECT cert_not_after FROM sign_ins WHERE user_id = u.user_id AND cert_sha256 = u.cert_sha256
			ORDER BY no DESC LIMIT 1) s
		WHERE u.active AND ($1 OR u.user_id = $2) AND s.cert_not_after <= $3
		ORDER BY s.cert_not_after, u.name, u.user_id`, sess.Role == auth.SuperAdmin, sess.UserID, now.AddDate(0, 0, dscWithin))
	return out, err
}
