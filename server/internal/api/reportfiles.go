package api

// The bytes of reports and tool logs (F6.15, F5.3). GET /api/cases/report gives the IO of a case the released
// report, for the CMS page to hand to the signing program, which checks it with the Auditor itself (FR-AUD-12).
// GET /api/cases/file opens a report or tool log for the officer who reviews the case (FR-WF-07, FR-WF-10).
// Neither adds a ledger block: each call is one entry of the audit log (FR-LOG-01).

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// filesRoutes are the two calls above.
func (l *lists) filesRoutes() []Route {
	return []Route{
		{Method: "GET", Path: "/api/cases/report", Roles: []auth.Role{auth.IO}, Handle: l.releasedReport},
		{Method: "GET", Path: "/api/cases/file", Acting: true, Roles: []auth.Role{auth.TeamLead, auth.LabManager}, Handle: l.reviewFile},
	}
}

// ofItem finds the case of the request for this officer and, when the mark names an item of it, puts that item
// (and kind) into the audit entry. Only such a mark is written there: a query can hold anything.
func (l *lists) ofItem(r *http.Request, sess *auth.Session, kind string) (ref, mark string, err error) {
	ref, mark = r.URL.Query().Get("case"), r.URL.Query().Get("mark")
	if l.cfg.Files == nil {
		return ref, mark, errors.New("no file store is configured")
	}
	if !utf8NoNUL(ref) || !utf8NoNUL(mark) {
		return ref, mark, notFound
	}
	sess, err = l.cfg.reader(r.Context(), sess)
	if err != nil {
		return ref, mark, err
	}
	err = readTx(r.Context(), l.cfg.DB, func(tx *sql.Tx) error {
		if _, err := ownCase(r.Context(), tx, sess, ref); err != nil {
			return err
		}
		list, err := readCases(r.Context(), tx, `case_ref = $1`, ref)
		if err != nil {
			return err
		}
		if len(list) == 1 && slices.ContainsFunc(list[0].items, func(i listedItem) bool { return i.mark == mark }) {
			auditlog.About(r.Context(), strings.TrimSpace(mark+" "+kind), ref)
		}
		return nil
	})
	return ref, mark, err
}

func (l *lists) releasedReport(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ref, mark, err := l.ofItem(r, sess, "")
	var sha [32]byte
	if err == nil {
		guard := guardFor(l.cfg, &auth.RevocationLists{DB: l.cfg.DB}, sess, address(r))
		sha, err = guard.ReleasedReport(ownEntry(r), ref, mark)
	}
	l.sendFile(w, r, sha, "report", ref, mark, err)
}

// ownEntry is the context for a guard of these two calls. A failed check is recorded by the guard (case.check), and
// each call for a file still has its own entry, which names the item and the result.
func ownEntry(r *http.Request) context.Context {
	ctx, _ := auditlog.ForRequest(r.Context())
	return ctx
}

// reviewStep is the case state in which each reviewer opens the files.
var reviewStep = map[auth.Role]workflow.CaseState{
	auth.TeamLead: workflow.CaseTechReview, auth.LabManager: workflow.CaseFinalReview,
}

// reviewStepOf is the case state in which the officer opens the files: that of the own role, or, when the case is
// in the state of the role acted in, that one (FR-AUTH-06).
func (l *lists) reviewStepOf(ctx context.Context, sess *auth.Session, ref string) (workflow.CaseState, error) {
	own := reviewStep[sess.Role]
	role, err := l.cfg.actedIn(ctx, sess)
	if err != nil || role == "" {
		return own, err
	}
	var status string
	if err := l.cfg.DB.QueryRowContext(ctx, `SELECT status FROM cases WHERE case_ref = $1`, ref).Scan(&status); err != nil {
		return "", fmt.Errorf("read the state of the case: %w", err)
	}
	if workflow.CaseState(shown(status)) == reviewStep[role] {
		return reviewStep[role], nil
	}
	return own, nil
}

func (l *lists) reviewFile(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	kind := r.URL.Query().Get("kind")
	if kind != "report" && kind != "log" {
		refuse(w, notFound)
		return
	}
	ref, mark, err := l.ofItem(r, sess, kind)
	var sha [32]byte
	if err == nil {
		guard := guardFor(l.cfg, &auth.RevocationLists{DB: l.cfg.DB}, sess, address(r))
		var step workflow.CaseState
		if step, err = l.reviewStepOf(r.Context(), sess, ref); err == nil {
			sha, err = guard.ReviewFile(ownEntry(r), ref, mark, kind == "log", step)
		}
	}
	l.sendFile(w, r, sha, kind, ref, mark, err)
}

// sendFile answers with the stored file sha, which the caller has just compared with its fingerprint, or with the
// refusal that err stands for. The bytes are hashed again as they go: the last byte is held back until the whole
// file has matched, so a file that changes under the transfer never arrives whole.
func (l *lists) sendFile(w http.ResponseWriter, r *http.Request, sha [32]byte, kind, ref, mark string, err error) {
	if errors.Is(err, workflow.ErrNoFile) {
		err = notFound
	}
	if err != nil {
		refuse(w, err)
		return
	}
	// A large file takes longer than the server's ordinary limit.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(uploadTime)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("api: the time limit of a download was not extended", "err", err)
	}
	ctx := context.WithoutCancel(r.Context())
	body, file, err := l.cfg.Files.Open(ctx, sha)
	if err != nil {
		fail(w, "send a file", err)
		return
	}
	// Close compares what was not read, so its error matters only when everything was sent, and then Read gave it.
	defer body.Close()

	in := bufio.NewReader(body)
	// Only the name and type depend on these bytes. A read that fails here is met again by stream, which hashes all
	// that it sends.
	head, _ := in.Peek(512)
	mediaType, ext := kindOfFile(file.MediaType, head)
	h := w.Header()
	h.Set("Content-Type", mediaType)
	h.Set("Content-Length", strconv.FormatInt(file.Size, 10))
	h.Set("Content-Disposition", `attachment; filename="`+fileName(kind, ref, mark, hex.EncodeToString(sha[:4]))+ext+`"`)
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	if err := stream(w, in, file.Size, sha); err != nil {
		slog.Error("api: a file was not sent whole", "err", err)
		panic(http.ErrAbortHandler) // breaks the transfer off
	}
}

// kindOfFile is the type and extension a file is given under. The signing program uploads a file without a type of
// its own, so a PDF, PNG or JPEG is also known by its first bytes. Nothing else is named as anything a computer opens.
func kindOfFile(declared string, head []byte) (mediaType, ext string) {
	if declared == "application/pdf" {
		return declared, ".pdf"
	}
	switch t := http.DetectContentType(head); t {
	case "application/pdf":
		return t, ".pdf"
	case "image/png":
		return t, ".png"
	case "image/jpeg":
		return t, ".jpg"
	}
	return "application/octet-stream", ".bin"
}

// stream writes size bytes of body, the last one only after all of it has matched sha.
func stream(w io.Writer, body io.Reader, size int64, sha [32]byte) error {
	h := sha256.New()
	in := io.TeeReader(body, h)
	var last []byte
	if size > 0 {
		if _, err := io.CopyN(w, in, size-1); err != nil {
			return err
		}
		last = make([]byte, 1)
		if _, err := io.ReadFull(in, last); err != nil {
			return err
		}
	}
	// The end of the file: the store reports a mismatch here, and more bytes than recorded are one.
	more, err := io.Copy(io.Discard, in)
	if err != nil {
		return err
	}
	if more != 0 || [32]byte(h.Sum(nil)) != sha {
		return fmt.Errorf("file %x changed while it was sent", sha)
	}
	_, err = w.Write(last)
	return err
}

// fileName is made of checked values only, with nothing that a file system or a header reads as anything else.
func fileName(parts ...string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			return r
		}
		return '-'
	}, strings.Join(parts, "_"))
}
