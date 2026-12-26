package api

// GET /api/reminders (F5.16): what waits for the signed-in officer and that he or she can act on: cases that are due,
// broken seals for the Lab Manager, and DSCs that end soon. Worked out on every read, with a fixed number of
// queries; nothing is stored. Admin and Auditor accounts get no case data.

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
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
	where, args := `due_date <= $1 OR case_ref IN (SELECT case_ref FROM items WHERE status = 'seal_broken')`, []any{soon}
	if roles[0] == auth.IO {
		where, args = `io = $1 AND due_date <= $2`, []any{userID, soon}
	}
	list, err := readCases(ctx, tx, where, args...)
	if err != nil {
		return nil, nil, err
	}
	due, seals := []dueCase{}, []sealWaiting{}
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
		if step := stepOf(c, userID, roles); step != "" {
			due = append(due, dueCase{c.ref, c.due, c.due < today.Format(time.DateOnly), step})
		}
	}
	slices.SortStableFunc(due, func(a, b dueCase) int { return strings.Compare(a.DueDate, b.DueDate) })
	return due, seals, nil
}

// stepOf is the step on a case that is this officer's to take, "" for none. A case whose report is released has none.
func stepOf(c *listedCase, userID string, roles []auth.Role) string {
	has := func(r auth.Role) bool { return slices.Contains(roles, r) }
	// Nobody reviews the own work.
	own := slices.ContainsFunc(c.items, func(i listedItem) bool { return i.analyst == userID })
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
		if has(auth.TeamLead) && !own {
			return "technical_review"
		}
	case workflow.CaseFinalReview:
		if has(auth.LabManager) && !own {
			return "final_review"
		}
	}
	return ""
}

// signerOf is the text of the index ledger_blocks_signer: the user ID of the first signature of a block, with the
// quote that ends it. The query and the index must use the same expression.
const (
	signedMark = `'","signatures":[{"by":"'::bytea`
	signerFrom = `substring(envelope from position(` + signedMark + ` in envelope) + 23 for 80)`
	signerOf   = `substring(` + signerFrom + ` for position('\x22'::bytea in ` + signerFrom + `))`
)

// endingCertificates are the DSCs that end within 30 days: the officer's own, and for the Super Admin those of every
// active account. The server keeps no certificate by itself, so it is taken from the newest block that the officer
// signed first.
//
// limit: a certificate under which nothing has been signed yet is not known here. The upgrade path is to keep the
// end date of the certificate presented at sign-in.
func endingCertificates(ctx context.Context, tx *sql.Tx, sess *auth.Session, now time.Time) ([]endingCertificate, error) {
	out := []endingCertificate{}
	last := now.AddDate(0, 0, dscWithin)
	err := rows(ctx, tx, func(r *sql.Rows) error {
		var id, name string
		var fingerprint, envelope []byte
		if err := r.Scan(&id, &name, &fingerprint, &envelope); err != nil {
			return err
		}
		e, err := ledger.ParseEnvelope(envelope)
		if err != nil {
			return err
		}
		if len(e.Signatures) == 0 || len(e.Signatures[0].Certs) == 0 {
			return nil
		}
		der, err := base64.StdEncoding.DecodeString(e.Signatures[0].Certs[0])
		if err != nil {
			return err
		}
		// After a renewal the newest block may still hold the old certificate.
		if sum := sha256.Sum256(der); string(sum[:]) != string(fingerprint) {
			return nil
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return err
		}
		if !cert.NotAfter.After(last) {
			out = append(out, endingCertificate{name, cert.NotAfter.UTC().Format(stamp), id == sess.UserID})
		}
		return nil
	}, `SELECT u.user_id, u.name, u.cert_sha256, b.envelope FROM users u CROSS JOIN LATERAL (
			SELECT envelope FROM ledger_blocks WHERE position(`+signedMark+` in envelope) > 0
				AND `+signerOf+` = convert_to(u.user_id || '"', 'UTF8')
			ORDER BY n DESC LIMIT 1) b
		WHERE u.active AND ($1 OR u.user_id = $2) ORDER BY u.name, u.user_id`, sess.Role == auth.SuperAdmin, sess.UserID)
	slices.SortStableFunc(out, func(a, b endingCertificate) int { return strings.Compare(a.Until, b.Until) })
	return out, err
}
