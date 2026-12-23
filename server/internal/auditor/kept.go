package auditor

// What is kept in memory between records, so that receiving one does not read and parse every user record and
// every earlier record of its case again (SDS §3.6). Nothing here is trusted by itself: each use first finds the
// record that it ends at still stored with the same code. A code covers the code of the record before it, so the
// same code means the same records from the first one, also after a restore of the database.

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

type memory struct {
	mu sync.Mutex
	// The stored blocks of no case in order, and the users they give. Neither is changed once set here.
	noCase  []ledger.Block
	history users.History
	// The case of the record last stored. One who takes it has it alone, and puts it back only when the next
	// record is stored: a refusal, an error or a transaction that did not commit leaves nothing.
	last *keptCase
}

// keptCase is one case as far as its first blocks records, the last of them with the code.
type keptCase struct {
	ref    string
	blocks int64
	code   [32]byte
	so     *workflow.CaseSoFar
}

// userRecords gives the stored blocks of no case and the users they give, reading only those added since it last
// did. It is safe for use by several goroutines. The caller must not change what it gets.
//
// limit: the users are worked out from all of these blocks again when one is added.
func (a *Auditor) userRecords(ctx context.Context, q querier) ([]ledger.Block, users.History, error) {
	a.memory.mu.Lock()
	blocks, history := a.memory.noCase, a.memory.history
	a.memory.mu.Unlock() // not held while reading: the reader may wait for a connection

	var from int64
	if len(blocks) > 0 {
		from = blocks[len(blocks)-1].N
	}
	added, err := readUserRecords(ctx, q, from)
	if err != nil {
		return nil, users.History{}, err
	}
	if from > 0 {
		if len(added) > 0 && added[0].N == from && added[0].Code == blocks[len(blocks)-1].Code {
			added = added[1:]
			if len(added) == 0 {
				return blocks, history, nil
			}
		} else { // the database is not the one these were read from
			blocks = nil
			if added, err = readUserRecords(ctx, q, 0); err != nil {
				return nil, users.History{}, err
			}
		}
	}
	blocks = slices.Clip(append(slices.Clip(blocks), added...))
	if history, err = users.HistoryOf(blocks); err != nil {
		return nil, users.History{}, fmt.Errorf("stored user blocks: %w", err)
	}
	a.memory.mu.Lock()
	a.memory.noCase, a.memory.history = blocks, history
	a.memory.mu.Unlock()
	return blocks, history, nil
}

func readUserRecords(ctx context.Context, q querier, from int64) ([]ledger.Block, error) {
	rows, err := q.QueryContext(ctx, `SELECT envelope FROM public.blocks WHERE case_ref IS NULL AND n >= $1 ORDER BY n`, from)
	if err != nil {
		return nil, fmt.Errorf("read stored blocks: %w", err)
	}
	return scanBlocks(rows)
}

// takeCase takes what is kept of the case, or nil when what is kept is not the case as its first blocks records,
// the last with the code.
func (a *Auditor) takeCase(ref string, blocks int64, code [32]byte) *workflow.CaseSoFar {
	a.memory.mu.Lock()
	defer a.memory.mu.Unlock()
	k := a.memory.last
	a.memory.last = nil
	if k == nil || k.ref != ref || k.blocks != blocks || k.code != code {
		return nil
	}
	return k.so
}

// keepCase keeps the case so, which was the case before the block b, now that b is stored. A block that cannot be
// added leaves nothing: the next record reads the case and finds what is wrong.
func (a *Auditor) keepCase(so *workflow.CaseSoFar, b ledger.Block) {
	if so == nil || so.Add(b) != nil {
		return
	}
	a.memory.mu.Lock()
	defer a.memory.mu.Unlock()
	a.memory.last = &keptCase{ref: b.CaseRef, blocks: b.CaseSeq, code: b.Code, so: so}
}
