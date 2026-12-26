// Package courtpkg makes the court package of a released case (FR-CRT-01, FR-CRT-05, FR-ALR-05, SDS §11): what a
// court or a defence expert needs to check one case without trusting the laboratory's servers. It also holds what
// the export shares with the Auditor and the offline verifier: the case tree and the texts.
package courtpkg

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// ErrNoCheckpoint refuses an export while a block of the package is in no signed checkpoint of the Auditor.
var ErrNoCheckpoint = feed.ErrNoCheckpoint

// Officer is who asks for the package.
type Officer struct {
	ID   string
	Role auth.Role
}

// HoldPlaced is signed with the Auditor server's key, not by an officer.
const HoldPlaced = "hold.placed"

// ServerSigned tells the blocks that are signed with the Auditor server's key: hold.placed, and hold.ended.
func ServerSigned(action string) bool { return action == HoldPlaced || action == "hold.ended" }

// pack is the package before it is written: its files in memory, and the released reports still in the store.
type pack struct {
	files   map[string][]byte
	reports [][32]byte
}

// Export writes the court package of the case to w as a ZIP file. It is for the Lab Manager and the IO who holds
// the case (workflow.ErrRole), after the checks of a release (workflow.ForCourt), and only when every block of
// the package is in a signed checkpoint (ErrNoCheckpoint). A refusal writes nothing. The export saves no ledger
// block; it queues the audit event "case.export" before the first byte is written.
//
// g.Lists must be able to give every list a signature of the case names.
func Export(ctx context.Context, g workflow.Guard, by Officer, caseRef string, w io.Writer) error {
	p, err := prepare(ctx, g, by, caseRef, "case.export")
	if err == nil {
		err = p.write(ctx, g, w)
	}
	if err != nil {
		return fmt.Errorf("courtpkg: export case %q: %w", caseRef, err)
	}
	return nil
}

// PrintCertificate writes certificate.txt of the package alone, for printing. It makes every check of Export and
// refuses as Export does; its audit event is "case.certificate".
func PrintCertificate(ctx context.Context, g workflow.Guard, by Officer, caseRef string, w io.Writer) error {
	p, err := prepare(ctx, g, by, caseRef, "case.certificate")
	if err == nil {
		_, err = w.Write(p.files[CertificateFile])
	}
	if err != nil {
		return fmt.Errorf("courtpkg: print the certificate of case %q: %w", caseRef, err)
	}
	return nil
}

// prepare makes every check, builds the package up to the reports' bytes and records the audit event.
func prepare(ctx context.Context, g workflow.Guard, by Officer, caseRef, action string) (pack, error) {
	var none pack
	var holder string
	switch {
	case by.Role == auth.LabManager && by.ID != "":
	case by.Role == auth.IO && by.ID != "":
		holder = by.ID
	default:
		return none, fmt.Errorf("%w: the court package is for the Lab Manager and the IO of the case", workflow.ErrRole)
	}
	blocks, err := g.ForCourt(ctx, caseRef, holder)
	if err != nil {
		return none, err
	}
	p, err := build(ctx, g, by, caseRef, blocks)
	if err != nil {
		return none, err
	}
	e := g.Who
	e.Time, e.UserID, e.Role, e.Action, e.Target, e.Result = g.Now(), by.ID, string(by.Role), action, caseRef, "ok"
	if err := auditlog.Queue(ctx, g.DB, e); err != nil {
		return none, err
	}
	return p, nil
}

// build gathers every part of the package but the reports' bytes, and checks the Auditor's answer against the
// main server's blocks.
func build(ctx context.Context, g workflow.Guard, by Officer, caseRef string, blocks []ledger.Block) (pack, error) {
	p := pack{files: map[string][]byte{}}
	var none pack
	// Those who signed a change of the Auditor's key are shown with those who signed the case (ADR-049).
	changes, err := keyBlocks(ctx, g.DB)
	if err != nil {
		return none, err
	}
	userBlocks, history, err := signerBlocks(ctx, g.DB, slices.Concat(blocks, changes))
	if err != nil {
		return none, err
	}
	// The files of an erased case are not given out, whether or not they are removed yet (FR-RET-02).
	erasure, err := erasureOf(blocks)
	if err != nil {
		return none, err
	}
	if erasure == nil {
		if p.reports, err = workflow.ReleasedReports(blocks); err != nil {
			return none, err
		}
	}

	all := slices.Concat(blocks, userBlocks)
	ns := make([]int64, len(all))
	for i, b := range all {
		ns[i] = b.N
	}
	answer, err := g.Auditor.Court(ctx, caseRef, by.ID, string(by.Role), ns)
	switch {
	case errors.Is(err, feed.ErrNoAnswer):
		return none, fmt.Errorf("%w: %w", workflow.ErrNoAuditor, err)
	case errors.Is(err, feed.ErrHeld):
		return none, fmt.Errorf("%w: %w", workflow.ErrHeld, err)
	case err != nil:
		return none, err
	}

	// The Auditor's statement and checkpoint must be of these blocks.
	var statement ledger.CaseStatement
	var checkpoint ledger.CheckpointBody
	if err := json.Unmarshal(answer.Statement, &statement); err != nil {
		return none, fmt.Errorf("the statement: %w", err)
	}
	if err := json.Unmarshal(answer.Checkpoint, &checkpoint); err != nil {
		return none, fmt.Errorf("the checkpoint: %w", err)
	}
	if statement.Case != caseRef || statement.Count != int64(len(blocks)) {
		return none, workflow.ErrCaseChanged
	}
	if !slices.Equal(statement.Users, Numbers(userBlocks)) {
		return none, fmt.Errorf("%w: the Auditor states other user records for the case", workflow.ErrCheckFailed)
	}
	root, casePaths, err := CaseTree(caseRef, blocks)
	if err != nil {
		return none, err
	}
	last := blocks[len(blocks)-1].Code
	if statement.Root != hex.EncodeToString(root[:]) || statement.Code != hex.EncodeToString(last[:]) {
		return none, fmt.Errorf("%w: the Auditor states other blocks for the case", workflow.ErrCheckFailed)
	}
	ledgerRoot, err := hash(checkpoint.Root)
	if err != nil {
		return none, fmt.Errorf("the checkpoint: %w", err)
	}
	proofs := Proofs{Blocks: []BlockProof{}, Users: []UserProof{}}
	for i, b := range all {
		path, err := Path(answer.LedgerProofs[i])
		if err == nil {
			code := ledger.Code(b.Envelope)
			err = merkle.VerifyInclusion(code[:], int(b.N-1), int(checkpoint.Size), path, ledgerRoot)
		}
		if err != nil {
			return none, fmt.Errorf("%w: block %d is not in the Auditor's checkpoint as saved here: %w", workflow.ErrCheckFailed, b.N, err)
		}
		if i < len(blocks) {
			proofs.Blocks = append(proofs.Blocks, BlockProof{N: b.N, CaseProof: hexes(casePaths[i]), LedgerProof: answer.LedgerProofs[i]})
		} else {
			proofs.Users = append(proofs.Users, UserProof{N: b.N, LedgerProof: answer.LedgerProofs[i]})
		}
	}
	raw, err := json.Marshal(proofs)
	if err != nil {
		return none, err
	}
	if p.files[ProofsFile], err = ledger.Canonical(raw); err != nil {
		return none, err
	}
	p.files[StatementFile], p.files[StatementSigFile] = answer.Statement, answer.StatementSig
	p.files[CheckpointFile], p.files[CheckpointSigFile] = answer.Checkpoint, answer.CheckpointSig
	keys, err := g.Auditor.Keys(ctx)
	if err != nil {
		return none, err
	}
	if err := p.keyChanges(ctx, g.DB, keys); err != nil {
		return none, err
	}
	der, err := x509.MarshalPKIXPublicKey(keys.Last())
	if err != nil {
		return none, fmt.Errorf("the Auditor's key: %w", err)
	}
	p.files[KeyFile] = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})

	for _, b := range blocks {
		p.files[BlockName(b.CaseSeq)] = b.Envelope
	}
	if err := p.receipts(ctx, g.DB, blocks); err != nil {
		return none, err
	}
	for _, b := range userBlocks {
		p.files[UserName(b.N)] = b.Envelope
	}
	lists, err := g.Lists.Loaded(ctx) // once, not a query for each signature
	if err != nil {
		return none, err
	}
	if err := p.signatures(ctx, lists, slices.Concat(all, changes)); err != nil {
		return none, err
	}

	if p.files[TimelineFile], err = Timeline(caseRef, blocks, history); err != nil {
		return none, err
	}
	if p.files[FingerprintsFile], err = Fingerprints(blocks); err != nil {
		return none, err
	}
	if p.files[CertificateFile], err = Certificate(caseRef, blocks, history); err != nil {
		return none, err
	}
	p.files[IncidentsFile] = Incidents(statement)
	p.files[ReadmeFile] = Readme(caseRef)
	for name, body := range p.files {
		if len(body) > MaxPart {
			return none, fmt.Errorf("%s is larger than %d bytes", name, MaxPart)
		}
	}
	return p, nil
}

// signerBlocks reads the user blocks and returns those of SignerBlocks.
func signerBlocks(ctx context.Context, conn *sql.DB, blocks []ledger.Block) ([]ledger.Block, users.History, error) {
	var noCase []ledger.Block
	rows, err := conn.QueryContext(ctx, `SELECT n, envelope FROM ledger_blocks WHERE case_ref IS NULL ORDER BY n`)
	if err != nil {
		return nil, users.History{}, fmt.Errorf("read the user blocks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.Envelope); err != nil {
			return nil, users.History{}, fmt.Errorf("read the user blocks: %w", err)
		}
		noCase = append(noCase, b)
	}
	if err := rows.Err(); err != nil {
		return nil, users.History{}, fmt.Errorf("read the user blocks: %w", err)
	}
	return SignerBlocks(noCase, blocks)
}

// SignerBlocks returns the user blocks, in order, that register the officers who signed a block of the case, as
// each was registered at that block, and the history of all users. noCase are the blocks of no case, in order,
// checked when stored; blocks are the case's. For a block of an acting officer they also hold the
// appointment, its early end if it had one, and the registration of the officer acted for, without which the
// block cannot be judged. The export and the Auditor's statement both use it.
func SignerBlocks(noCase, blocks []ledger.Block) ([]ledger.Block, users.History, error) {
	h, err := users.HistoryOf(noCase)
	if err != nil {
		return nil, users.History{}, fmt.Errorf("%w: the record of users: %w", workflow.ErrCheckFailed, err)
	}
	confirmed := map[int64]bool{}
	// The officers who acted on the case and those they acted for.
	var stoodIn []string
	for _, b := range blocks {
		e, action, err := envelope(b)
		if err != nil {
			return nil, users.History{}, err
		}
		if ServerSigned(action) {
			continue
		}
		read, err := cases.ReadBlock(b)
		if err != nil {
			return nil, users.History{}, fmt.Errorf("block %d: %w", b.N, err)
		}
		if c := read.Content; c.For != "" && len(e.Signatures) > 0 {
			a, ok := h.Acting(b.N, c.Actor, e.SavedAt)
			absent, known := h.At(b.N, c.For)
			if !ok || !known || a.For != c.For {
				return nil, users.History{}, fmt.Errorf("%w: no appointment covers block %d, taken for %q",
					workflow.ErrCheckFailed, b.N, c.For)
			}
			confirmed[a.LastBlock], confirmed[absent.LastBlock] = true, true
			stoodIn = append(stoodIn, c.Actor, c.For)
			// Without its early end a later appointment for the same dates could not be told apart from it.
			if a.EndBlock != 0 {
				confirmed[a.EndBlock] = true
			}
		}
		// Whether the Lab Manager may correct what was signed while acting depends on whether that appointment still
		// held then: the package shows both persons as they were at the correction (ADR-035).
		if action == "record.corrected" {
			for _, id := range stoodIn {
				if u, ok := h.At(b.N, id); ok {
					confirmed[u.LastBlock] = true
				}
			}
		}
		for _, s := range e.Signatures {
			u, ok := h.At(b.N, s.By)
			if !ok {
				return nil, users.History{}, fmt.Errorf("%w: no user block registers %q, who signed block %d",
					workflow.ErrCheckFailed, s.By, b.N)
			}
			confirmed[u.LastBlock] = true
		}
	}
	out, err := users.RecordBlocks(noCase, slices.Sorted(maps.Keys(confirmed)))
	return out, h, err
}

// Numbers are the ledger numbers of the blocks.
func Numbers(blocks []ledger.Block) []int64 {
	out := []int64{}
	for _, b := range blocks {
		out = append(out, b.N)
	}
	return out
}

func envelope(b ledger.Block) (ledger.Envelope, string, error) {
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		return e, "", fmt.Errorf("block %d: %w", b.N, err)
	}
	var c struct{ Action string }
	if err := json.Unmarshal(e.Content, &c); err != nil {
		return e, "", fmt.Errorf("block %d: %w", b.N, err)
	}
	return e, c.Action, nil
}

// receipts adds the Auditor's receipt of each block, as stored here. ForCourt has checked each with the
// Auditor's key.
func (p pack) receipts(ctx context.Context, conn *sql.DB, blocks []ledger.Block) error {
	byN := map[int64]ledger.Block{}
	ns := make([]int64, len(blocks))
	for i, b := range blocks {
		byN[b.N], ns[i] = b, b.N
	}
	rows, err := conn.QueryContext(ctx, `SELECT n, alg, code, received_at, sig, late FROM receipts WHERE n = ANY($1::bigint[])`, ns)
	if err != nil {
		return fmt.Errorf("read the receipts: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var r ledger.Receipt
		var code []byte
		if err := rows.Scan(&r.N, &r.Alg, &code, &r.Time, &r.Sig, &r.Late); err != nil {
			return fmt.Errorf("read the receipts: %w", err)
		}
		b := byN[r.N]
		copy(r.Code[:], code)
		r.CaseRef, r.CaseSeq = b.CaseRef, b.CaseSeq
		body, err := r.Bytes()
		if err != nil {
			return fmt.Errorf("receipt %d: %w", r.N, err)
		}
		p.files[ReceiptName(b.CaseSeq)], p.files[ReceiptSigName(b.CaseSeq)] = body, r.Sig
		found++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read the receipts: %w", err)
	}
	if found != len(blocks) {
		return workflow.ErrAwaitingReceipt
	}
	return nil
}

// signatures adds every certificate that a signature of the blocks carries and every revocation list it names,
// each under its SHA-256.
func (p pack) signatures(ctx context.Context, lists *auth.RevocationLists, blocks []ledger.Block) error {
	for _, b := range blocks {
		e, action, err := envelope(b)
		if err != nil {
			return err
		}
		if ServerSigned(action) {
			continue
		}
		for _, s := range e.Signatures {
			for _, c := range s.Certs {
				der, err := base64.StdEncoding.DecodeString(c)
				if err != nil {
					return fmt.Errorf("block %d: certificate: %w", b.N, err)
				}
				p.files[CertificateName(sha256.Sum256(der))] = der
			}
			for _, name := range s.CRLs {
				h, err := hash(name)
				if err != nil {
					return fmt.Errorf("block %d: revocation list: %w", b.N, err)
				}
				crl, err := lists.Get(ctx, h)
				if err != nil {
					return fmt.Errorf("block %d names a revocation list: %w", b.N, err)
				}
				if sha256.Sum256(crl.Raw) != h {
					return fmt.Errorf("%w: a stored revocation list was changed", workflow.ErrCheckFailed)
				}
				p.files[ListName(h)] = crl.Raw
			}
		}
	}
	return nil
}

// write writes the ZIP file. The reports are streamed from the store; a report that no longer matches its
// fingerprint ends the writing with an error, and the file is left without its end.
func (p pack) write(ctx context.Context, g workflow.Guard, w io.Writer) error {
	z := zip.NewWriter(w)
	names := slices.Sorted(maps.Keys(p.files))
	for _, name := range names {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		if _, err := f.Write(p.files[name]); err != nil {
			return err
		}
	}
	for _, sha := range p.reports {
		if err := stream(ctx, g, z, sha); err != nil {
			return fmt.Errorf("report %x: %w", sha, err)
		}
	}
	return z.Close()
}

func stream(ctx context.Context, g workflow.Guard, z *zip.Writer, sha [32]byte) error {
	r, _, err := g.Files.Open(ctx, sha)
	if err != nil {
		return err
	}
	defer r.Close()
	f, err := z.Create(FileName(sha))
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return err
}

// CertificateName, ListName and FileName name the parts that are named by their SHA-256.
func CertificateName(h [32]byte) string { return "certificates/" + hex.EncodeToString(h[:]) + ".cer" }
func ListName(h [32]byte) string        { return "crls/" + hex.EncodeToString(h[:]) + ".crl" }
func FileName(h [32]byte) string        { return "files/" + hex.EncodeToString(h[:]) }

// hash reads 64 hex characters.
func hash(s string) ([32]byte, error) {
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != sha256.Size {
		return [32]byte{}, fmt.Errorf("%.80q is not a SHA-256", s)
	}
	return [32]byte(raw), nil
}

// Path reads an audit path written in hex.
func Path(path []string) ([][32]byte, error) {
	out := make([][32]byte, len(path))
	for i, s := range path {
		h, err := hash(s)
		if err != nil {
			return nil, err
		}
		out[i] = h
	}
	return out, nil
}

func hexes(path [][32]byte) []string {
	out := make([]string, len(path))
	for i, h := range path {
		out[i] = hex.EncodeToString(h[:])
	}
	return out
}
