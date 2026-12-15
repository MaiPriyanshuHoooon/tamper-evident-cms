package ledger_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// M3 security audit, finding S2 (docs/08-reviews/M3-intake.md): one chain check, in ledger, that every
// package which projects the ledger (cases.Rebuild, users.Rebuild, users.VerifiedHistory) calls first.
//
// API specified here:
//
//	var ErrChain error                                // every refusal of CheckChain wraps it
//	func CheckChain(blocks []ledger.Block) error      // pure; blocks are ALL blocks, in order
//
// CheckChain returns nil for an empty or nil list and for a sound chain. It returns an error wrapping
// ErrChain when, for any block:
//   - the envelope bytes are not the canonical form of a valid envelope;
//   - the n column is not the envelope n, or n does not run 1, 2, 3 with no gap, repeat or reorder;
//   - the envelope prev is not the previous block's code (all zeros for the first block, as Append
//     leaves it);
//   - alg is not SHA-256, or code is not SHA-256(envelope bytes);
//   - the action_id column is not the id in the content;
//   - the case_ref and case_seq columns are not those of the envelope and content.
//
// Fixed vectors come from the real ledger.Append, and every tampered block is built with the real
// ledger.NewBlock so that one field at a time is wrong and the rest stays consistent.

// chainOf saves three blocks through ledger.Append: n 1 has no case, n 2 and 3 are case 1/2026 (case_seq 1, 2).
func chainOf(t *testing.T) []ledger.Block {
	t.Helper()
	conn := appDB(t)
	ctx := context.Background()
	for _, ref := range []string{"", "1/2026", "1/2026"} {
		if _, err := ledger.Append(ctx, conn, signedFor(t, ref), fixedTime); err != nil {
			t.Fatal(err)
		}
	}
	var out []ledger.Block
	for _, r := range readRows(t, conn) {
		b := ledger.Block{N: r.n, CaseRef: r.caseRef.String, CaseSeq: r.caseSeq.Int64, ActionID: r.actionID, Alg: r.alg, Envelope: r.envelope}
		copy(b.Code[:], r.code)
		out = append(out, b)
	}
	if len(out) != 3 {
		t.Fatalf("setup: %d blocks, want 3", len(out))
	}
	return out
}

func copyChain(in []ledger.Block) []ledger.Block {
	out := make([]ledger.Block, len(in))
	for i, b := range in {
		out[i] = b
		out[i].Envelope = append([]byte(nil), b.Envelope...)
	}
	return out
}

// reseal changes the envelope of b with edit and rebuilds the block from it (code recomputed from the new
// bytes), leaving the columns as they were unless the test sets them afterwards.
func reseal(t *testing.T, b ledger.Block, edit func(e *ledger.Envelope)) ledger.Block {
	t.Helper()
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	edit(&e)
	nb, err := ledger.NewBlock(e)
	if err != nil {
		t.Fatal(err)
	}
	return nb
}

func random32(t *testing.T) (out [32]byte) {
	t.Helper()
	if _, err := rand.Read(out[:]); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCheckChain_SoundChainAndEmptyAreAccepted_FR_LED_02_S2(t *testing.T) {
	blocks := chainOf(t)
	if err := ledger.CheckChain(blocks); err != nil {
		t.Errorf("sound chain: %v", err)
	}
	if err := ledger.CheckChain(blocks[:1]); err != nil {
		t.Errorf("one block: %v", err)
	}
	if err := ledger.CheckChain(nil); err != nil {
		t.Errorf("nil: %v", err)
	}
	if err := ledger.CheckChain([]ledger.Block{}); err != nil {
		t.Errorf("empty: %v", err)
	}
}

func TestCheckChain_RefusesOneWrongFieldAtATime_FR_LED_02_S2(t *testing.T) {
	last := 2
	tcs := []struct {
		name string
		edit func(t *testing.T, blocks []ledger.Block)
	}{
		{"n column repeats the previous n", func(t *testing.T, b []ledger.Block) { b[last].N = 2 }},
		{"n column leaves a gap", func(t *testing.T, b []ledger.Block) { b[last].N = 4 }},
		{"envelope n differs from the n column", func(t *testing.T, b []ledger.Block) {
			col := b[last].N
			b[last] = reseal(t, b[last], func(e *ledger.Envelope) { e.N = 999 })
			b[last].N = col
		}},
		{"envelope n and column n agree but leave a gap", func(t *testing.T, b []ledger.Block) {
			b[last] = reseal(t, b[last], func(e *ledger.Envelope) { e.N = 5 })
		}},
		{"prev is another block's code", func(t *testing.T, b []ledger.Block) {
			b[last] = reseal(t, b[last], func(e *ledger.Envelope) { e.Prev = b[0].Code })
		}},
		{"prev is random", func(t *testing.T, b []ledger.Block) {
			p := random32(t)
			b[last] = reseal(t, b[last], func(e *ledger.Envelope) { e.Prev = p })
		}},
		{"prev is all zeros after the first block", func(t *testing.T, b []ledger.Block) {
			b[last] = reseal(t, b[last], func(e *ledger.Envelope) { e.Prev = [32]byte{} })
		}},
		{"first block's prev is not zeros", func(t *testing.T, b []ledger.Block) {
			p := random32(t)
			b[0] = reseal(t, b[0], func(e *ledger.Envelope) { e.Prev = p })
		}},
		{"code column is random", func(t *testing.T, b []ledger.Block) { b[last].Code = random32(t) }},
		{"code column differs in one bit", func(t *testing.T, b []ledger.Block) { b[last].Code[31] ^= 1 }},
		{"alg is not SHA-256", func(t *testing.T, b []ledger.Block) { b[last].Alg = "SHA-1" }},
		{"alg is empty", func(t *testing.T, b []ledger.Block) { b[last].Alg = "" }},
		{"action_id column is not the content id", func(t *testing.T, b []ledger.Block) { b[last].ActionID = "not-the-content-id" }},
		{"action_id column is another block's id", func(t *testing.T, b []ledger.Block) { b[last].ActionID = b[0].ActionID }},
		{"case_ref column is another case", func(t *testing.T, b []ledger.Block) { b[last].CaseRef = "2/2026" }},
		{"case_ref column is empty on a case block", func(t *testing.T, b []ledger.Block) { b[last].CaseRef = "" }},
		{"case_ref column is set on a block with no case", func(t *testing.T, b []ledger.Block) { b[0].CaseRef = "1/2026" }},
		{"case_seq column is wrong", func(t *testing.T, b []ledger.Block) { b[last].CaseSeq = 5 }},
		{"case_seq column is wrong on a block with no case", func(t *testing.T, b []ledger.Block) { b[0].CaseSeq = 1 }},
		{"envelope bytes changed, code kept", func(t *testing.T, b []ledger.Block) {
			b[last].Envelope = bytes.Replace(b[last].Envelope, []byte("officer-1"), []byte("officer-2"), 1)
		}},
		{"envelope bytes are not an envelope", func(t *testing.T, b []ledger.Block) { b[last].Envelope = []byte("not json") }},
	}
	for _, c := range tcs {
		t.Run(c.name, func(t *testing.T) {
			blocks := copyChain(chainOf(t))
			c.edit(t, blocks)
			err := ledger.CheckChain(blocks)
			if err == nil {
				t.Fatal("accepted")
			}
			if !errors.Is(err, ledger.ErrChain) {
				t.Errorf("error does not wrap ErrChain: %v", err)
			}
		})
	}
}

func TestCheckChain_RefusesGapDuplicateAndReorder_FR_LED_02_S2(t *testing.T) {
	tcs := []struct {
		name string
		make func(b []ledger.Block) []ledger.Block
	}{
		{"middle block missing", func(b []ledger.Block) []ledger.Block { return []ledger.Block{b[0], b[2]} }},
		{"a block repeated", func(b []ledger.Block) []ledger.Block { return []ledger.Block{b[0], b[1], b[1]} }},
		{"blocks swapped", func(b []ledger.Block) []ledger.Block { return []ledger.Block{b[0], b[2], b[1]} }},
		{"first block removed, starts at n 2", func(b []ledger.Block) []ledger.Block { return b[1:] }},
		{"starts at n 3", func(b []ledger.Block) []ledger.Block { return b[2:] }},
	}
	for _, c := range tcs {
		t.Run(c.name, func(t *testing.T) {
			err := ledger.CheckChain(c.make(copyChain(chainOf(t))))
			if err == nil || !errors.Is(err, ledger.ErrChain) {
				t.Errorf("err = %v, want one wrapping ErrChain", err)
			}
		})
	}
}

// An earlier block that is rewritten consistently (new envelope, new code) still breaks the next block's prev.
func TestCheckChain_RewrittenEarlierBlockBreaksTheLink_FR_LED_02_S2(t *testing.T) {
	blocks := copyChain(chainOf(t))
	blocks[1] = reseal(t, blocks[1], func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(1e9) })
	if err := ledger.CheckChain(blocks); err == nil || !errors.Is(err, ledger.ErrChain) {
		t.Errorf("err = %v, want one wrapping ErrChain", err)
	}
}
