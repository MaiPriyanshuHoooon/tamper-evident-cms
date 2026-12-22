package signer_test

// The program's own file picker and fingerprints (FR-SIG-04, SDS 11).

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// SHA-256 of "abc", from FIPS 180-2 appendix B.1.
const sumABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// SHA-256 of 134217728 zero bytes, computed with coreutils:
// head -c 134217728 /dev/zero | sha256sum
const sumZeros128MiB = "254bcc3fc4f27172636df4bf32de9f107f620d559b20d760197e452b97453917"

func TestSigner_PickFingerprintsAndStreamsTheFile_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	path := writeFile(t, "seizure list.pdf", "abc")
	a := r.read(r.page("POST", "/v1/files", nil), "POST /v1/files")
	if got := r.poll("files", a.ID); got.State != "waiting" || got.SHA256 != "" {
		t.Fatalf("before the officer: state %q", got.State)
	}
	if w := r.page("GET", "/v1/files/"+a.ID+"/content", nil); w.Code == 200 {
		t.Fatal("content before anything was picked")
	}
	// The picker is the program's own window.
	listing := r.view(filepath.Dir(path))
	if listing.Code != 200 || !strings.Contains(text(listing.Body.String()), "seizure list.pdf") {
		t.Fatalf("the window does not list the folder: status %d", listing.Code)
	}
	r.pickFile(a.ID, path)
	got := r.poll("files", a.ID)
	if got.State != "done" || got.Name != "seizure list.pdf" || got.Size != 3 || got.SHA256 != sumABC {
		t.Fatalf("picked: %+v", got)
	}
	w := r.page("GET", "/v1/files/"+a.ID+"/content", nil)
	if w.Code != 200 || w.Body.String() != "abc" {
		t.Fatalf("content: status %d, %q", w.Code, w.Body)
	}
}

func TestSigner_PickCancelled_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	a := r.read(r.page("POST", "/v1/files", nil), "POST /v1/files")
	r.cancel(a.ID)
	if got := r.poll("files", a.ID); got.State != "cancelled" || got.SHA256 != "" {
		t.Fatalf("state %q", got.State)
	}
	r.pickFile(a.ID, writeFile(t, "a", "abc"))
	r.notDone("files", a.ID)
}

func TestSigner_PickRefusesWhatIsNotAFile_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	a := r.read(r.page("POST", "/v1/files", nil), "POST /v1/files")
	for name, path := range map[string]string{
		"missing": filepath.Join(t.TempDir(), "absent"), "a folder": t.TempDir(), "a device": "/dev/null", "empty": "",
	} {
		r.pickFile(a.ID, path)
		t.Log(name)
		r.notDone("files", a.ID)
	}
}

// Only the window can name a file: the page cannot make the program read one.
func TestSigner_PageCannotChooseThePath_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	path := writeFile(t, "private.txt", "abc")
	a := r.read(r.page("POST", "/v1/files", map[string]any{"path": path}), "POST /v1/files")
	r.notDone("files", a.ID)
}

// contents for each action that needs picked files. Each takes the fingerprint
// of the picked file and a second one.
var fileActions = map[string]func(a, b string) map[string]any{
	"case.registered": func(a, b string) map[string]any {
		return map[string]any{
			"documents": []any{map[string]any{"kind": "request_letter", "name": "l.pdf", "alg": "SHA-256", "sha256": a}},
			"items": []any{map[string]any{"mark": "A", "condition_seized": map[string]any{
				"photographs": []any{hashObj(b)}}}},
		}
	},
	"case.resubmitted": func(a, b string) map[string]any {
		return map[string]any{"documents": []any{hashObj(a), hashObj(b)}}
	},
	"case.accepted": func(a, b string) map[string]any {
		return map[string]any{"items": []any{map[string]any{"mark": "A", "condition_arrived": map[string]any{
			"photographs": []any{hashObj(a), hashObj(b)}}}}}
	},
	"items.received": func(a, b string) map[string]any {
		return map[string]any{"upload": true, "items": []any{"A"}, "receipts": []any{map[string]any{
			"mark": "A", "fingerprint": map[string]any{"computed": hashObj(a), "registered": hashObj(b)}}}}
	},
	"item.imaged": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "imaged": hashObj(a), "verified": hashObj(b)}
	},
	"report.signed": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "reports": []any{map[string]any{
			"mark": "A", "report": hashObj(a), "log": hashObj(b), "tool": "x", "tool_version": "1"}}}
	},
	"items.resealed": func(a, b string) map[string]any {
		return map[string]any{"items": []any{"A"}, "reseals": []any{map[string]any{
			"mark": "A", "seal_impression": hashObj(a), "condition_resealed": map[string]any{
				"photographs": []any{hashObj(b)}}}}}
	},
}

func TestSigner_FingerprintNotPickedIsRefused_FR_SIG_04(t *testing.T) {
	for action, data := range fileActions {
		t.Run(action, func(t *testing.T) {
			r := signedIn(t)
			one, two := writeFile(t, "one.bin", "file one "+action), writeFile(t, "two.bin", "file two "+action)
			s1, s2 := sum("file one "+action), sum("file two "+action)
			c := content(t, action, "prao", "318/2026", data(s1, s2))

			opens := r.opens()
			if w := r.postSign(c); !refused(w) {
				t.Fatalf("nothing picked: status %d, want a refusal", w.Code)
			}
			if r.opens() != opens {
				t.Error("the refused content opened the window")
			}
			r.pick(one)
			if w := r.postSign(c); !refused(w) {
				t.Fatalf("one of two picked: status %d, want a refusal", w.Code)
			}
			r.pick(two)
			// The server sends another fingerprint than the file's.
			wrong := content(t, action, "prao", "318/2026", data(s1, sum("another file")))
			if w := r.postSign(wrong); !refused(w) {
				t.Fatalf("another fingerprint: status %d, want a refusal", w.Code)
			}
			id := r.askSign(c)
			page := text(r.window())
			for _, want := range []string{s1, s2, "one.bin", "two.bin"} {
				if !strings.Contains(page, want) {
					t.Errorf("the window does not show %q", want)
				}
			}
			r.confirm(id)
			r.signed(id, c)
		})
	}
}

func TestSigner_UpperCaseOrBareFingerprintStillNeedsThePick_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	for name, data := range map[string]map[string]any{
		"upper case": {"imaged": strings.ToUpper(sumABC)},
		"bare text":  {"imaged": sumABC},
	} {
		if w := r.postSign(content(t, "item.imaged", "prao", "318/2026", data)); !refused(w) {
			t.Errorf("%s: status %d, want a refusal", name, w.Code)
		}
	}
}

func TestSigner_ReceiptOfADeviceNeedsNoFile_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	c := content(t, "items.received", "prao", "318/2026", map[string]any{
		"items": []any{"A"}, "receipts": []any{map[string]any{"mark": "A"}}})
	id := r.askSign(c)
	r.confirm(id)
	r.signed(id, c)
}

func TestSigner_OtherActionsShowTheFingerprints_FR_SIG_04(t *testing.T) {
	for _, action := range []string{"report.released", "review.approved", "item.mismatch"} {
		t.Run(action, func(t *testing.T) {
			r := signedIn(t)
			c := content(t, action, "prao", "318/2026", map[string]any{
				"reports": []any{map[string]any{"mark": "A", "report": hashObj(sumABC)}}})
			id := r.askSign(c)
			if !strings.Contains(text(r.window()), sumABC) {
				t.Fatal("the window does not show the fingerprint")
			}
			r.confirm(id)
			r.signed(id, c)
		})
	}
}

func imaged(t *testing.T, sha string) []byte {
	t.Helper()
	return content(t, "item.imaged", "prao", "318/2026", map[string]any{
		"items": []any{"A"}, "imaged": hashObj(sha), "verified": hashObj(sha)})
}

// changes alters a picked file. The same size and time must not hide it.
var changes = map[string]func(t *testing.T, path string){
	"same size, same time": func(t *testing.T, path string) {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("abd"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
			t.Fatal(err)
		}
	},
	"longer": func(t *testing.T, path string) {
		if err := os.WriteFile(path, []byte("abcd"), 0o600); err != nil {
			t.Fatal(err)
		}
	},
	"deleted": func(t *testing.T, path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	},
}

func TestSigner_FileChangedAfterPickIsNotSigned_FR_SIG_04(t *testing.T) {
	for name, change := range changes {
		for _, when := range []string{"before the request", "before the click"} {
			t.Run(name+"/"+when, func(t *testing.T) {
				r := signedIn(t)
				path := writeFile(t, "image.e01", "abc")
				r.pick(path)
				c := imaged(t, sumABC)
				if when == "before the request" {
					change(t, path)
				}
				w := r.postSign(c)
				if when == "before the request" && refused(w) {
					return
				}
				id := r.read(w, "POST /v1/sign").ID
				if when == "before the click" {
					change(t, path)
				}
				page := r.confirm(id)
				r.notDone("sign", id)
				if len(r.tok.signatures()) != 1 {
					t.Fatal("signed a fingerprint of a file that changed")
				}
				if !strings.Contains(strings.ToLower(text(page)), "changed") {
					t.Error("the window does not tell the officer that the file changed")
				}
			})
		}
	}
}

func TestSigner_ChangedFileIsNotSentToThePage_FR_SIG_04(t *testing.T) {
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			r := signedIn(t)
			path := writeFile(t, "image.e01", "abc")
			id, _ := r.pick(path)
			change(t, path)
			// Either the call is refused, or the transfer is broken off.
			aborted := false
			var w *httptest.ResponseRecorder
			func() {
				defer func() {
					if p := recover(); p != nil {
						if p != http.ErrAbortHandler {
							panic(p)
						}
						aborted = true
					}
				}()
				w = r.page("GET", "/v1/files/"+id+"/content", nil)
			}()
			if !aborted && w.Code == 200 {
				t.Fatalf("the page got %q as the picked file", w.Body)
			}
		})
	}
}

func TestSigner_PicksDoNotOutliveTheSitting_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	id, _ := r.pick(writeFile(t, "a.bin", "abc"))
	r.page("POST", "/v1/end", nil)
	r.signIn()
	if w := r.postSign(imaged(t, sumABC)); !refused(w) {
		t.Fatalf("a file picked in an earlier sitting: status %d, want a refusal", w.Code)
	}
	if w := r.page("GET", "/v1/files/"+id+"/content", nil); w.Code == 200 {
		t.Fatal("the new sitting reads a file picked in the earlier one")
	}
}

// hashWriter takes a response without keeping it.
type hashWriter struct {
	h    hash.Hash
	hdr  http.Header
	code int
	n    int64
}

func (w *hashWriter) Header() http.Header { return w.hdr }
func (w *hashWriter) WriteHeader(c int)   { w.code = c }
func (w *hashWriter) Write(b []byte) (int, error) {
	w.n += int64(len(b))
	return w.h.Write(b)
}

func TestSigner_LargeFileIsNotLoadedWhole_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	path := writeFile(t, "disk.img", "")
	if err := os.Truncate(path, 128<<20); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	start := time.Now()
	id, got := r.pick(path)
	sid := r.askSign(imaged(t, sumZeros128MiB))
	r.confirm(sid)
	req := httptest.NewRequest("GET", "http://"+addr+"/v1/files/"+id+"/content", nil)
	req.Header.Set("Origin", cmsOrigin)
	req.Header.Set("Authorization", "Bearer "+r.bearer)
	w := &hashWriter{h: sha256.New(), hdr: http.Header{}, code: 200}
	r.p.Handler().ServeHTTP(w, req)

	runtime.ReadMemStats(&after)
	t.Logf("took %s", time.Since(start))
	if got.SHA256 != sumZeros128MiB || got.Size != 128<<20 {
		t.Fatalf("fingerprint %s, size %d", got.SHA256, got.Size)
	}
	if r.poll("sign", sid).State != "done" {
		t.Fatal("not signed")
	}
	if w.code != 200 || w.n != 128<<20 || fmt.Sprintf("%x", w.h.Sum(nil)) != sumZeros128MiB {
		t.Fatalf("content: status %d, %d bytes", w.code, w.n)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 32<<20 {
		t.Fatalf("%d MiB allocated for a 128 MiB file: it must be streamed", used>>20)
	}
}
