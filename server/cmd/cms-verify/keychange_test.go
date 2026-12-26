package main

// F6.21 (Q25, D-80, ADR-049): the change of the Auditor server's key, from the proposal to the court package,
// on the real main server, Auditor server and offline verifier.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type auditorKey struct {
	key     *auditor.Key
	private *ecdsa.PrivateKey
}

func newAuditorKey(t *testing.T) auditorKey {
	t.Helper()
	path, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	return auditorKey{key, private}
}

func firstKey(s *courttest.Site) auditorKey { return auditorKey{s.AuditorKey, s.Key} }

// restart is the Auditor server started again with another configuration. The main server keeps the key that was
// installed with it. database is the Auditor's: s.AuditorDB, or a restored one.
func restart(t *testing.T, s *courttest.Site, signing auditorKey, old, oldPublic *auditorKey) {
	t.Helper()
	a := auditor.New(s.AuditorDB, signing.key, s.Clock.Now, s.PKI.Pool)
	if old != nil {
		a.OldKey = old.key
	}
	if oldPublic != nil {
		a.OldPublic = &oldPublic.private.PublicKey
	}
	if err := a.CheckKeys(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	serve(t, s, a)
}

func serve(t *testing.T, s *courttest.Site, a *auditor.Auditor) {
	t.Helper()
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, http.Handler(a.Handler()), auditor.ServerTLS(server.TLS, main.FP))
	sender, err := feed.New(s.App, ts.URL, feed.ClientTLS(main.TLS, server.FP), &s.Key.PublicKey,
		func() time.Time { return s.Clock.T })
	if err != nil {
		t.Fatal(err)
	}
	s.Auditor, s.Sender, s.Guard.Auditor = a, sender, sender
}

// propose has the Auditor propose the change and sign it, and the Lab Manager sign it after him.
func propose(t *testing.T, s *courttest.Site, reason string, by ...audittest.Actor) []byte {
	t.Helper()
	ctx := context.Background()
	content, err := s.Auditor.ProposeKeyChange(ctx, audittest.AU.ID, reason)
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	for _, a := range by {
		if err := s.Auditor.Sign(ctx, content, s.PKI.Sign(a.Cert, a.ID, content)); err != nil {
			t.Fatalf("sign by %s: %v", a.ID, err)
		}
	}
	return content
}

// take has the main server save the signed change and both servers go on.
func take(t *testing.T, s *courttest.Site, afterSaving ...func()) {
	t.Helper()
	saved, err := s.Guard.SyncKey(context.Background())
	if err != nil || !saved {
		t.Fatalf("SyncKey: saved %v, %v", saved, err)
	}
	// The test's chain learns of the block that the server saved, to build on it.
	var envelope []byte
	if err := s.Super.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, len(s.Chain.Blocks)+1).Scan(&envelope); err != nil {
		t.Fatalf("the saved block: %v", err)
	}
	b, err := ledger.FromEnvelope(envelope)
	if err != nil {
		t.Fatal(err)
	}
	s.Chain.Blocks = append(s.Chain.Blocks, b)
	for _, f := range afterSaving {
		f() // as after a crash between the two servers
	}
	s.Deliver(t)
	s.Check(t)
	if saved, err = s.Guard.SyncKey(context.Background()); err != nil || saved {
		t.Fatalf("SyncKey again: saved %v, %v", saved, err)
	}
}

// receiptKey tells which of the keys signed the main server's receipt of block n: its place in keys, or -1.
func receiptKey(t *testing.T, s *courttest.Site, n int64, keys ...auditorKey) int {
	t.Helper()
	r := ledger.Receipt{N: n}
	var code []byte
	var ref *string
	var seq *int64
	err := s.Super.QueryRow(`SELECT r.alg, r.code, b.case_ref, b.case_seq, r.received_at, r.late, r.sig
		FROM receipts r JOIN ledger_blocks b ON b.n = r.n WHERE r.n = $1`, n).
		Scan(&r.Alg, &code, &ref, &seq, &r.Time, &r.Late, &r.Sig)
	if err != nil {
		t.Fatalf("the receipt of block %d: %v", n, err)
	}
	copy(r.Code[:], code)
	if ref != nil {
		r.CaseRef, r.CaseSeq = *ref, *seq
	}
	r.Time = r.Time.UTC()
	for i, k := range keys {
		if r.Verify(&k.private.PublicKey) == nil {
			return i
		}
	}
	return -1
}

func fingerprintOf(t *testing.T, k auditorKey) string { return courttest.Fingerprint(t, k.private) }

// verifyWith checks the package with the fingerprint of one key.
func verifyWith(t *testing.T, x fixture, files courttest.Files, k auditorKey) (int, string) {
	t.Helper()
	x.auditor = fingerprintOf(t, k)
	return x.check(files.Zip(t))
}

func resign(t *testing.T, k auditorKey, body []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(body)
	sig, err := ecdsa.SignASN1(nil, k.private, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func with(f courttest.Files, name string, body []byte) courttest.Files {
	out := courttest.Files{}
	for k, v := range f {
		out[k] = v
	}
	if body == nil {
		delete(out, name)
	} else {
		out[name] = body
	}
	return out
}

func refused(t *testing.T, code int, out, about string) {
	t.Helper()
	if code != 1 || !strings.Contains(out, about) {
		t.Errorf("exit %d, want 1 and a FAIL about %q:\n%s", code, about, out)
	}
}

func TestKeyChange_APlannedChangeKeepsWhatWasSignedBefore_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)
	before := int64(len(s.Codes(t)))

	// Waiting for the second signature, and across a restart at every step, nothing changes.
	restart(t, s, second, &first, nil)
	replaced := propose(t, s, ledger.KeyPlanned)
	propose(t, s, ledger.KeyPlanned, audittest.AU)
	if err := s.Auditor.Sign(ctx, replaced, s.PKI.Sign(audittest.AU.Cert, audittest.AU.ID, replaced)); err == nil {
		t.Error("a proposal that another replaced took a signature")
	}
	restart(t, s, second, &first, nil)
	if saved, err := s.Guard.SyncKey(ctx); err != nil || saved {
		t.Fatalf("with one signature: saved %v, %v", saved, err)
	}
	waiting := s.Comment(t, courttest.CaseA, "before the change")
	s.Deliver(t)
	if got := receiptKey(t, s, waiting.N, first, second); got != 0 {
		t.Errorf("a record before the change is receipted by key %d, want the old one", got)
	}
	content := propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	restart(t, s, second, &first, nil)
	take(t, s, func() { restart(t, s, second, &first, nil) })
	restart(t, s, second, &first, nil) // after the block arrived

	change := waiting.N + 1
	after := s.Comment(t, courttest.CaseA, "after the change")
	s.Deliver(t)
	s.Check(t)
	for n, want := range map[int64]int{1: 0, before: 0, change: 1, after.N: 1} {
		if got := receiptKey(t, s, n, first, second); got != want {
			t.Errorf("block %d: receipted by key %d, want %d", n, got, want)
		}
	}
	if err := s.Auditor.Sign(ctx, content, s.PKI.Sign(audittest.LM.Cert, audittest.LM.ID, content)); err == nil {
		t.Error("the recorded change took another signature")
	}
	// The old key is no longer needed by the configuration once the change is recorded.
	restart(t, s, second, nil, &first)

	// The copy for a put-back after a restore of the main server is read with the first key or the newest.
	var copied bytes.Buffer
	if _, err := s.Auditor.CopyOut(ctx, &copied); err != nil {
		t.Fatalf("CopyOut: %v", err)
	}
	for name, k := range map[string]auditorKey{"old": first, "new": second} {
		if _, err := ledger.ReadCopy(bytes.NewReader(copied.Bytes()), &k.private.PublicKey); err != nil {
			t.Errorf("read the copy with the %s key: %v", name, err)
		}
	}

	x := fixtureOf(t, s)
	for name, k := range map[string]auditorKey{"old": first, "new": second} {
		code, out := verifyWith(t, x, x.f, k)
		passed(t, code, out, "a planned change, checked with the "+name+" fingerprint")
	}
	code, out := verifyWith(t, x, x.f, newAuditorKey(t))
	refused(t, code, out, "not the Auditor's key")

	seqOld, seqNew := waiting.CaseSeq, after.CaseSeq
	old, newer := courtpkg.ReceiptName(seqNew), courtpkg.ReceiptName(seqOld)
	code, out = verifyWith(t, x, with(x.f, courtpkg.ReceiptSigName(seqNew), resign(t, first, x.f[old])), second)
	refused(t, code, out, "receipts/") // the old key for a record after the change
	code, out = verifyWith(t, x, with(x.f, courtpkg.ReceiptSigName(seqOld), resign(t, second, x.f[newer])), first)
	refused(t, code, out, "receipts/") // the new key for a record before it
	for _, gone := range []string{courtpkg.KeyName(change), courtpkg.KeyReceiptSigName(change)} {
		code, out = verifyWith(t, x, with(x.f, gone, nil), first)
		refused(t, code, out, "FAIL")
	}
}

func TestKeyChange_AfterALossOnlyTheNewFingerprintPasses_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)

	// The old key is gone: the Auditor stores what arrives and signs nothing.
	restart(t, s, second, nil, &first)
	waiting := s.Comment(t, courttest.CaseA, "while the key is lost")
	if _, err := s.Sender.Send(ctx); !errors.Is(err, feed.ErrHeld) {
		t.Errorf("Send without the key: %v, want the block kept and not receipted", err)
	}
	if _, err := s.Sender.CaseCount(ctx, courttest.CaseA); err == nil {
		t.Error("a count was signed without the key that counts")
	}
	if _, err := s.Auditor.ProposeKeyChange(ctx, audittest.AU.ID, ledger.KeyPlanned); err == nil {
		t.Error("a planned change was proposed without the old key")
	}
	s.Hold(t, courttest.CaseB) // hold.placed waits for the change too
	propose(t, s, ledger.KeyLost, audittest.AU, audittest.LM)
	take(t, s)
	if got := receiptKey(t, s, waiting.N, first, second); got != 1 {
		t.Errorf("the record that waited is receipted by key %d, want the new one", got)
	}
	if got := receiptKey(t, s, 1, first, second); got != 0 {
		t.Errorf("block 1 is receipted by key %d, want the old one still", got)
	}
	if _, err := s.Guard.SyncHolds(ctx); err != nil {
		t.Fatalf("holds: %v", err)
	}
	s.Deliver(t)
	s.Check(t)

	var copied bytes.Buffer
	if _, err := s.Auditor.CopyOut(ctx, &copied); err != nil {
		t.Fatalf("CopyOut: %v", err)
	}
	if _, err := ledger.ReadCopy(bytes.NewReader(copied.Bytes()), &first.private.PublicKey); !errors.Is(err, ledger.ErrNewKeyNeeded) {
		t.Errorf("read the copy with the lost key: %v", err)
	}
	if _, err := ledger.ReadCopy(bytes.NewReader(copied.Bytes()), &second.private.PublicKey); err != nil {
		t.Errorf("read the copy with the new key: %v", err)
	}

	x := fixtureOf(t, s)
	code, out := verifyWith(t, x, x.f, second)
	passed(t, code, out, "after a lost key, checked with the new fingerprint")
	code, out = verifyWith(t, x, x.f, first)
	refused(t, code, out, "fingerprint of the new key")
}

func TestKeyChange_TwoOneAfterAnotherDuringAWholeLedgerHold_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second, third := firstKey(s), newAuditorKey(t), newAuditorKey(t)
	code := s.Codes(t)[2]
	s.Tamper(t, `UPDATE ledger_blocks SET code = decode(repeat('00', 32), 'hex') WHERE n = 3`)
	if _, err := s.Auditor.Check(ctx, s.RO); err != nil {
		t.Fatal(err)
	}
	s.Tamper(t, `UPDATE ledger_blocks SET code = $1 WHERE n = 3`, code[:])
	if _, err := s.Guard.SyncHolds(ctx); err != nil {
		t.Fatalf("holds: %v", err)
	}
	s.Deliver(t)

	restart(t, s, second, &first, nil)
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	take(t, s)
	restart(t, s, third, &second, nil)
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	take(t, s)
	keys, err := s.Sender.Keys(ctx)
	if err != nil || len(keys.Changes()) != 2 || !keys.Last().Equal(&third.private.PublicKey) {
		t.Fatalf("the main server holds %d changes, %v", len(keys.Changes()), err)
	}
	second1, last := keys.Changes()[0].N, keys.Changes()[1].N
	if a, b := receiptKey(t, s, second1, first, second, third), receiptKey(t, s, last, first, second, third); a != 1 || b != 2 {
		t.Errorf("the two changes are receipted by keys %d and %d, want 1 and 2", a, b)
	}
}

func TestKeyChange_NoOtherKeyComesInByTheMainServer_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second, attacker := firstKey(s), newAuditorKey(t), newAuditorKey(t)
	restart(t, s, second, &first, nil)

	// The worst case: the attacker has both officers' DSCs, but not a key of the Auditor server.
	s.Chain.At = s.Clock.T
	forge := func(reason string, from int64) ledger.Block {
		data, cross, err := ledger.KeyChangeData(&first.private.PublicKey, &attacker.private.PublicKey, reason, from, nil)
		if err != nil {
			t.Fatal(err)
		}
		if reason == ledger.KeyPlanned {
			data["old_sig"] = base64.StdEncoding.EncodeToString(resign(t, attacker, cross))
		}
		return s.Chain.Push(s.Chain.DSC(audittest.AU, "", ledger.ActionKeyChanged, data, audittest.LM))
	}
	for _, reason := range []string{ledger.KeyStolen, ledger.KeyPlanned} {
		from := int64(0)
		if reason == ledger.KeyStolen {
			from = int64(len(s.Chain.Blocks) + 1)
		}
		b := forge(reason, from)
		if _, err := s.Super.Exec(`INSERT INTO ledger_blocks (n, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5)`,
			b.N, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Sender.Send(ctx); err == nil {
			t.Errorf("%s: the Auditor took a change of key to a key that is not its own", reason)
		}
		var receipts int
		if err := s.Super.QueryRow(`SELECT count(*) FROM receipts WHERE n = $1`, b.N).Scan(&receipts); err != nil || receipts != 0 {
			t.Errorf("%s: %d receipts of the forged block, %v", reason, receipts, err)
		}
		s.Tamper(t, `DELETE FROM ledger_blocks WHERE n = $1`, b.N)
		s.Chain.Blocks = s.Chain.Blocks[:len(s.Chain.Blocks)-1]
	}

	// A package that claims the change does not pass with the old fingerprint.
	restart(t, s, first, nil, nil)
	x := export(t)
	der, err := x509.MarshalPKIXPublicKey(&attacker.private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	other := with(x.f, courtpkg.KeyFile, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	for _, name := range []string{courtpkg.StatementFile, courtpkg.CheckpointFile} {
		other[strings.TrimSuffix(name, ".json")+".sig"] = resign(t, attacker, other[name])
	}
	code, out := x.check(other.Zip(t))
	refused(t, code, out, "not the Auditor's key")
}

// A restore of the Auditor server from a backup made before the change: the main server sends the blocks again,
// the change among them, and the Auditor takes it as its own key is in its configuration.
func TestKeyChange_AnAuditorRestoredFromBeforeTheChangeTakesItAgain_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)
	restart(t, s, second, &first, nil)
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	take(t, s)
	after := s.Comment(t, courttest.CaseA, "after the change")
	s.Deliver(t)

	url, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, s.PKI.CRL)
	s.AuditorDB = dbtest.As(t, url, "cms_auditor")
	restart(t, s, second, &first, nil)
	// The server learns that the Auditor is behind when it next has a block to send.
	after = s.Comment(t, courttest.CaseA, "after the restore")
	// The Auditor finds that its database went back and holds the whole ledger, as after any restore; the blocks
	// that are sent again come with the receipts that the main server holds.
	if _, err := s.Sender.Send(ctx); !errors.Is(err, feed.ErrHeld) {
		t.Fatalf("send to the restored Auditor: %v", err)
	}
	keys, err := s.Auditor.Keys(ctx)
	if err != nil || !keys.Last().Equal(&second.private.PublicKey) {
		t.Fatalf("the restored Auditor's newest key: %v", err)
	}
	var n int64
	if err := admin.QueryRow(`SELECT max(n) FROM receipts`).Scan(&n); err != nil || n != after.N-1 {
		t.Fatalf("the restored Auditor receipted up to %d, want %d: %v", n, after.N-1, err)
	}
}
