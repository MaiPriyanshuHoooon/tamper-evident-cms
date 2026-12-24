package main_test

// F9.5 (NFR-AVL-01): the command put-back against a restored database and a copy that a real Auditor wrote. The
// backup holds the installation; the registration of one case came after it.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// textABCDBC is the FIPS 180-2 vector B.2, whose digest is audittest.PhotoABCDBC.
const textABCDBC = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"

type restored struct {
	*site
	second      string
	in          string // the Auditor's copy
	backup, all int    // blocks of the backup and of the ledger
}

// newRestored is a main server restored from a backup, with every file in the storage, and the Auditor's copy of
// the whole ledger.
func newRestored(t *testing.T) *restored {
	t.Helper()
	ctx := context.Background()
	s := newSite(t)
	pki := audittest.NewPKI(t)
	pki.FirstListUntil(audittest.Time.AddDate(5, 0, 0))
	c := audittest.NewChainWith(t, pki)
	backup := len(c.Blocks)
	reg := audittest.RegData()
	reg["items"].([]any)[0].(map[string]any)["lock_held"] = true
	c.Push(c.DSC(audittest.IO, "7/2026", "case.registered", reg))

	// The Auditor receives every block and writes its copy.
	audURL, audAdmin := audittest.NewDB(t)
	audittest.StoreList(t, audAdmin, pki.CRL)
	keyFile, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	clock := &audittest.Clock{T: audittest.Time}
	aud := auditor.New(dbtest.As(t, audURL, "cms_auditor"), key, clock.Now, pki.Pool)
	for _, b := range c.Blocks {
		if _, err := aud.Receive(ctx, b.Envelope, clock.T); err != nil {
			t.Fatalf("Receive block %d: %v", b.N, err)
		}
	}
	var copied bytes.Buffer
	if _, err := aud.CopyOut(ctx, &copied); err != nil {
		t.Fatalf("CopyOut: %v", err)
	}

	// The main database holds the blocks of the backup and their rows.
	audittest.StoreList(t, s.super, pki.CRL)
	for _, b := range c.Blocks[:backup] {
		if _, err := s.super.Exec(ledger.InsertBlockSQL, b.N, nil, nil, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
			t.Fatalf("insert block %d: %v", b.N, err)
		}
	}
	lists := revocationLists(s.super)
	if err := workflow.Rebuild(ctx, s.super, pki.Pool, lists); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if err := users.Rebuild(ctx, s.super, pki.Pool, lists); err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	// The root is the second certificate of every signature of this PKI.
	root, err := base64.StdEncoding.DecodeString(pki.Sign(audittest.IO.Cert, audittest.IO.ID, []byte("x")).Certs[1])
	if err != nil {
		t.Fatal(err)
	}
	s.config["root_certs"] = s.file(t, "roots.pem", pemBytes("CERTIFICATE", root), 0o644)
	s.file(t, "crl/dsc.crl", pki.CRL, 0o644)
	s.config["auditor_key"] = s.file(t, "auditor-signing.pub", publicPEM(t, &private.PublicKey), 0o644)

	r := &restored{site: s, second: t.TempDir(), backup: backup, all: len(c.Blocks),
		in: s.file(t, "ledger-copy.jsonl", copied.Bytes(), 0o600)}
	for sha, body := range map[string]string{
		audittest.PhotoABC: "abc", audittest.PhotoABCDBC: textABCDBC, audittest.FileSHA: strings.Repeat("a", 1000000),
	} {
		if err := os.WriteFile(filepath.Join(s.storage, sha), []byte(body), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{s.storage, r.second} {
		if err := os.WriteFile(filepath.Join(dir, storage.MarkName), []byte("mark\n"), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// lose moves one file from the storage to the second store.
func (r *restored) lose(t *testing.T, sha string) {
	t.Helper()
	if err := os.Rename(filepath.Join(r.storage, sha), filepath.Join(r.second, sha)); err != nil {
		t.Fatal(err)
	}
}

func (r *restored) putBack(t *testing.T) (int, string) {
	t.Helper()
	return run(t, "put-back", "-config", r.write(t), "-in", r.in)
}

func (r *restored) fileSize(t *testing.T, sha string) (size int) {
	t.Helper()
	raw, err := hex.DecodeString(sha)
	if err != nil {
		t.Fatal(err)
	}
	return r.count(t, `SELECT size FROM files WHERE sha256 = $1`, raw)
}

// The row of a lost file takes its size from the second store and can never be corrected, so put-back writes
// nothing while the settings do not name that store.
func TestPutBack_RefusesALostFileWithoutTheSecondStore_NFR_AVL_02(t *testing.T) {
	r := newRestored(t)
	r.lose(t, audittest.PhotoABCDBC)
	nothing := func(t *testing.T, names ...string) {
		t.Helper()
		code, out := r.putBack(t)
		if code != 1 {
			t.Fatalf("exit code %d, want 1:\n%s", code, out)
		}
		for _, n := range append(names, "nothing was put back", "second_storage", audittest.PhotoABCDBC) {
			if !strings.Contains(out, n) {
				t.Errorf("the message does not say %q:\n%s", n, out)
			}
		}
		if blocks, files := r.count(t, `SELECT count(*) FROM ledger_blocks`), r.count(t, `SELECT count(*) FROM files`); blocks != r.backup || files != 0 {
			t.Errorf("%d blocks and %d files, want %d and none", blocks, files, r.backup)
		}
	}
	t.Run("no entry", func(t *testing.T) { nothing(t) })
	t.Run("a folder that is not the store", func(t *testing.T) {
		r.config["second_storage"] = t.TempDir()
		nothing(t, "mounted")
	})
	t.Run("with the entry", func(t *testing.T) {
		r.config["second_storage"] = r.second
		code, out := r.putBack(t)
		if code != 0 {
			t.Fatalf("exit code %d:\n%s", code, out)
		}
		if size := r.fileSize(t, audittest.PhotoABCDBC); size != len(textABCDBC) {
			t.Errorf("size %d, want %d", size, len(textABCDBC))
		}
	})
}

func revocationLists(conn *sql.DB) *auth.RevocationLists { return &auth.RevocationLists{DB: conn} }

// The command to its end: the records are put back, and it names what a person has to do.
func TestPutBack_PutsTheRecordsBackAndNamesWhatIsLost_NFR_AVL_01(t *testing.T) {
	r := newRestored(t)
	r.config["second_storage"] = r.second
	r.lose(t, audittest.PhotoABCDBC)
	code, out := r.putBack(t)
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	for _, n := range []string{
		"1 blocks put back, from block 9 to block 9", "receipts put back",
		"the storage does not hold them", audittest.PhotoABCDBC,
		"the lock code of these items", "item M-1 of case 7/2026",
		"next: start cms-server",
	} {
		if !strings.Contains(out, n) {
			t.Errorf("the output does not say %q:\n%s", n, out)
		}
	}
	r.noSecrets(t, out)
	if blocks, cases := r.count(t, `SELECT count(*) FROM ledger_blocks`), r.count(t, `SELECT count(*) FROM cases`); blocks != r.all || cases != 1 {
		t.Errorf("%d blocks and %d cases, want %d and 1", blocks, cases, r.all)
	}
	if code, out = r.putBack(t); code != 0 || !strings.Contains(out, "no block is missing") {
		t.Errorf("a second run: exit code %d:\n%s", code, out)
	}
}
