package main

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const (
	listsEvery = 5 * time.Second
	maxList    = 64 << 20 // a list is held in memory while it is read
)

// lists takes the revocation lists of the folder into the database, at start and
// while the server runs. The database is add-only and sign-in and signing use the
// newest list whose signature checks, so an older, false or broken file put in
// the folder never replaces a good list.
type lists struct {
	dir    string
	stored map[[32]byte]bool
	said   map[string]bool // what has been logged, so that it is said once
}

type listFile struct {
	name string
	der  []byte
	crl  *x509.RevocationList
}

// read returns the lists of the folder (files ending .crl) and what is wrong
// with any of them.
func (l *lists) read() (good []listFile, err error) {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return nil, err
	}
	var bad []error
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), ".crl") {
			continue
		}
		der, err := readList(filepath.Join(l.dir, name))
		var crl *x509.RevocationList
		if err == nil {
			crl, err = x509.ParseRevocationList(der)
		}
		if err != nil {
			bad = append(bad, fmt.Errorf("%s is not a revocation list in DER form: %w", name, err))
			continue
		}
		good = append(good, listFile{name, der, crl})
	}
	return good, errors.Join(bad...)
}

func readList(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	der, err := io.ReadAll(io.LimitReader(f, maxList+1))
	if err == nil && len(der) > maxList {
		err = errors.New("the file is too large")
	}
	return der, err
}

// check is what start-up demands: at least one list, and every list readable.
func (l *lists) check(now time.Time) error {
	good, err := l.read()
	if err != nil {
		return err
	}
	if len(good) == 0 {
		return fmt.Errorf("%s holds no revocation list (a file ending .crl)", l.dir)
	}
	l.warnOverdue(good, now)
	return nil
}

// load stores the lists not stored yet and logs what is wrong.
func (l *lists) load(ctx context.Context, store *auth.RevocationLists, now time.Time) {
	good, err := l.read()
	if err != nil {
		l.once(err.Error(), func() { slog.Error("cms-server: a revocation list cannot be used", "err", err) })
	}
	for _, f := range good {
		sum := sha256.Sum256(f.der)
		if l.stored[sum] {
			continue
		}
		if _, err := store.Store(ctx, f.der); err != nil {
			if ctx.Err() == nil {
				l.once(f.name+err.Error(), func() { slog.Error("cms-server: a revocation list was not stored", "file", f.name, "err", err) })
			}
			continue // tried again at the next reading
		}
		if l.stored == nil {
			l.stored = map[[32]byte]bool{}
		}
		l.stored[sum] = true
		slog.Info("cms-server: revocation list stored", "file", f.name, "issuer", f.crl.Issuer.String(), "issued", f.crl.ThisUpdate.UTC())
	}
	l.warnOverdue(good, now)
}

// warnOverdue says which issuer's newest list in the folder is past its next
// update. Until a newer one comes, its officers cannot sign in or sign.
func (l *lists) warnOverdue(good []listFile, now time.Time) {
	newest := map[string]listFile{}
	for _, f := range good {
		// The key identifier keeps a false list of the same name apart.
		issuer := string(f.crl.RawIssuer) + string(f.crl.AuthorityKeyId)
		if old, ok := newest[issuer]; !ok || f.crl.ThisUpdate.After(old.crl.ThisUpdate) {
			newest[issuer] = f
		}
	}
	for _, f := range newest {
		if next := f.crl.NextUpdate; !next.IsZero() && next.Before(now) {
			l.once("overdue"+f.name+next.String(), func() {
				slog.Warn("cms-server: a revocation list is past its next update; bring the new one",
					"file", f.name, "issuer", f.crl.Issuer.String(), "next_update", next.UTC())
			})
		}
	}
}

func (l *lists) once(what string, say func()) {
	if l.said[what] {
		return
	}
	if l.said == nil {
		l.said = map[string]bool{}
	}
	l.said[what] = true
	say()
}
