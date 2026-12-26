package auditor

// The nightly check of the stored files (FR-AUD-07, SDS §5.4). The Auditor reads the evidence storage itself, with
// read-only access, and takes the list of files from its own blocks, never from the main server. Each night it
// reads the files that were read longest ago, so that each is read at least once in 30 days.
//
// The second write-once store (NFR-AVL-02), which the main server fills every night, is read in the same run. A
// file that the blocks name must be there one night after the Auditor received the block that first names it.

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	// AlertFile is a stored file that is changed, missing or unreadable, or a store that cannot be read.
	AlertFile = "file"
	// AlertFilesOverdue is no finished check of the stored files for 48 hours.
	AlertFilesOverdue = "files_overdue"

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

	// A run that has not finished after fileRunLimit ends, and the next goes on. A read that does not return is
	// given up after hungGrace more.
	fileRunLimit = 12 * time.Hour
	hungGrace    = time.Minute
	// Files that no record names are read last: at most unnamedFiles of them a run, for at most unnamedLimit.
	// Whoever fills the storage with them cannot keep the named files from being read.
	unnamedFiles = 100
	unnamedLimit = time.Hour
	// filesOverdueAfter without a finished run raises an alert.
	filesOverdueAfter = 48 * time.Hour

	runStarted  = "started"
	runFinished = "finished"
	runCut      = "cut"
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
	// cases are those that still need the file: an erased case is left out while another case names it too.
	cases []string
	since time.Time // when the Auditor received the first block of those cases that names it
	// done says that every case that names the file has an erasure order that this server has receipted and that
	// counts (FR-RET-02, workflow.OrderCounts). A store can then rightly be without it.
	done bool
	// erased says done, and that the file is no court order: it raises nothing when gone (see mayBeGone).
	erased bool
	// removable says that cms-server erase can have removed the file: at the time of an erasure order that counts,
	// every case that then named it had one, and it was no court order. A case can name it again later.
	removable bool
	// heldSince is when the oldest hold that lasts, of a case that names the file or of the whole ledger, began; zero
	// without one.
	heldSince time.Time
}

// mayBeGone gives the files that one of the two stores can rightly be without: the erased ones, but for those that
// were read there as good after a hold of one of their cases began. cms-server erase removes no file of a held case,
// so such a file was removed by somebody else.
//
// limit: a file removed by hand after the hold began and before the first nightly run that reads it is not told from
// one that was erased before the hold.
func (a *Auditor) mayBeGone(ctx context.Context, second bool, named map[string]namedFile) (map[string]bool, error) {
	gone := map[string]bool{}
	held := false
	for sha, f := range named {
		if f.erased {
			gone[sha] = true
			held = held || !f.heldSince.IsZero()
		}
	}
	if !held {
		return gone, nil
	}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var sha []byte
		var at time.Time
		if err := rows.Scan(&sha, &at); err != nil {
			return err
		}
		name := hex.EncodeToString(sha)
		if since := named[name].heldSince; !since.IsZero() && at.After(since) {
			delete(gone, name)
		}
		return nil
	}, `SELECT sha256, max(time) FROM public.file_checks WHERE sha256 IS NOT NULL AND second = $1 AND result = $2
		GROUP BY sha256`, second, resultOK)
	if err != nil {
		return nil, fmt.Errorf("read the earlier checks: %w", err)
	}
	return gone, nil
}

// CheckFiles is one night's run over the folder dir, and over SecondDir when it is set. It holds no lock and no
// transaction while it reads. The files that the records name are read first, in both stores, and with them the run
// is finished; then those that no record names. It ends with an error when ctx ends; a file that was not read to its
// end is not counted, and the next run takes it last. A store that cannot be listed does not stop the reading of
// the other.
func (a *Auditor) CheckFiles(ctx context.Context, dir string) (FileCheck, error) {
	var out FileCheck
	fail := func(err error) (FileCheck, error) { return out, fmt.Errorf("auditor: check the stored files: %w", err) }
	// A block that cannot be read stops the files that it names only; its error is returned with the run.
	named, unread := a.namedFiles(ctx)
	if named == nil {
		return fail(unread)
	}
	cut, err := a.cutAt(ctx)
	if err != nil {
		return fail(err)
	}
	if err := a.noteRun(ctx, runStarted, ""); err != nil {
		return fail(err)
	}
	pace := storage.NewPace(ctx)
	var unnamed []string
	var stopped string // the file being read when ctx ended
	store := func(dir string, second bool) ([]FileResult, error) {
		due, others, err := a.dueInStore(ctx, dir, second, named)
		if err != nil {
			return nil, err
		}
		unnamed = append(unnamed, others...)
		// The file at which the last run was cut off is taken last, so that it keeps no other from being read.
		if i := slices.Index(due, cut); i >= 0 {
			due = append(slices.Delete(due, i, i+1), cut)
		}
		read, at, err := a.readFiles(ctx, pace, dir, second, due, named)
		stopped = cmp.Or(stopped, at)
		return read, err
	}
	out.Files, err = store(dir, false)
	if ctx.Err() == nil && a.SecondDir != "" {
		var serr error
		if out.Second, serr = store(a.SecondDir, true); serr != nil {
			err = errors.Join(err, fmt.Errorf("the second store: %w", serr))
		}
	}
	// Written also when ctx has ended.
	switch {
	case ctx.Err() != nil:
		err = errors.Join(fmt.Errorf("not finished: %w", ctx.Err()), a.noteRun(context.WithoutCancel(ctx), runCut, stopped))
	case err == nil:
		err = a.noteRun(ctx, runFinished, "")
	}
	if ctx.Err() == nil {
		limited, cancel := context.WithTimeout(ctx, unnamedLimit)
		defer cancel()
		read, _, uerr := a.readFiles(limited, storage.NewPace(limited), dir, false, unnamed, named)
		out.Files = append(out.Files, read...)
		// Their own time limit is not a failure of the run.
		if uerr != nil && (limited.Err() == nil || ctx.Err() != nil) {
			err = errors.Join(err, uerr)
		}
	}
	if err := errors.Join(err, unread); err != nil {
		return fail(err)
	}
	return out, nil
}

// dueInStore gives tonight's files of one of the two stores: those that the records name, and those that no record
// names.
func (a *Auditor) dueInStore(ctx context.Context, dir string, second bool, named map[string]namedFile) (due, unnamed []string, err error) {
	there, err := a.lookAtStore(ctx, dir, second, named)
	if err != nil {
		return nil, nil, err
	}
	last, err := lastChecks(ctx, a.conn, second)
	if err != nil {
		return nil, nil, err
	}
	gone, err := a.mayBeGone(ctx, second, named)
	if err != nil {
		return nil, nil, err
	}
	// Of the storage, every named file is looked at, and any other file in it. Of the second store, the named
	// files that are in it; a missing one is reported below.
	var all, absent, others []string
	for sha, f := range named {
		switch {
		case gone[sha] && !there[sha]:
		case !second || there[sha]:
			all = append(all, sha)
		case a.now().Sub(f.since) > copyWait && last[sha].result != whatMissing:
			absent = append(absent, sha)
		}
	}
	if !second {
		for sha := range there {
			if _, ok := named[sha]; !ok {
				others = append(others, sha)
			}
		}
	}
	due = a.withFaulty(a.dueFiles(all, last), all, last)
	unnamed = a.withFaulty(a.dueFiles(others, last), others, last)
	unnamed = unnamed[:min(len(unnamed), unnamedFiles)]
	if !second {
		// The files of a held case are read on every run, whatever their last result: a release needs each file
		// of the hold to have been read again and found good.
		held, err := heldScopes(ctx, a.conn)
		if err != nil {
			return nil, nil, err
		}
		for _, sha := range all {
			isHeld := slices.ContainsFunc(named[sha].cases, func(ref string) bool { return slices.Contains(held, ref) })
			if isHeld && !slices.Contains(due, sha) {
				due = append(due, sha)
			}
		}
	}
	slices.Sort(absent) // only the second store has absent files
	return append(absent, due...), unnamed, nil
}

// lookAtStore lists the files of one of the two stores. An error says that it cannot be read or is not the store;
// that is recorded, and alerted once.
func (a *Auditor) lookAtStore(ctx context.Context, dir string, second bool, named map[string]namedFile) (map[string]bool, error) {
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
	return there, err
}

// withFaulty adds to due the files of all with a fault: such a file is read again every night, so that a file put
// back is confirmed and a later fault is seen as a new one.
func (a *Auditor) withFaulty(due, all []string, last map[string]lastCheck) []string {
	for _, sha := range all {
		if l, ok := last[sha]; ok && l.result != resultOK && !slices.Contains(due, sha) {
			due = append(due, sha)
		}
	}
	return due
}

// readFiles reads the files in turn and keeps their results. stopped is the file it was reading when ctx ended.
func (a *Auditor) readFiles(ctx context.Context, pace *storage.Pace, dir string, second bool, shas []string,
	named map[string]namedFile) (out []FileResult, stopped string, err error) {
	for _, sha := range shas {
		result, err := readStored(ctx, pace, filepath.Join(dir, sha), sha)
		if err != nil {
			return out, sha, err
		}
		if result == whatMissing {
			// An erasure can be ordered and the file removed while the run goes on.
			now, err := a.namedFiles(ctx)
			if now == nil {
				return out, "", err
			}
			gone, err := a.mayBeGone(ctx, second, now)
			if err != nil {
				return out, "", err
			}
			if gone[sha] {
				continue
			}
		}
		f := FileResult{SHA256: sha, Result: result, Cases: named[sha].cases}
		if err := a.storeFile(ctx, second, f); err != nil {
			return out, "", err
		}
		out = append(out, f)
	}
	return out, "", nil
}

// noteRun records that a run started, finished, or was cut off at the file sha.
func (a *Auditor) noteRun(ctx context.Context, state, sha string) error {
	var raw []byte
	if sha != "" {
		var err error
		if raw, err = hex.DecodeString(sha); err != nil {
			return err
		}
	}
	if _, err := a.conn.ExecContext(ctx, `INSERT INTO public.file_runs (time, state, sha256) VALUES ($1, $2, $3)`,
		a.now().UTC(), state, raw); err != nil {
		return fmt.Errorf("note the run: %w", err)
	}
	return nil
}

// cutAt is the file at which the last run that ended was cut off, or "".
func (a *Auditor) cutAt(ctx context.Context) (string, error) {
	var state string
	var sha []byte
	err := a.conn.QueryRowContext(ctx, `SELECT state, sha256 FROM public.file_runs WHERE state <> $1
		ORDER BY id DESC LIMIT 1`, runStarted).Scan(&state, &sha)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the last run: %w", err)
	}
	return hex.EncodeToString(sha), nil
}

// filesOverdue raises the alert when no run has finished for 48 hours: counted from the last finished one, or from
// the first that started, or from the start of this program. One alert for one silence. It reads no file, so that
// storage that hangs cannot stop it.
func (a *Auditor) filesOverdue(ctx context.Context) error {
	var last, first sql.NullTime
	if err := a.conn.QueryRowContext(ctx, `SELECT (SELECT max(time) FROM public.file_runs WHERE state = $1),
		(SELECT min(time) FROM public.file_runs)`, runFinished).Scan(&last, &first); err != nil {
		return fmt.Errorf("auditor: read the last check of the stored files: %w", err)
	}
	since := a.started
	switch {
	case last.Valid:
		since = last.Time
	case first.Valid:
		since = first.Time
	}
	now := a.now()
	if now.Sub(since) <= filesOverdueAfter {
		return nil
	}
	res, err := a.conn.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check, reason)
		SELECT $1::timestamptz, $2::text, '[]', (SELECT coalesce(max(id), 0) FROM public.checks), $3::text
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND time > $4::timestamptz)`,
		now.UTC(), AlertFilesOverdue, "no check of the stored files has finished for more than 48 hours", since)
	if err != nil {
		return fmt.Errorf("auditor: store the alert: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		log.Print("cms-auditor: alert: no check of the stored files has finished for more than 48 hours")
	}
	return nil
}

// limit: a file whose read never returns is not noted as the one where the run was cut off, so the next run can
// stop at it again. The alert of 48 hours tells of it.
//
// within runs do with a time limit. A do that does not return although its context has ended, a read of storage
// that hangs, is left behind after grace.
func within(ctx context.Context, limit, grace time.Duration, do func(context.Context) error) error {
	run, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- do(run) }()
	select {
	case err := <-done:
		return err
	case <-run.Done():
	}
	select {
	case err := <-done:
		return err
	case <-time.After(grace):
		return fmt.Errorf("auditor: not finished, and a read does not return: %w", run.Err())
	}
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
		// A store from which the files of erased cases are gone is empty by right: they are not expected, and nor
		// is the court order that stays for them.
		expected = expected || !f.done && (!second || a.now().Sub(f.since) > copyWait)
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
	erased := map[string]bool{}                // the cases with a receipted erasure order that counts
	orders := map[string]bool{}                // the files of court orders, which are kept
	since := map[string]map[string]time.Time{} // by file and case: when the case first named it
	first := map[string]map[string]int64{}     // by file and case: the number of the first block that names it
	ordered := map[string]int64{}              // by case: the number of its first erasure order that counts
	orderFrom := map[string]int64{}            // by file of a court order: the number of the first order that names it
	logs := map[string]*cases.Log{}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var n int64
		var envelope []byte
		var at time.Time
		var receipt sql.NullTime // the time that this server signed into its receipt
		if err := rows.Scan(&n, &envelope, &at, &receipt); err != nil {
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
			if since[name] == nil {
				since[name], first[name] = map[string]time.Time{}, map[string]int64{}
			}
			if earliest, ok := since[name][b.CaseRef]; !ok || at.Before(earliest) {
				since[name][b.CaseRef] = at
			}
			if no, ok := first[name][b.CaseRef]; !ok || n < no {
				first[name][b.CaseRef] = n
			}
		}
		// An order held back without a receipt, during a hold, excuses nothing. Nor does one that cms-server erase
		// refuses because this server received it before the retention period was over.
		o, err := workflow.ReadErasure(b)
		if err != nil {
			unread = append(unread, fmt.Errorf("case %s: %w", b.CaseRef, err))
			return nil
		}
		if logs[b.CaseRef] == nil {
			logs[b.CaseRef] = &cases.Log{}
		}
		if o != nil && receipt.Valid {
			counts, err := workflow.OrderCounts(*o, logs[b.CaseRef], receipt.Time)
			if err != nil {
				unread = append(unread, fmt.Errorf("case %s: %w", b.CaseRef, err))
				return nil
			}
			if counts {
				erased[b.CaseRef] = true
				if no, ok := ordered[b.CaseRef]; !ok || n < no {
					ordered[b.CaseRef] = n
				}
				if o.Order != nil {
					name := hex.EncodeToString(o.Order[:])
					orders[name] = true
					if no, ok := orderFrom[name]; !ok || n < no {
						orderFrom[name] = n
					}
				}
			}
		}
		read, err := cases.ReadBlock(b)
		if err != nil {
			unread = append(unread, fmt.Errorf("case %s: %w", b.CaseRef, err))
			return nil
		}
		logs[b.CaseRef].Add(read)
		return nil
	}, `SELECT b.n, b.envelope, b.received_at, r.received_at FROM public.blocks b LEFT JOIN public.receipts r ON r.n = b.n
		WHERE b.case_ref IS NOT NULL ORDER BY b.case_ref, b.case_seq`)
	if err != nil {
		return nil, fmt.Errorf("read the stored blocks: %w", err)
	}
	holds, err := readHolds(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	for name, byCase := range since {
		refs := slices.Sorted(maps.Keys(byCase))
		live := slices.DeleteFunc(slices.Clone(refs), func(ref string) bool { return erased[ref] })
		f := namedFile{cases: live, done: len(live) == 0}
		if f.done {
			f.cases, f.erased = refs, !orders[name]
		}
		// A file that was erased and then taken in again for a new case has its night to be copied: the time is
		// that of the cases that need it.
		for _, ref := range f.cases {
			if at := byCase[ref]; f.since.IsZero() || at.Before(f.since) {
				f.since = at
			}
		}
		from, isOrder := orderFrom[name]
		for ref := range byCase {
			t, ok := ordered[ref]
			if !ok || isOrder && from <= t || first[name][ref] > t {
				continue
			}
			f.removable = f.removable || !slices.ContainsFunc(refs, func(other string) bool {
				no, ok := ordered[other]
				return first[name][other] <= t && (!ok || no > t)
			})
		}
		for _, h := range holds { // the oldest first
			if h.lifted().IsZero() && (h.CaseRef == wholeLedger || slices.Contains(refs, h.CaseRef)) {
				f.heldSince = h.Since
				break
			}
		}
		named[name] = f
	}
	return named, errors.Join(unread...)
}

// lastCheck is the newest result of one file in one store.
type lastCheck struct {
	at     time.Time
	result string
}

func lastChecks(ctx context.Context, q querier, second bool) (map[string]lastCheck, error) {
	last := map[string]lastCheck{}
	err := each(ctx, q, func(rows *sql.Rows) error {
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
