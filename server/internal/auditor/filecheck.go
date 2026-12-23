package auditor

// The nightly check of the stored files (FR-AUD-07, SDS §5.4). The Auditor reads the evidence storage itself, with
// read-only access, and takes the list of files from its own blocks, never from the main server. Each night it
// reads the files that were read longest ago, so that each is read at least once in 30 days.
//
// The second write-once store (NFR-AVL-02), which the main server fills every night, is read in the same run. A
// file that the blocks name must be there one night after the Auditor received the block that first names it.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	// AlertFile is a stored file that is changed, missing or unreadable, or a store that cannot be read.
	AlertFile = "file"

	tableFiles       = "files"
	tableSecondFiles = "second_files"
	whatUnreadable   = "unreadable"
	resultOK         = "ok"

	// fileCycle is how many days the reading of all files is spread over. A file not read for that long is read
	// whatever the night's share is. It leaves two days of the 30 for a night that is missed.
	fileCycle = 28
	// copyWait is how long after its block a file may be absent from the second store: one night's copy, and a
	// late start.
	copyWait  = 36 * time.Hour
	readChunk = 1 << 20
	// The night starts at midnight IST. A run is started in its first hours; after a day and a half without one,
	// at any hour.
	nightHours = 6 * time.Hour
	overdueRun = 36 * time.Hour
)

var india = time.FixedZone("IST", 5*3600+30*60)

// FileResult is what reading one stored file gave.
type FileResult struct {
	SHA256 string
	Result string   // ok, changed, missing or unreadable
	Cases  []string // the cases that name the file; none for one that no block names
}

// FileCheck is the files read by one run, of the storage and of the second store.
type FileCheck struct {
	Files, Second []FileResult
}

// namedFile is a stored file that the Auditor's blocks name.
type namedFile struct {
	cases []string
	since time.Time // when the Auditor received the first block that names it
}

// CheckFiles is one night's run over the folder dir, and over SecondDir when it is set. It holds no lock and no
// transaction while it reads. It ends with an error when ctx ends; a file that was not read to its end is not
// counted. A store that cannot be listed does not stop the reading of the other.
func (a *Auditor) CheckFiles(ctx context.Context, dir string) (FileCheck, error) {
	var out FileCheck
	fail := func(err error) (FileCheck, error) { return out, fmt.Errorf("auditor: check the stored files: %w", err) }
	// A block that cannot be read stops the files that it names only; its error is returned with the run.
	named, unread := a.namedFiles(ctx)
	if named == nil {
		return fail(unread)
	}
	pace := storage.NewPace(ctx)
	first, err := a.checkStore(ctx, pace, dir, false, named)
	out.Files = first
	if ctx.Err() != nil {
		return fail(err)
	}
	if a.SecondDir != "" {
		second, serr := a.checkStore(ctx, pace, a.SecondDir, true, named)
		out.Second = second
		if serr != nil {
			err = errors.Join(err, fmt.Errorf("the second store: %w", serr))
		}
	}
	if err := errors.Join(err, unread); err != nil {
		return fail(err)
	}
	return out, nil
}

// checkStore reads tonight's files of one of the two stores and keeps their results.
func (a *Auditor) checkStore(ctx context.Context, pace *storage.Pace, dir string, second bool, named map[string]namedFile) ([]FileResult, error) {
	listed, err := os.ReadDir(dir)
	there := map[string]bool{}
	for _, e := range listed {
		// Stored files are named by their fingerprint; anything else is not a stored file.
		if isFingerprint(e.Name()) {
			there[e.Name()] = true
		}
	}
	if err == nil {
		err = a.isStore(dir, second, there, named)
	}
	if serr := a.storeSeen(ctx, second, err); serr != nil {
		return nil, errors.Join(err, serr)
	}
	if err != nil {
		return nil, err
	}
	last, err := a.lastChecks(ctx, second)
	if err != nil {
		return nil, err
	}
	// Of the storage, every named file is looked at, and any other file in it. Of the second store, the named
	// files that are in it; a missing one is reported below.
	var all, absent []string
	for sha, f := range named {
		switch {
		case !second || there[sha]:
			all = append(all, sha)
		case a.now().Sub(f.since) > copyWait && last[sha].result != whatMissing:
			absent = append(absent, sha)
		}
	}
	if !second {
		for sha := range there {
			if _, ok := named[sha]; !ok {
				all = append(all, sha)
			}
		}
	}
	due := a.dueFiles(all, last)
	// A file with a fault is read again every night, so that a file put back is confirmed and a later fault is
	// seen as a new one.
	for _, sha := range all {
		if l, ok := last[sha]; ok && l.result != resultOK && !slices.Contains(due, sha) {
			due = append(due, sha)
		}
	}
	if !second {
		// The files of a held case are read on every run, whatever their last result: a release needs each file
		// of the hold to have been read again and found good.
		held, err := heldScopes(ctx, a.conn)
		if err != nil {
			return nil, err
		}
		for _, sha := range all {
			isHeld := slices.ContainsFunc(named[sha].cases, func(ref string) bool { return slices.Contains(held, ref) })
			if isHeld && !slices.Contains(due, sha) {
				due = append(due, sha)
			}
		}
	}
	slices.Sort(absent) // only the second store has absent files
	due = append(absent, due...)
	var out []FileResult
	for _, sha := range due {
		result, err := readStored(ctx, pace, filepath.Join(dir, sha), sha)
		if err != nil {
			return out, err
		}
		f := FileResult{SHA256: sha, Result: result, Cases: named[sha].cases}
		if err := a.storeFile(ctx, second, f); err != nil {
			return out, err
		}
		out = append(out, f)
	}
	return out, nil
}

func isFingerprint(name string) bool {
	raw, err := hex.DecodeString(name)
	return err == nil && len(raw) == sha256.Size && name == strings.ToLower(name)
}

var errNotTheStore = errors.New("the folder holds none of the files that the records name, and not the mark of the store")

// isStore tells the store from the empty folder of a disk that is not mounted: its error is errNotTheStore when
// files are expected in it, it holds not one of those that the records name, and it has no mark
// (storage.MarkName). With one named file there, or with the mark, each missing file is a fault of that file.
// Whoever takes away every file and the mark gets an alert all the same, for the store as a whole.
func (a *Auditor) isStore(dir string, second bool, there map[string]bool, named map[string]namedFile) error {
	expected := false
	for sha, f := range named {
		if there[sha] {
			return nil
		}
		expected = expected || !second || a.now().Sub(f.since) > copyWait
	}
	if !expected {
		return nil
	}
	_, err := os.Lstat(filepath.Join(dir, storage.MarkName))
	if errors.Is(err, fs.ErrNotExist) {
		return errNotTheStore
	}
	return err
}

// namedFiles gives each file that the Auditor's blocks name, with the cases that name it and the time of the first
// such block. The map is nil when the blocks could not be read at all.
func (a *Auditor) namedFiles(ctx context.Context) (map[string]namedFile, error) {
	named := map[string]namedFile{}
	var unread []error
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var envelope []byte
		var at time.Time
		if err := rows.Scan(&envelope, &at); err != nil {
			return err
		}
		b, err := ledger.FromEnvelope(envelope)
		if err != nil {
			return err
		}
		shas, err := workflow.NamedFiles([]ledger.Block{b})
		if err != nil {
			unread = append(unread, fmt.Errorf("case %s: %w", b.CaseRef, err))
			return nil
		}
		for _, sha := range shas {
			name := hex.EncodeToString(sha[:])
			f, ok := named[name]
			if !ok || at.Before(f.since) {
				f.since = at
			}
			if !slices.Contains(f.cases, b.CaseRef) {
				f.cases = append(f.cases, b.CaseRef)
				slices.Sort(f.cases)
			}
			named[name] = f
		}
		return nil
	}, `SELECT envelope, received_at FROM public.blocks WHERE case_ref IS NOT NULL ORDER BY case_ref, case_seq`)
	if err != nil {
		return nil, fmt.Errorf("read the stored blocks: %w", err)
	}
	return named, errors.Join(unread...)
}

// lastCheck is the newest result of one file in one store.
type lastCheck struct {
	at     time.Time
	result string
}

func (a *Auditor) lastChecks(ctx context.Context, second bool) (map[string]lastCheck, error) {
	last := map[string]lastCheck{}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var sha []byte
		var l lastCheck
		if err := rows.Scan(&sha, &l.at, &l.result); err != nil {
			return err
		}
		last[hex.EncodeToString(sha)] = l
		return nil
	}, `SELECT DISTINCT ON (sha256) sha256, time, result FROM public.file_checks
		WHERE sha256 IS NOT NULL AND second = $1 ORDER BY sha256, id DESC`, second)
	if err != nil {
		return nil, fmt.Errorf("read the earlier checks: %w", err)
	}
	return last, nil
}

// dueFiles picks tonight's files of all: those never read, those not read for fileCycle days, and then those read
// longest ago until a share of 1 in fileCycle of all files is reached.
func (a *Auditor) dueFiles(all []string, last map[string]lastCheck) []string {
	all = slices.Clone(all)
	// A file never read has the zero time and comes first.
	slices.SortFunc(all, func(x, y string) int {
		if c := last[x].at.Compare(last[y].at); c != 0 {
			return c
		}
		return strings.Compare(x, y)
	})
	share, old := (len(all)+fileCycle-1)/fileCycle, a.now().Add(-fileCycle*24*time.Hour)
	n := 0
	for n < len(all) && (n < share || last[all[n]].at.IsZero() || last[all[n]].at.Before(old)) {
		n++
	}
	return all[:n]
}

// readStored gives the result for the file at path. Its error means that the run was stopped, not that the file is
// bad.
func readStored(ctx context.Context, pace *storage.Pace, path, sha string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	bad := func(err error) (string, error) {
		log.Printf("cms-auditor: stored file %s cannot be read: %v", sha, err)
		return whatUnreadable, nil
	}
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return whatMissing, nil
	case err != nil:
		return bad(err)
	case !info.Mode().IsRegular(): // opening a pipe would wait for ever
		return bad(errors.New("not a file"))
	}
	f, err := os.Open(path)
	if err != nil {
		return bad(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, pace.Reader(f), make([]byte, readChunk)); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return bad(err)
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return whatChanged, nil
	}
	return resultOK, nil
}

// storeSeen records whether a store could be listed. One alert is raised for as long as it cannot.
func (a *Auditor) storeSeen(ctx context.Context, second bool, listing error) error {
	result := resultOK
	if listing != nil {
		result = whatUnreadable
	}
	reason := "the evidence storage cannot be read by the Auditor server, so no stored file is checked"
	if second {
		reason = "the second store of the evidence files cannot be read by the Auditor server, so no copy is checked"
	}
	if errors.Is(listing, errNotTheStore) {
		reason += ": " + errNotTheStore.Error() + " (is the disk mounted?)"
	}
	return a.keepFileResult(ctx, second, nil, result, nil, reason)
}

func (a *Auditor) storeFile(ctx context.Context, second bool, f FileResult) error {
	sha, err := hex.DecodeString(f.SHA256)
	if err != nil {
		return err
	}
	refs := f.Cases
	if len(refs) == 0 {
		refs = []string{""}
	}
	table, what := tableFiles, "the stored file"
	if second {
		table, what = tableSecondFiles, "in the second store, the copy of file"
	}
	diffs := make([]Difference, len(refs))
	for i, ref := range refs {
		diffs[i] = Difference{Table: table, Key: f.SHA256, Case: ref, What: f.Result}
	}
	of := "no record names it"
	if len(f.Cases) > 0 {
		of = "case " + strings.Join(f.Cases, ", ")
	}
	return a.keepFileResult(ctx, second, sha, f.Result, diffs, fmt.Sprintf("%s %s is %s (%s)", what, f.SHA256, f.Result, of))
}

// keepFileResult adds one result of one store (sha nil: of its folder as a whole) and raises the alert for a fault that the
// result before did not have. A result "ok" of the folder is kept only after a fault.
//
// Such a fault of a file in the storage also holds each case that names it, under the number of the alert
// (FR-ALR-01). A fault in the second store holds nothing: the evidence itself is whole. Nor does a folder that
// cannot be read, which says nothing about any one case.
func (a *Auditor) keepFileResult(ctx context.Context, second bool, sha []byte, result string, diffs []Difference, reason string) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	// lockRows is what the holds are placed under; its other holders never ask for lockFiles.
	for _, l := range []int{lockFiles, lockRows} {
		if err := lock(ctx, tx, l); err != nil {
			return err
		}
	}
	before := resultOK
	// "=" and "IS NULL", not IS NOT DISTINCT FROM, which the index on the fingerprint does not serve.
	of, args := `sha256 = $2`, []any{second, sha}
	if sha == nil {
		of, args = `sha256 IS NULL`, args[:1]
	}
	err = tx.QueryRowContext(ctx, `SELECT result FROM public.file_checks WHERE second = $1 AND `+of+`
		ORDER BY id DESC LIMIT 1`, args...).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if sha == nil && result == before {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.file_checks (time, sha256, alg, result, second)
		VALUES ($1, $2, 'SHA-256', $3, $4)`, a.now().UTC(), sha, result, second); err != nil {
		return err
	}
	alert := result != resultOK && result != before
	if alert {
		no, err := a.raise(ctx, tx, AlertFile, diffs, reason)
		if err != nil {
			return err
		}
		if !second {
			inCase := slices.DeleteFunc(slices.Clone(diffs), func(d Difference) bool { return d.Case == "" })
			if err := a.place(ctx, tx, inCase, no, 0); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if alert {
		log.Printf("cms-auditor: alert: %s", reason)
	}
	return nil
}

// fileRunDue tells whether a run is to be started now, when the last one started at last.
func fileRunDue(now, last time.Time) bool {
	y, m, d := now.In(india).Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, india)
	return last.Before(midnight) && (now.Sub(midnight) < nightHours || now.Sub(last) > overdueRun)
}
