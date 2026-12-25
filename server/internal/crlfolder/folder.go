// Package crlfolder takes the certificate revocation lists that the IT staff put
// in a folder into a server's database. cms-server and cms-auditor use it.
package crlfolder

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
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const every = 5 * time.Second

// Folder takes the revocation lists of the folder into the database, at start and
// while the server runs. The database is add-only and sign-in and signing use the
// newest list whose signature checks, so an older, false or broken file put in
// the folder never replaces a good list.
type Folder struct {
	Dir     string
	Program string // the name before each log message
	// Roots are the trusted root certificates. A root with no list is warned of.
	Roots []*x509.Certificate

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
func (l *Folder) read() (good []listFile, err error) {
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		return nil, err
	}
	var bad []error
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), ".crl") {
			continue
		}
		der, err := readList(filepath.Join(l.Dir, name))
		var crl *x509.RevocationList
		if err == nil {
			crl, err = auth.ParseList(der)
		}
		if err != nil {
			bad = append(bad, fmt.Errorf("%s is not a revocation list in DER form that can be used: %w", name, err))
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
	der, err := io.ReadAll(io.LimitReader(f, auth.MaxList+1))
	if err == nil && len(der) > auth.MaxList {
		err = errors.New("the file is too large")
	}
	return der, err
}

// Check is what start-up demands: at least one list, and every list readable.
func (l *Folder) Check(now time.Time) error {
	good, err := l.read()
	if err != nil {
		return err
	}
	if len(good) == 0 {
		return fmt.Errorf("%s holds no revocation list (a file ending .crl)", l.Dir)
	}
	l.warnOverdue(good, now)
	return nil
}

// Keep loads the folder again every few seconds until ctx ends.
func (l *Folder) Keep(ctx context.Context, store *auth.RevocationLists) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
			l.Load(ctx, store, time.Now())
		}
	}
}

// Load stores the lists not stored yet and logs what is wrong.
func (l *Folder) Load(ctx context.Context, store *auth.RevocationLists, now time.Time) {
	good, err := l.read()
	if err != nil {
		l.once(err.Error(), func() { slog.Error(l.Program+": a revocation list cannot be used", "err", err) })
	}
	for _, f := range good {
		sum := sha256.Sum256(f.der)
		if l.stored[sum] {
			continue
		}
		if _, err := store.Store(ctx, f.der); err != nil {
			if ctx.Err() == nil {
				l.once(f.name+err.Error(), func() { slog.Error(l.Program+": a revocation list was not stored", "file", f.name, "err", err) })
			}
			continue // tried again at the next reading
		}
		if l.stored == nil {
			l.stored = map[[32]byte]bool{}
		}
		l.stored[sum] = true
		slog.Info(l.Program+": revocation list stored", "file", f.name, "issuer", f.crl.Issuer.String(), "issued", f.crl.ThisUpdate.UTC())
	}
	l.warnOverdue(good, now)
	l.warnOld(ctx, store, now)
	l.warnNoRootList(ctx, store)
}

// warnNoRootList says which root has no list: a cancellation of an issuing authority under it is not noticed.
func (l *Folder) warnNoRootList(ctx context.Context, store *auth.RevocationLists) {
	for _, root := range l.Roots {
		_, _, err := store.NewestForAuthorities(ctx, root)
		switch {
		case errors.Is(err, auth.ErrNoRevocationList):
			l.once("root "+string(root.Raw), func() {
				slog.Warn(l.Program+": no revocation list of a root authority is held, so a cancelled issuing authority under it would not be noticed; bring its list", "root", root.Subject.String())
			})
		case err != nil && ctx.Err() == nil:
			l.once("root-read"+err.Error(), func() { slog.Error(l.Program+": the list of a root cannot be read", "err", err) })
		}
	}
}

// warnOld says which issuer's newest list, from the folder or imported, was issued long ago (FR-SIG-03). It is
// said once, and again when it has been true anew.
func (l *Folder) warnOld(ctx context.Context, store *auth.RevocationLists, now time.Time) {
	issuers, err := store.OldIssuers(ctx, now)
	if err != nil {
		if ctx.Err() == nil {
			l.once("old"+err.Error(), func() { slog.Error(l.Program+": the age of the revocation lists cannot be checked", "err", err) })
		}
		return
	}
	for _, issuer := range issuers {
		l.once("old "+issuer, func() {
			slog.Warn(l.Program+": the newest revocation list is more than 7 days old; bring the new one", "issuer", issuer)
		})
	}
	// A warning is forgotten when it no longer holds.
	for what := range l.said {
		if issuer, ok := strings.CutPrefix(what, "old "); ok && !slices.Contains(issuers, issuer) {
			delete(l.said, what)
		}
	}
}

// warnOverdue says which issuer's newest list in the folder is past its next
// update. Until a newer one comes, its officers cannot sign in or sign.
func (l *Folder) warnOverdue(good []listFile, now time.Time) {
	newest := map[string]listFile{}
	for _, f := range good {
		// The key identifier keeps a false list of the same name apart, and a list of one kind of certificate
		// does not stand for the other.
		issuer := string(f.crl.RawIssuer) + string(f.crl.AuthorityKeyId) + auth.KindWords(f.crl)
		if old, ok := newest[issuer]; !ok || f.crl.ThisUpdate.After(old.crl.ThisUpdate) {
			newest[issuer] = f
		}
	}
	for _, f := range newest {
		if next := f.crl.NextUpdate; !next.IsZero() && next.Before(now) {
			l.once("overdue"+f.name+next.String(), func() {
				slog.Warn(l.Program+": a revocation list is past its next update; bring the new one",
					"file", f.name, "issuer", f.crl.Issuer.String(), "next_update", next.UTC())
			})
		}
	}
}

func (l *Folder) once(what string, say func()) {
	if l.said[what] {
		return
	}
	if l.said == nil {
		l.said = map[string]bool{}
	}
	l.said[what] = true
	say()
}
