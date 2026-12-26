package ledger

// The Auditor's copy of the ledger as a file, from which records that a restored backup of the main server lacks
// are put back (NFR-AVL-01, G-04, G-05, ADR-043). cms-auditor writes it and cms-server reads it.
//
// The file is one JSON value for each line: the blocks from number 1 in order, each with its receipt when it has
// one, then the lists of cancelled DSCs that the blocks name, and last the Auditor's signed statement. The
// statement gives the number of blocks and the root over their codes, so that no block can be changed, left out,
// added or moved.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

// ErrCopy means a file is not the Auditor's copy as the Auditor wrote it.
var ErrCopy = errors.New("ledger: the copy is refused")

// CopyKind is the kind a statement states, so that it cannot be taken for anything else that the Auditor signs.
const CopyKind = "ledger copy"

// CopyStatement is what the Auditor signs about one copy.
type CopyStatement struct {
	Kind   string `json:"kind"`
	Alg    string `json:"alg"`
	Blocks int64  `json:"blocks"`
	Root   string `json:"root"` // the Merkle root over the codes of the blocks, hex
	// AuditNo is the highest number of an entry of the main server's audit log that the Auditor holds.
	AuditNo int64 `json:"audit_no"`
	// Accounts are the entries that say that an officer set a password and an authenticator.
	Accounts []CopyAccount `json:"accounts"`
	Lists    []string      `json:"lists"` // the SHA-256 of each list in the file, hex
	Time     string        `json:"time"`  // UTC
}

// CopyAccount is one such entry, by its number in the audit log.
type CopyAccount struct {
	No     int64  `json:"no"`
	UserID string `json:"user_id"`
	Time   string `json:"time"`
}

// Bytes returns the canonical JSON that the Auditor signs.
func (s CopyStatement) Bytes() ([]byte, error) {
	if s.Accounts == nil {
		s.Accounts = []CopyAccount{}
	}
	if s.Lists == nil {
		s.Lists = []string{}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("ledger: copy statement: %w", err)
	}
	return Canonical(raw)
}

// CopyLine is one line of the file: a block with its receipt, a list, or the statement with its signature.
type CopyLine struct {
	Block     []byte   `json:"block,omitempty"` // the envelope
	Receipt   *Receipt `json:"receipt,omitempty"`
	List      []byte   `json:"list,omitempty"` // DER
	Statement string   `json:"statement,omitempty"`
	Signature []byte   `json:"signature,omitempty"`
}

// Copy is a file that ReadCopy accepted.
type Copy struct {
	Statement CopyStatement
	Blocks    []Block    // from number 1
	Receipts  []*Receipt // of the block at the same place; nil when it has none
	Lists     [][]byte
}

// ReadCopy reads a copy and checks all of it: the statement is signed with the Auditor's key, every block has the
// next number and follows the one before, every receipt is the Auditor's receipt of its block, and the blocks are
// all those that were signed for. A refusal wraps ErrCopy and names the first block that is wrong. It does not
// check the officers' signatures: the one who puts the blocks back does.
//
// limit: the whole copy is held in memory, as a rebuild of the working tables holds the whole ledger.
func ReadCopy(r io.Reader, key *ecdsa.PublicKey) (Copy, error) {
	refuse := func(format string, a ...any) (Copy, error) {
		return Copy{}, fmt.Errorf("%w: "+format, append([]any{ErrCopy}, a...)...)
	}
	var lines []CopyLine
	var last *CopyLine
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	for {
		var line CopyLine
		err := d.Decode(&line)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return refuse("it cannot be read: %v", err)
		}
		if last != nil {
			return refuse("there are lines after the end of the copy")
		}
		if line.Statement != "" {
			last = &line
			continue
		}
		lines = append(lines, line)
	}
	if last == nil {
		return refuse("it has no signed statement at its end: it is not whole")
	}
	// The changes of key that the copy holds say which key signed what (ADR-049). A file is not this server's own
	// ledger, so a lost or stolen key is not followed from the old one.
	var changes []KeyChange
	for _, line := range lines {
		if bytes.Contains(line.Block, []byte(`"content":{"action":"`+ActionKeyChanged+`"`)) {
			change, err := ReadKeyChange(line.Block)
			if err != nil {
				return refuse("a change of the Auditor's key in it is refused: %v", err)
			}
			changes = append(changes, change)
		}
	}
	keys, err := KeysFrom(key, changes, false)
	if err != nil {
		return refuse("%w", err)
	}
	if !VerifyECDSA(keys.Last(), []byte(last.Statement), last.Signature) {
		return refuse("its statement is not signed with the key of this Auditor server")
	}
	var c Copy
	if err := json.Unmarshal([]byte(last.Statement), &c.Statement); err != nil {
		return refuse("its statement cannot be read: %v", err)
	}
	if c.Statement.Kind != CopyKind || c.Statement.Alg != Alg {
		return refuse("its statement is not that of a copy of the ledger")
	}

	var prev [32]byte
	var codes [][]byte
	lists := map[string]bool{}
	for _, line := range lines {
		if len(line.List) > 0 && line.Block == nil {
			sum := sha256.Sum256(line.List)
			c.Lists = append(c.Lists, line.List)
			lists[hex.EncodeToString(sum[:])] = true
			continue
		}
		want := int64(len(c.Blocks) + 1)
		b, err := FromEnvelope(line.Block)
		if err != nil {
			return refuse("block %d cannot be read: %v", want, err)
		}
		if b.N != want {
			return refuse("block %d is not in its place: the file holds block %d there", want, b.N)
		}
		if rec := line.Receipt; rec != nil && (rec.N != b.N || rec.Code != b.Code || rec.CaseRef != b.CaseRef ||
			rec.CaseSeq != b.CaseSeq || rec.Verify(keys.At(b.N)) != nil) {
			return refuse("the receipt of block %d is not the Auditor's receipt of this block: one of the two was changed", want)
		}
		e, err := ParseEnvelope(b.Envelope)
		if err != nil {
			return refuse("block %d cannot be read: %v", want, err)
		}
		if e.Prev != prev {
			return refuse("block %d does not follow block %d: one of them was changed", want, want-1)
		}
		prev = b.Code
		c.Blocks, c.Receipts = append(c.Blocks, b), append(c.Receipts, line.Receipt)
		codes = append(codes, b.Code[:])
	}
	if got := int64(len(c.Blocks)); got != c.Statement.Blocks {
		return refuse("it holds %d blocks and the Auditor signed for %d: blocks are left out or added", got, c.Statement.Blocks)
	}
	if root := merkle.Root(codes); hex.EncodeToString(root[:]) != c.Statement.Root {
		return refuse("the blocks are not those that the Auditor signed for")
	}
	named := len(c.Statement.Lists) == len(lists)
	for _, sha := range c.Statement.Lists {
		named = named && lists[sha]
	}
	if !named {
		return refuse("the lists of cancelled DSCs are not those that the Auditor signed for")
	}
	return c, nil
}
