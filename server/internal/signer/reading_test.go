package signer_test

// M2 review C1, decided in D-66: a large disk image can be picked and signed. A request does not expire while its
// file is read; a file whose reading took long is not read a second time, but kept open and checked.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

// disk stands in for a slow disk: the clock moves on while a file is read, or the reading waits at a gate.
type disk struct {
	mu    sync.Mutex
	reads int           // calls to Read
	bytes int64         // bytes handed out
	takes time.Duration // the clock passes this at the first Read of a file
	gate  chan struct{} // nil, or each Read waits for one value or for the gate to close
	r     *rig
}

type slowFile struct {
	d     *disk
	in    io.Reader
	first bool
}

func (s *slowFile) Read(b []byte) (int, error) {
	s.d.mu.Lock()
	takes, gate := s.d.takes, s.d.gate
	s.d.reads++
	s.d.mu.Unlock()
	if !s.first && takes > 0 {
		s.first = true
		s.d.r.pass(takes)
	}
	if gate != nil {
		<-gate
		b = b[:min(len(b), 1)] // a byte at a time, so that a stopped reading has something left to stop at
	}
	n, err := s.in.Read(b)
	s.d.mu.Lock()
	s.d.bytes += int64(n)
	s.d.mu.Unlock()
	return n, err
}

func (d *disk) count() (int, int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.reads, d.bytes
}

func (d *disk) set(takes time.Duration, gate chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.takes, d.gate = takes, gate
}

func (r *rig) disk() *disk {
	d := &disk{r: r}
	signer.SlowDisk(r.p, func(in io.Reader) io.Reader { return &slowFile{d: d, in: in} })
	return d
}

type progress struct {
	State   string `json:"state"`
	Reading bool   `json:"reading"`
	Read    int64  `json:"read"`
	Of      int64  `json:"of"`
}

func (r *rig) progress(id string) progress {
	r.t.Helper()
	w := r.page("GET", "/v1/files/"+id, nil)
	var p progress
	if !ok(w) || json.Unmarshal(w.Body.Bytes(), &p) != nil {
		r.t.Fatalf("poll: %d %s", w.Code, w.Body)
	}
	return p
}

func (r *rig) until(what string, cond func() bool) {
	r.t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			r.t.Fatal("waited in vain for " + what)
		}
	}
}

// startSlowPick asks for a file and clicks Pick on one whose reading waits at the gate.
func startSlowPick(t *testing.T) (r *rig, d *disk, id, path string, gate chan struct{}) {
	t.Helper()
	r = signedIn(t)
	d = r.disk()
	gate = make(chan struct{})
	d.set(0, gate)
	signer.ClickWait(r.p, 10*time.Millisecond)
	path = writeFile(t, "image.e01", "abc")
	id = r.read(r.page("POST", "/v1/files", nil), "POST /v1/files").ID
	r.pickFile(id, path)
	return r, d, id, path, gate
}

func TestSigner_AFileDoesNotExpireWhileItIsRead_D66_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	r.disk().set(45*time.Minute, nil)
	id, got := r.pick(writeFile(t, "image.e01", "abc"))
	if got.SHA256 != sumABC {
		t.Fatalf("fingerprint %q", got.SHA256)
	}
	r.pass(2 * time.Hour) // a picked file stays for the sitting
	if r.progress(id).State != "done" {
		t.Fatal("the picked file was forgotten")
	}
}

func TestSigner_AReadingShowsItsProgressAndTheWaitStartsAgainAfterIt_D66(t *testing.T) {
	r, _, id, _, gate := startSlowPick(t)
	gate <- struct{}{} // one byte of three
	r.until("the first byte", func() bool { return r.progress(id).Read == 1 })
	r.pass(25 * time.Minute)
	if p := r.progress(id); p.State != "waiting" || !p.Reading || p.Read != 1 || p.Of != 3 {
		t.Fatalf("while reading: %+v", p)
	}
	page := text(r.window())
	for _, want := range []string{"Reading image.e01", "1 of 3 bytes read", "Cancel", `http-equiv="refresh"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not show %q:\n%s", want, page)
		}
	}
	close(gate)
	r.until("the end of the reading", func() bool { return r.progress(id).State == "done" })
}

func TestSigner_CancelStopsTheReadingAtOnce_D66(t *testing.T) {
	cancels := map[string]func(r *rig, id string){
		"in the window": func(r *rig, id string) { r.cancel(id) },
		"by the page":   func(r *rig, id string) { r.abandon(id) },
		"by signing out": func(r *rig, _ string) {
			if w := r.page("POST", "/v1/end", nil); !ok(w) {
				r.t.Fatalf("end: %d", w.Code)
			}
		},
		"by removing the token": func(r *rig, _ string) {
			r.tok.set(func() { r.tok.present = false })
			r.pass(time.Second)
		},
	}
	for name, stop := range cancels {
		t.Run(name, func(t *testing.T) {
			r, d, id, _, gate := startSlowPick(t)
			r.until("the reading to start", func() bool { n, _ := d.count(); return n == 1 })
			stop(r, id)
			close(gate) // the read in hand returns; no other one may follow
			time.Sleep(50 * time.Millisecond)
			if n, got := d.count(); n != 1 || got > 1 {
				t.Fatalf("read %d times, %d bytes, after the cancel", n, got)
			}
		})
	}
}

func TestSigner_TheTokenLocksDuringALongReadingAndSigningAsksThePIN_D66_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	d := r.disk()
	d.set(45*time.Minute, nil)
	r.pick(writeFile(t, "image.e01", "abc"))
	if r.tok.isUnlocked() {
		t.Fatal("reading a file kept the token unlocked")
	}
	c := imaged(t, sumABC)
	id := r.askSign(c)
	if !asksPIN(r.window()) {
		t.Fatal("the window does not ask for the PIN")
	}
	r.confirmPIN(id, pin)
	if a := r.poll("sign", id); a.State != "done" {
		t.Fatalf("state %q", a.State)
	}
}

func TestSigner_AFileThatTookLongIsNotReadAgainAtSigning_D66_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	d := r.disk()
	d.set(3*time.Minute, nil)
	r.pick(writeFile(t, "image.e01", "abc")) // read at 09:33 IST
	reads, _ := d.count()
	d.set(0, nil)
	c := imaged(t, sumABC)
	id := r.askSign(c)
	page := text(r.window())
	for _, want := range []string{"Read at 09 Dec 2026, 09:33:00 IST and not read again", "same file, with the same size and time of change"} {
		if !strings.Contains(page, want) {
			t.Errorf("the window does not say %q:\n%s", want, page)
		}
	}
	r.confirm(id)
	r.signed(id, c)
	if n, _ := d.count(); n != reads {
		t.Fatalf("read again: %d reads, %d before the click", n, reads)
	}
}

func TestSigner_AFileThatTookLongAndWasChangedIsNotSigned_D66_FR_SIG_04(t *testing.T) {
	changed := map[string]func(t *testing.T, path string){
		"longer":  changes["longer"],
		"deleted": changes["deleted"],
		"written again with the same size": func(t *testing.T, path string) {
			if err := os.Chtimes(path, time.Now(), time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		},
		"another file put in its place": func(t *testing.T, path string) {
			st, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(filepath.Dir(path), "other")
			if err := os.WriteFile(other, []byte("abd"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(other, st.ModTime(), st.ModTime()); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(other, path); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range changed {
		t.Run(name, func(t *testing.T) {
			r := signedIn(t)
			r.disk().set(3*time.Minute, nil)
			path := writeFile(t, "image.e01", "abc")
			r.pick(path)
			id := r.askSign(imaged(t, sumABC))
			change(t, path)
			page := r.confirm(id)
			r.notDone("sign", id)
			if len(r.tok.signatures()) != 1 || !strings.Contains(text(page), "changed") {
				t.Fatalf("signed or not told:\n%s", text(page))
			}
		})
	}
}

// Several files that each took less than the limit must not add up to more than a prepared action lasts.
func TestSigner_SeveralFilesAreReadAgainOnlyUpToTheLimitTogether_D66(t *testing.T) {
	r := signedIn(t)
	d := r.disk()
	d.set(90*time.Second, nil)
	r.pick(writeFile(t, "one.e01", "abc"))
	r.pick(writeFile(t, "two.e01", "abd"))
	_, before := d.count()
	d.set(0, nil)
	c := content(t, "item.imaged", "prao", "318/2026", map[string]any{
		"items": []any{"A"}, "imaged": hashObj(sumABC), "verified": hashObj(sum("abd"))})
	id := r.askSign(c)
	r.confirm(id)
	r.signed(id, c)
	if _, after := d.count(); after-before != 3 {
		t.Fatalf("%d bytes read again, want those of one file", after-before)
	}
}

func TestSigner_AFileThatTookLongIsSentAfterOneReadingOnly_D66(t *testing.T) {
	r := signedIn(t)
	d := r.disk()
	d.set(3*time.Minute, nil)
	id, _ := r.pick(writeFile(t, "image.e01", "abc"))
	_, before := d.count()
	d.set(0, nil)
	req := httptest.NewRequest("GET", "http://"+addr+"/v1/files/"+id+"/content", nil)
	req.Header.Set("Origin", cmsOrigin)
	req.Header.Set("Authorization", "Bearer "+r.bearer)
	req.Host = addr
	w := httptest.NewRecorder()
	r.p.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "abc" {
		t.Fatalf("content: %d %q", w.Code, w.Body)
	}
	if _, after := d.count(); after-before != 3 {
		t.Fatalf("%d bytes read to send 3", after-before)
	}
}
