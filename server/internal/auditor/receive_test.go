package auditor_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type env struct {
	a     *auditor.Auditor
	pki   *audittest.PKI // its root is the one the Auditor trusts
	key   *auditor.Key
	clock *audittest.Clock
	url   string
	admin *sql.DB
	svc   *sql.DB // signed in as the Auditor's service account
}

func newEnv(t *testing.T) env {
	t.Helper()
	u, admin := audittest.NewDB(t)
	svc := dbtest.As(t, u, "cms_auditor")
	return envWith(t, u, admin, svc, audittest.NewPKI(t))
}

// envWith is an Auditor that trusts the PKI given and holds its first revocation list.
func envWith(t *testing.T, u string, admin, svc *sql.DB, pki *audittest.PKI) env {
	t.Helper()
	audittest.StoreList(t, admin, pki.CRL)
	e := env{pki: pki, key: audittest.Key(t), clock: &audittest.Clock{T: audittest.Time}, url: u, admin: admin, svc: svc}
	e.a = e.restart(svc)
	return e
}

// restart is another Auditor process on the same database.
func (e env) restart(conn *sql.DB) *auditor.Auditor {
	return auditor.New(conn, e.key, e.clock.Now, e.pki.Pool)
}

// chain starts a chain signed under the Auditor's root.
func (e env) chain(t *testing.T) *audittest.Chain {
	t.Helper()
	return audittest.NewChainWith(t, e.pki)
}

// load sends every block of the chain that the Auditor does not hold yet, each at
// its own saved_at, and expects every receipt on time.
func (e env) load(t *testing.T, c *audittest.Chain) {
	t.Helper()
	for _, b := range c.Blocks[count(t, e.admin, "blocks"):] {
		en, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		e.clock.T = en.SavedAt
		if r := e.receive(t, b); r.Late {
			t.Fatalf("block %d was receipted late", b.N)
		}
	}
}

func (e env) receive(t *testing.T, b ledger.Block) ledger.Receipt {
	t.Helper()
	r, err := e.a.Receive(context.Background(), b.Envelope, e.clock.T)
	if err != nil {
		t.Fatalf("Receive block %d: %v", b.N, err)
	}
	return r
}

// refused sends bytes that must be refused and checks that nothing changed.
func (e env) refused(t *testing.T, envelope []byte) {
	t.Helper()
	before := dump(t, e.admin)
	_, err := e.a.Receive(context.Background(), envelope, e.clock.T)
	if !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("Receive = %v, want ErrRefused", err)
	}
	if after := dump(t, e.admin); !reflect.DeepEqual(before, after) {
		t.Fatalf("a refused block changed the Auditor database:\n before %v\n after  %v", before, after)
	}
}

// dump reads everything the Auditor stores about blocks and receipts.
func dump(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT b::text FROM blocks b ORDER BY n`,
		`SELECT r::text FROM receipts r ORDER BY n`,
	} {
		rows, err := conn.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	return out
}

func count(t *testing.T, conn *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReceive_StoresWholeBlockAndSignsReceipt_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	// A case block, a block of no case, a second case, then the first case again.
	for i, caseRef := range []string{"318/2026", "", "9/2026", "318/2026"} {
		c.At = audittest.Time.Add(time.Duration(i) * time.Second)
		e.clock.T = c.At
		b := c.Add(caseRef)
		r := e.receive(t, b)
		want := ledger.Receipt{
			N: b.N, Code: sha256.Sum256(b.Envelope), Alg: "SHA-256",
			CaseRef: b.CaseRef, CaseSeq: b.CaseSeq, Time: e.clock.T, Late: false, Sig: r.Sig,
		}
		if r.N != want.N || r.Code != want.Code || r.Alg != want.Alg || r.CaseRef != want.CaseRef ||
			r.CaseSeq != want.CaseSeq || !r.Time.Equal(want.Time) || r.Late {
			t.Fatalf("receipt = %+v, want %+v", r, want)
		}
		if err := r.Verify(e.key.Public()); err != nil {
			t.Fatalf("receipt %d does not verify: %v", b.N, err)
		}

		var env, code, rcode, sig []byte
		var alg, ralg string
		var caseRef sql.NullString
		var seq sql.NullInt64
		var got, rgot time.Time
		if err := e.admin.QueryRow(`SELECT envelope, alg, code, case_ref, case_seq, received_at FROM blocks WHERE n = $1`, b.N).
			Scan(&env, &alg, &code, &caseRef, &seq, &got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(env, b.Envelope) || alg != "SHA-256" || !bytes.Equal(code, b.Code[:]) ||
			caseRef.String != b.CaseRef || seq.Int64 != b.CaseSeq || caseRef.Valid != (b.CaseRef != "") || !got.Equal(e.clock.T) {
			t.Fatalf("stored block %d is not the block sent", b.N)
		}
		if err := e.admin.QueryRow(`SELECT alg, code, received_at, sig FROM receipts WHERE n = $1`, b.N).
			Scan(&ralg, &rcode, &rgot, &sig); err != nil {
			t.Fatal(err)
		}
		if ralg != "SHA-256" || !bytes.Equal(rcode, b.Code[:]) || !bytes.Equal(sig, r.Sig) || !rgot.Equal(r.Time) {
			t.Fatalf("stored receipt %d differs from the answer", b.N)
		}
	}
}

func TestReceive_SameBlockAgainGivesSameReceipt_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	b1, b2 := c.Add("318/2026"), c.Add("318/2026")
	first := e.receive(t, b1)
	e.receive(t, b2)
	before := dump(t, e.admin)

	e.clock.T = audittest.Time.Add(time.Hour)
	// The same Auditor, and one restarted on the same database: no second receipt is made.
	for _, a := range []*auditor.Auditor{e.a, e.restart(e.svc)} {
		again, err := a.Receive(context.Background(), b1.Envelope, e.clock.T)
		if err != nil {
			t.Fatal(err)
		}
		if !again.Time.Equal(first.Time) || !bytes.Equal(again.Sig, first.Sig) || again.N != audittest.Preamble+1 ||
			again.Code != first.Code || again.CaseSeq != first.CaseSeq || again.Late != first.Late {
			t.Fatalf("receipt changed on resend: %+v, first %+v", again, first)
		}
		if err := again.Verify(e.key.Public()); err != nil {
			t.Fatal(err)
		}
	}
	if after := dump(t, e.admin); !reflect.DeepEqual(before, after) {
		t.Fatal("a resent block changed the Auditor database")
	}
}

func TestReceive_DifferentBlockWithStoredNumberRefused_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	b1 := c.Add("318/2026")
	e.receive(t, b1)
	other := c.Envelope("318/2026", "rewritten")
	other.N, other.Prev, other.CaseSeq = b1.N, c.Blocks[len(c.Blocks)-2].Code, 1
	e.refused(t, c.Block(other).Envelope)

	// Tampered block: one value in the content of a stored block is changed.
	tampered := bytes.Replace(b1.Envelope, []byte(`Cheating by personation`), []byte(`Cheating by persuasion`), 1)
	if bytes.Equal(tampered, b1.Envelope) {
		t.Fatal("test did not change the envelope")
	}
	e.refused(t, tampered)
}

// SDS §3.6 check 1: n is the last + 1 and prev is the Auditor's own code.
func TestReceive_RefusesBrokenChain_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)

	first, err := ledger.ParseEnvelope(c.Blocks[0].Envelope)
	if err != nil {
		t.Fatal(err)
	}
	first.Prev[0] = 1
	e.refusedAs(t, c.Block(first), 1) // block 1 must have 32 zero bytes as prev
	first.Prev[0], first.N = 0, 2
	e.refusedAs(t, c.Block(first), 1)

	e.load(t, c)
	gap := c.Envelope("", "n")
	gap.N += 2
	e.refusedAs(t, c.Block(gap), 1)
	wrong := c.Envelope("", "n")
	wrong.Prev[31] ^= 1
	e.refusedAs(t, c.Block(wrong), 1)
	zero := c.Envelope("", "n")
	zero.Prev = [32]byte{}
	e.refusedAs(t, c.Block(zero), 1)

	e.receive(t, c.Add("")) // the honest next block is still accepted
}

// SDS §3.6 check 3: case_seq is the Auditor's own count for the case + 1.
func TestReceive_RefusesWrongCaseNumber_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	e.receive(t, c.Add("318/2026"))
	e.receive(t, c.Add("9/2026"))
	for _, seq := range []int64{1, 3} {
		x := c.Envelope("318/2026", "n")
		x.CaseSeq = seq
		e.refusedAs(t, c.Block(x), 3)
	}
	x := c.Envelope("77/2026", "n")
	x.CaseSeq = 2
	e.refusedAs(t, c.Block(x), 3)
	e.receive(t, c.Add("318/2026"))
}

func TestReceive_RefusesBytesThatAreNotACanonicalEnvelope_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	good := c.Add("318/2026").Envelope
	for name, b := range map[string][]byte{
		"empty":         nil,
		"not JSON":      []byte("block"),
		"truncated":     good[:len(good)-1],
		"space added":   append([]byte("{ "), good[1:]...),
		"data after":    append(bytes.Clone(good), 'x'),
		"unknown key":   append(bytes.Clone(good[:len(good)-1]), []byte(`,"zz":1}`)...),
		"other alg":     bytes.Replace(good, []byte(`"SHA-256"`), []byte(`"SHA-1"`), 1),
		"empty content": []byte(`{}`),
	} {
		t.Run(name, func(t *testing.T) { e.refused(t, b) })
	}
	e.receive(t, c.Blocks[audittest.Preamble])
}

func TestReceive_AtOnceStoresOneBlockAndOneReceipt_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	b := c.Add("318/2026")
	got := make([]ledger.Receipt, 8)
	errs := make([]error, len(got))
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i], errs[i] = e.a.Receive(context.Background(), b.Envelope, e.clock.T)
		}()
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil {
			t.Fatalf("sender %d: %v", i, errs[i])
		}
		if !bytes.Equal(got[i].Sig, got[0].Sig) {
			t.Fatal("two different receipts for one block")
		}
	}
	if count(t, e.admin, "blocks") != audittest.Preamble+1 || count(t, e.admin, "receipts") != audittest.Preamble+1 {
		t.Fatal("want exactly one block and one receipt")
	}
}

// A block the Auditor could not receipt is not left half stored.
func TestReceive_BlockAndReceiptStoredTogether_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	e.load(t, c)
	b := c.Add("318/2026")
	if _, err := e.admin.Exec(`REVOKE INSERT ON receipts FROM cms_auditor`); err != nil {
		t.Fatal(err)
	}
	_, err := e.a.Receive(context.Background(), b.Envelope, e.clock.T)
	if err == nil || errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("Receive = %v, want a storage fault (not a refusal)", err)
	}
	if count(t, e.admin, "blocks") != audittest.Preamble {
		t.Fatal("the block was stored without its receipt")
	}
}

func TestAuditorDatabase_IsAddOnly_FR_AUD_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.chain(t)
	c.Add("318/2026")
	e.load(t, c)
	before := dump(t, e.admin)
	for _, table := range []string{"blocks", "receipts", "revocation_lists", "schema_migrations"} {
		col := map[string]string{"blocks": "code", "receipts": "code", "revocation_lists": "sha256", "schema_migrations": "sha256"}[table]
		for _, stmt := range []string{
			"UPDATE " + table + " SET " + col + " = " + col,
			"DELETE FROM " + table,
			"TRUNCATE " + table,
		} {
			if _, err := e.svc.Exec(stmt); err == nil {
				t.Errorf("service account: %q was allowed", stmt)
			}
			// The triggers refuse even the superuser.
			if _, err := e.admin.Exec(stmt); err == nil {
				t.Errorf("superuser: %q was allowed", stmt)
			}
		}
	}
	if _, err := e.svc.Exec(`CREATE TABLE x (i int)`); err == nil {
		t.Error("the service account may create tables")
	}
	if !reflect.DeepEqual(before, dump(t, e.admin)) {
		t.Fatal("the stored rows changed")
	}
}

// NFR-SEC-02 / CLAUDE.md §6: the two servers share no database account.
func TestNoSharedDatabaseAccount_FR_AUD_01(t *testing.T) {
	t.Parallel()
	mainURL, main := dbtest.New(t) // the main server's database and accounts
	if err := migrateMain(main); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)

	for _, role := range []string{"cms_app", "cms_auditor_ro", "cms_backup", "cms_emergency"} {
		var connect bool
		if err := e.admin.QueryRow(`SELECT has_database_privilege($1, current_database(), 'CONNECT')`, role).Scan(&connect); err != nil {
			t.Fatal(err)
		}
		if role != "cms_emergency" && connect {
			t.Errorf("main account %s may connect to the Auditor database", role)
		}
		for _, table := range []string{"blocks", "receipts", "revocation_lists"} {
			var any bool
			if err := e.admin.QueryRow(`SELECT has_table_privilege($1, $2, 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE')`, role, table).Scan(&any); err != nil {
				t.Fatal(err)
			}
			if any {
				t.Errorf("main account %s has rights on the Auditor's %s", role, table)
			}
		}
	}
	if err := dbtest.As(t, e.url, "cms_app").Ping(); err == nil {
		t.Error("the main server's account signed in to the Auditor database")
	}

	var connect bool
	if err := main.QueryRow(`SELECT has_database_privilege('cms_auditor', current_database(), 'CONNECT')`).Scan(&connect); err != nil {
		t.Fatal(err)
	}
	if connect {
		t.Error("the Auditor's service account may connect to the main database")
	}
	var tables int
	if err := main.QueryRow(`SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r'
		AND has_table_privilege('cms_auditor', oid, 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE')`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Errorf("the Auditor's service account has rights on %d tables of the main database", tables)
	}
	if err := dbtest.As(t, mainURL, "cms_auditor").Ping(); err == nil {
		t.Error("the Auditor's service account signed in to the main database")
	}
}

// The Auditor's private key cannot be taken out of package auditor.
func TestKey_PrivateKeyNeverLeavesAuditor_FR_AUD_01(t *testing.T) {
	t.Parallel()
	path, private := audittest.KeyFile(t)
	k, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if !private.PublicKey.Equal(k.Public()) {
		t.Fatal("Public() is not the public half of the loaded key")
	}
	if _, ok := any(k).(crypto.Signer); ok {
		t.Error("Key is a crypto.Signer: any holder could sign with it")
	}
	typ := reflect.TypeOf(k)
	for i := 0; i < typ.Elem().NumField(); i++ {
		if f := typ.Elem().Field(i); f.IsExported() {
			t.Errorf("Key has the exported field %s", f.Name)
		}
	}
	for i := 0; i < typ.NumMethod(); i++ {
		if m := typ.Method(i); m.Name != "Public" {
			t.Errorf("Key has the exported method %s; only Public is expected", m.Name)
		}
	}
}

func TestLoadKey_RefusesUnsafeOrWrongFile_FR_AUD_01(t *testing.T) {
	t.Parallel()
	open, _ := audittest.KeyFile(t)
	if err := os.Chmod(open, 0o644); err != nil {
		t.Fatal(err)
	}
	garbage := t.TempDir() + "/k"
	if err := os.WriteFile(garbage, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"readable by others": open, "not a key": garbage, "missing": t.TempDir() + "/none",
	} {
		if _, err := auditor.LoadKey(path); err == nil {
			t.Errorf("%s: LoadKey accepted the file", name)
		}
	}
}
