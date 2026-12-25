package workflow

// The removal of the files of erased cases (FR-RET-02, ADR-037). It is a job of its own (cms-server erase), run
// after the order, and run again until nothing is left.

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// Erasure is what a run did for one case that has an erasure order.
type Erasure struct {
	CaseRef string
	Removed int  // files that this run removed
	Left    int  // files that are due to go and are still there
	Kept    int  // files of the case that stay because a case without an order that counts names them
	Refused bool // the order did not count in this run, so nothing of the case was looked at
}

// fileUses is which cases name each stored file, as the blocks give it.
type fileUses struct {
	cases  map[[32]byte][]string // the cases that name a file
	orders map[[32]byte]bool     // the files of court orders, which are never removed
	erased map[string]bool       // the cases with an erasure order
}

// due reports whether the file is to go: every case that names it is in counted, and it is no court order.
func (u fileUses) due(sha [32]byte, counted map[string]bool) bool {
	return !u.orders[sha] && !slices.ContainsFunc(u.cases[sha], func(ref string) bool { return !counted[ref] })
}

// files are the fingerprints in a fixed order.
func (u fileUses) files() [][32]byte {
	return slices.SortedFunc(maps.Keys(u.cases), func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) })
}

// add takes what one block of a case says about files.
func (u fileUses) add(b ledger.Block) error {
	named, err := NamedFiles([]ledger.Block{b})
	if err != nil {
		return fmt.Errorf("workflow: case %s: %w", b.CaseRef, err)
	}
	for _, sha := range named {
		if !slices.Contains(u.cases[sha], b.CaseRef) {
			u.cases[sha] = append(u.cases[sha], b.CaseRef)
		}
	}
	o, err := ReadErasure(b)
	if err != nil {
		return fmt.Errorf("workflow: case %s: %w", b.CaseRef, err)
	}
	if o != nil {
		u.erased[b.CaseRef] = true
		if o.Order != nil {
			u.orders[*o.Order] = true
		}
	}
	return nil
}

// readUses reads the blocks of every case. A block that cannot be read stops it: the file it names could be taken
// for one that no other case needs.
//
// limit: every block of every case is read for each run. A table of the files that each case names is the change
// when that is too slow.
func readUses(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (fileUses, error) {
	u := fileUses{cases: map[[32]byte][]string{}, orders: map[[32]byte]bool{}, erased: map[string]bool{}}
	rows, err := q.QueryContext(ctx, `SELECT envelope FROM ledger_blocks WHERE case_ref IS NOT NULL ORDER BY case_ref, case_seq`)
	if err != nil {
		return u, fmt.Errorf("workflow: read the blocks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var envelope []byte
		if err := rows.Scan(&envelope); err != nil {
			return u, fmt.Errorf("workflow: read the blocks: %w", err)
		}
		b, err := ledger.FromEnvelope(envelope)
		if err != nil {
			return u, fmt.Errorf("workflow: read the blocks: %w", err)
		}
		if err := u.add(b); err != nil {
			return u, err
		}
	}
	return u, rows.Err()
}

// ErrNotCounted means that the folder of the storage cannot be told from that of a disk that is not mounted.
var ErrNotCounted = errors.New("workflow: the files cannot be counted: the storage folder does not hold the mark of the store")

// FilesLeft counts the files that the blocks of one erased case name and that are still in the storage: those that
// are still to be removed, and those that stay because another case names them. The file of the court order stays
// with the record and is not counted. No block of another case is read.
//
// "No file" is believed only of the store itself: a folder with neither the mark of the store (storage.MarkName)
// nor the court order of the case is ErrNotCounted.
func (g Guard) FilesLeft(blocks []ledger.Block) (int, error) {
	files, err := NamedFiles(blocks)
	if err != nil {
		return 0, err
	}
	var order *[32]byte
	for _, b := range blocks {
		o, err := ReadErasure(b)
		if err != nil {
			return 0, err
		}
		if o != nil && o.Order != nil {
			order = o.Order
			files = slices.DeleteFunc(files, func(sha [32]byte) bool { return sha == *o.Order })
		}
	}
	left := 0
	for _, sha := range files {
		here, err := g.Files.Here(sha)
		if err != nil {
			return 0, fmt.Errorf("workflow: look for file %x: %w", sha, err)
		}
		if here {
			left++
		}
	}
	if left > 0 {
		return left, nil
	}
	if order != nil {
		here, err := g.Files.Here(*order)
		if err != nil {
			return 0, fmt.Errorf("workflow: look for file %x: %w", *order, err)
		}
		if here {
			return 0, nil
		}
	}
	switch _, err := os.Lstat(filepath.Join(g.Files.Dir, storage.MarkName)); {
	case errors.Is(err, fs.ErrNotExist):
		return 0, ErrNotCounted
	case err != nil:
		return 0, fmt.Errorf("workflow: look for the mark of the store: %w", err)
	}
	return 0, nil
}

// inSecond refuses when a file that is to go is in the storage and not in the second store: that folder is not the
// one that the nightly copy fills, or the copy has not run since the file was taken in. A file that an earlier run
// noted can rightly be gone there: that run removed it from the second store first and did not finish.
//
// limit: a file that was erased once and then taken in again is noted already, and is not looked for.
func (g Guard) inSecond(second string, u fileUses, counted map[string]bool, noted map[[32]byte]bool) error {
	other := &storage.Store{Dir: second}
	for _, sha := range u.files() {
		if !u.due(sha, counted) || noted[sha] {
			continue
		}
		here, err := g.Files.Here(sha)
		if err != nil {
			return fmt.Errorf("workflow: look for file %x: %w", sha, err)
		}
		if !here {
			continue
		}
		there, err := other.Here(sha)
		if err != nil {
			return fmt.Errorf("workflow: look for file %x in the second store: %w", sha, err)
		}
		if !there {
			return fmt.Errorf("workflow: erase: nothing is removed: file %x is in the storage and not in the second store "+
				"%s (is this the right folder? has filecopy run since the file was taken in?)", sha, second)
		}
	}
	return nil
}

// periodEnded refuses an order that the Auditor received too early to count (OrderCounts). A late receipt is not
// refused as such. An order refused here stays refused: the day of its receipt does not change.
func (g Guard) periodEnded(ctx context.Context, c checked) error {
	for _, b := range c.Blocks {
		o, err := ReadErasure(b)
		if err != nil {
			return err
		}
		if o == nil || o.Ground != groundPeriod {
			continue
		}
		at, err := g.Auditor.ReceiptTime(ctx, b)
		if err != nil {
			return err
		}
		counts, err := OrderCounts(*o, c.log, at)
		if err != nil {
			return err
		}
		if !counts {
			return fmt.Errorf("%w: the Auditor received the order on %s, which is not after the last day the files "+
				"are kept (is the clock of this server ahead?)", ErrOutOfOrder, at.In(india).Format(time.DateOnly))
		}
	}
	return nil
}

// atAuditor asks the Auditor once more, now for the whole ledger, and refuses unless the main ledger holds exactly
// the newest block that the Auditor names, with a good chain up to it. A main server that lacks records, for example
// after a restore from an older backup, would otherwise take a file of a live case for one that no case needs.
// The caller holds the ledger lock, so no block is saved while it looks; a block of the main server above that
// number has no receipt yet, and the files it names count like any other (readUses).
//
// limit: the whole ledger is read and hashed once in each run that removes something.
func (g Guard) atAuditor(ctx context.Context, tx *sql.Tx) (ledger.CaseCount, error) {
	fail := func(err error) (ledger.CaseCount, error) {
		return ledger.CaseCount{}, fmt.Errorf("workflow: erase: nothing is removed: %w", err)
	}
	// Read before the Auditor is asked: a receipt that is here now is for a block that the Auditor has to hold.
	var receipted int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM receipts`).Scan(&receipted); err != nil {
		return fail(err)
	}
	answer, err := g.Auditor.CaseCount(ctx, "") // it has its own time limit
	switch {
	case errors.Is(err, feed.ErrNoAnswer):
		return fail(fmt.Errorf("%w: %w", ErrNoAuditor, err))
	case err != nil:
		return fail(err)
	case answer.Count == 0:
		return fail(errors.New("the Auditor names no newest block: is it of the same release as this server?"))
	case answer.Count < receipted:
		return fail(fmt.Errorf("this server has a receipt for block %d, and the newest block of the Auditor is %d: "+
			"was the Auditor restored from a backup?", receipted, answer.Count))
	}
	if err := ledger.CheckTable(ctx, tx, "ledger_blocks"); err != nil {
		return fail(err)
	}
	var code []byte
	err = tx.QueryRowContext(ctx, `SELECT code FROM ledger_blocks WHERE n = $1`, answer.Count).Scan(&code)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fail(err)
	}
	if !bytes.Equal(code, answer.LastCode[:]) {
		return fail(fmt.Errorf("this server does not hold block %d as the Auditor has it: records are missing or "+
			"changed here (restored from an older backup?)", answer.Count))
	}
	return answer, nil
}

// begin stores, before the first file of a case is removed, the audit entry that its erasure has started, so that a
// run that is stopped before its last entry leaves a trace. A file that neither store has starts nothing.
func (g Guard) begin(ctx context.Context, second string, sha [32]byte, refs []string, begun map[string]bool, at time.Time) error {
	here, err := g.Files.Here(sha)
	if err == nil && !here && second != "" {
		here, err = (&storage.Store{Dir: second}).Here(sha)
	}
	if err == nil && !here { // when it cannot be looked for, the removal says so, and the entry is stored first
		return nil
	}
	for _, ref := range refs {
		if begun[ref] {
			continue
		}
		event := g.Who
		event.Time, event.Action, event.Target, event.Result = at, "case.erase", ref, "started"
		if err := auditlog.Queue(ctx, g.DB, event); err != nil {
			return fmt.Errorf("workflow: erase: stopped, the start of the erasure of case %s cannot be recorded: %w", ref, err)
		}
		begun[ref] = true
	}
	return nil
}

// Erase removes from the storage, and from the folder second when one is given, each file whose every case has an
// erasure order that counts. An order counts only when the case passes the checks of a release: the Auditor answers,
// there is no hold, every block has a receipt and nothing of the record is changed. The file of a court order stays.
// Nothing at all is removed unless this server holds every record that the Auditor holds (atAuditor).
//
// The error names each case that does not count and each file that could not be removed; the others are done all
// the same, and a later run finishes. No block and no row of the record is changed.
func (g Guard) Erase(ctx context.Context, second string) ([]Erasure, error) {
	if second != "" {
		if err := storage.CheckSecond(g.Files.Dir, second); err != nil {
			return nil, err
		}
	}
	release, err := g.Files.LockErasure(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	before, err := readUses(ctx, g.DB)
	if err != nil {
		return nil, err
	}
	var errs []error
	counted := map[string]bool{}
	for _, ref := range slices.Sorted(maps.Keys(before.erased)) {
		c, err := g.ready(ctx, ref, false, true)
		if err == nil && c.state.Case != CaseErased {
			err = fmt.Errorf("%w: the case is not erased", ErrOutOfOrder)
		}
		if err == nil {
			err = g.periodEnded(ctx, c)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("case %s: %w", ref, g.refused(ctx, ref, err)))
			continue
		}
		counted[ref] = true
	}

	// What earlier runs set out to remove. Only an erasure adds to it, and no other runs now.
	noted, err := g.Files.Erased(ctx)
	if err != nil {
		return nil, fmt.Errorf("workflow: erase: read the list of erased files: %w", err)
	}

	// The files are removed under the ledger lock, and the blocks are read again under it, so that no case can
	// come to name a file between the reading and the removal.
	tx, err := g.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("workflow: erase: %w", err)
	}
	defer tx.Rollback() // it writes nothing; given back below, before anything else is stored
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return nil, fmt.Errorf("workflow: erase: lock: %w", err)
	}
	var answer ledger.CaseCount
	if len(counted) > 0 {
		if answer, err = g.atAuditor(ctx, tx); err != nil {
			return nil, errors.Join(append(errs, err)...)
		}
		// A hold can have been placed since the cases were checked, while this run waited for the lock.
		for _, ref := range slices.Sorted(maps.Keys(counted)) {
			if err := HoldSet(answer.Holds).Refuse(ref); err != nil {
				errs = append(errs, fmt.Errorf("case %s: %w", ref, err))
				delete(counted, ref)
			}
		}
	}
	now, err := readUses(ctx, tx)
	if err != nil {
		return nil, err
	}
	if second != "" {
		if err := g.inSecond(second, now, counted, noted); err != nil {
			return nil, errors.Join(append(errs, err)...)
		}
	}
	did := map[string]*Erasure{}
	for ref := range now.erased {
		did[ref] = &Erasure{CaseRef: ref}
	}
	failed := map[string]bool{}
	// Why no further file is removed: the connection that holds the ledger lock, or the Auditor, no longer answers.
	var lost error
	told := map[string]bool{}  // the cases whose hold, placed during the run, was named
	begun := map[string]bool{} // the cases whose entry "started" is stored
	for _, sha := range now.files() {
		if !now.due(sha, counted) {
			if now.orders[sha] {
				continue
			}
			here, err := g.Files.Here(sha)
			if err != nil {
				errs = append(errs, fmt.Errorf("workflow: look for file %x: %w", sha, err))
			}
			for _, ref := range now.cases[sha] {
				if here && counted[ref] {
					did[ref].Kept++
				}
			}
			continue
		}
		// A hold can be placed at any time, also while this run reads the ledger or removes files: the Auditor is
		// asked again before each removal.
		var held error
		if lost == nil {
			asked, err := g.Auditor.CaseCount(ctx, "")
			if err != nil {
				lost = fmt.Errorf("workflow: erase: stopped, the Auditor cannot be asked about holds: %w", err)
				if errors.Is(err, feed.ErrNoAnswer) {
					lost = fmt.Errorf("%w: %w", ErrNoAuditor, lost)
				}
				errs = append(errs, lost)
			} else {
				answer = asked
				for _, ref := range now.cases[sha] {
					if herr := HoldSet(asked.Holds).Refuse(ref); herr != nil {
						held = herr
						if !told[ref] {
							errs = append(errs, fmt.Errorf("case %s: %w", ref, herr))
							told[ref] = true
						}
					}
				}
			}
		}
		// The lock is gone with its connection, and a record that names the file could then be saved: the
		// connection is asked before each removal. What is still due is counted as left.
		if lost == nil {
			if _, lost = tx.ExecContext(ctx, `SELECT 1`); lost != nil {
				errs = append(errs, fmt.Errorf("workflow: erase: stopped, the ledger lock is lost: %w", lost))
			}
		}
		var removed bool
		err := cmp.Or(lost, held)
		if err == nil {
			at := g.Now()
			if lost = g.begin(ctx, second, sha, now.cases[sha], begun, at); lost != nil {
				err = lost
				errs = append(errs, lost)
			} else if removed, err = g.Files.Erase(ctx, second, sha, at); err != nil {
				errs = append(errs, err)
			}
		}
		for _, ref := range now.cases[sha] {
			if removed {
				did[ref].Removed++
			}
			if err != nil {
				did[ref].Left++
				failed[ref] = true
			}
		}
	}

	// The lock and its connection are given back before the holds that were heard are stored.
	if err := tx.Rollback(); err != nil {
		errs = append(errs, fmt.Errorf("workflow: erase: %w", err))
	}
	if answer.Sig != nil {
		if _, err := g.heard(ctx, answer); err != nil {
			errs = append(errs, err)
		}
	}

	var out []Erasure
	for _, ref := range slices.Sorted(maps.Keys(did)) {
		e := *did[ref]
		e.Refused = !counted[ref]
		out = append(out, e)
		event := g.Who
		event.Time, event.Action, event.Target, event.Result = g.Now(), "case.erase", ref, "ok"
		switch {
		case failed[ref]:
			event.Result = "failed"
			slog.Error("workflow: an erasure is not finished", "case", ref, "files_left", e.Left)
		case !counted[ref] || e.Removed == 0:
			continue // nothing was done; a check that failed is recorded by refused
		}
		if err := auditlog.Queue(ctx, g.DB, event); err != nil {
			errs = append(errs, err)
		}
	}
	return out, errors.Join(errs...)
}
