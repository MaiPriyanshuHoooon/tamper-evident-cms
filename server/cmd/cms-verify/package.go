package main

// Reading a package, which may be made to harm the reader: nothing is written, no link is followed, no name may
// leave the package, no part that is read into memory is larger than its kind can be (partLimit), and the parts
// together are bounded.

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// maxReport bounds a released report: the largest file the system takes (20 GiB). A report is streamed.
//
// limit: nothing bounds the reports together, so a small ZIP file with reports of zeros can keep the program busy
// for long, though it never passes and uses little memory.
const maxReport = 20 << 30

// maxSmall bounds the parts that are a few hundred bytes: receipts, signatures, certificates and the like.
const maxSmall = 64 << 10

// maxParts bounds all the parts that are not reports together, as a small ZIP file can unpack to very much.
//
// limit: 1 GiB. A case of some thousand blocks is a few tens of MiB. A larger package would be refused here
// although the export wrote it; the upgrade path is to raise this and read the blocks one at a time.
const maxParts = 1 << 30

// partLimit is the largest a part with this name can be.
func partLimit(name string) uint64 {
	folder, _, _ := strings.Cut(name, "/")
	switch {
	case folder == "files" && name != folder:
		return maxReport
	case folder == "blocks" || folder == "users" || folder == "keys" && strings.HasSuffix(name, ".json"):
		return ledger.MaxEnvelopeBytes
	case folder == "receipts" || folder == "certificates" || folder == "keys" || strings.HasSuffix(name, ".sig") ||
		name == courtpkg.CheckpointFile || name == courtpkg.KeyFile:
		return maxSmall
	}
	return courtpkg.MaxPart
}

// maxEntries bounds the number of files of a package.
const maxEntries = 200_000

type packageFiles struct {
	files  map[string]func() (io.ReadCloser, error)
	faults []fault // names and entries that are refused
	// refused holds the names of the refused entries, so that they are not also reported as missing.
	refused map[string]bool
	// seen holds every name in lower case: on some computers two names that differ only in case are one file.
	seen  map[string]string
	total uint64 // the listed sizes of the parts taken that are not reports
	close func() error
}

type fault struct{ name, what string }

func (p *packageFiles) refuse(name, what string) {
	p.faults = append(p.faults, fault{name, what})
	p.refused[name] = true
}

// add takes one entry of the package.
func (p *packageFiles) add(name string, mode fs.FileMode, size uint64, open func() (io.ReadCloser, error)) {
	report := strings.HasPrefix(name, "files/")
	switch {
	case !filepath.IsLocal(name) || path.Clean(name) != name || strings.ContainsAny(name, `\:`) ||
		strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r > '~' }):
		p.refuse(name, "a name that leaves the package or is not allowed")
	case mode&fs.ModeSymlink != 0:
		p.refuse(name, "a link, not a file")
	case !mode.IsRegular():
		p.refuse(name, "not an ordinary file")
	case p.files[name] != nil || p.refused[name]:
		p.refuse(name, "the same name twice")
	case size > partLimit(name):
		p.refuse(name, "too large for a part of a package")
	case p.seen[strings.ToLower(name)] != "":
		p.refuse(name, "a name that differs only in case from "+p.seen[strings.ToLower(name)])
	case !report && p.total+size > maxParts:
		if p.total <= maxParts { // said once
			p.refuse(name, "too much for a court package, with the parts before it")
			p.total = maxParts + 1
		}
		p.refused[name] = true
	default:
		p.files[name], p.seen[strings.ToLower(name)] = open, name
		if !report {
			p.total += size
		}
	}
}

// open reads the list of files of a ZIP file or a folder.
func open(file string) (*packageFiles, error) {
	p := &packageFiles{files: map[string]func() (io.ReadCloser, error){}, refused: map[string]bool{},
		seen:  map[string]string{},
		close: func() error { return nil }}
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return p, p.folder(file)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a file and not a folder")
	}
	z, err := zip.OpenReader(file)
	if errors.Is(err, zip.ErrInsecurePath) { // the names are checked here
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("not a ZIP file: %w", err)
	}
	p.close = z.Close
	if len(z.File) > maxEntries {
		z.Close()
		return nil, errors.New("too many files for a court package")
	}
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, "/") {
			p.add(f.Name, f.Mode(), f.UncompressedSize64, f.Open)
		}
	}
	// The check of the layout unpacks every part, so it is left out for a file that is refused already.
	if len(p.faults) > 0 {
		return p, nil
	}
	raw, err := os.Open(file)
	if err != nil {
		z.Close()
		return nil, err
	}
	defer raw.Close()
	info, err = raw.Stat()
	if err != nil {
		z.Close()
		return nil, err
	}
	if err := asWritten(&z.Reader, raw, info.Size()); err != nil {
		p.faults = append(p.faults, fault{"the ZIP file", fmt.Sprintf("it is not as the system writes it (%v). "+
			"Check the file exactly as you received it; do not unpack it and pack it again", err)})
	}
	return p, nil
}

func (p *packageFiles) folder(root string) error {
	root, err := filepath.EvalSymlinks(root) // the folder itself may be reached by a link
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if len(p.files) >= maxEntries {
			return errors.New("too many files for a court package")
		}
		p.add(filepath.ToSlash(name), info.Mode(), uint64(info.Size()), func() (io.ReadCloser, error) { return os.Open(path) })
		return nil
	})
}

// looksLikeOne tells whether there is anything of a court package here.
func (p *packageFiles) looksLikeOne() bool {
	if p.files[courtpkg.StatementFile] != nil || len(p.faults) > 0 {
		return true
	}
	for name := range p.files {
		if strings.HasPrefix(name, "blocks/") {
			return true
		}
	}
	return false
}

var errMissing = errors.New("missing")

// read is the whole content of a part that is not under files/.
func (p *packageFiles) read(name string) ([]byte, error) {
	open := p.files[name]
	if open == nil {
		return nil, errMissing
	}
	r, err := open()
	if err != nil {
		return nil, fmt.Errorf("it cannot be read: %w", err)
	}
	defer r.Close()
	limit := int64(partLimit(name))
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("it cannot be read: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, errors.New("too large for a part of a package")
	}
	return body, nil
}

// sum is the SHA-256 of a report, read in pieces.
func (p *packageFiles) sum(name string) ([32]byte, error) {
	r, err := p.files[name]()
	if err != nil {
		return [32]byte{}, err
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, maxReport+1))
	if err == nil && n > maxReport {
		err = errors.New("too large for a part of a package")
	}
	return [32]byte(h.Sum(nil)), err
}

// names are the files whose name starts with prefix, sorted.
func (p *packageFiles) names(prefix string) []string {
	var out []string
	for name := range p.files {
		if strings.HasPrefix(name, prefix) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// readList reads a revocation list given with -crl, DER or PEM.
func readList(path string) (givenList, error) {
	var none givenList
	f, err := os.Open(path)
	if err != nil {
		return none, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, courtpkg.MaxPart))
	if err != nil {
		return none, err
	}
	if block, _ := pem.Decode(raw); block != nil {
		raw = block.Bytes
	}
	crl, err := auth.ParseList(raw)
	if err != nil {
		return none, fmt.Errorf("not a usable list of cancelled certificates: %w", err)
	}
	return givenList{path, raw, crl}, nil
}
