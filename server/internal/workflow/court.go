package workflow

// What the court package's export takes from the rules of this package (FR-CRT-01).

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ForCourt makes the checks of a release (CheckDownload) and returns the blocks of the case that passed them.
// With io not empty, that officer must be the present IO of the case by its blocks (ErrRole).
func (g Guard) ForCourt(ctx context.Context, caseRef, io string) ([]ledger.Block, error) {
	// Before the checks as well, so that another IO learns nothing of the case's state.
	if io != "" {
		tx, err := g.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, fmt.Errorf("workflow: court package: %w", err)
		}
		defer tx.Rollback() // read only
		blocks, err := ledger.CaseBlocks(ctx, tx, caseRef)
		if err != nil {
			return nil, err
		}
		if err := presentIO(blocks, io); err != nil {
			return nil, err
		}
		tx.Rollback() // before the checks take their own connection
	}
	// The record of an erased case is still given, without its files (FR-RET-02).
	c, err := g.ready(ctx, caseRef, false, true)
	if err == nil && !c.state.hasRelease() && c.state.Case != CaseErased {
		err = fmt.Errorf("%w: the report of case %s is not released", ErrOutOfOrder, caseRef)
	}
	if err != nil {
		return nil, g.refused(ctx, caseRef, err)
	}
	if io != "" {
		if err := presentIO(c.Blocks, io); err != nil {
			return nil, err
		}
	}
	return c.Blocks, nil
}

// presentIO refuses, with ErrRole, an officer who is not the present IO of the case.
func presentIO(blocks []ledger.Block, officer string) error {
	log := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return fmt.Errorf("%w: block %d cannot be read", ErrRole, raw.N)
		}
		log.Add(b)
	}
	ios, err := caseIOs(log)
	if err != nil {
		return err
	}
	if len(ios) == 0 || ios[len(ios)-1] != officer {
		return fmt.Errorf("%w: %q is not the IO of the case", ErrRole, officer)
	}
	return nil
}

// ReleasedReports returns the fingerprint of every report that a release of the case gave, earlier versions
// included (FR-WF-16), sorted and each once.
func ReleasedReports(blocks []ledger.Block) ([][32]byte, error) {
	versions, err := Versions(blocks)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 && !slices.ContainsFunc(blocks, isRelease) {
		return nil, fmt.Errorf("%w: no block releases a report", ErrOutOfOrder)
	}
	var out [][32]byte
	for _, v := range versions {
		out = append(out, v.SHA256)
	}
	slices.SortFunc(out, func(a, b [32]byte) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out), nil
}

func isRelease(raw ledger.Block) bool {
	b, err := cases.ReadBlock(raw)
	return err == nil && b.Content.Action == actionReleased
}
