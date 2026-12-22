package api_test

// POST /api/files (FR-CASE-02, NFR-SEC, SDS 5.1): the server fingerprints what
// it receives, writes it once, and a file belongs to its uploader until a block
// names it.
//
// Two additions to what web/src/api.ts sends: an optional form field "sha256",
// which the server compares with its own fingerprint (422 "fingerprint"), and
// the codes 413 "too_large", 415 "file_type", 400 "bad_request", and at
// prepare or commit 422 "file" for a file that is not the caller's to name.

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

type stored struct {
	SHA256 string `json:"sha256"`
	Alg    string `json:"alg"`
}

func (w *world) upload(who, mediaType string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
	w.t.Helper()
	typ, body := multipartBody(w.t, "evidence.bin", mediaType, data, fields)
	return w.serveReq(request(w.as(who), "POST", "/api/files", typ, bytes.NewReader(body)))
}

// onDisk lists every file under the storage folder.
func (w *world) onDisk() (out []string) {
	w.t.Helper()
	err := filepath.WalkDir(w.dir, func(p string, d fs.DirEntry, err error) error {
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

func (w *world) fileRows() int { return w.count(`SELECT count(*) FROM files`) }

func TestUpload_TheServerFingerprintsAndStoresTheFileOnce_FR_CASE_02(t *testing.T) {
	w := newWorld(t)
	rows := w.fileRows()
	// SHA-256("The quick brown fox jumps over the lazy dog."), from sha256sum.
	const text, sum = "The quick brown fox jumps over the lazy dog.", "ef537f25c895bfa782526529a9b63d97aa631564d5d789c2b765448c8635fb6c"
	var got stored
	w.json(w.upload(uIO, "application/pdf", []byte(text), nil), &got, "upload")
	if got != (stored{sum, "SHA-256"}) {
		t.Fatalf("answer %+v", got)
	}
	if w.fileRows() != rows+1 {
		t.Error("no row in files")
	}
	var path string
	if err := w.app.QueryRow(`SELECT path FROM files ORDER BY stored_at DESC, path DESC LIMIT 1`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	full := ""
	for _, p := range w.onDisk() {
		if b, err := os.ReadFile(p); err == nil && string(b) == text {
			full = p
		}
	}
	if full == "" {
		t.Fatal("the file is not in the storage folder")
	}
	st, err := os.Stat(full)
	if err != nil || st.Mode().Perm() != 0o444 {
		t.Errorf("mode %v, %v: want write-once 0444", st.Mode(), err)
	}
	before := st.ModTime()
	w.json(w.upload(uAN, "application/pdf", []byte(text), nil), &got, "same bytes again")
	after, err := os.Stat(full)
	if err != nil || !after.ModTime().Equal(before) || got.SHA256 != sum || w.fileRows() != rows+1 {
		t.Error("a stored file must not be written again")
	}
}

func TestUpload_TheGivenFingerprintMustMatch_FR_CASE_02(t *testing.T) {
	w := newWorld(t)
	var got stored
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), map[string]string{"sha256": shaABC}), &got, "matching")
	const text = "a file whose sender states a wrong fingerprint"
	w.wantError(w.upload(uIO, "application/pdf", []byte(text), map[string]string{"sha256": shaABC}),
		http.StatusUnprocessableEntity, "fingerprint", "another fingerprint")
	// The refused bytes may not be named in an action.
	n := w.blocks()
	// `printf %s 'a file whose sender states a wrong fingerprint' | sha256sum`
	w.wantError(w.registerWith(uIO, caseA, "501857905ee38dfb119bed2e3f02b6f138d0ab6218e7c3e3cc27cc9a2aa2827e"), http.StatusUnprocessableEntity, "file", "naming the refused file")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

func TestUpload_SizeLimitAndFileType_FR_CASE_02_S11(t *testing.T) {
	w := newWorld(t) // the limit is 1 MiB
	rows, disk := w.fileRows(), len(w.onDisk())
	w.wantError(w.upload(uIO, "application/pdf", bytes.Repeat([]byte("x"), 1<<20+1), nil),
		http.StatusRequestEntityTooLarge, "too_large", "one byte over")
	w.wantError(w.upload(uIO, "text/html", []byte("<script>"), nil), http.StatusUnsupportedMediaType, "file_type", "an HTML file")
	for name, r := range map[string]struct{ typ, body string }{
		"not multipart": {"application/json", `{}`},
		"no file field": {"multipart/form-data; boundary=x", "--x\r\nContent-Disposition: form-data; name=\"other\"\r\n\r\ny\r\n--x--\r\n"},
	} {
		rec := w.serveReq(request(w.as(uIO), "POST", "/api/files", r.typ, bytes.NewReader([]byte(r.body))))
		w.wantError(rec, http.StatusBadRequest, "bad_request", name)
	}
	if w.fileRows() != rows || len(w.onDisk()) != disk {
		t.Errorf("a refused upload left something: %d rows, %v", w.fileRows()-rows, w.onDisk())
	}
	var got stored
	w.json(w.upload(uIO, "application/pdf", bytes.Repeat([]byte("x"), 1<<20), nil), &got, "exactly the limit")
}

func TestUpload_AnInterruptedUploadLeavesNothingUsable_NFR_REL(t *testing.T) {
	w := newWorld(t)
	rows, disk := w.fileRows(), len(w.onDisk())
	typ, body := multipartBody(t, "e.bin", "application/octet-stream", bytes.Repeat([]byte("z"), 200<<10), nil)
	cut := body[:len(body)/2]
	for name, r := range map[string]io.Reader{
		"the connection fails":            io.MultiReader(bytes.NewReader(cut), &failing{}),
		"the body ends before its end":    bytes.NewReader(cut),
		"the last boundary never arrives": bytes.NewReader(body[:len(body)-8]),
	} {
		rec := w.serveReq(request(w.as(uIO), "POST", "/api/files", typ, r))
		if rec.Code < 400 {
			t.Errorf("%s: status %d", name, rec.Code)
		}
		if w.fileRows() != rows || len(w.onDisk()) != disk {
			t.Fatalf("%s: left %d rows and %v", name, w.fileRows()-rows, w.onDisk())
		}
	}
	var got stored // control: the whole body is accepted
	w.json(w.serveReq(request(w.as(uIO), "POST", "/api/files", typ, bytes.NewReader(body))), &got, "the whole upload")
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// zeros makes n bytes without holding them.
type zeros struct{ n int }

func (z *zeros) Read(p []byte) (int, error) {
	if z.n == 0 {
		return 0, io.EOF
	}
	p = p[:min(len(p), z.n)]
	clear(p)
	z.n -= len(p)
	return len(p), nil
}

// Not parallel: it measures what the process allocates.
func TestUpload_ALargeFileIsStreamedNotHeldInMemory_NFR_PERF(t *testing.T) {
	w := newWorld(t)
	cfg := w.config()
	cfg.MaxUpload = 0 // the built-in limit must allow a file of this size
	w.serve(cfg)
	const size = 64 << 20
	var head bytes.Buffer
	m := multipart.NewWriter(&head)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="image.dd"`)
	h.Set("Content-Type", "application/octet-stream")
	if _, err := m.CreatePart(h); err != nil {
		t.Fatal(err)
	}
	body := io.MultiReader(&head, &zeros{size}, bytes.NewReader([]byte("\r\n--"+m.Boundary()+"--\r\n")))
	r := request(w.as(uAN), "POST", "/api/files", m.FormDataContentType(), body)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	rec := w.serveReq(r)
	runtime.ReadMemStats(&after)
	var got stored
	w.json(rec, &got, "a 64 MiB upload")
	// `head -c 67108864 /dev/zero | sha256sum`
	if got.SHA256 != "3b6a07d0d404fab4e23b6d34bc6696a6a312dd92821332385e5af7c01c421351" {
		t.Errorf("fingerprint %s", got.SHA256)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 24<<20 {
		t.Errorf("the upload allocated %d MiB", used>>20)
	}
}

// ---------- longer time limits, for this route only ----------

type deadlines struct {
	*httptest.ResponseRecorder
	read, write time.Time
}

func (d *deadlines) SetReadDeadline(t time.Time) error  { d.read = t; return nil }
func (d *deadlines) SetWriteDeadline(t time.Time) error { d.write = t; return nil }

func TestUpload_OnlyThisRouteGetsLongerTimeLimits_SDS_5_1(t *testing.T) {
	w := newWorld(t)
	serve := func(r *http.Request) *deadlines {
		d := &deadlines{ResponseRecorder: httptest.NewRecorder()}
		w.h.ServeHTTP(d, r)
		return d
	}
	typ, body := multipartBody(t, "a.pdf", "application/pdf", []byte("abc"), nil)
	d := serve(request(w.as(uIO), "POST", "/api/files", typ, bytes.NewReader(body)))
	soon := time.Now().Add(5 * time.Minute) // the server's ordinary limit is 1 minute
	if d.Code != http.StatusOK || !d.read.After(soon) || !d.write.After(soon) {
		t.Errorf("upload: %d, read until %v, write until %v", d.Code, d.read, d.write)
	}
	for what, r := range map[string]*http.Request{
		"no session":    request(nil, "POST", "/api/files", typ, bytes.NewReader(body)),
		"another route": request(w.as(uIO), "GET", "/api/me", "", nil),
	} {
		if d := serve(r); !d.read.IsZero() || !d.write.IsZero() {
			t.Errorf("%s: the time limit was changed", what)
		}
	}
}

// ---------- a file belongs to its uploader ----------

// registerWith prepares a registration that names this file.
func (w *world) registerWith(io, ref, sha string) *httptest.ResponseRecorder {
	w.t.Helper()
	data := w.registration(caseOpts{photo: sha})
	rec := w.tryPrepare(io, "case.registered", ref, data)
	if rec.Code != http.StatusOK {
		return rec
	}
	var p prepared
	w.json(rec, &p, "prepare")
	return w.commit(io, w.sig(io, p))
}

func TestUpload_AFileIsItsUploadersUntilABlockNamesIt_FR_AUTH_03(t *testing.T) {
	w := newWorld(t)
	var got stored
	w.json(w.upload(uIO, "application/pdf", []byte("the request letter of inspector Sharma"), nil), &got, "upload")
	n := w.blocks()
	w.wantError(w.registerWith(uIO2, caseB, got.SHA256), http.StatusUnprocessableEntity, "file", "another officer names the file")
	w.wantError(w.registerWith(uIO2, caseB, "0000000000000000000000000000000000000000000000000000000000000000"),
		http.StatusUnprocessableEntity, "file", "a file nobody uploaded")
	if w.blocks() != n {
		t.Fatal("a block was saved")
	}
	w.saved(w.registerWith(uIO, caseA, got.SHA256), 1, "the uploader")
	var own stored
	w.json(w.upload(uIO2, "application/pdf", []byte("another letter"), nil), &own, "upload")
	w.wantError(w.registerWith(uIO2, caseA, own.SHA256), http.StatusConflict, "case_exists", "a registered case reference")
	// Once a block of another case names it, it is still not for the other IO.
	w.wantError(w.registerWith(uIO2, caseB, got.SHA256), http.StatusUnprocessableEntity, "file", "after the block")
	// The other IO who has the same file himself may use it.
	w.json(w.upload(uIO2, "application/pdf", []byte("the request letter of inspector Sharma"), nil), &got, "same bytes")
	w.saved(w.registerWith(uIO2, caseB, got.SHA256), 1, "the same bytes uploaded by both")
}
