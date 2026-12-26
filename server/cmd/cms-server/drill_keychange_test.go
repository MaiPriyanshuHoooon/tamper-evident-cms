package main_test

// ADR-049: the restore drill and a change of the Auditor server's key. The drill does not check the officers'
// signatures of a change, so after a lost or stolen key it follows none: it is given the new key.

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// changeForStolen adds to the main database a change of the drill's key for reason stolen, with signatures that
// are no officers', and signs the receipts from that block on with the new key. It returns the new key's file.
func changeForStolen(t *testing.T, d *drillSite) string {
	t.Helper()
	blk, _ := pem.Decode(read(t, d.config["auditor_key"].(string)))
	old, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	next := newKey(t)
	var env []byte
	if err := d.super.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, d.blocks).Scan(&env); err != nil {
		t.Fatal(err)
	}
	n := int64(d.blocks) + 1
	data, _, err := ledger.KeyChangeData(old.(*ecdsa.PublicKey), &next.PublicKey, ledger.KeyStolen, n, nil)
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{Action: ledger.ActionKeyChanged, Actor: "u-x", Role: "auditor", Data: data,
		ID: "00ff0203040506070809aa0b0c0d0e0f", Time: audittest.Time}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	sig := func(by string) ledger.Signature {
		return ledger.Signature{By: by, Sig: "AAAA", Certs: []string{"AAAA"}}
	}
	b, err := ledger.NewBlock(ledger.Envelope{N: n, Prev: ledger.Code(env), SavedAt: audittest.Time,
		Content: content, Signatures: []ledger.Signature{sig("u-x"), sig("u-y")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.super.Exec(`INSERT INTO ledger_blocks (n, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5)`,
		b.N, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
		t.Fatal(err)
	}
	d.blocks++
	r := ledger.Receipt{N: b.N, Code: b.Code, Alg: b.Alg, Time: audittest.Time}
	body, err := r.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if r.Sig, err = ecdsa.SignASN1(nil, next, sum[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := d.super.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)`,
		r.N, r.Alg, r.Code[:], sql.NullTime{Time: r.Time, Valid: true}, r.Sig, r.Late); err != nil {
		t.Fatal(err)
	}
	d.backup = d.take(t)
	for _, k := range []string{"auditor_url", "auditor_fingerprint", "tls_cert", "tls_key"} {
		delete(d.config, k)
	}
	der, err := x509.MarshalPKIXPublicKey(&next.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "auditor-signing-2.pub")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestDrill_FollowsNoChangeForAStolenKeyOfTheBackup_F6_21(t *testing.T) {
	d := newDrillSite(t, 0)
	changeForStolen(t, d)
	d.fails(t, nil, `the new key must be installed`)
}

func TestDrill_PassesWithTheNewKeyAfterAChangeForAStolenKey_F6_21(t *testing.T) {
	d := newDrillSite(t, 0)
	d.config["auditor_key"] = changeForStolen(t, d)
	d.passes(t, nil)
}
