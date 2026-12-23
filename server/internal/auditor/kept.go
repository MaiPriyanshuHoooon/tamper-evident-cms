package auditor

// What is kept in memory between records, so that receiving one does not read and parse every earlier record of
// its case again (SDS §3.6). Nothing here is trusted by itself: each use first finds the
// record that it ends at still stored with the same code. A code covers the code of the record before it, so the
// same code means the same records from the first one, also after a restore of the database.

import (
	"sync"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

type memory struct {
	mu sync.Mutex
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
