package cases

// The blocks of a case, read once (FR-LED-04).

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Content is the part of a block's signed content that the rules read.
type Content struct {
	Action string          `json:"action"`
	Actor  string          `json:"actor"`
	Case   string          `json:"case"`
	Role   string          `json:"role"`
	Data   json.RawMessage `json:"data"`
	Time   time.Time       `json:"time"` // the signed time
	For    string          `json:"for"`  // whom an acting officer acts for (FR-AUTH-06)
}

// ReadContent reads signed content.
func ReadContent(raw []byte) (Content, error) {
	var c Content
	if err := json.Unmarshal(raw, &c); err != nil {
		return Content{}, fmt.Errorf("content: %w", err)
	}
	return c, nil
}

// Block is a ledger block with its envelope and signed content read.
type Block struct {
	ledger.Block
	Envelope ledger.Envelope
	Content  Content
}

// ReadBlock reads the envelope of a block and its signed content.
func ReadBlock(b ledger.Block) (Block, error) {
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		return Block{}, err
	}
	c, err := ReadContent(e.Content)
	return Block{Block: b, Envelope: e, Content: c}, err
}

// Log is the blocks of one case, in case order. The zero value is a case with no block.
type Log struct {
	Blocks []Block
	// records holds each corrected block as far as Current has worked it out, so that no correction is made twice.
	records map[int64]*record
}

type record struct {
	Record
	next       int  // the first of Blocks not yet looked at
	superseded bool // a later version of the registration counts
}

// Add appends the next block of the case.
func (l *Log) Add(b Block) { l.Blocks = append(l.Blocks, b) }

// Record is an earlier block as it counts now: who signed it, and its data with every correction of it.
type Record struct {
	Action, Actor, Role string
	For                 string    // whom the signer acted for; empty in the own role
	SavedAt             time.Time // of the block itself
	Data                json.RawMessage
}

// Replaced reads the data of a record.corrected block against the blocks before it, which l holds: what it
// changes, and the value that each change replaced, as the earlier corrections had left it.
func (l *Log) Replaced(data json.RawMessage) (Correction, []any, error) {
	corr, err := ParseCorrection(data)
	if err != nil {
		return corr, nil, err
	}
	before, ok, err := l.Current(corr.Block)
	if err != nil || !ok {
		return corr, nil, fmt.Errorf("cases: the corrected block %d cannot be read: %w", corr.Block, err)
	}
	old, err := corr.Old(before.Action, before.Data)
	return corr, old, err
}

// Current returns block n of the case as it counts now. ok is false unless n can be corrected: the latest
// registration of the case, or its acceptance. A correction that cannot be read or applied is a damaged block.
func (l *Log) Current(n int64) (Record, bool, error) {
	r := l.records[n]
	if r == nil {
		i, found := slices.BinarySearchFunc(l.Blocks, n, func(b Block, n int64) int { return cmp.Compare(b.N, n) })
		if !found {
			return Record{}, false, nil
		}
		b := l.Blocks[i]
		if _, ok := correctable[b.Content.Action]; !ok {
			return Record{}, false, nil
		}
		r = &record{next: i + 1, Record: Record{Action: b.Content.Action, Actor: b.Content.Actor, Role: b.Content.Role,
			For: b.Content.For, SavedAt: b.Envelope.SavedAt, Data: b.Content.Data}}
		if l.records == nil {
			l.records = map[int64]*record{}
		}
		l.records[n] = r
	}
	for ; r.next < len(l.Blocks) && !r.superseded; r.next++ {
		switch b := l.Blocks[r.next]; b.Content.Action {
		case actionResubmitted: // never after an acceptance
			r.superseded = true
		case actionCorrected:
			corr, err := ParseCorrection(b.Content.Data)
			if err == nil && corr.Block == n {
				var data json.RawMessage
				if data, err = corr.Apply(r.Action, r.Data); err == nil {
					r.Data = data
				}
			}
			if err != nil {
				// The cause is not wrapped: it is no refusal of the data of the action being checked.
				return Record{}, false, fmt.Errorf("%w: block %d: %v", ledger.ErrDamagedBlock, b.N, err)
			}
		}
	}
	if r.superseded {
		return Record{}, false, nil
	}
	return r.Record, true, nil
}
