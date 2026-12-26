package auditor

// What the two servers' pages are told of the maintenance window (FR-AUD-10, SDS §11).

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// windowNow is the window that is not closed, or the proposal that waits for the Lab Manager. Content is the
// text for the Lab Manager to sign, once the Auditor has: the opening, or the closing when Closing is true.
type windowNow struct {
	What     string     `json:"what"`
	Workers  string     `json:"workers"`
	Versions string     `json:"versions"`
	From     time.Time  `json:"from"`
	Until    time.Time  `json:"until"`
	Open     bool       `json:"open"`
	Ended    *time.Time `json:"ended,omitempty"`
	Closing  bool       `json:"closing"`
	Signers  []string   `json:"signers"`
	Content  []byte     `json:"content"`
}

func (a *Auditor) signersOfWindow(p prepared) []string {
	out := []string{}
	for _, s := range p.signatures {
		out = append(out, s.By)
	}
	return out
}

// windowToShow is nil when no window is agreed or proposed.
func (a *Auditor) windowToShow(ctx context.Context) (*windowNow, error) {
	if err := a.EndWindows(ctx); err != nil {
		return nil, err
	}
	ws, err := readWindows(ctx, a.conn)
	if err != nil || len(ws) == 0 {
		return nil, err
	}
	w, agreed := unfinished(ws)
	if !agreed {
		if w = ws[len(ws)-1]; w.agreed() || a.now().After(w.From) {
			return nil, nil
		}
	}
	opening, known, err := a.readPrepared(ctx, a.conn, `window_id = $1 AND action = $2`, w.ID, actionWindowOpened)
	if err != nil || !known || len(opening.signatures) == 0 {
		return nil, err
	}
	out := &windowNow{What: w.What, Workers: w.Workers, Versions: w.Versions, From: w.From, Until: w.Until,
		Open: w.open(a.now()), Signers: a.signersOfWindow(opening)}
	waiting := opening
	switch {
	case !w.Ended.IsZero():
		out.Ended = &w.Ended
		return out, nil
	case agreed:
		closing, known, err := a.readPrepared(ctx, a.conn, `window_id = $1 AND action = $2`, w.ID, actionWindowClosed)
		if err != nil || !known || len(closing.signatures) != 1 {
			return out, err
		}
		waiting, out.Closing = closing, true
	}
	if err := a.signersStand(ctx, a.conn, waiting); err == nil {
		out.Content = waiting.content
	} else {
		log.Printf("cms-auditor: the maintenance window cannot be signed as it is: %v", err)
		out.Closing = false
	}
	return out, nil
}

// getMaintenance answers the main server.
func (a *Auditor) getMaintenance(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	window, err := a.windowToShow(r.Context())
	if err != nil {
		log.Print(err)
		http.Error(w, "the maintenance window could not be read", http.StatusInternalServerError)
		return
	}
	answerJSON(w, "the maintenance window", map[string]any{"window": window})
}

type windowRecord struct {
	What     string        `json:"what"`
	Workers  string        `json:"workers"`
	Versions string        `json:"versions"`
	From     time.Time     `json:"from"`
	Until    time.Time     `json:"until"`
	Ended    *time.Time    `json:"ended"`
	EndedBy  string        `json:"ended_by"`
	Matched  *time.Time    `json:"matched"`
	Signers  []string      `json:"signers"`
	Entries  []WindowEntry `json:"entries"`
	Commands []windowLine  `json:"commands"`
	More     int           `json:"more"` // commands not shown
}

// windowLine is one command of the emergency account, as the page shows it.
type windowLine struct {
	Time       time.Time `json:"time"`
	Command    string    `json:"command"`
	Migration  bool      `json:"migration"`
	Unreadable bool      `json:"unreadable"`
	NotFull    bool      `json:"not_full"`
	// NotRecorded: kept before the marks were, so Migration says nothing.
	NotRecorded bool     `json:"not_recorded"`
	Touches     []string `json:"touches"`
}

// recordOf is one window as a list shows it.
func recordOf(w Window) windowRecord {
	at := func(t time.Time) *time.Time { return nullTime(sql.NullTime{Time: t, Valid: !t.IsZero()}) }
	commands := make([]windowLine, len(w.Commands))
	for j, l := range w.Commands {
		commands[j] = windowLine{l.Time, l.Command, l.Migration, l.Unreadable, l.NotFull, l.NotRecorded, l.Touches}
	}
	return windowRecord{w.What, w.Workers, w.Versions, w.From, w.Until, at(w.Ended), w.EndedBy, at(w.Matched),
		w.Signers, w.Entries, commands, w.More}
}

func (a *Auditor) pageMaintenance(r *http.Request) (any, error) {
	current, err := a.windowToShow(r.Context())
	if err != nil {
		return nil, err
	}
	windows, err := a.Windows(r.Context())
	if err != nil {
		return nil, err
	}
	out := []windowRecord{}
	for i := len(windows) - 1; i >= 0 && len(out) < listed; i-- {
		if w := windows[i]; !w.Agreed.IsZero() {
			out = append(out, recordOf(w))
		}
	}
	return map[string]any{"window": current, "windows": out}, nil
}

func (a *Auditor) postWindow(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		End      bool      `json:"end"`
		What     string    `json:"what"`
		Workers  string    `json:"workers"`
		Versions string    `json:"versions"`
		From     time.Time `json:"from"`
		Until    time.Time `json:"until"`
	}
	if !readBody(w, r, &f) {
		return
	}
	var content []byte
	var err error
	if f.End {
		content, err = a.PrepareWindowEnd(r.Context(), sess.UserID)
	} else {
		content, err = a.PrepareWindow(r.Context(), WindowPlan{What: f.What, Workers: f.Workers, Versions: f.Versions,
			From: f.From, Until: f.Until}, sess.UserID)
	}
	if err != nil {
		answerError(w, err)
		return
	}
	answer(w, map[string]any{"content": content})
}

// signWindowPage takes the signature of the signed-in officer over a text of a window.
func (a *Auditor) signWindowPage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	a.signPrepared(w, r, sess, func(p prepared) error {
		if !isWindowAction(p.action) {
			return refusedf("this content is not of a maintenance window")
		}
		return nil
	})
}
