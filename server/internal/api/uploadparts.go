package api

// A large file in parts, which goes on where it stopped (F5.20, ADR-050). The page states the file (POST
// /api/uploads), sends what the server does not have (POST …/part) and asks for the end (POST …/finish), or drops
// it (POST …/stop). The parts
// wait in a folder that is not evidence (package partial). The write-once store gets the file only at the end, and
// the checks of POST /api/files are made then; who may, and a hold, are checked at every step.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/partial"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// The longest name of a file and reference of a case or draft, in bytes.
const maxName, maxRef = 1000, 200

func (u *uploads) routes() []Route {
	roles := []auth.Role{auth.IO, auth.LabManager, auth.Analyst} // those of POST /api/files
	return []Route{
		{Method: "POST", Path: "/api/uploads", Acting: true, Roles: roles, Handle: u.start},
		// Every part gives an entry of the audit log (FR-LOG-01): about 130 for each GiB.
		{Method: "POST", Path: "/api/uploads/{id}/part", Acting: true, Roles: roles, Handle: u.part},
		{Method: "POST", Path: "/api/uploads/{id}/finish", Acting: true, Roles: roles, Handle: u.finish},
		{Method: "POST", Path: "/api/uploads/{id}/stop", Acting: true, Roles: roles, Handle: u.stop},
	}
}

func (u *uploads) start(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if !u.ready(w) {
		return
	}
	var form struct {
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
		Type   string `json:"type"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, uploadOverhead)).Decode(&form); err != nil {
		refuse(w, badRequest)
		return
	}
	ref := r.URL.Query().Get("case")
	want, err := hex.DecodeString(form.SHA256)
	if err != nil || len(want) != sha256.Size || hex.EncodeToString(want) != form.SHA256 || form.Size < 1 ||
		form.Name == "" || len(form.Name) > maxName || !utf8NoNUL(form.Name) || len(ref) > maxRef || !utf8NoNUL(ref) {
		refuse(w, badRequest)
		return
	}
	mediaType, _, err := mime.ParseMediaType(form.Type)
	if err != nil || !storage.Allowed(mediaType) {
		refuse(w, fileType)
		return
	}
	if form.Size > u.limit() {
		refuse(w, tooLarge)
		return
	}
	if err := u.onHold(r.Context(), sess, ref); err != nil {
		refuse(w, err)
		return
	}
	info := partial.Info{User: sess.UserID, Case: ref, Name: form.Name, Size: form.Size, SHA256: form.SHA256, Type: mediaType}
	longTime(w) // a file that the server has is read again
	// The page may have lost the answer of finish: a file that is complete is not sent twice.
	if _, err := u.cfg.Parts.Get(info.ID()); errors.Is(err, partial.ErrGone) {
		have, err := u.has(r.Context(), sess.UserID, want, form.Size)
		if err != nil {
			fail(w, "upload", err)
			return
		}
		if have {
			writeJSON(w, map[string]string{"sha256": form.SHA256, "alg": "SHA-256"})
			return
		}
	}
	up, err := u.cfg.Parts.Start(info, u.cfg.Now())
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, map[string]any{"id": up.ID(), "received": up.Received, "part_size": partial.PartSize})
}

// has reports whether the store holds this file, unchanged, as one that the user uploaded.
func (u *uploads) has(ctx context.Context, userID string, sha []byte, size int64) (bool, error) {
	var mine bool
	if err := u.cfg.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files f JOIN file_uploads u USING (sha256)
		WHERE f.sha256 = $1 AND f.size = $2 AND u.user_id = $3)`, sha, size, userID).Scan(&mine); err != nil || !mine {
		return false, err
	}
	err := u.cfg.Files.Verify(ctx, [32]byte(sha))
	if errors.Is(err, storage.ErrNotFound) || errors.Is(err, storage.ErrMismatch) {
		return false, nil // sent again; the store then says what is wrong
	}
	return err == nil, err
}

func (u *uploads) part(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if !u.ready(w) {
		return
	}
	longTime(w)
	up, unlock, err := u.own(r, sess)
	if err != nil {
		refuse(w, err)
		return
	}
	defer unlock()
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil {
		refuse(w, badRequest)
		return
	}
	up, err = u.cfg.Parts.Append(up, offset, readingUpload{r.Body}, u.cfg.Now())
	var unread badUpload
	switch {
	case errors.As(err, &unread):
		refuse(w, badRequest)
	case err != nil:
		refuse(w, err)
	default:
		writeJSON(w, map[string]int64{"received": up.Received})
	}
}

func (u *uploads) finish(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if !u.ready(w) {
		return
	}
	longTime(w)
	up, unlock, err := u.own(r, sess)
	if err != nil {
		refuse(w, err)
		return
	}
	defer unlock()
	if up.Received != up.Size {
		refuse(w, uploadIncomplete)
		return
	}
	data, err := u.cfg.Parts.Open(up)
	if err != nil {
		fail(w, "upload", err)
		return
	}
	defer data.Close()
	want, err := hex.DecodeString(up.SHA256)
	if err != nil {
		fail(w, "upload", err)
		return
	}
	// To the end even if the page is gone, as for a whole upload.
	ctx := context.WithoutCancel(r.Context())
	f, err := u.cfg.Files.Put(ctx, &proven{r: data, hash: sha256.New(), want: want}, up.Type, u.limit(), u.cfg.Now())
	if err == nil {
		err = u.record(ctx, f, sess.UserID)
	}
	// What can never be stored is removed. After another fault the parts stay, and finish can be asked again.
	if err == nil || errors.Is(err, wrongPrint) || errors.Is(err, storage.ErrMismatch) {
		if rerr := u.cfg.Parts.Remove(up.ID()); rerr != nil {
			slog.Error("api: a finished upload was not removed from the temporary folder", "err", rerr)
		}
	}
	switch {
	case err == nil:
		writeJSON(w, map[string]string{"sha256": hex.EncodeToString(f.SHA256[:]), "alg": f.Alg})
	case errors.Is(err, storage.ErrTooLarge):
		refuse(w, tooLarge)
	case errors.Is(err, storage.ErrType):
		refuse(w, fileType)
	case errors.Is(err, storage.ErrMismatch):
		slog.Error("api: an upload does not agree with the stored file", "err", err)
		refuse(w, fileHeld)
	default:
		refuse(w, err)
	}
}

// stop drops an unfinished upload of the officer, as the page's Stop asks: its room is free again.
func (u *uploads) stop(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if !u.ready(w) {
		return
	}
	up, unlock, err := u.own(r, sess)
	if err != nil {
		refuse(w, err)
		return
	}
	defer unlock()
	if err := u.cfg.Parts.Remove(up.ID()); err != nil {
		fail(w, "upload", err)
		return
	}
	writeJSON(w, map[string]string{})
}

// own takes the upload of the address for this request. It must be the officer's own, of a case not on hold.
func (u *uploads) own(r *http.Request, sess *auth.Session) (partial.Upload, func(), error) {
	id := r.PathValue("id")
	up, err := u.cfg.Parts.Get(id)
	if err != nil {
		return up, nil, err
	}
	if up.User != sess.UserID {
		return up, nil, partial.ErrGone
	}
	unlock, err := u.cfg.Parts.Lock(id)
	if err != nil {
		return up, nil, err
	}
	// Read again now that no other request can change it.
	up, err = u.cfg.Parts.Get(id)
	if err == nil {
		err = u.onHold(r.Context(), sess, up.Case)
	}
	if err != nil {
		unlock()
		return up, nil, err
	}
	return up, unlock, nil
}

// onHold refuses when the ledger is on hold, or a case that this officer may see. ref may name a draft or nothing.
func (u *uploads) onHold(ctx context.Context, sess *auth.Session, ref string) error {
	held, err := workflow.Held(ctx, u.cfg.DB)
	if err != nil {
		return err
	}
	if held[""] {
		return workflow.ErrHeld
	}
	if !held[ref] {
		return nil
	}
	sess, err = u.cfg.reader(ctx, sess)
	if err != nil {
		return err
	}
	err = readTx(ctx, u.cfg.DB, func(tx *sql.Tx) error {
		_, err := ownCase(ctx, tx, sess, ref)
		return err
	})
	switch {
	case errors.Is(err, notFound):
		return nil // not the officer's case: its hold is not told
	case err != nil:
		return fmt.Errorf("check the hold of an upload: %w", err)
	}
	return workflow.ErrHeld
}

func (u *uploads) ready(w http.ResponseWriter) bool {
	if u.cfg.Files == nil || u.cfg.Parts == nil {
		fail(w, "upload", errors.New("no file store or temporary folder is configured"))
		return false
	}
	return true
}

// readingUpload marks the errors of the request's body.
type readingUpload struct{ r io.Reader }

func (b readingUpload) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && err != io.EOF {
		return n, badUpload{err}
	}
	return n, err
}

// proven gives io.EOF, which lets the store keep the file, only when the bytes have the stated fingerprint.
type proven struct {
	r    io.Reader
	hash hash.Hash
	want []byte
}

func (p *proven) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.hash.Write(b[:n]) // hash.Hash.Write never fails
	if err == io.EOF && !bytes.Equal(p.want, p.hash.Sum(nil)) {
		return n, wrongPrint
	}
	return n, err
}
