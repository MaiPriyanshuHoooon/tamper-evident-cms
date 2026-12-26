package api_test

// A large file goes up in parts, and goes on where it stopped (F5.20, ADR-050). The parts wait in a folder that is
// not evidence; the write-once store gets the file only once, complete and checked.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/partial"
)

const partSize = 8 << 20

// big is a world that takes uploads of 64 MiB, and a file of two parts and a bit.
func bigWorld(t *testing.T) (*world, []byte) {
	t.Helper()
	w := newWorld(t)
	w.largeUploads()
	data := make([]byte, 2*partSize+1000)
	for i := range data {
		data[i] = byte(i / 4093)
	}
	return w, data
}

func (w *world) largeUploads() {
	w.t.Helper()
	cfg := w.config()
	cfg.MaxUpload = 64 << 20
	w.serve(cfg)
}

type sending struct {
	ref  string
	name string
	size int
	sha  string
}

func sendingOf(ref string, data []byte) sending {
	sum := sha256.Sum256(data)
	return sending{ref, "disk image.dd", len(data), hex.EncodeToString(sum[:])}
}

type began struct {
	ID       string `json:"id"`
	Received int    `json:"received"`
	PartSize int    `json:"part_size"`
	SHA256   string `json:"sha256"`
}

func (w *world) begin(who string, s sending) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/uploads?case="+url.QueryEscape(s.ref),
		map[string]any{"name": s.name, "size": s.size, "sha256": s.sha, "type": "application/octet-stream"})
}

func (w *world) began(who string, s sending) began {
	w.t.Helper()
	var b began
	w.json(w.begin(who, s), &b, "start the upload")
	return b
}

func (w *world) part(who, id string, offset int, body io.Reader) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.serveReq(request(w.as(who), "POST", "/api/uploads/"+id+"/part?offset="+strconv.Itoa(offset), "application/octet-stream", body))
}

// sendAll sends what the server does not have yet.
func (w *world) sendAll(who string, b began, data []byte) {
	w.t.Helper()
	for at := b.Received; at < len(data); {
		var got struct{ Received int }
		w.json(w.part(who, b.ID, at, bytes.NewReader(data[at:min(at+b.PartSize, len(data))])), &got, "a part")
		at = got.Received
	}
}

func (w *world) finish(who, id string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", "/api/uploads/"+id+"/finish", nil)
}

// waiting lists the files of the temporary folder.
func (w *world) waiting() (out []string) {
	w.t.Helper()
	err := filepath.WalkDir(w.parts.Dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

func TestUploadParts_GoesOnAfterABreakAndARestart_FR_ITEM_03(t *testing.T) {
	w, data := bigWorld(t)
	s := sendingOf("", data)
	rows, disk := w.fileRows(), len(w.onDisk())
	b := w.began(uIO, s)
	if b.Received != 0 || b.PartSize != partSize || len(b.ID) != 64 {
		t.Fatalf("began %+v", b)
	}
	w.json(w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize])), &struct{}{}, "the first part")
	// The connection breaks in the middle of the second part.
	rec := w.part(uIO, b.ID, partSize, io.MultiReader(bytes.NewReader(data[partSize:partSize+5000]), &failing{}))
	if rec.Code < 400 {
		t.Fatalf("a broken part: %d", rec.Code)
	}
	if w.fileRows() != rows || len(w.onDisk()) != disk {
		t.Fatal("an unfinished upload is in the store")
	}
	for _, p := range w.waiting() {
		if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v, %v", p, st.Mode(), err)
		}
		if strings.Contains(p, "disk image") {
			t.Errorf("the browser's name is in a path: %s", p)
		}
	}

	// The server is started again, and the page is loaded again: the same file is named.
	w.parts = &partial.Store{Dir: w.parts.Dir}
	w.largeUploads()
	again := w.began(uIO, s)
	if again.ID != b.ID || again.Received != partSize {
		t.Fatalf("after the restart %+v", again)
	}
	w.sendAll(uIO, again, data)
	if w.fileRows() != rows {
		t.Fatal("the file is recorded before it is finished")
	}
	var got stored
	w.json(w.finish(uIO, b.ID), &got, "finish")
	if got != (stored{s.sha, "SHA-256"}) || w.fileRows() != rows+1 || len(w.onDisk()) != disk+1 {
		t.Fatalf("answer %+v, %d new rows, %v", got, w.fileRows()-rows, w.onDisk())
	}
	stored_, err := os.ReadFile(filepath.Join(w.dir, s.sha))
	if err != nil || !bytes.Equal(stored_, data) {
		t.Fatal("the stored file is not the file", err)
	}
	if n := w.count(`SELECT count(*) FROM file_uploads WHERE user_id = $1 AND encode(sha256,'hex') = $2`, uIO, s.sha); n != 1 {
		t.Errorf("uploader rows %d", n)
	}
	if left := w.waiting(); len(left) != 0 {
		t.Errorf("left in the temporary folder: %v", left)
	}
	// The answer of finish was lost on the way: the page starts again and is told that the server has the file.
	if done := w.began(uIO, s); done.SHA256 != s.sha || done.ID != "" || len(w.waiting()) != 0 {
		t.Errorf("after the end %+v, %v", done, w.waiting())
	}
	// Another officer who names the same fingerprint is not told so: he or she sends the file.
	if other := w.began(uIO2, s); other.SHA256 != "" || other.Received != 0 {
		t.Errorf("another officer %+v", other)
	}
}

func TestUploadParts_AnotherOfficersOrWrongPartsAreRefused_FR_AUTH_03(t *testing.T) {
	w, data := bigWorld(t)
	s := sendingOf("", data)
	b := w.began(uIO, s)
	first := func() io.Reader { return bytes.NewReader(data[:partSize]) }

	w.wantError(w.part(uIO2, b.ID, 0, first()), http.StatusNotFound, "upload_gone", "a part of another officer")
	w.wantError(w.finish(uIO2, b.ID), http.StatusNotFound, "upload_gone", "another officer finishes")
	for _, id := range []string{"..", strings.Repeat("0", 64), strings.Repeat("A", 64), "%2e%2e%2fetc"} {
		if rec := w.part(uIO, id, 0, first()); rec.Code != http.StatusNotFound {
			t.Errorf("id %s: %d", id, rec.Code)
		}
	}
	// Another case or another file is another upload, which has nothing.
	for _, other := range []sending{{caseA, s.name, s.size, s.sha}, {"", "other.dd", s.size, s.sha}, {"", s.name, s.size + 1, s.sha}, {"", s.name, s.size, shaABC}} {
		if o := w.began(uIO, other); o.ID == b.ID || o.Received != 0 {
			t.Errorf("%+v shares the upload", other)
		}
		w.parts.Remove(w.began(uIO, other).ID)
	}
	w.wantError(w.part(uIO, b.ID, partSize, bytes.NewReader(data[partSize:2*partSize])), http.StatusConflict, "upload_offset", "a later part first")
	w.wantError(w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize+1])), http.StatusRequestEntityTooLarge, "too_large", "a longer part")
	w.wantError(w.part(uIO, b.ID, 0, bytes.NewReader(data[:100])), http.StatusBadRequest, "bad_request", "a shorter part")
	w.wantError(w.finish(uIO, b.ID), http.StatusConflict, "upload_incomplete", "finish too early")
	if got := w.began(uIO, s); got.Received != 0 {
		t.Fatalf("a refused part was kept: %d", got.Received)
	}
	w.sendAll(uIO, b, data)
	w.wantError(w.part(uIO, b.ID, len(data), bytes.NewReader([]byte("x"))), http.StatusConflict, "upload_offset", "after the end")
	w.wantError(w.part(uIO, b.ID, 0, first()), http.StatusConflict, "upload_offset", "the first part again")
	var got stored
	w.json(w.finish(uIO, b.ID), &got, "finish")
}

func TestUploadParts_TheFingerprintIsCheckedAtTheEnd_FR_CASE_02(t *testing.T) {
	w, data := bigWorld(t)
	s := sendingOf("", data)
	rows, disk := w.fileRows(), len(w.onDisk())
	b := w.began(uIO, s)
	data[len(data)-1]++ // the file changed on the way
	w.sendAll(uIO, b, data)
	w.wantError(w.finish(uIO, b.ID), http.StatusUnprocessableEntity, "fingerprint", "changed bytes")
	if w.fileRows() != rows || len(w.onDisk()) != disk || len(w.waiting()) != 0 {
		t.Errorf("left %d rows, %v, %v", w.fileRows()-rows, w.onDisk(), w.waiting())
	}
}

func TestUploadParts_WhatCannotBeStartedAndTheLimits_S11(t *testing.T) {
	w := newWorld(t) // the limit is 1 MiB
	s := sending{"", "a.dd", 1<<20 + 1, shaABC}
	w.wantError(w.begin(uIO, s), http.StatusRequestEntityTooLarge, "too_large", "larger than allowed")
	for name, body := range map[string]map[string]any{
		"no name":          {"name": "", "size": 3, "sha256": shaABC, "type": "application/pdf"},
		"no size":          {"name": "a", "size": 0, "sha256": shaABC, "type": "application/pdf"},
		"no fingerprint":   {"name": "a", "size": 3, "sha256": "", "type": "application/pdf"},
		"a zero byte":      {"name": "a\x00b", "size": 3, "sha256": shaABC, "type": "application/pdf"},
		"a very long name": {"name": strings.Repeat("n", 1001), "size": 3, "sha256": shaABC, "type": "application/pdf"},
	} {
		w.wantError(w.call(uIO, "POST", "/api/uploads", body), http.StatusBadRequest, "bad_request", name)
	}
	w.wantError(w.call(uIO, "POST", "/api/uploads", map[string]any{"name": "a.html", "size": 3, "sha256": shaABC, "type": "text/html"}),
		http.StatusUnsupportedMediaType, "file_type", "an HTML file")

	for i := range 5 {
		w.began(uIO, sending{"", strconv.Itoa(i), 100, shaABC})
	}
	w.wantError(w.begin(uIO, sending{"", "sixth", 100, shaABC}), http.StatusTooManyRequests, "too_many_uploads", "a sixth upload")
	w.began(uIO, sending{"", "0", 100, shaABC}) // one of the five goes on
	w.began(uIO2, sending{"", "sixth", 100, shaABC})

	// After a day without a part they are removed.
	w.advance(25 * time.Hour)
	clear(w.logins)
	if got := w.began(uIO, sending{"", "sixth", 100, shaABC}); got.Received != 0 {
		t.Fatal(got)
	}
	if left := w.waiting(); len(left) != 1 {
		t.Errorf("old uploads stay: %v", left)
	}
}

func TestUploadParts_AllUnfinishedUploadsTogetherHaveALimit(t *testing.T) {
	w := newWorld(t)
	cfg := w.config()
	cfg.MaxUpload = 0
	w.serve(cfg)
	for i, who := range []string{uIO, uIO, uAN, uAN, uLM} { // 100 GiB are spoken for
		w.began(who, sending{"", strconv.Itoa(i), 20 << 30, shaABC})
	}
	w.wantError(w.begin(uIO2, sending{"", "one more", 100, shaABC}), http.StatusInsufficientStorage, "uploads_full", "over the total")
}

// One officer cannot take the whole room by stating sizes: 40 GiB together, two of the largest files (D-83).
func TestUploadParts_OneOfficersUnfinishedUploadsHaveALimit(t *testing.T) {
	w := newWorld(t)
	cfg := w.config()
	cfg.MaxUpload = 0
	w.serve(cfg)
	for _, name := range []string{"a.dd", "b.dd"} {
		w.began(uIO, sending{"", name, 20 << 30, shaABC})
	}
	w.wantError(w.begin(uIO, sending{"", "c.dd", 1, shaABC}), http.StatusTooManyRequests, "uploads_own_full", "over the officer's limit")
	w.began(uIO, sending{"", "a.dd", 20 << 30, shaABC}) // one of them goes on
	w.began(uIO2, sending{"", "c.dd", 1, shaABC})       // another officer is not held back
}

func TestUploadParts_TwoTabsAtOnce(t *testing.T) {
	w, data := bigWorld(t)
	s := sendingOf("", data)
	b := w.began(uIO, s)
	pr, pw := io.Pipe()
	req := request(w.as(uIO), "POST", "/api/uploads/"+b.ID+"/part?offset=0", "application/octet-stream", pr)
	first := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); w.h.ServeHTTP(first, req) }()
	if _, err := pw.Write(data[:1000]); err != nil { // returns when the server reads the part
		t.Fatal(err)
	}
	w.wantError(w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize])), http.StatusConflict, "upload_busy", "the same part from another tab")
	w.wantError(w.begin(uIO, s), http.StatusConflict, "upload_busy", "another tab starts")
	w.wantError(w.finish(uIO, b.ID), http.StatusConflict, "upload_busy", "another tab finishes")
	if _, err := pw.Write(data[1000:partSize]); err != nil {
		t.Fatal(err)
	}
	pw.Close()
	<-done
	if first.Code != http.StatusOK {
		t.Fatal(first.Code, first.Body)
	}
	if got := w.began(uIO, s); got.Received != partSize {
		t.Fatal(got)
	}
}

func TestUploadParts_ASignOutInTheMiddle_FR_AUTH_05(t *testing.T) {
	w, data := bigWorld(t)
	s := sendingOf("", data)
	b := w.began(uIO, s)
	w.json(w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize])), &struct{}{}, "the first part")
	old := w.as(uIO)
	if rec := w.call(uIO, "POST", "/api/sign-out", nil); rec.Code != http.StatusNoContent {
		t.Fatal(rec.Code)
	}
	rec := w.serveReq(request(old, "POST", "/api/uploads/"+b.ID+"/part?offset="+strconv.Itoa(partSize), "application/octet-stream", bytes.NewReader(data[partSize:2*partSize])))
	if rec.Code != http.StatusUnauthorized {
		t.Fatal("after the sign-out:", rec.Code)
	}
	delete(w.logins, uIO)
	if got := w.began(uIO, s); got.Received != partSize {
		t.Fatalf("after signing in again: %+v", got)
	}
}

func TestUploadParts_AHoldThatBeginsInTheMiddle_FR_HOLD(t *testing.T) {
	w, data := bigWorld(t)
	w.register(caseA, uIO, caseOpts{})
	s := sendingOf(caseA, data)
	rows, disk := w.fileRows(), len(w.onDisk())
	b := w.began(uIO, s)
	w.sendAll(uIO, b, data)
	w.hold(caseA)
	w.wantError(w.begin(uIO, s), http.StatusConflict, "held", "start on a held case")
	w.wantError(w.part(uIO, b.ID, len(data), bytes.NewReader(nil)), http.StatusConflict, "held", "a part on a held case")
	w.wantError(w.finish(uIO, b.ID), http.StatusConflict, "held", "finish on a held case")
	if w.fileRows() != rows || len(w.onDisk()) != disk || len(w.waiting()) != 2 {
		t.Errorf("%d rows, %v, %v", w.fileRows()-rows, w.onDisk(), w.waiting())
	}
	// An officer who may not see the case is not told of its hold.
	if got := w.began(uIO2, s); got.Received != 0 {
		t.Error(got)
	}
}

func TestUploadParts_AFullDiskSaysSo(t *testing.T) {
	w, data := bigWorld(t)
	b := w.began(uIO, sendingOf("", data))
	// /dev/full answers every write as a full disk does.
	if err := os.Symlink("/dev/full", filepath.Join(w.parts.Dir, b.ID+".part")); err != nil {
		t.Skip(err)
	}
	rec := w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize]))
	w.wantError(rec, http.StatusInsufficientStorage, "disk_full", "a full disk")
}

// The answers never hold the bytes: no address reads an unfinished upload.
func TestUploadParts_NothingCanBeReadBack(t *testing.T) {
	w, data := bigWorld(t)
	b := w.began(uIO, sendingOf("", data))
	for _, path := range []string{"/api/uploads/" + b.ID, "/api/uploads/" + b.ID + "/part", "/api/uploads"} {
		if rec := w.call(uIO, "GET", path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	var m map[string]any
	if err := json.Unmarshal(w.begin(uIO, sendingOf("", data)).Body.Bytes(), &m); err != nil || len(m) != 3 {
		t.Error("the answer of a start:", m, err)
	}
}

// An upload of which nothing has arrived holds its room for one hour only, so that sizes stated and never sent do
// not fill the folder's limit for everybody.
func TestUploadParts_AnUploadWithNothingSentEndsAfterAnHour(t *testing.T) {
	w := newWorld(t)
	sent := w.partWaits(uIO, 3)
	empty := w.began(uIO, sending{"", "a.dd", 100, shaABC}).ID
	waits := func(id string) bool {
		_, err := w.parts.Get(id)
		return err == nil
	}
	w.advance(59 * time.Minute)
	clear(w.logins)
	w.began(uIO2, sending{"", "b.dd", 100, shaABC})
	if !waits(empty) {
		t.Fatal("removed before the hour")
	}
	w.advance(time.Minute)
	w.began(uIO2, sending{"", "b.dd", 100, shaABC})
	if waits(empty) || !waits(sent) {
		t.Errorf("after the hour: nothing sent still waits %v, one with bytes waits %v", waits(empty), waits(sent))
	}
}

// The page's Stop drops the upload of the officer, and only that.
func TestUploadParts_StopDropsTheOfficersOwnUpload(t *testing.T) {
	w, data := bigWorld(t)
	b := w.began(uIO, sendingOf("", data))
	w.json(w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize])), &struct{}{}, "the first part")
	stop := func(who string) *httptest.ResponseRecorder {
		return w.call(who, "POST", "/api/uploads/"+b.ID+"/stop", nil)
	}
	w.wantError(stop(uIO2), http.StatusNotFound, "upload_gone", "another officer stops it")
	if len(w.waiting()) != 2 {
		t.Fatal(w.waiting())
	}
	entries := `SELECT count(*) FROM audit_queue`
	before := w.count(entries)
	if rec := stop(uIO); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	if n := w.count(entries) - before; n != 1 {
		t.Errorf("%d entries of the audit log", n)
	}
	if len(w.waiting()) != 0 {
		t.Errorf("left: %v", w.waiting())
	}
	w.wantError(stop(uIO), http.StatusNotFound, "upload_gone", "stopped twice")
}

// A new case that is saved as a draft while its file is on the way does not begin the file again. A draft is never
// on hold; a case keeps its own uploads (see above).
func TestUploadParts_SavingADraftDoesNotBeginTheFileAgain(t *testing.T) {
	w, data := bigWorld(t)
	s := sendingOf("", data)
	b := w.began(uIO, s)
	w.json(w.part(uIO, b.ID, 0, bytes.NewReader(data[:partSize])), &struct{}{}, "the first part")
	draft := w.newDraft(uIO, draftOf(w, "77/2026"))
	for _, ref := range []string{draft, "", draft} {
		s.ref = ref
		if got := w.began(uIO, s); got.ID != b.ID || got.Received != partSize {
			t.Fatalf("for %q: %+v, want %s with %d bytes", ref, got, b.ID, partSize)
		}
		// The hold is looked for where the officer is now.
		if up, err := w.parts.Get(b.ID); err != nil || up.Case != ref {
			t.Errorf("for %q the upload is of %q, %v", ref, up.Case, err)
		}
	}
}

// partWaits puts an unfinished upload of who, of the bytes xyz, of which sent have arrived.
func (w *world) partWaits(who string, sent int) string {
	w.t.Helper()
	sum := sha256.Sum256([]byte("xyz"))
	up, err := w.parts.Start(partial.Info{User: who, Name: "x.dd", Size: 3, SHA256: hex.EncodeToString(sum[:]), Type: "application/pdf"}, w.now)
	if err != nil {
		w.t.Fatal(err)
	}
	if sent > 0 && up.Received == 0 {
		if _, err := w.parts.Append(up, 0, strings.NewReader("xyz"), w.now); err != nil {
			w.t.Fatal(err)
		}
	}
	return up.ID()
}

func TestUploadParts_AnUnreadableLeftoverDoesNotStopUploads(t *testing.T) {
	w := newWorld(t)
	bad := filepath.Join(w.parts.Dir, strings.Repeat("a", 64)+".json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.began(uIO, sending{"", "a.dd", 100, shaABC})
	if _, err := os.Stat(bad); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the unreadable file stays:", err)
	}
}
