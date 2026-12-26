package signer_test

// F6.21 (ADR-049): a signing program that has only the old key of the Auditor, after the key was changed.

import (
	"net/http"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// afterKeyChange is an officer's program with the first key, and an Auditor that has changed to a second one.
func afterKeyChange(t *testing.T, reason string) receiptRig {
	t.Helper()
	ctx := t.Context()
	u, admin := audittest.NewDB(t)
	load := func() (*auditor.Key, *auditorServer) {
		path, private := audittest.KeyFile(t)
		key, err := auditor.LoadKey(path)
		if err != nil {
			t.Fatal(err)
		}
		return key, &auditorServer{t: t, key: private}
	}
	first, installed := load()
	second, _ := load()
	chain := audittest.NewChain(t)
	chain.Case(dlCase, audittest.Released) // registers the team that the next case needs
	chain.Case(rcCase, audittest.Accepted)
	audittest.StoreList(t, admin, chain.PKI.CRL)
	clock := &audittest.Clock{T: audittest.Time}
	conn := dbtest.As(t, u, "cms_auditor")
	receive := func(aud *auditor.Auditor, b ledger.Block) {
		t.Helper()
		if _, err := aud.Receive(ctx, b.Envelope, clock.T); err != nil {
			t.Fatalf("Receive block %d: %v", b.N, err)
		}
	}
	before := auditor.New(conn, first, clock.Now, chain.PKI.Pool)
	for _, b := range chain.Blocks {
		receive(before, b)
	}
	aud := auditor.New(conn, second, clock.Now, chain.PKI.Pool)
	if reason == ledger.KeyPlanned {
		aud.OldKey = first
	} else {
		aud.OldPublic = &installed.key.PublicKey
	}
	content, err := aud.ProposeKeyChange(ctx, audittest.AU.ID, reason)
	if err != nil {
		t.Fatal(err)
	}
	for _, by := range []audittest.Actor{audittest.AU, audittest.LM} {
		if err := aud.Sign(ctx, content, chain.PKI.Sign(by.Cert, by.ID, content)); err != nil {
			t.Fatalf("sign by %s: %v", by.ID, err)
		}
	}
	change, err := aud.KeyChangeBlock(ctx)
	if err != nil || change == nil {
		t.Fatalf("KeyChangeBlock: %v", err)
	}
	receive(aud, chain.Push(*change))

	a := &auditorServer{t: t, chain: chain, aud: aud, key: installed.key, cert: audittest.NewCert(t, "auditor")}
	handler := aud.Officers()
	a.ts = audittest.ServeTLS(t, http.HandlerFunc(handler.ServeHTTP), auditor.OfficerTLS(a.cert.TLS))
	folder := t.TempDir()
	return receiptRig{rig: a.officer(t, audittest.TL.Cert, a.link(folder)), a: a, folder: folder}
}

func TestSigner_FollowsAPlannedChangeOfTheAuditorsKey_F6_21(t *testing.T) {
	r := afterKeyChange(t, ledger.KeyPlanned)
	content := r.assignment()
	sig := r.signRecord(content)
	r.deliver(content, sig)
	r.after(3 * time.Second)
	r.says("receipt received")
	r.saysNot(noReceipt, "could not be trusted")
}

func TestSigner_WarnsAndAcceptsNothingAfterALostKey_F6_21(t *testing.T) {
	r := afterKeyChange(t, ledger.KeyLost)
	content := r.assignment()
	sig := r.signRecord(content)
	r.deliver(content, sig)
	r.after(3 * time.Second)
	r.says("This computer needs the new key")
	r.saysNot("receipt received")
}
