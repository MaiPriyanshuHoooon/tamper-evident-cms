package workflow

// The checks before an action is saved and before a report is given out (FR-AUD-05, FR-AUD-06, SDS §5.2).

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

var (
	// ErrNoAuditor refuses a release or download while the Auditor does not answer.
	ErrNoAuditor = errors.New("workflow: the Auditor cannot be reached")
	// ErrAwaitingReceipt refuses a release or download while a block of the case has no receipt.
	ErrAwaitingReceipt = errors.New("workflow: a record of the case is awaiting the Auditor")
	// ErrCaseChanged refuses a release when the case gained a record while it was being checked.
	ErrCaseChanged = errors.New("workflow: the case changed while it was being checked; try again")
	// ErrFileGone refuses an action that names a file which the storage does not have, for example one that was
	// erased with another case after it was attached.
	ErrFileGone = fmt.Errorf("%w: %w", ErrInvalid, storage.ErrNotFound)
)

// Apply saves one action as Apply does, after the checks the action needs: none on a held case; a release and a download need a case
// that passes every check, with every record at the Auditor and every file unchanged; the receipt of an uploaded
// file needs the stored file unchanged, and no Auditor. The checks stop when ctx ends; a release that has passed
// them is saved even then, for the officer has signed.
func (g Guard) Apply(ctx context.Context, s ledger.Signed, savedAt time.Time, also ...ledger.CheckFunc) (ledger.Block, error) {
	if err := precheck(s); err != nil {
		return ledger.Block{}, err
	}
	c, err := cases.ReadContent(s.Content)
	if err != nil {
		return ledger.Block{}, err
	}
	// Every action asks the Auditor what is on hold. A release and a download ask with the case itself (ready).
	if c.Action != actionReleased && c.Action != actionDownloaded {
		if err := g.NotHeld(ctx, c.Case); err != nil {
			return ledger.Block{}, g.refused(ctx, c.Case, err)
		}
	}
	if g.Files != nil {
		also = append(also[:len(also):len(also)], g.stored)
	}
	period, err := g.periodByAuditor(ctx, c)
	if err != nil {
		return ledger.Block{}, err
	}
	if period != nil {
		also = append(also[:len(also):len(also)], period)
	}
	switch c.Action {
	case actionReleased:
		return g.release(ctx, c.Case, s, savedAt, also)
	case actionDownloaded:
		if _, err := g.ready(ctx, c.Case, false, false); err != nil {
			return ledger.Block{}, g.refused(ctx, c.Case, err)
		}
	case actionReceived:
		if err := g.checkUploads(ctx, c); err != nil {
			return ledger.Block{}, g.refused(ctx, c.Case, err)
		}
	}
	b, err := Apply(ctx, g.DB, s, savedAt, g.Roots, g.Lists, also...)
	return b, g.refused(ctx, c.Case, err)
}

// release saves report.released. The checks and the reading of the files are made before the ledger lock is taken;
// under the lock the case must still have exactly the blocks that were checked.
//
// limit: a file changed between its reading and the saving is not seen here; the officer's own comparison at
// download (FR-AUD-12) and the nightly file check (F6.10) are the controls.
func (g Guard) release(ctx context.Context, caseRef string, s ledger.Signed, savedAt time.Time, also []ledger.CheckFunc) (ledger.Block, error) {
	c, err := g.ready(ctx, caseRef, false, false)
	if err != nil {
		return ledger.Block{}, g.refused(ctx, caseRef, err)
	}
	check := blockCheck(g.Roots, g.Lists)
	unchanged := func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		now, err := ledger.CaseBlocks(ctx, tx, caseRef)
		if err != nil {
			return err
		}
		if !slices.EqualFunc(now, c.Blocks, func(a, b ledger.Block) bool { return a.N == b.N && bytes.Equal(a.Envelope, b.Envelope) }) {
			return ErrCaseChanged
		}
		return check(ctx, tx, next)
	}
	b, err := ledger.AppendChecked(context.WithoutCancel(ctx), g.DB, s, savedAt, ledger.Then(unchanged, also...))
	return b, g.refused(ctx, caseRef, err)
}

// CheckDownload makes the checks of a release before a released report is given out, each time.
func (g Guard) CheckDownload(ctx context.Context, caseRef string) error {
	_, err := g.ready(ctx, caseRef, true, true)
	if err != nil {
		return g.refused(ctx, caseRef, err)
	}
	return nil
}

// ready is the check of SDS §5.2: the check of an opening, then an Auditor that answers, no hold, a receipt for
// every block, the same count on both servers and every file as recorded. released says that what is asked needs a
// released report; rows is false when a block is saved next (Guard.check).
func (g Guard) ready(ctx context.Context, caseRef string, released, rows bool) (checked, error) {
	c, err := g.check(ctx, caseRef, rows, false)
	if err != nil {
		return c, err
	}
	switch {
	case released && c.state.Case == CaseErased:
		return c, fmt.Errorf("%w: case %s", ErrErased, caseRef)
	case released && !c.state.hasRelease():
		return c, fmt.Errorf("%w: the report of case %s is not released", ErrOutOfOrder, caseRef)
	case !c.AuditorReached:
		return c, ErrNoAuditor
	case c.Held:
		return c, fmt.Errorf("%w: case %s", ErrHeld, caseRef)
	case len(c.Awaiting) > 0:
		return c, fmt.Errorf("%w: blocks %v", ErrAwaitingReceipt, c.Awaiting)
	case c.count.Count != int64(len(c.Blocks)):
		// Every block is receipted, so one was saved and receipted after the Auditor was asked.
		return c, ErrCaseChanged
	}
	if c.state.Case == CaseErased { // its files are removed, or are about to be
		return c, nil
	}
	files, err := namedFiles(c.log)
	if err != nil {
		return c, failedCheck{what: "the files a block names", cause: err}
	}
	for _, sha := range files {
		if err := g.checkFile(ctx, sha); err != nil {
			return c, err
		}
	}
	return c, nil
}

// NamesStored refuses, before anybody signs, an action that names a file which the storage does not have. content
// is what is to be signed and has passed Check. The saving looks again, under the ledger lock (stored).
func (g Guard) NamesStored(content []byte) error {
	c, err := cases.ReadContent(content)
	if err != nil || g.Files == nil {
		return err
	}
	log := &cases.Log{}
	log.Add(cases.Block{Content: c, Envelope: ledger.Envelope{SavedAt: c.Time}})
	files, err := namedFiles(log)
	if err != nil {
		return err
	}
	return g.here(files)
}

// stored refuses, under the ledger lock, a new block that names a file which the storage does not have. A row of
// the files table stays after an erasure, so the row alone does not show that the file is there.
func (g Guard) stored(_ context.Context, _ *sql.Tx, next ledger.Block) error {
	files, err := NamedFiles([]ledger.Block{next})
	if err != nil {
		return err
	}
	return g.here(files)
}

// here refuses with ErrFileGone unless the storage has each of the files.
func (g Guard) here(files [][32]byte) error {
	for _, sha := range files {
		here, err := g.Files.Here(sha)
		if err != nil {
			return fmt.Errorf("workflow: look for file %x: %w", sha, err)
		}
		if !here {
			return fmt.Errorf("%w: file %x", ErrFileGone, sha)
		}
	}
	return nil
}

// checkFile reads the stored file again, in pieces, and compares its fingerprint. It stops when ctx ends.
func (g Guard) checkFile(ctx context.Context, sha [32]byte) error {
	err := g.Files.Verify(ctx, sha)
	var unreadable *fs.PathError
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, storage.ErrMismatch) || errors.Is(err, storage.ErrNotFound) || errors.As(err, &unreadable):
		return failedCheck{what: "a stored file", cause: fmt.Errorf("file %x: %w", sha, err)}
	}
	return fmt.Errorf("workflow: check file %x: %w", sha, err)
}

// namedFiles lists each stored file that a block of the case names, once: the documents and photographs of every
// registration, the photographs at acceptance, every report and tool log, and the seal impressions and photographs
// of a re-sealing. An uploaded evidence file is a document of its registration.
//
// limit: an action added later that names a stored file needs its own case here.
// NamedFiles uses it too, so the Auditor's nightly check reads the same files.
func namedFiles(log *cases.Log) ([][32]byte, error) {
	var out [][32]byte
	seen := map[[32]byte]bool{}
	add := func(shas ...[32]byte) {
		for _, sha := range shas {
			if !seen[sha] {
				seen[sha] = true
				out = append(out, sha)
			}
		}
	}
	for _, b := range log.Blocks {
		var err error
		switch data := b.Content.Data; b.Content.Action {
		case actionErasure:
			var o ErasureOrder
			if o, err = parseErasure(data); err == nil && o.Order != nil {
				add(*o.Order)
			}
		case actionRegistered, actionResubmitted:
			var d cases.Data
			d, err = cases.ParseData(data, b.Envelope.SavedAt)
			for _, doc := range d.Documents {
				add(doc.SHA256)
			}
			for _, it := range d.Items {
				add(it.ConditionSeized.Photographs...)
			}
		case actionReceived:
			var st step
			st, err = parseStep(b.Content)
			for _, doc := range st.photos() {
				add(doc.SHA256)
			}
		case actionAccepted:
			var a Acceptance
			a, err = ParseAcceptance(data)
			for _, it := range a.Items {
				add(it.Condition.Photographs...)
			}
		case actionReport:
			var docs []cases.Document
			_, docs, _, _, err = parseReport(data)
			for _, doc := range docs {
				add(doc.SHA256)
			}
		case actionResealed:
			var entries []reseal
			_, entries, err = parseReseals(data)
			for _, r := range entries {
				add(r.impression)
				add(r.condition.Photographs...)
			}
		}
		if err != nil {
			return nil, damaged(b.N, err)
		}
	}
	return out, nil
}

// checkUploads reads again the stored file of each uploaded item that c receives (FR-AUD-05). The fingerprint is
// the registered one, from the ledger. What else is wrong with c is for Apply to say.
func (g Guard) checkUploads(ctx context.Context, c cases.Content) error {
	st, err := parseStep(c)
	if err != nil {
		return err
	}
	// Read and given back before the files are: each is looked up in the database, and no connection is held
	// while it is read.
	var blocks []ledger.Block
	tx, err := g.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err == nil {
		blocks, err = ledger.CaseBlocks(ctx, tx, c.Case)
		err = errors.Join(err, tx.Rollback()) // read only
	}
	if err != nil {
		return fmt.Errorf("workflow: receipt: %w", err)
	}
	if len(blocks) == 0 {
		return nil
	}
	_, prior, err := readCase(blocks)
	if err != nil {
		return err
	}
	reg, err := registeredItems(prior)
	if err != nil {
		return err
	}
	for _, mark := range st.marks {
		if ri := reg[mark]; ri.upload {
			for _, sha := range ri.prints {
				if err := g.checkFile(ctx, sha); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// NamedFiles lists the fingerprints of the stored files that the blocks of one case name, each once. Device
// images are not among them: they stay on the laboratory's own storage (SDS §5.4).
func NamedFiles(blocks []ledger.Block) ([][32]byte, error) {
	log := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("workflow: block %d: %w", raw.N, err)
		}
		log.Add(b)
	}
	return namedFiles(log)
}
