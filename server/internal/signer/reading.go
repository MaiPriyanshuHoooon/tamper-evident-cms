package signer

// Reading picked files (FR-SIG-04, D-66). A large disk image takes long to read, so a request does not expire
// while its file is read, the page and the window show how far the reading is, and a cancel stops it. A file that
// took long is read once only: the program keeps it open and checks at signing that it is still the same file.

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"sync/atomic"
	"time"
)

const (
	// reReadLimit is the longest that the readings at one signature may take. Files whose first reading fits are
	// read again at the click on "Sign". The click is answered when they have been read, and a browser gives up
	// waiting for an answer after about 5 minutes; a prepared action lasts 10. Two minutes leaves room for a
	// second reading that is slower than the first, inside both.
	reReadLimit = 2 * time.Minute
	// holdAfter: a file that took longer than this is kept open, so that it can be checked without reading it when
	// the files of one signature together take more than reReadLimit. A shorter one is closed, so that its disk
	// can be removed.
	holdAfter = 10 * time.Second
	// clickWait is how long a click on "Pick" waits for the reading before the window shows its progress.
	clickWait = 10 * time.Second
)

// reading is a file, or the files of one signature, being read. p.mu guards the field of the request that holds
// it; read is counted without it.
type reading struct {
	stop context.CancelFunc
	name string
	of   int64
	read atomic.Int64
}

// counted counts what is read and stops at once when the reading is cancelled.
type counted struct {
	ctx context.Context
	in  io.Reader
	n   *atomic.Int64
}

func (c counted) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.in.Read(b)
	c.n.Add(int64(n))
	return n, err
}

// fingerprint reads f as a stream. It never runs with p.mu held.
func (p *Program) fingerprint(ctx context.Context, f *os.File, n *atomic.Int64) (sha string, size int64, err error) {
	h := sha256.New()
	size, err = io.Copy(h, counted{ctx, p.disk(f), n})
	return hex.EncodeToString(h.Sum(nil)), size, err
}

// release stops the reading of q and closes the file it keeps. p.mu is held.
func (q *request) release() {
	if q.reading != nil {
		q.reading.stop()
		q.reading = nil
	}
	if q.file.held != nil {
		closeRead(q.file.held)
		q.file.held = nil
	}
}

// closeRead closes a file that was only read: nothing can be lost.
func closeRead(f *os.File) {
	if err := f.Close(); err != nil {
		slog.Debug("signer: close a read file", "err", err)
	}
}

// sameAs reports whether two looks at a file show the same size and time of change.
func sameAs(a, b fs.FileInfo) bool { return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) }

// pick fingerprints the file the officer picked. The reading goes on by itself; the click waits for it only a
// short time. p.mu is held, and is let go while waiting.
func (p *Program) pick(q *request, path string) error {
	f, err := openRegular(path)
	var info fs.FileInfo
	if err == nil {
		if info, err = f.Stat(); err != nil {
			closeRead(f)
		}
	}
	if err != nil {
		return fmt.Errorf("this file cannot be picked: %w", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	r := &reading{stop: stop, name: info.Name(), of: info.Size()}
	q.reading = r
	finished := make(chan struct{})
	start := p.cfg.Now()
	go func() {
		defer close(finished)
		defer stop()
		sha, size, err := p.fingerprint(ctx, f, &r.read)
		p.picked1(q, r, pickedFile{path: path, name: info.Name(), sha256: sha, size: size, info: info, held: f}, start, err)
	}()
	p.mu.Unlock()
	select {
	case <-finished:
	case <-time.After(p.clickWait):
	}
	p.enter()
	return nil
}

// picked1 takes the result of one reading. The file is closed unless it is kept.
func (p *Program) picked1(q *request, r *reading, file pickedFile, start time.Time, err error) {
	p.enter()
	defer p.mu.Unlock()
	f := file.held
	file.held = nil
	// Cancelled, signed out or the token removed meanwhile: nothing is kept.
	if q.reading != r || q.state != waiting || !slices.Contains(p.requests, q) {
		closeRead(f)
		return
	}
	q.reading = nil
	now := p.cfg.Now()
	q.at = now // the time of the request starts again after the reading
	if err == nil {
		var after fs.FileInfo
		if after, err = f.Stat(); err == nil && (!sameAs(file.info, after) || file.size != after.Size()) {
			err = errors.New("it was changed while it was read: pick it again")
		}
	}
	if err != nil {
		q.problem = "this file cannot be picked: " + err.Error()
		closeRead(f)
		return
	}
	file.readAt, file.took = now, now.Sub(start)
	if file.took > holdAfter {
		file.held = f
	} else {
		closeRead(f)
	}
	q.file, q.state = file, done
	q.result = answer{Name: file.name, Size: file.size, SHA256: file.sha256}
}

// secondReading says which of the picked files are read again at signing: the quickest first, as many as fit in
// reReadLimit together. A file that is not held open was quick, and is always read again.
func secondReading(files []pickedFile) (again map[string]bool) {
	again = map[string]bool{}
	var total time.Duration
	for _, f := range slices.SortedStableFunc(slices.Values(files), func(a, b pickedFile) int { return cmp.Compare(a.took, b.took) }) {
		if total += f.took; total <= reReadLimit || f.held == nil {
			again[f.path] = true
		}
	}
	return again
}

func changedAfterPick(name string) error {
	return fmt.Errorf("%s was changed, moved or removed after you picked it: nothing is signed", name)
}

// asPicked checks a file that is not read again: the file kept open still has the size and time of change it had
// when it was read, and its path still leads to it.
//
// limit: a change that keeps the size and sets back the time is not seen here (D-66). It is seen at the next
// comparison of the fingerprint.
func (f pickedFile) asPicked() error {
	if f.held != nil {
		open, err := f.held.Stat()
		at, e := os.Lstat(f.path)
		if err == nil && e == nil && at.Mode().IsRegular() && os.SameFile(open, at) && sameAs(f.info, open) && sameAs(f.info, at) {
			return nil
		}
	}
	return changedAfterPick(f.name)
}

// readAgain reads the files again and reports the first that is not as picked.
func (p *Program) readAgain(ctx context.Context, files []pickedFile, n *atomic.Int64) error {
	for _, f := range files {
		open, err := openRegular(f.path)
		if err != nil {
			return changedAfterPick(f.name)
		}
		sha, _, err := p.fingerprint(ctx, open, n)
		closeRead(open)
		if err != nil || sha != f.sha256 {
			return changedAfterPick(f.name)
		}
	}
	return nil
}

// unchanged checks the picked files of a signature before it is made. It reports whether q still waits: it may
// have been cancelled, or the sitting may have ended, while the files were read. p.mu is held, and let go while
// reading.
func (p *Program) unchanged(q *request, files []pickedFile) (bool, error) {
	again := secondReading(files)
	var read []pickedFile
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	r := &reading{stop: stop}
	for _, f := range files {
		if again[f.path] {
			read = append(read, f)
			r.name, r.of = f.name, r.of+f.size
		}
	}
	var err error
	if len(read) > 0 {
		q.reading = r
		if !p.withoutLock(q, func() { err = p.readAgain(ctx, read, &r.read) }) {
			return false, nil
		}
		q.reading = nil
		q.at = p.cfg.Now()
	}
	// The files that are not read again are looked at last, right before the signature.
	for _, f := range files {
		if err == nil && !again[f.path] {
			err = f.asPicked()
		}
	}
	return true, err
}
