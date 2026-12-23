package auditor

// The nightly check of the stored files (FR-AUD-07, SDS §5.4). The Auditor reads the evidence storage itself, with
// read-only access, and takes the list of files from its own blocks, never from the main server. Each night it
// reads the files that were read longest ago, so that each is read at least once in 30 days.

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
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	// AlertFile is a stored file that is changed, missing or unreadable, or a store that cannot be read.
	AlertFile = "file"

	tableFiles     = "files"
	whatUnreadable = "unreadable"
	resultOK       = "ok"
	lockFiles      = 6 // one result of the file check at a time

	// fileCycle is how many days the reading of all files is spread over. A file not read for that long is read
	// whatever the night's share is. It leaves two days of the 30 for a night that is missed.
	fileCycle = 28
	// readRate is the most bytes read in a second, so that the officers' work on the storage is not hindered.
	// limit: 50 MiB a second reads about 1 TiB in six hours. A larger store needs a higher rate here.
	readRate  = 50 << 20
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

// FileCheck is the files read by one run.
type FileCheck struct {
	Files []FileResult
}

// CheckFiles is one night's run over the folder dir. It holds no lock and no transaction while it reads. It ends
// with an error when ctx ends; a file that was not read to its end is not counted.
func (a *Auditor) CheckFiles(ctx context.Context, dir string) (FileCheck, error) {
	var out FileCheck
	fail := func(err error) (FileCheck, error) { return out, fmt.Errorf("auditor: check the stored files: %w", err) }
	stored, err := os.ReadDir(dir)
	if serr := a.storeSeen(ctx, err); serr != nil {
		return fail(errors.Join(err, serr))
	}
	if err != nil {
		return fail(err)
	}
	// A block that cannot be read stops the files of its case only; its error is returned with the run.
	named, unread := a.namedFiles(ctx)
	if named == nil {
		return fail(unread)
	}
	for _, e := range stored {
		// Stored files are named by their fingerprint; anything else is a file being taken in.
		if _, ok := named[e.Name()]; !ok && isFingerprint(e.Name()) {
			named[e.Name()] = nil
		}
	}
	due, err := a.dueFiles(ctx, named)
	if err != nil {
		return fail(err)
	}
	pace := &pace{ctx: ctx, started: time.Now()}
	for _, sha := range due {
		result, err := pace.read(filepath.Join(dir, sha), sha)
		if err != nil {
			return fail(errors.Join(err, unread))
		}
		f := FileResult{SHA256: sha, Result: result, Cases: named[sha]}
		if err := a.storeFile(ctx, f); err != nil {
			return fail(err)
		}
		out.Files = append(out.Files, f)
	}
	if unread != nil {
		return fail(unread)
	}
	return out, nil
}

func isFingerprint(name string) bool {
	raw, err := hex.DecodeString(name)
	return err == nil && len(raw) == sha256.Size && name == strings.ToLower(name)
}

// namedFiles gives each file that the Auditor's blocks name, with the cases that name it. The map is nil when the
// blocks could not be read at all.
func (a *Auditor) namedFiles(ctx context.Context) (map[string][]string, error) {
	byCase := map[string][]ledger.Block{}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var envelope []byte
		if err := rows.Scan(&envelope); err != nil {
			return err
		}
		b, err := ledger.FromEnvelope(envelope)
		byCase[b.CaseRef] = append(byCase[b.CaseRef], b)
		return err
	}, `SELECT envelope FROM public.blocks WHERE case_ref IS NOT NULL ORDER BY case_ref, case_seq`)
	if err != nil {
		return nil, fmt.Errorf("read the stored blocks: %w", err)
	}
	named := map[string][]string{}
	var unread []error
	for ref, blocks := range byCase {
		shas, err := workflow.NamedFiles(blocks)
		if err != nil {
			unread = append(unread, fmt.Errorf("case %s: %w", ref, err))
			continue
		}
		for _, sha := range shas {
			name := hex.EncodeToString(sha[:])
			named[name] = append(named[name], ref)
		}
	}
	for _, refs := range named {
		slices.Sort(refs)
	}
	return named, errors.Join(unread...)
}

// dueFiles picks tonight's files: those never read, those not read for fileCycle days, and then those read
// longest ago until a share of 1 in fileCycle of all files is reached.
func (a *Auditor) dueFiles(ctx context.Context, named map[string][]string) ([]string, error) {
	last := map[string]time.Time{}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var sha []byte
		var at time.Time
		if err := rows.Scan(&sha, &at); err != nil {
			return err
		}
		last[hex.EncodeToString(sha)] = at
		return nil
	}, `SELECT sha256, max(time) FROM public.file_checks WHERE sha256 IS NOT NULL GROUP BY sha256`)
	if err != nil {
		return nil, fmt.Errorf("read the earlier checks: %w", err)
	}
	all := make([]string, 0, len(named))
	for sha := range named {
		all = append(all, sha)
	}
	// A file never read has the zero time and comes first.
	slices.SortFunc(all, func(x, y string) int {
		if c := last[x].Compare(last[y]); c != 0 {
			return c
		}
		return strings.Compare(x, y)
	})
	share, old := (len(all)+fileCycle-1)/fileCycle, a.now().Add(-fileCycle*24*time.Hour)
	n := 0
	for n < len(all) && (n < share || last[all[n]].IsZero() || last[all[n]].Before(old)) {
		n++
	}
	return all[:n], nil
}

// pace reads files at no more than readRate and stops when ctx ends.
type pace struct {
	ctx     context.Context
	started time.Time
	bytes   int64
	file    io.Reader
}

func (p *pace) Read(b []byte) (int, error) {
	if len(b) > readChunk {
		b = b[:readChunk]
	}
	early := time.Duration(float64(p.bytes)/readRate*float64(time.Second)) - time.Since(p.started)
	select {
	case <-p.ctx.Done():
		return 0, p.ctx.Err()
	case <-time.After(max(early, 0)):
	}
	n, err := p.file.Read(b)
	p.bytes += int64(n)
	return n, err
}

// read gives the result for the file at path. Its error means that the run was stopped, not that the file is bad.
func (p *pace) read(path, sha string) (string, error) {
	if err := p.ctx.Err(); err != nil {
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
	p.file = f
	if _, err := io.CopyBuffer(h, p, make([]byte, readChunk)); err != nil {
		if p.ctx.Err() != nil {
			return "", p.ctx.Err()
		}
		return bad(err)
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return whatChanged, nil
	}
	return resultOK, nil
}

// storeSeen records whether the folder could be listed. One alert is raised for as long as it cannot.
func (a *Auditor) storeSeen(ctx context.Context, listing error) error {
	result := resultOK
	if listing != nil {
		result = whatUnreadable
	}
	return a.keepFileResult(ctx, nil, result, nil,
		"the evidence storage cannot be read by the Auditor server, so no stored file is checked")
}

func (a *Auditor) storeFile(ctx context.Context, f FileResult) error {
	sha, err := hex.DecodeString(f.SHA256)
	if err != nil {
		return err
	}
	refs := f.Cases
	if len(refs) == 0 {
		refs = []string{""}
	}
	diffs := make([]Difference, len(refs))
	for i, ref := range refs {
		diffs[i] = Difference{Table: tableFiles, Key: f.SHA256, Case: ref, What: f.Result}
	}
	of := "no record names it"
	if len(f.Cases) > 0 {
		of = "case " + strings.Join(f.Cases, ", ")
	}
	return a.keepFileResult(ctx, sha, f.Result, diffs, fmt.Sprintf("the stored file %s is %s (%s)", f.SHA256, f.Result, of))
}

// keepFileResult adds one result (sha nil: of the folder as a whole) and raises the alert for a fault that the
// result before did not have. A result "ok" of the folder is kept only after a fault.
func (a *Auditor) keepFileResult(ctx context.Context, sha []byte, result string, diffs []Difference, reason string) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockFiles); err != nil {
		return err
	}
	before := resultOK
	err = tx.QueryRowContext(ctx, `SELECT result FROM public.file_checks WHERE sha256 IS NOT DISTINCT FROM $1
		ORDER BY id DESC LIMIT 1`, sha).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if sha == nil && result == before {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.file_checks (time, sha256, alg, result) VALUES ($1, $2, 'SHA-256', $3)`,
		a.now().UTC(), sha, result); err != nil {
		return err
	}
	alert := result != resultOK && result != before
	if alert {
		if err := a.raise(ctx, tx, AlertFile, diffs, reason); err != nil {
			return err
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
