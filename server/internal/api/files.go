package api

// POST /api/files (FR-CASE-02, FR-ITEM-03, SDS §5.1). The file is hashed while it is written to the write-once
// store; it is never held in memory. Nothing is stored unless the whole request arrived and, when the page gave
// its own fingerprint, the two match.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

const (
	// maxUpload is the largest file when Config.MaxUpload is 0.
	// limit: a fixed ceiling; raise it here if the laboratory takes larger files through the browser.
	maxUpload = 20 << 30
	// uploadOverhead allows for the boundaries, headers and the fingerprint field around the file.
	uploadOverhead = 64 << 10
	// uploadTime is how long an upload may take, in place of the server's ordinary limits.
	uploadTime = time.Hour
)

type uploads struct{ cfg Config }

func (u *uploads) upload(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if u.cfg.Files == nil {
		fail(w, "upload", errors.New("no file store is configured"))
		return
	}
	// The router has checked who asks.
	longTime(w)
	limit := u.limit()
	r.Body = http.MaxBytesReader(w, r.Body, limit+uploadOverhead)

	f, err := u.store(context.WithoutCancel(r.Context()), r, limit, sess.UserID)
	var tooBig *http.MaxBytesError
	var unread badUpload
	switch {
	case err == nil:
		writeJSON(w, map[string]string{"sha256": hex.EncodeToString(f.SHA256[:]), "alg": f.Alg})
	case errors.As(err, &tooBig), errors.Is(err, storage.ErrTooLarge):
		refuse(w, tooLarge)
	case errors.As(err, &unread):
		refuse(w, badRequest)
	case errors.Is(err, storage.ErrType):
		refuse(w, fileType)
	case errors.Is(err, storage.ErrMismatch):
		slog.Error("api: an upload does not agree with the stored file", "err", err)
		refuse(w, fileHeld)
	default:
		refuse(w, err)
	}
}

// longTime gives an upload more time than the server's ordinary limits. A test recorder or another wrapper may not
// support deadlines.
func longTime(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	until := time.Now().Add(uploadTime)
	for _, err := range []error{rc.SetReadDeadline(until), rc.SetWriteDeadline(until)} {
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			slog.Warn("api: the time limit of an upload was not extended", "err", err)
		}
	}
}

// limit is the largest file that is taken.
func (u *uploads) limit() int64 {
	if u.cfg.MaxUpload == 0 {
		return maxUpload
	}
	return u.cfg.MaxUpload
}

// badUpload marks an error of reading the request, as opposed to one of the server.
type badUpload struct{ err error }

func (e badUpload) Error() string { return "api: unreadable upload: " + e.err.Error() }
func (e badUpload) Unwrap() error { return e.err }

// store reads the form, stores the field "file" and records its uploader. An optional field "sha256" may stand
// before or after the file.
func (u *uploads) store(ctx context.Context, r *http.Request, limit int64, userID string) (storage.File, error) {
	var none storage.File
	form, err := r.MultipartReader()
	if err != nil {
		return none, badUpload{err}
	}
	file := &filePart{form: form, hash: sha256.New()}
	part, err := form.NextPart()
	for ; err == nil && part.FormName() != "file"; part, err = form.NextPart() {
		if err := file.field(part); err != nil {
			return none, err
		}
	}
	if err != nil { // io.EOF included: there is no file
		return none, badUpload{err}
	}
	mediaType, _, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
	if err != nil {
		return none, storage.ErrType
	}
	file.part = part
	f, err := u.cfg.Files.Put(ctx, file, mediaType, limit, u.cfg.Now())
	if err != nil {
		return none, err
	}
	if err := u.record(ctx, f, userID); err != nil {
		return none, err
	}
	return f, nil
}

// record says who uploaded the file.
func (u *uploads) record(ctx context.Context, f storage.File, userID string) error {
	if _, err := u.cfg.DB.ExecContext(ctx, `INSERT INTO file_uploads (sha256, user_id, uploaded_at)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, f.SHA256[:], userID, u.cfg.Now()); err != nil {
		return fmt.Errorf("record the uploader: %w", err)
	}
	return nil
}

// filePart is the file of the form. It gives io.EOF, which lets the store keep the file, only after the rest of
// the request has been read and checked.
type filePart struct {
	form  *multipart.Reader
	part  *multipart.Part
	hash  hash.Hash
	given []byte // the fingerprint the page gave, if any
}

// field reads the only other field a form may have.
func (f *filePart) field(part *multipart.Part) error {
	if part.FormName() != "sha256" || f.given != nil {
		return badUpload{errors.New("unexpected field")}
	}
	v, err := io.ReadAll(io.LimitReader(part, 2*sha256.Size+1))
	if err != nil {
		return badUpload{err}
	}
	if f.given, err = hex.DecodeString(string(v)); err != nil || len(f.given) != sha256.Size {
		return badUpload{errors.New("sha256 is not a fingerprint")}
	}
	return nil
}

func (f *filePart) Read(p []byte) (int, error) {
	n, err := f.part.Read(p)
	f.hash.Write(p[:n]) // hash.Hash.Write never fails
	switch {
	case err == nil:
		return n, nil
	case err != io.EOF:
		return n, badUpload{err}
	}
	for {
		next, err := f.form.NextPart()
		if err == io.EOF { // only a complete form ends in exactly this error; a cut one wraps it
			break
		}
		if err != nil {
			return n, badUpload{err}
		}
		if err := f.field(next); err != nil {
			return n, err
		}
	}
	if f.given != nil && !bytes.Equal(f.given, f.hash.Sum(nil)) {
		return n, wrongPrint
	}
	return n, io.EOF
}
