package api

// What an acting officer gets (FR-AUTH-06, FR-AUTH-03, ADR-035): the case duties of the role acted in, and the
// reading they need, while an appointment is in force at this request. Not the oversight and administration of a
// Lab Manager. The rules of the appointment are those of package users; package workflow judges every block.

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// appointmentsRead is the key of what one request has read of appointments.
type appointmentsRead struct{}

type foundAppointment struct {
	a  users.Appointment
	ok bool
}

// readingOnce returns a context in which the appointment of a user is read from the ledger once. It is for the
// goroutine of one request.
func readingOnce(ctx context.Context) context.Context {
	return context.WithValue(ctx, appointmentsRead{}, map[string]foundAppointment{})
}

// appointment is the one of the officer in force now, as the request first read it.
func (cfg Config) appointment(ctx context.Context, userID string) (users.Appointment, bool, error) {
	seen, _ := ctx.Value(appointmentsRead{}).(map[string]foundAppointment)
	if f, read := seen[userID]; read {
		return f.a, f.ok, nil
	}
	var f foundAppointment
	err := readTx(ctx, cfg.DB, func(tx *sql.Tx) (err error) {
		f.a, f.ok, err = workflow.ActingAt(ctx, tx, userID, cfg.Now().UTC(), cfg.Roots, (&auth.RevocationLists{DB: cfg.DB}).In(tx))
		return err
	})
	if err == nil && seen != nil {
		seen[userID] = f
	}
	return f.a, f.ok, err
}

// actingRole is the role acted in now, "" for none.
func (cfg Config) actingRole(ctx context.Context, userID string) (auth.Role, error) {
	a, _, err := cfg.appointment(ctx, userID)
	return a.Role, err
}

// inRole is sess with the role acted in, for the checks of which case an officer may see. The session keeps its
// own role everywhere else.
func inRole(sess *auth.Session, role auth.Role) *auth.Session {
	s := *sess
	s.Role = role
	return &s
}

// mayStandIn reports whether an officer of the role can be appointed to act for another.
func mayStandIn(role auth.Role) bool { return role == auth.TeamLead || role == auth.Analyst }

// actedIn is the role the officer of sess acts in now, "" for none.
func (cfg Config) actedIn(ctx context.Context, sess *auth.Session) (auth.Role, error) {
	if !mayStandIn(sess.Role) {
		return "", nil
	}
	return cfg.actingRole(ctx, sess.UserID)
}

// reader is sess as it opens a case to read it. An analyst who acts for a Team Lead reads the cases a Team Lead
// may; a Team Lead reads every case already.
func (cfg Config) reader(ctx context.Context, sess *auth.Session) (*auth.Session, error) {
	if sess.Role != auth.Analyst {
		return sess, nil
	}
	role, err := cfg.actedIn(ctx, sess)
	if err != nil || role == "" {
		return sess, err
	}
	return inRole(sess, role), nil
}

// takes returns whom the officer of sess acts for, and in which role, when the action on the case is one that only
// the role acted in may take. Otherwise it returns the own role and "": also where neither may take it, so that
// the refusal is that of the own role.
func (cfg Config) takes(ctx context.Context, sess *auth.Session, action, caseRef string, data []byte) (auth.Role, string, error) {
	mayNot := workflow.CheckRole(action, sess.Role)
	if !mayStandIn(sess.Role) {
		return sess.Role, "", mayNot
	}
	a, ok, err := cfg.appointment(ctx, sess.UserID)
	if err != nil {
		return "", "", err
	}
	if !ok || workflow.CheckRole(action, a.Role) != nil {
		return sess.Role, "", mayNot
	}
	if mayNot == nil {
		own, err := cfg.ownMayTake(ctx, sess, action, caseRef, data)
		if err != nil || own {
			return sess.Role, "", err
		}
	}
	return a.Role, a.For, nil
}

// of returns sess as the content of a prepared action says it acts: in the own role, or in the role of an
// appointment that is still in force.
func (cfg Config) of(ctx context.Context, sess *auth.Session, c signedContent) (*auth.Session, error) {
	if c.For == "" {
		return sess, nil
	}
	a, ok, err := cfg.appointment(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	if !ok || a.For != c.For || string(a.Role) != c.Role {
		return nil, notAllowed
	}
	return inRole(sess, a.Role), nil
}

type actingRow struct {
	Proposal string `json:"proposal,omitempty"`
	UserID   string `json:"user_id,omitempty"`
	Name     string `json:"name,omitempty"`
	For      string `json:"for"`
	ForName  string `json:"for_name"`
	Role     string `json:"role"`
	From     string `json:"from"`
	Until    string `json:"until"`
	Ends     bool   `json:"ends,omitempty"` // of a waiting change: the early end of the appointment, not a new one
}

func rowOfAppointment(a users.Appointment, names map[string]string) actingRow {
	return actingRow{For: a.For, ForName: names[a.For], Role: string(a.Role),
		From: a.From.UTC().Format(stamp), Until: a.Until.UTC().Format(stamp)}
}

// acting lists the appointments that are confirmed and not over, and apart from them the proposals that wait for a
// second officer and can still be confirmed, for those who propose and confirm them.
func (l *lists) acting(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		_, names, _, err := people(ctx, tx)
		if err != nil {
			return nil, err
		}
		blocks, err := noCaseBlocks(ctx, tx)
		if err != nil {
			return nil, err
		}
		h, err := users.HistoryOf(blocks)
		if err != nil {
			return nil, err
		}
		out := []actingRow{}
		for _, a := range h.Appointments(l.cfg.Now()) {
			row := rowOfAppointment(a, names)
			row.Proposal, row.UserID, row.Name = a.Proposal, a.UserID, names[a.UserID]
			out = append(out, row)
		}
		pending, err := users.Pending(blocks)
		if err != nil {
			return nil, err
		}
		waiting := []actingRow{}
		for _, p := range pending {
			if p.Acting == nil || !l.cfg.Now().Before(p.Acting.Until) {
				continue
			}
			row := rowOfAppointment(*p.Acting, names)
			row.Proposal, row.UserID, row.Name, row.Ends = p.ID, p.Record.UserID, names[p.Record.UserID], p.Ends != ""
			waiting = append(waiting, row)
		}
		return m{"appointments": out, "waiting": waiting}, nil
	})
}

// ownMayTake is workflow.OwnMayTake for a comment that is not saved yet.
func (cfg Config) ownMayTake(ctx context.Context, sess *auth.Session, action, caseRef string, data []byte) (own bool, err error) {
	err = readTx(ctx, cfg.DB, func(tx *sql.Tx) error {
		blocks, err := ledger.CaseBlocks(ctx, tx, caseRef)
		if err != nil {
			return err
		}
		prior := &cases.Log{}
		for _, b := range blocks {
			read, err := cases.ReadBlock(b)
			if err != nil {
				return err
			}
			prior.Add(read)
		}
		own = workflow.OwnMayTake(cases.Content{Action: action, Actor: sess.UserID, Case: caseRef, Data: data}, sess.Role, prior)
		return nil
	})
	return own, err
}
