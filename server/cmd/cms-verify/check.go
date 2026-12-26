package main

// The checks. Every fault is listed, not only the first. Signatures, the tree, the rules of the blocks and the
// texts are those of the server's own packages.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// maxMissing is how many missing blocks are named one by one.
const maxMissing = 100

type verifier struct {
	pkg    *packageFiles
	out    io.Writer
	failed bool

	key       *ecdsa.PublicKey      // the Auditor's newest; nil when the key on paper does not lead to auditor.pem
	keys      ledger.Keys           // which key signed which record, as far as it is trusted
	keyBlocks []ledger.Block        // the changes of key, in ledger order
	statement *ledger.CaseStatement // nil when statement.json cannot be read
	stated    bool                  // the statement is signed with the Auditor's key
	tree      *ledger.CheckpointBody
	treeRoot  [32]byte

	blocks []ledger.Block // the case's blocks that could be read, in case order
	users  []ledger.Block // the user blocks that could be read, in ledger order
	late   map[int64]bool // the ledger numbers the Auditor marked late
}

// line writes one line. Text from the package cannot add a line or move the cursor.
func (v *verifier) line(format string, a ...any) {
	fmt.Fprintln(v.out, courtpkg.Clean(fmt.Sprintf(format, a...)))
}

func (v *verifier) fail(name, format string, a ...any) {
	v.failed = true
	v.line("FAIL: %s: %s", name, fmt.Sprintf(format, a...))
}

// step runs one group of checks and writes its PASS line when nothing failed in it.
func (v *verifier) step(passed string, f func()) {
	before := v.failed
	v.failed = false
	f()
	if !v.failed {
		v.line("PASS: %s", passed)
	}
	v.failed = v.failed || before
}

func (v *verifier) check(key [32]byte, roots [][32]byte, given []givenList) {
	v.step("every file of the package has an allowed name and is an ordinary file", func() {
		for _, f := range v.pkg.faults {
			v.fail(f.name, "%s", f.what)
		}
	})
	v.step("the Auditor's key is the one given with -auditor", func() { v.auditorKey(key) })
	v.step("the Auditor's statement and checkpoint are signed with that key", v.statementAndCheckpoint)
	v.step("the blocks of the case are complete: their number, newest code and case root are those the Auditor signed", v.caseBlocks)
	v.step("every block has the Auditor's signed receipt", v.receipts)
	v.step("every block is in the case tree and in the ledger tree of the signed checkpoint", v.proofs)
	v.step("every signature, certificate and signer passes the rules of the system, as at the time of saving", func() {
		v.signatures(roots, given)
	})
	v.step("the released reports are the files that the blocks name", v.reports)
	v.step("the timeline, certificate, incidents, fingerprints and README say what the signed records say", v.texts)
}

// read reads a part, and lists it when it cannot.
func (v *verifier) read(name string) ([]byte, bool) {
	body, err := v.pkg.read(name)
	if err != nil {
		if !v.pkg.refused[name] {
			v.fail(name, "%v", err)
		} else {
			v.failed = true // already listed with its reason
		}
		return nil, false
	}
	return body, true
}

// strict reads canonical JSON with no unknown field.
func strict(body []byte, into any) error {
	canon, err := ledger.Canonical(body)
	if err != nil || !bytes.Equal(canon, body) {
		return errors.New("not readable: not canonical JSON")
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return fmt.Errorf("not readable: %w", err)
	}
	return nil
}

func (v *verifier) auditorKey(want [32]byte) {
	body, ok := v.read(courtpkg.KeyFile)
	if !ok {
		return
	}
	block, rest := pem.Decode(body)
	if block == nil || block.Type != "PUBLIC KEY" || len(rest) != 0 {
		v.fail(courtpkg.KeyFile, "not a public key")
		return
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	key, isECDSA := parsed.(*ecdsa.PublicKey)
	if err != nil || !isECDSA || !bytes.Equal(body, pem.EncodeToMemory(block)) {
		v.fail(courtpkg.KeyFile, "not an ECDSA public key in its usual form")
		return
	}
	if err := v.trust(want, key, v.keyChanges()); err != nil {
		v.fail(courtpkg.KeyFile, "%v", err)
		return
	}
	v.key = key
}

// summary says what was checked, from what the Auditor signed, so that a result on paper cannot be taken for one
// of another case or an older state of it, or for more than it is.
func (v *verifier) summary() {
	if !v.stated {
		return
	}
	v.line("CHECKED: case %s, %d blocks, as the Auditor stated at %s", v.statement.Case, v.statement.Count,
		courtpkg.WhenIST(v.statement.Time))
	unsigned := 0
	for _, b := range v.blocks {
		if e, err := ledger.ParseEnvelope(b.Envelope); err == nil && e.Session != 0 {
			unsigned++
		}
	}
	if unsigned > 0 {
		v.line("NOTE: %d of these steps carry no signature of an officer: they are tied to no person", unsigned)
	}
}

// signed reads a part and the Auditor's signature over it. The content is returned also when the signature does
// not hold, so that the other checks can still say what differs.
func (v *verifier) signed(name, sigName string) ([]byte, bool) {
	body, ok := v.read(name)
	sig, sigOK := v.read(sigName)
	switch {
	case !ok || !sigOK:
	case v.key == nil:
		v.fail(sigName, "not checked, as there is no trusted key of the Auditor")
	case !ledger.VerifyECDSA(v.key, body, sig):
		v.fail(sigName, "%s is not signed with the Auditor's key", name)
	}
	return body, ok
}

func (v *verifier) statementAndCheckpoint() {
	if body, ok := v.signed(courtpkg.StatementFile, courtpkg.StatementSigFile); ok {
		var s ledger.CaseStatement
		switch err := strict(body, &s); {
		case err != nil:
			v.fail(courtpkg.StatementFile, "%v", err)
		case s.Alg != ledger.Alg:
			v.fail(courtpkg.StatementFile, "the algorithm is not %s", ledger.Alg)
		default:
			sig, err := v.pkg.read(courtpkg.StatementSigFile)
			v.statement, v.stated = &s, err == nil && v.key != nil && ledger.VerifyECDSA(v.key, body, sig)
		}
	}
	if body, ok := v.signed(courtpkg.CheckpointFile, courtpkg.CheckpointSigFile); ok {
		var c ledger.CheckpointBody
		err := strict(body, &c)
		if err == nil {
			var root [][32]byte
			if root, err = courtpkg.Path([]string{c.Root}); err == nil && (c.Alg != ledger.Alg || c.Size < 1) {
				err = errors.New("not a checkpoint")
			}
			if err == nil {
				v.tree, v.treeRoot = &c, root[0]
			}
		}
		if err != nil {
			v.fail(courtpkg.CheckpointFile, "%v", err)
		}
	}
}

// numbered reads the number of a file named as name(number) gives it.
func numbered(file string, name func(int64) string) (int64, bool) {
	var n int64
	prefix, _, _ := strings.Cut(name(0), "/")
	if _, err := fmt.Sscanf(file, prefix+"/%d.json", &n); err != nil || n < 1 || name(n) != file {
		return 0, false
	}
	return n, true
}

// caseBlocks reads the blocks and holds their number, order, newest code and tree to the statement.
func (v *verifier) caseBlocks() {
	s := v.statement
	present := map[int64]bool{}
	var highest, previousN int64
	var previous [32]byte
	for _, name := range v.pkg.names("blocks/") {
		seq, ok := numbered(name, courtpkg.BlockName)
		if !ok {
			v.fail(name, "not the name of a block")
			continue
		}
		present[seq], highest = true, max(highest, seq)
	}
	for _, seq := range slices.Sorted(maps.Keys(present)) {
		name := courtpkg.BlockName(seq)
		body, ok := v.read(name)
		if !ok {
			continue
		}
		b, err := ledger.FromEnvelope(body)
		if err != nil {
			v.fail(name, "not a ledger block: %v", err)
			continue
		}
		if s != nil && b.CaseRef != s.Case {
			v.fail(name, "the block is of case %q, the statement is of case %q", b.CaseRef, s.Case)
			continue
		}
		if b.CaseSeq != seq {
			v.fail(name, "the block is number %d of its case, not %d", b.CaseSeq, seq)
			continue
		}
		e, err := ledger.ParseEnvelope(body)
		if err != nil {
			v.fail(name, "not a ledger block: %v", err)
			continue
		}
		if b.N <= previousN || b.N == previousN+1 && previousN > 0 && e.Prev != previous {
			v.fail(name, "it does not follow the block before it in the ledger")
		}
		if v.statement != nil && seq > v.statement.Count {
			v.fail(name, "the Auditor's count of the case is %d", v.statement.Count)
		}
		previousN, previous = b.N, b.Code
		v.blocks = append(v.blocks, b)
	}
	if s == nil {
		v.fail("blocks/", "not compared with the Auditor's statement, which cannot be read")
		return
	}
	named := 0
	for seq := int64(1); seq <= min(s.Count, highest+maxMissing) && named < maxMissing; seq++ {
		if !present[seq] {
			v.fail(courtpkg.BlockName(seq), "missing: the Auditor's count of the case is %d", s.Count)
			named++
		}
	}
	if int64(len(present)) != s.Count {
		v.fail(courtpkg.StatementFile, "the Auditor's count of the case is %d, the package holds %d blocks", s.Count, len(present))
	}
	if len(v.blocks) == 0 || int64(len(v.blocks)) != s.Count {
		return // what is wrong is listed above
	}
	root, _, err := courtpkg.CaseTree(s.Case, v.blocks)
	if err != nil {
		v.fail("blocks/", "%v", err)
		return
	}
	if hex.EncodeToString(root[:]) != s.Root {
		v.fail(courtpkg.StatementFile, "the case root is not that of the blocks")
	}
	if last := v.blocks[len(v.blocks)-1].Code; hex.EncodeToString(last[:]) != s.Code {
		v.fail(courtpkg.StatementFile, "the newest code of the statement is not that of the newest block")
	}
}

func (v *verifier) receipts() {
	v.late = map[int64]bool{}
	used := map[string]bool{}
	for _, b := range v.blocks {
		name, sigName := courtpkg.ReceiptName(b.CaseSeq), courtpkg.ReceiptSigName(b.CaseSeq)
		used[name], used[sigName] = true, true
		v.receipt(courtpkg.BlockName(b.CaseSeq), name, sigName, b)
	}
	v.keyReceipts(used)
	for _, name := range slices.Concat(v.pkg.names("receipts/"), v.pkg.names("keys/")) {
		if !used[name] {
			v.fail(name, "a receipt of no block in the package")
		}
	}
}

// receipt checks the receipt of the block b, whose file is blockName, with the key that counts at its number.
func (v *verifier) receipt(blockName, name, sigName string, b ledger.Block) {
	body, ok := v.read(name)
	sig, sigOK := v.read(sigName)
	if !ok || !sigOK {
		return
	}
	var r struct {
		Alg     string `json:"alg"`
		Case    string `json:"case"`
		CaseSeq int64  `json:"case_seq"`
		Code    string `json:"code"`
		Late    bool   `json:"late"`
		N       int64  `json:"n"`
		Time    string `json:"time"`
	}
	if err := strict(body, &r); err != nil {
		v.fail(name, "%v", err)
		return
	}
	at, err := time.Parse(time.RFC3339, r.Time)
	if err != nil || r.Alg != ledger.Alg {
		v.fail(name, "not a receipt")
		return
	}
	// The receipt that this block must have, at that time.
	want, err := ledger.Receipt{N: b.N, Code: b.Code, Alg: b.Alg, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq,
		Time: at, Late: r.Late}.Bytes()
	switch {
	case err != nil || !bytes.Equal(want, body):
		v.fail(name, "it is not the receipt of %s as it stands", blockName)
	case v.key == nil:
		v.fail(sigName, "not checked, as there is no trusted key of the Auditor")
	case !ledger.VerifyECDSA(v.keys.At(b.N), body, sig):
		v.fail(sigName, "%s is not signed with the Auditor's key", name)
	case r.Late:
		v.late[b.N] = true
		v.line("NOTE: %s: the Auditor marked this block late", blockName)
	}
}

// inTree checks one audit path for the code of a block at a place in a tree.
func inTree(code [32]byte, index, size int64, path []string, root [32]byte) error {
	p, err := courtpkg.Path(path)
	if err != nil {
		return err
	}
	return merkle.VerifyInclusion(code[:], int(index), int(size), p, root)
}

// proofs checks the audit paths, and reads the user blocks, which proofs.json lists.
func (v *verifier) proofs() {
	var proofs courtpkg.Proofs
	if body, ok := v.read(courtpkg.ProofsFile); ok {
		if err := strict(body, &proofs); err != nil {
			v.fail(courtpkg.ProofsFile, "%v", err)
		}
	}
	ofBlock, ofUser := map[int64]courtpkg.BlockProof{}, map[int64]courtpkg.UserProof{}
	for _, p := range proofs.Blocks {
		if _, twice := ofBlock[p.N]; twice {
			v.fail(courtpkg.ProofsFile, "block %d is listed twice", p.N)
		}
		ofBlock[p.N] = p
	}
	for _, p := range proofs.Users {
		if _, twice := ofUser[p.N]; twice {
			v.fail(courtpkg.ProofsFile, "user block %d is listed twice", p.N)
		}
		ofUser[p.N] = p
	}
	inLedger := func(name string, b ledger.Block, path []string) {
		if v.tree == nil {
			v.fail(name, "its proof cannot be checked without a checkpoint")
		} else if err := inTree(b.Code, b.N-1, v.tree.Size, path, v.treeRoot); err != nil {
			v.fail(name, "its proof does not lead to the root of the signed checkpoint: %v", err)
		}
	}
	var caseRoot [][32]byte
	if v.statement != nil {
		caseRoot, _ = courtpkg.Path([]string{v.statement.Root})
	}
	listed := map[int64]bool{}
	for _, b := range v.blocks {
		name := courtpkg.BlockName(b.CaseSeq)
		p, ok := ofBlock[b.N]
		if !ok {
			v.fail(courtpkg.ProofsFile, "no proof of %s", name)
			continue
		}
		listed[b.N] = true
		if caseRoot == nil {
			v.fail(name, "its proof cannot be checked without the case root")
		} else if err := inTree(b.Code, b.CaseSeq-1, v.statement.Count, p.CaseProof, caseRoot[0]); err != nil {
			v.fail(name, "its proof does not lead to the case root: %v", err)
		}
		inLedger(name, b, p.LedgerProof)
	}
	for _, p := range proofs.Blocks {
		if !listed[p.N] {
			v.fail(courtpkg.ProofsFile, "a proof of ledger block %d, which is not in the package", p.N)
		}
	}

	used := map[string]bool{}
	for _, n := range slices.Sorted(maps.Keys(ofUser)) {
		if n < 1 {
			v.fail(courtpkg.ProofsFile, "there is no block %d", n)
			continue
		}
		name := courtpkg.UserName(n)
		used[name] = true
		body, ok := v.read(name)
		if !ok {
			continue
		}
		b, err := ledger.FromEnvelope(body)
		if err != nil || b.N != n || b.CaseRef != "" {
			v.fail(name, "not the user block with that number")
			continue
		}
		inLedger(name, b, ofUser[n].LedgerProof)
		v.users = append(v.users, b)
	}
	for _, name := range v.pkg.names("users/") {
		if !used[name] {
			v.fail(name, "a user block that %s does not list", courtpkg.ProofsFile)
		}
	}
	v.userRecords(used)
}

// userRecords holds the user blocks of the package to those the Auditor's statement names.
func (v *verifier) userRecords(listed map[string]bool) {
	if v.statement == nil {
		return // said by the check of the statement
	}
	stated := map[string]bool{}
	for _, n := range v.statement.Users {
		name := courtpkg.UserName(n)
		stated[name] = true
		if !listed[name] {
			v.fail(name, "missing: the Auditor's statement names it as the record of an officer who signed")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(listed)) {
		if !stated[name] {
			v.fail(name, "the Auditor's statement does not name it as the record of an officer who signed")
		}
	}
}

// signatures checks the certificates and revocation lists of the package and then every signature.
func (v *verifier) signatures(trusted [][32]byte, given []givenList) {
	certs, lists := map[string]bool{}, map[string]bool{}
	pool, rootFound := x509.NewCertPool(), false
	var all []signedBlock
	for i, b := range slices.Concat(v.blocks, v.users, v.keyBlocks) {
		name := courtpkg.BlockName(b.CaseSeq)
		switch {
		case i >= len(v.blocks)+len(v.users):
			name = courtpkg.KeyName(b.N)
		case i >= len(v.blocks):
			name = courtpkg.UserName(b.N)
		}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			v.fail(name, "not a ledger block: %v", err)
			continue
		}
		if courtpkg.ServerSigned(actionOf(e)) {
			continue
		}
		all = append(all, signedBlock{name, b, e, i >= len(v.blocks)+len(v.users)})
		for _, s := range e.Signatures {
			for _, c := range s.Certs {
				der, err := base64.StdEncoding.DecodeString(c)
				if err != nil {
					v.fail(name, "a certificate of its signature cannot be read")
					continue
				}
				h := sha256.Sum256(der)
				certs[courtpkg.CertificateName(h)] = true
				if cert, err := x509.ParseCertificate(der); err == nil && slices.Contains(trusted, h) {
					pool.AddCert(cert)
					rootFound = true
				}
			}
			for _, h := range s.CRLs {
				lists[h] = true
			}
		}
	}
	if !rootFound {
		v.fail("certificates/", "no root certificate of the signatures has the SHA-256 given with -root")
	}

	// The files are those the signatures carry and name, no more and no fewer.
	for _, name := range slices.Sorted(maps.Keys(certs)) {
		if body, ok := v.read(name); ok && courtpkg.CertificateName(sha256.Sum256(body)) != name {
			v.fail(name, "not the certificate with that SHA-256")
		}
	}
	var ders [][]byte
	listNames := map[string]bool{}
	for _, h := range slices.Sorted(maps.Keys(lists)) {
		name := "crls/" + h + ".crl"
		listNames[name] = true
		if raw, err := hex.DecodeString(h); err != nil || len(raw) != sha256.Size {
			v.fail("crls/", "a signature names %q, which is not a SHA-256", h)
			continue
		}
		body, ok := v.read(name)
		if !ok {
			continue
		}
		if courtpkg.ListName(sha256.Sum256(body)) != name {
			v.fail(name, "not the list with that SHA-256")
			continue
		}
		if _, err := x509.ParseRevocationList(body); err != nil {
			v.fail(name, "not a list of cancelled certificates")
			continue
		}
		ders = append(ders, body)
	}
	for _, name := range v.pkg.names("certificates/") {
		if !certs[name] {
			v.fail(name, "a certificate that no signature carries")
		}
	}
	for _, name := range v.pkg.names("crls/") {
		if !listNames[name] {
			v.fail(name, "a list that no signature names")
		}
	}
	held, err := auth.ListsFrom(ders...)
	if err != nil {
		v.fail("crls/", "%v", err)
		return
	}

	ctx := context.Background()
	v.givenLists(ctx, given, ders, all)
	history, signers, err := users.PartialHistory(v.users)
	if err != nil {
		v.fail("users/", "%v", err)
	}
	// A signature that was accepted late by the Auditor stays noted; anything else is a fault.
	judge := func(name string, n int64, err error) {
		lateKind := errors.Is(err, ledger.ErrClockSkew) || errors.Is(err, auth.ErrNoCurrentList)
		if lateKind && v.late[n] {
			v.line("NOTE: %s: %v", name, err)
			return
		}
		v.fail(name, "the signatures and rules of the block are not accepted: %v", err)
	}
	workflow.CheckPackageKeys(ctx, v.blocks, history, pool, held, v.keys, func(b ledger.Block, err error) {
		judge(courtpkg.BlockName(b.CaseSeq), b.N, err)
	})
	for _, x := range all {
		// The user blocks: the signature with the certificate the block carries, to a trusted root.
		if x.keyChange {
			if err := workflow.CheckKeyChange(ctx, x.b, history, pool, held); err != nil {
				judge(x.name, x.b.N, err)
				continue
			}
		} else if x.b.CaseRef == "" {
			if len(x.e.Signatures) != 1 {
				v.fail(x.name, "a user block has one signature")
				continue
			}
			err := auth.CheckStoredSignature(ctx, held, x.e.Signatures[0], x.e.Content, pool, signers[x.b.N], x.e.SavedAt)
			switch {
			case errors.Is(err, auth.ErrNoCurrentList):
				v.line("NOTE: %s: %v", x.name, err)
			case err != nil:
				v.fail(x.name, "its signature is not accepted: %v", err)
				continue
			}
		}
		// A newer list may withdraw a certificate from before the signing (FR-SIG-02).
		for _, s := range x.e.Signatures {
			if _, err := auth.CheckEnded(ctx, held, s, pool, x.e.SavedAt, x.e.SavedAt); err != nil {
				v.fail(x.name, "the certificate of %s is not accepted: %v", s.By, err)
				break
			}
		}
	}
}

// signedBlock is one block of the package that officers signed, and the name of its file.
type signedBlock struct {
	name string
	b    ledger.Block
	e    ledger.Envelope
	// keyChange is the block of a change of the Auditor's key.
	keyChange bool
}

func actionOf(e ledger.Envelope) string {
	var c struct{ Action string }
	if json.Unmarshal(e.Content, &c) != nil {
		return ""
	}
	return c.Action
}

// erasure reports whether the block orders the erasure of the files. A block that cannot be read is no order; the
// checks of the blocks refuse it.
func erasure(b ledger.Block) bool {
	o, err := workflow.ReadErasure(b)
	return err == nil && o != nil
}

func (v *verifier) reports() {
	released, err := workflow.ReleasedReports(v.blocks)
	// A package made after an erasure order holds no file (FR-RET-02). The order is a block, checked like the others.
	if i := slices.IndexFunc(v.blocks, erasure); i >= 0 && err == nil {
		v.line("NOTE: the files of this case were ordered to be erased: the package holds none of them")
		released = nil
	}
	if err != nil {
		v.fail("files/", "which reports were released cannot be read from the blocks: %v", err)
		return
	}
	want := map[string]bool{}
	for _, sha := range released {
		name := courtpkg.FileName(sha)
		want[name] = true
		if v.pkg.files[name] == nil {
			if !v.pkg.refused[name] {
				v.fail(name, "missing: a released report")
			} else {
				v.failed = true
			}
			continue
		}
		got, err := v.pkg.sum(name)
		if err != nil {
			v.fail(name, "it cannot be read: %v", err)
		} else if got != sha {
			v.fail(name, "the file does not have the fingerprint of the released report")
		}
	}
	for _, name := range v.pkg.names("files/") {
		if !want[name] {
			v.fail(name, "files/ holds only the released reports, and no block releases this file")
		}
	}
}

// texts writes each text again from what is signed and compares. It also refuses every other file.
func (v *verifier) texts() {
	compare := func(name string, want []byte, err error) {
		body, ok := v.read(name)
		switch {
		case !ok:
		case err != nil:
			v.fail(name, "it cannot be compared: %v", err)
		case !bytes.Equal(body, want):
			v.fail(name, "it does not say what the signed records say")
		}
	}
	history, _, herr := users.PartialHistory(v.users)
	if v.statement == nil {
		for _, name := range []string{courtpkg.TimelineFile, courtpkg.CertificateFile, courtpkg.IncidentsFile,
			courtpkg.ReadmeFile} {
			compare(name, nil, errors.New("there is no statement"))
		}
	} else {
		timeline, err := courtpkg.Timeline(v.statement.Case, v.blocks, history)
		compare(courtpkg.TimelineFile, timeline, errors.Join(herr, err))
		certificate, err := courtpkg.Certificate(v.statement.Case, v.blocks, history)
		compare(courtpkg.CertificateFile, certificate, errors.Join(herr, err))
		compare(courtpkg.IncidentsFile, courtpkg.Incidents(*v.statement), nil)
		for _, in := range v.statement.Incidents {
			if in.Ended != "" && in.Released == "" {
				v.line("NOTE: incident %d: the hold ended by itself and the two officers have not signed: not a release", in.Alert)
			}
		}
		compare(courtpkg.ReadmeFile, courtpkg.Readme(v.statement.Case), nil)
	}
	prints, err := courtpkg.Fingerprints(v.blocks)
	compare(courtpkg.FingerprintsFile, prints, err)

	single := []string{courtpkg.StatementFile, courtpkg.StatementSigFile, courtpkg.CheckpointFile, courtpkg.CheckpointSigFile,
		courtpkg.KeyFile, courtpkg.ProofsFile, courtpkg.TimelineFile, courtpkg.IncidentsFile, courtpkg.FingerprintsFile,
		courtpkg.ReadmeFile, courtpkg.CertificateFile}
	for _, name := range v.pkg.names("") {
		folder, _, inFolder := strings.Cut(name, "/")
		switch {
		case !inFolder && slices.Contains(single, name):
		case inFolder && slices.Contains([]string{"blocks", "receipts", "users", "certificates", "crls", "files", "keys"}, folder):
		default:
			v.fail(name, "not a part of a court package")
		}
	}
}
