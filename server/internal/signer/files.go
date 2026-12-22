package signer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// pickedFile is a file the officer picked, as it was read at that moment.
type pickedFile struct {
	path, name, sha256 string
	size               int64
}

var errNotAFile = errors.New("this is not an ordinary file")

// openRegular opens an ordinary file and nothing else: no folder, device, pipe
// or link to another place.
func openRegular(path string) (*os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, errNotAFile
	}
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errNotAFile
	}
	// Non-blocking, so that a pipe put in its place cannot hang the program.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err == nil && (!after.Mode().IsRegular() || !os.SameFile(before, after)) {
		err = errNotAFile
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// readFile fingerprints a file as a stream.
func readFile(path string) (pickedFile, error) {
	f, err := openRegular(path)
	if err != nil {
		return pickedFile{}, err
	}
	defer f.Close() // read only: nothing can be lost
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return pickedFile{}, err
	}
	return pickedFile{path: path, name: filepath.Base(path), size: n, sha256: hex.EncodeToString(h.Sum(nil))}, nil
}

// picksFor returns a picked file for every fingerprint that needs one. p.mu is held.
func (p *Program) picksFor(contents []signed) ([]pickedFile, error) {
	var out []pickedFile
	for _, c := range contents {
		for _, want := range c.fingerprints {
			file, ok := p.picked(want)
			if !ok {
				return nil, fmt.Errorf("no file with the fingerprint %s was picked in the signing program", want)
			}
			out = append(out, file)
		}
	}
	return out, nil
}

// picked returns the latest picked file with that fingerprint. p.mu is held.
func (p *Program) picked(sha string) (pickedFile, bool) {
	for _, q := range slices.Backward(p.requests) {
		if q.kind == kindFile && q.state == done && q.file.sha256 == sha {
			return q.file, true
		}
	}
	return pickedFile{}, false
}

// unchanged reads the files again and reports the first that is not as picked.
func unchanged(files []pickedFile) error {
	for _, f := range files {
		now, err := readFile(f.path)
		if err != nil || now.sha256 != f.sha256 {
			return fmt.Errorf("%s was changed, moved or removed after you picked it: nothing is signed", f.name)
		}
	}
	return nil
}

// fileContent sends a picked file to the page, only if it is still the one that
// was fingerprinted.
func (p *Program) fileContent(w http.ResponseWriter, r *http.Request) {
	p.enter()
	if !p.signedIn(w, r) {
		p.mu.Unlock()
		return
	}
	q := p.find(kindFile, r.PathValue("id"))
	var file pickedFile
	if q != nil && q.state == done {
		file = q.file
	}
	p.mu.Unlock()
	if file.path == "" {
		http.Error(w, "no such file", http.StatusNotFound)
		return
	}
	const changed = "the file was changed, moved or removed after it was picked"
	f, err := openRegular(file.path)
	if err != nil {
		http.Error(w, changed, http.StatusConflict)
		return
	}
	defer f.Close() // read only: nothing can be lost

	// Read once to refuse with a clear answer, then again while sending: the
	// bytes sent are the bytes hashed.
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n != file.size || hex.EncodeToString(h.Sum(nil)) != file.sha256 {
		http.Error(w, changed, http.StatusConflict)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "the file cannot be read again", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(file.size, 10))
	if file.size == 0 {
		return
	}
	h.Reset()
	// The last byte is held back until the fingerprint is right, so a file that
	// changes during the transfer never arrives whole.
	last := make([]byte, 1)
	_, err = io.CopyN(w, io.TeeReader(f, h), file.size-1)
	if err == nil {
		_, err = io.ReadFull(f, last)
	}
	h.Write(last)
	if err == nil && hex.EncodeToString(h.Sum(nil)) != file.sha256 {
		err = errors.New(changed)
	}
	if err == nil {
		_, err = w.Write(last)
	}
	if err != nil {
		slog.Warn("signer: a file was not sent whole", "err", err)
		panic(http.ErrAbortHandler) // breaks the transfer off
	}
}

// entry is one line of the picker.
type entry struct {
	Name, Path string
	Dir        bool
}

// listFolder lists the folders and ordinary files of dir. Links, devices and
// pipes are left out.
func listFolder(dir string) ([]entry, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("%q is not a full folder path", dir)
	}
	all, err := os.ReadDir(dir)
	var out []entry
	for _, e := range all {
		if t := e.Type(); t == 0 || t == fs.ModeDir {
			out = append(out, entry{Name: e.Name(), Path: filepath.Join(dir, e.Name()), Dir: e.IsDir()})
		}
	}
	slices.SortStableFunc(out, func(a, b entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, err
}
