package api

// Holds and alerts on the main server: the Lab Manager sees them and signs the release second (FR-ALR-01,
// FR-ALR-04, SDS §11). Everything is asked of the Auditor server, which alone places and ends a hold.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

var (
	// An empty list would tell the Lab Manager that there is no alert, so it is never given for no answer.
	noAlerts = refusal{http.StatusConflict, "no_auditor",
		"The Auditor server cannot be reached, so the alerts and holds cannot be shown. Try again later."}
	releaseRefused = refusal{http.StatusConflict, "release_refused",
		"The Auditor server did not take this signature. Open the page again."}
)

// auditorError stands for an answer of the Auditor server that did not come.
func auditorError(err error) error {
	if errors.Is(err, feed.ErrNoAnswer) {
		slog.Warn("api: the Auditor server did not answer", "err", err)
		return noAlerts
	}
	return err
}

type incidentView struct {
	Alert       int64     `json:"alert"`
	CaseRef     string    `json:"case_ref"` // "" is the whole ledger
	Since       time.Time `json:"since"`
	Differences []any     `json:"differences"`
	More        int       `json:"more_differences,omitempty"`
	Content     []byte    `json:"content,omitempty"`
	// Ended is set when the hold ended by itself and the signatures are missing (D-74).
	Ended *time.Time `json:"ended,omitempty"`
}

type alerts struct{ actions *actions }

func (h alerts) list(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	ctx, auditor := r.Context(), h.actions.cfg.Auditor
	all, err := auditor.Alerts(ctx)
	if err != nil {
		refuse(w, auditorError(err))
		return
	}
	incidents, err := auditor.Incidents(ctx)
	if err != nil {
		refuse(w, auditorError(err))
		return
	}
	views := []incidentView{}
	for _, i := range incidents {
		views = append(views, incidentView{i.Alert, i.CaseRef, i.Since, i.Differences, i.More, i.Content, i.Ended})
	}
	if all == nil {
		all = []feed.Alert{}
	}
	keys, err := h.auditorKeys(ctx)
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, m{"alerts": all, "incidents": views, "auditor_key": keys})
}

// release passes the signature of the signed-in officer over a release to the Auditor server. It is checked here
// first, so that the officer reads why it is not accepted; the Auditor checks it again.
func (h alerts) release(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ctx := r.Context()
	var f struct {
		Content []byte `json:"content"`
		signature
	}
	alert, err := strconv.ParseInt(r.PathValue("alert"), 10, 64)
	if err != nil {
		refuse(w, notFound)
		return
	}
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	if err := h.sendRelease(ctx, sess, alert, f.Content, f.signature); err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, m{"signed": true})
}

func (h alerts) sendRelease(ctx context.Context, sess *auth.Session, alert int64, content []byte, sig signature) error {
	var c struct {
		Case string `json:"case"`
		Data struct {
			AlertNo int64 `json:"alert_no"`
		} `json:"data"`
	}
	if err := json.Unmarshal(content, &c); err != nil || c.Data.AlertNo != alert {
		return releaseRefused
	}
	if c.Case != "" {
		auditlog.About(ctx, "", c.Case)
	}
	cfg := h.actions.cfg
	u, found, err := cfg.accounts().Registered(ctx, sess.UserID)
	if err == nil && !found {
		err = errors.New("api: the user of the session is not there")
	}
	if err != nil {
		return err
	}
	s, err := h.actions.dsc(ctx, sess.UserID, sig)
	if err != nil {
		return err
	}
	if err := auth.CheckSignature(ctx, h.actions.lists, s, content, cfg.Roots, u.CertSHA256, h.actions.now().UTC()); err != nil {
		return err
	}
	switch err := cfg.Auditor.SignRelease(ctx, content, s); {
	case errors.Is(err, feed.ErrRefused):
		slog.Warn("api: the Auditor server refused a release", "err", err)
		return releaseRefused
	case err != nil:
		return auditorError(err)
	}
	return nil
}

// maintenance tells every signed-in user of the maintenance window: who works and until when (FR-AUD-10). The
// text to sign goes to the Lab Manager only. While the Auditor does not answer, its last signed answer counts.
func (h alerts) maintenance(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ctx, cfg := r.Context(), h.actions.cfg
	window, err := cfg.Auditor.Maintenance(ctx)
	if errors.Is(err, feed.ErrNoAnswer) {
		slog.Warn("api: the Auditor server did not answer", "err", err)
		window, err = h.storedWindow(ctx)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	if window != nil && sess.Role != auth.LabManager {
		window.Content = nil
	}
	writeJSON(w, m{"window": window})
}

func (h alerts) storedWindow(ctx context.Context) (*feed.Window, error) {
	from, until, err := workflow.StoredWindow(ctx, h.actions.cfg.DB, h.actions.cfg.Auditor)
	now := h.actions.now()
	if err != nil || until.IsZero() || !now.Before(until) {
		return nil, err
	}
	return &feed.Window{From: from, Until: until, Open: !now.Before(from)}, nil
}

// auditorKeys is the Auditor's keys as the ledger records them, and the change that waits for the Lab Manager
// (F6.21, ADR-049). He signs it as a release is signed, with the alert number 0.
func (h alerts) auditorKeys(ctx context.Context) (m, error) {
	auditor := h.actions.cfg.Auditor
	keys, err := auditor.Keys(ctx)
	if err != nil {
		return nil, err
	}
	change, err := auditor.ProposedKeyChange(ctx)
	if err != nil {
		return nil, auditorError(err)
	}
	return m{"keys": keys.Ranges(), "change": change}, nil
}

// lasting returns the number of incidents that are not released.
func lasting(incidents []feed.Incident) int {
	seen := map[int64]bool{}
	for _, i := range incidents {
		seen[i.Alert] = true
	}
	return len(seen)
}
