package signer

// Step 10 (FR-AUD-12, FR-SIG-04; SDS 5.2 step 4): the IO gets the released report only through this program. The
// CMS page only carries the report files here, and the main server is not trusted: what was released is asked of
// the Auditor server, over a connection to the installed address that accepts the installed certificate only, with
// the officer's DSC certificate. A file is kept only if it is what the release block names, under a name made
// here, and no earlier file is written over.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

const (
	// The further states of a report request: the Auditor agreed, or the download ended with nothing saved.
	ready   = "ready"
	refused = "refused"

	// Why a download was refused.
	reasonNoAuditor   = "no_auditor"
	reasonBadAnswer   = "bad_answer"
	reasonHeld        = "held"
	reasonNotYours    = "not_yours"
	reasonNotReleased = "not_released"
	reasonMismatch    = "mismatch"

	// What became of the alert about a report that differs.
	alertSending = "sending"
	alertTold    = "told"
	alertUntold  = "untold"

	// partPattern names a file that is not checked yet; no program opens it as a report.
	partPattern = ".cms-part-*"
	// uploadTime is how long one report may take to arrive from the page.
	uploadTime = time.Hour
)

// reportFile is one released report.
type reportFile struct {
	Mark   string `json:"mark"`
	SHA256 string `json:"sha256"`
	By     string `json:"-"` // the officer who signed it
}

// download is what one report request holds.
type download struct {
	caseRef     string
	release     int64        // the number of the release block
	files       []reportFile // in the order of their marks
	notExamined []string
	reason      string // why it was refused
	wrong       string // the item whose report differed
	alert       string
	parts       map[string]bool   // the unchecked files now on the disk
	checked     map[string]string // mark to the file that matched
	saved       []string
}

func (p *Program) askReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Case string `json:"case"`
	}
	p.enter()
	ok := p.signedIn(w, r)
	p.mu.Unlock()
	if !ok || !readJSON(w, r, 4<<10, &in) {
		return
	}
	p.enter()
	q, status, problem := (*request)(nil), 0, ""
	switch {
	case !p.signedIn(w, r):
		p.mu.Unlock()
		return
	case p.cfg.Auditor == nil:
		status, problem = http.StatusUnprocessableEntity,
			"this signing program has no Auditor server set, so it cannot collect reports: ask for it to be set up"
	case !cases.ValidRef(in.Case):
		status, problem = http.StatusUnprocessableEntity, "this is not a case reference"
	case p.pending(kindReport) != nil:
		status, problem = http.StatusConflict, "another report is waiting in the signing program"
	default:
		p.dropReports()
		p.lastUse = p.cfg.Now()
		q = p.add(&request{kind: kindReport, report: &download{caseRef: in.Case}})
		p.report = q
	}
	p.mu.Unlock()
	if q == nil {
		http.Error(w, problem, status)
		return
	}
	p.show(w, q)
}

func (p *Program) pollReport(w http.ResponseWriter, r *http.Request) {
	p.poll(w, r, kindReport)
}

// confirmReport asks the Auditor for the release, after the officer's click. The PIN is asked only when the token
// is locked. p.mu is held.
func (p *Program) confirmReport(q *request, pin []byte) error {
	if p.sitting == nil {
		return nil
	}
	if present, err := p.cfg.Token.Present(); err != nil || !present {
		return errors.Join(err, p.tokenGone())
	}
	if !p.unlocked {
		if err := p.unlock(pin); err != nil {
			return err
		}
	}
	chain, err := p.cfg.Token.Chain()
	if err != nil {
		return err
	}
	if len(chain) == 0 || !chain[0].Equal(p.sitting.cert) {
		return errors.Join(errors.New("this is not the token of this sign-in: sign in again"), p.tokenGone())
	}
	p.lastUse = p.cfg.Now()
	d := q.report
	var answer released
	var reason string
	if !p.withoutLock(q, func() { answer, reason, err = p.fetchRelease(d.caseRef, chain) }) {
		return nil
	}
	if err != nil {
		// The token did not sign the connection: it is locked again, and the officer may try once more.
		return errors.Join(err, p.lock())
	}
	p.lastUse = p.cfg.Now()
	q.at = p.lastUse
	if reason != "" {
		q.state, d.reason = refused, reason
		return nil
	}
	d.release, d.files, d.notExamined = answer.block, answer.files, answer.notExamined
	d.parts, d.checked = map[string]bool{}, map[string]string{}
	q.state = ready
	if len(d.files) == 0 {
		q.state = done
	}
	return nil
}

// receiveReport takes the bytes of one report from the page. They are written beside the folder's other files as
// they arrive, never held in memory.
func (p *Program) receiveReport(w http.ResponseWriter, r *http.Request) {
	mark := r.URL.Query().Get("mark")
	q, want, part, status, problem := p.startPart(w, r, mark)
	if part == nil {
		if status != 0 {
			http.Error(w, problem, status)
		}
		return
	}
	d := q.report
	if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadTime)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("signer: the time limit of an upload was not extended", "err", err)
	}
	h := sha256.New()
	_, err := io.Copy(io.MultiWriter(part, h), r.Body)
	err = errors.Join(err, part.Sync(), part.Close())

	p.enter()
	defer p.mu.Unlock()
	// Signing out, removing the token and a mismatch of another file all end the download meanwhile.
	live := slices.Contains(p.requests, q) && q.state == ready
	if err != nil || !live {
		p.removePart(d, part.Name())
		if err != nil {
			slog.Warn("signer: a report did not arrive whole", "err", err)
			http.Error(w, "the report did not arrive whole: nothing of it was kept", http.StatusBadRequest)
			return
		}
		http.Error(w, "this download has ended", http.StatusConflict)
		return
	}
	p.lastUse = p.cfg.Now()
	q.at = p.lastUse
	if got := hex.EncodeToString(h.Sum(nil)); got != want.SHA256 {
		p.removePart(d, part.Name())
		p.mismatch(q, want, got)
		http.Error(w, "this is not the report that was released: it was not saved", http.StatusUnprocessableEntity)
		return
	}
	if old := d.checked[mark]; old != "" {
		p.removePart(d, old)
	}
	d.checked[mark] = part.Name()
	if len(d.checked) == len(d.files) {
		if err := p.publish(d); err != nil {
			slog.Error("signer: save the reports", "err", err)
			p.discard(d)
			http.Error(w, "the reports could not be saved in the folder: nothing was saved", http.StatusInternalServerError)
			return
		}
		q.state = done
	}
	w.WriteHeader(http.StatusNoContent)
}

// startPart opens the file that the bytes of the report of mark go to. part is nil when they are not taken; the
// request has been answered when status is 0.
func (p *Program) startPart(w http.ResponseWriter, r *http.Request, mark string) (q *request, want reportFile,
	part *os.File, status int, problem string) {
	p.enter()
	defer p.mu.Unlock()
	if !p.signedIn(w, r) {
		return nil, want, nil, 0, ""
	}
	if q = p.find(kindReport, r.PathValue("id")); q == nil {
		return nil, want, nil, http.StatusNotFound, "no such request"
	}
	if q.state != ready {
		return nil, want, nil, http.StatusConflict, "this download takes no file now"
	}
	i := slices.IndexFunc(q.report.files, func(f reportFile) bool { return f.Mark == mark })
	if i < 0 {
		return nil, want, nil, http.StatusNotFound, "no report of this item was released"
	}
	folder := p.cfg.Auditor.Folder
	err := os.MkdirAll(folder, 0o700)
	if err == nil {
		part, err = os.CreateTemp(folder, partPattern)
	}
	if err != nil {
		slog.Error("signer: make a file in the reports folder", "err", err)
		return nil, want, nil, http.StatusInternalServerError, "the reports folder cannot be written to"
	}
	q.report.parts[part.Name()] = true
	p.lastUse = p.cfg.Now()
	return q, q.report.files[i], part, 0, ""
}

// mismatch refuses the whole download and tells the Auditor. p.mu is held; it is released while the Auditor is
// asked, so that sign-out and the idle lock keep working.
func (p *Program) mismatch(q *request, want reportFile, got string) {
	d := q.report
	q.state, d.reason, d.wrong, d.alert = refused, reasonMismatch, want.Mark, alertSending
	p.discard(d)
	chain, err := p.cfg.Token.Chain()
	if err == nil && (p.sitting == nil || len(chain) == 0 || !chain[0].Equal(p.sitting.cert)) {
		err = errors.New("the token of this sign-in is not there")
	}
	if err == nil {
		p.mu.Unlock()
		err = p.alertAuditor(d.caseRef, want.Mark, want.SHA256, got, chain)
		p.enter()
	}
	d.alert = alertTold
	if err != nil {
		slog.Error("signer: the Auditor was not told of a report that differs", "case", d.caseRef, "err", err)
		d.alert = alertUntold
	}
}

// publish gives every checked file its name. A name that is taken is left alone and another one is used. If one
// file cannot be saved, those saved before it are removed again.
//
// limit: the folder must be on a file system with hard links, as the ones of Windows, Linux and macOS are; a
// memory stick formatted as FAT is not.
func (p *Program) publish(d *download) (err error) {
	var made []string
	defer func() {
		if err != nil {
			for _, path := range made {
				err = errors.Join(err, os.Remove(path))
			}
			d.saved = nil
		}
	}()
	for _, f := range d.files {
		part := d.checked[f.Mark]
		ext, err := extension(part)
		if err != nil {
			return err
		}
		if err := os.Chmod(part, 0o400); err != nil {
			return err
		}
		base := filepath.Join(p.cfg.Auditor.Folder, "report_"+fileWord(d.caseRef)+"_"+fileWord(f.Mark)+"_"+f.SHA256[:8])
		path := base + ext
		for n := 2; ; n++ {
			err = os.Link(part, path)
			if !errors.Is(err, fs.ErrExist) {
				break
			}
			path = base + "_" + strconv.Itoa(n) + ext
		}
		if err != nil {
			return err
		}
		made = append(made, path)
		d.saved = append(d.saved, path)
	}
	p.discard(d)
	return nil
}

// extension is chosen from the first bytes of the file, not from anything the page says.
func extension(path string) (ext string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	switch http.DetectContentType(head[:n]) {
	case "application/pdf":
		return ".pdf", nil
	case "image/png":
		return ".png", nil
	case "image/jpeg":
		return ".jpg", nil
	}
	return ".bin", nil
}

// fileWord keeps of a checked case reference or item mark what every file system takes in a name.
func fileWord(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, s)
	return s[:min(len(s), 32)]
}

func (p *Program) removePart(d *download, path string) {
	if !d.parts[path] {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("signer: an unchecked file was not removed", "file", path, "err", err)
		return
	}
	delete(d.parts, path)
}

// discard removes every unchecked file of a download from the disk. p.mu is held.
func (p *Program) discard(d *download) {
	for path := range d.parts {
		p.removePart(d, path)
	}
	clear(d.checked)
}

// dropReports forgets every report request, with its unchecked files. p.mu is held.
func (p *Program) dropReports() {
	p.requests = slices.DeleteFunc(p.requests, func(q *request) bool {
		if q.kind != kindReport {
			return false
		}
		p.discard(q.report)
		return true
	})
	p.report = nil
}

// Close removes what an unfinished download left on the disk. The program calls it when it stops.
func (p *Program) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dropReports()
	p.release(nil)
}

// RemoveLeftovers removes the unchecked files that a stopped computer or program left in the reports folder. It is
// called once, at start.
func (p *Program) RemoveLeftovers() error {
	if p.cfg.Auditor == nil {
		return nil
	}
	left, err := filepath.Glob(filepath.Join(p.cfg.Auditor.Folder, partPattern))
	half, e := filepath.Glob(filepath.Join(p.cfg.Auditor.Folder, listPattern)) // a list not fully written
	err = errors.Join(err, e)
	for _, path := range append(left, half...) {
		err = errors.Join(err, os.Remove(path))
	}
	return err
}

// reportAnswer adds to a poll what the page needs of a report request.
func reportAnswer(a *answer, d *download) {
	a.Reason, a.Files, a.NotExamined = d.reason, d.files, d.notExamined
}
