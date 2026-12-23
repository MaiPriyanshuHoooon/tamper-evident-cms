package api

// The court package and the print of its certificate (FR-CRT-01, FR-CRT-02, FR-AUD-05, FR-AUD-06; ADR-028). Both
// are plain GET addresses that a link of the page can fetch. courtpkg makes every check before the first byte, so a
// refusal is plain words with no file. Each request gives one audit event.

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func (l *lists) courtRoutes() []Route {
	roles := []auth.Role{auth.IO, auth.LabManager}
	return []Route{
		{Method: "GET", Path: "/api/cases/court-package", Roles: roles, Handle: l.courtPackage},
		{Method: "GET", Path: "/api/cases/certificate", Roles: roles, Handle: l.certificate},
	}
}

func (l *lists) courtPackage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	l.court(w, r, sess, courtpkg.Export, func(h http.Header, ref string) {
		h.Set("Content-Type", "application/zip")
		h.Set("Content-Disposition", `attachment; filename="`+packageName(ref)+`"`)
	})
}

func (l *lists) certificate(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	l.court(w, r, sess, courtpkg.PrintCertificate, func(h http.Header, _ string) {
		h.Set("Content-Type", "text/plain; charset=utf-8")
	})
}

// packageName is court-package-<case>.zip, with nothing that a file system or a header reads as anything else.
func packageName(ref string) string {
	return "court-package-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '-'
	}, ref) + ".zip"
}

// download is the answer of courtpkg. Its first byte sets the headers: until then the request can still be refused
// in plain words.
type download struct {
	w       http.ResponseWriter
	r       *http.Request
	head    func(http.Header)
	started bool
}

func (d *download) Write(p []byte) (int, error) {
	if !d.started {
		d.started = true
		h := d.w.Header()
		d.head(h)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		// courtpkg has queued the event of this request before it writes.
		auditlog.Written(d.r.Context())
	}
	return d.w.Write(p)
}

type courtMaker func(context.Context, workflow.Guard, courtpkg.Officer, string, io.Writer) error

func (l *lists) court(w http.ResponseWriter, r *http.Request, sess *auth.Session, make courtMaker, head func(http.Header, string)) {
	ref := r.URL.Query().Get("case")
	err := error(notFound)
	if utf8NoNUL(ref) {
		// Whose case it is first, so that another IO learns nothing of it.
		err = readTx(r.Context(), l.cfg.DB, func(tx *sql.Tx) error {
			_, err := ownCase(r.Context(), tx, sess, ref)
			return err
		})
	}
	if err == nil && l.cfg.Files == nil {
		err = errors.New("no file store is configured")
	}
	if err != nil {
		refuse(w, err)
		return
	}
	// Every stored file of the case is read before the first byte, and the reports are sent: longer than the
	// server's ordinary limit.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(uploadTime)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("api: the time limit of a court package was not extended", "err", err)
	}
	guard := guardFor(l.cfg, &auth.RevocationLists{DB: l.cfg.DB}, sess, address(r))
	out := &download{w: w, r: r, head: func(h http.Header) { head(h, ref) }}
	err = make(ownEntry(r), guard, courtpkg.Officer{ID: sess.UserID, Role: sess.Role}, ref, out)
	switch {
	case err == nil:
		return
	case out.started:
		slog.Error("api: a court package was not sent whole", "err", err)
		panic(http.ErrAbortHandler) // breaks the transfer off, so that a part is never taken for the whole
	case errors.Is(err, courtpkg.ErrNoCheckpoint):
		if ask := l.cfg.Auditor.AskFullCheck(r.Context()); ask != nil {
			slog.Error("api: no full check could be asked for", "err", ask)
			err = noAuditor
		} else {
			err = notChecked
		}
	case errors.Is(err, workflow.ErrOutOfOrder):
		err = notReleased
	case errors.Is(err, workflow.ErrRole):
		err = notFound
	}
	refuse(w, err)
}
