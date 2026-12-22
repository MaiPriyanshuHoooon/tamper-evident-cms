package feed_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// mainSide is the main server: its database (as cms_app), with blocks in it,
// and its client certificate. chain made the blocks; the Auditor's users come
// from them.
type mainSide struct {
	app, admin *sql.DB
	cert       audittest.Cert
	chain      *audittest.Chain
}

// newMain's ledger starts with the chain's audittest.Preamble user blocks, then
// one block for each case named.

func newMain(t *testing.T, cases ...string) mainSide {
	t.Helper()
	u, admin := dbtest.New(t)
	if err := db.Migrate(context.Background(), admin, db.Migrations); err != nil {
		t.Fatal(err)
	}
	m := mainSide{app: dbtest.As(t, u, "cms_app"), admin: admin, cert: audittest.NewCert(t, "main"), chain: audittest.NewChain(t)}
	for _, b := range m.chain.Blocks {
		m.save(t, b)
	}
	for _, c := range cases {
		m.append(t, c)
	}
	return m
}

// save writes a block of the chain into the main ledger. The main server's own
// rules are tested elsewhere, so the check lets everything pass.
func (m mainSide) save(t *testing.T, b ledger.Block) {
	t.Helper()
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ledger.AppendChecked(context.Background(), m.app,
		ledger.Signed{Content: e.Content, Signatures: e.Signatures, Session: e.Session}, e.SavedAt,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if saved.Code != b.Code {
		t.Fatalf("test setup: block %d was saved with other bytes", b.N)
	}
}

func (m mainSide) append(t *testing.T, caseRef string) ledger.Block {
	t.Helper()
	b := m.chain.Add(caseRef)
	m.save(t, b)
	return b
}

// clock is the main server's clock, when a test does not drift it.
func clock() time.Time { return audittest.Time }

// upTo lists 1 to n.
func upTo(n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = int64(i) + 1
	}
	return out
}

// receipted lists the block numbers that have a receipt on the main server.
func (m mainSide) receipted(t *testing.T) []int64 {
	t.Helper()
	rows, err := m.admin.Query(`SELECT n FROM receipts ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (m mainSide) sender(t *testing.T, url string, server audittest.Cert, pub *ecdsa.PublicKey) *feed.Sender {
	t.Helper()
	s, err := feed.New(m.app, url, feed.ClientTLS(m.cert.TLS, server.FP), pub, clock)
	if err != nil {
		t.Fatalf("feed.New: %v", err)
	}
	return s
}

// auditSide is the real Auditor behind TLS. tap, when set, sees each request
// after the real handler has answered it and may change the answer: it stands
// for the network and for a dishonest peer.
type auditSide struct {
	key    *auditor.Key
	admin  *sql.DB
	cert   audittest.Cert
	ts     *httptest.Server
	mu     sync.Mutex
	posts  [][]byte
	clocks []string // the Cms-Server-Time header of each request
	tap    func(call int, res *httptest.ResponseRecorder)
	before func(call int) (status int) // non-zero: answer this without reaching the Auditor
}

func newAudit(t *testing.T, main mainSide) *auditSide {
	t.Helper()
	u, admin := audittest.NewDB(t)
	a := &auditSide{key: audittest.Key(t), admin: admin, cert: audittest.NewCert(t, "auditor")}
	audittest.StoreList(t, admin, main.chain.PKI.CRL)
	aud := auditor.New(dbtest.As(t, u, "cms_auditor"), a.key, (&audittest.Clock{T: audittest.Time}).Now, main.chain.PKI.Pool)
	real := aud.Handler()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		a.mu.Lock()
		a.posts = append(a.posts, body)
		a.clocks = append(a.clocks, r.Header.Get("Cms-Server-Time"))
		call, tap, before := len(a.posts), a.tap, a.before
		a.mu.Unlock()
		if before != nil {
			if status := before(call); status != 0 {
				w.WriteHeader(status)
				return
			}
		}
		rec := httptest.NewRecorder()
		real.ServeHTTP(rec, r)
		if tap != nil {
			tap(call, rec)
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	})
	a.ts = audittest.ServeTLS(t, h, auditor.ServerTLS(a.cert.TLS, main.cert.FP))
	return a
}

func (a *auditSide) calls() int { a.mu.Lock(); defer a.mu.Unlock(); return len(a.posts) }

func (a *auditSide) set(before func(int) int, tap func(int, *httptest.ResponseRecorder)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.before, a.tap = before, tap
}

func count(t *testing.T, conn *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func send(t *testing.T, s *feed.Sender, want int) {
	t.Helper()
	n, err := s.Send(context.Background())
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if n != want {
		t.Fatalf("Send stored %d receipts, want %d", n, want)
	}
}

// sendFails expects Send to stop with an error, having stored the receipts in want.
func sendFails(t *testing.T, s *feed.Sender, m mainSide, want ...int64) {
	t.Helper()
	n, err := s.Send(context.Background())
	if err == nil {
		t.Fatal("Send returned no error")
	}
	if got := m.receipted(t); n != len(want) || !slices.Equal(got, want) {
		t.Fatalf("Send stored %d, receipts for %v; want %v (%v)", n, got, want, err)
	}
}

func TestSend_EveryBlockInOrderAndKeepsItsReceipt_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "", "9/2026", "318/2026")
	a := newAudit(t, m)
	s := m.sender(t, a.ts.URL, a.cert, a.key.Public())
	const all = audittest.Preamble + 4
	send(t, s, all)

	rows, err := m.admin.Query(`SELECT b.n, b.envelope, b.case_ref, b.case_seq, r.alg, r.code, r.received_at, r.sig, r.late
		FROM ledger_blocks b JOIN receipts r ON r.n = b.n ORDER BY b.n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var r ledger.Receipt
		var env, code []byte
		var caseRef sql.NullString
		var seq sql.NullInt64
		if err := rows.Scan(&r.N, &env, &caseRef, &seq, &r.Alg, &code, &r.Time, &r.Sig, &r.Late); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.posts[i], env) {
			t.Fatalf("request %d was not the exact envelope of block %d", i+1, i+1)
		}
		i++
		copy(r.Code[:], code)
		r.CaseRef, r.CaseSeq = caseRef.String, seq.Int64
		// The stored receipt can be checked again later (SDS §5.1 step 3).
		if err := r.Verify(a.key.Public()); err != nil {
			t.Fatalf("stored receipt %d does not verify: %v", r.N, err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if i != all || a.calls() != all || count(t, a.admin, "blocks") != all {
		t.Fatalf("receipts %d, requests %d", i, a.calls())
	}

	send(t, s, 0) // nothing left
	if a.calls() != all {
		t.Fatal("a receipted block was sent again")
	}
	m.append(t, "318/2026")
	send(t, s, 1)
}

func TestSend_StopsAtFirstFailureAndRetriesInOrder_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "318/2026", "318/2026")
	a := newAudit(t, m)
	s := m.sender(t, a.ts.URL, a.cert, a.key.Public())
	const failing = audittest.Preamble + 2 // the second case block
	a.set(func(call int) int {
		if call == failing {
			return http.StatusInternalServerError
		}
		return 0
	}, nil)
	sendFails(t, s, m, upTo(failing-1)...)
	if a.calls() != failing {
		t.Fatalf("%d requests, want %d: the next block must wait", a.calls(), failing)
	}
	a.set(nil, nil)
	send(t, s, 2)
	if !bytes.Equal(a.posts[failing], a.posts[failing-1]) {
		t.Fatal("the retry did not start with the block that failed")
	}
}

// The Auditor stored the block but its answer was lost; then the main server
// restarts. Nothing is lost and no second block is made.
func TestSend_LostAnswerAndRestart_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "318/2026")
	a := newAudit(t, m)
	a.set(nil, func(_ int, res *httptest.ResponseRecorder) {
		res.Code = http.StatusBadGateway
		res.Body.Reset()
	})
	sendFails(t, m.sender(t, a.ts.URL, a.cert, a.key.Public()), m)
	if count(t, a.admin, "blocks") != 1 {
		t.Fatal("test setup: the Auditor should hold block 1")
	}
	a.set(nil, nil)
	send(t, m.sender(t, a.ts.URL, a.cert, a.key.Public()), audittest.Preamble+2) // a new Sender: the state is in the database
	if count(t, a.admin, "blocks") != audittest.Preamble+2 {
		t.Fatal("blocks were duplicated or lost")
	}
}

func TestSend_AuditorUnreachableThenBack_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026")
	a := newAudit(t, m)
	dead := httptest.NewTLSServer(http.NotFoundHandler())
	dead.Close()
	sendFails(t, m.sender(t, dead.URL, a.cert, a.key.Public()), m)
	send(t, m.sender(t, a.ts.URL, a.cert, a.key.Public()), audittest.Preamble+1)
}

func TestSend_RefusesReceiptSignedWithAnotherKey_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "318/2026")
	a := newAudit(t, m)
	sendFails(t, m.sender(t, a.ts.URL, a.cert, &audittest.NewECDSA(t).PublicKey), m)
	if a.calls() != 1 {
		t.Fatalf("%d requests after a bad receipt, want 1", a.calls())
	}
	send(t, m.sender(t, a.ts.URL, a.cert, a.key.Public()), audittest.Preamble+2)
}

// Each receipt here carries a valid signature of the installed key, but is not
// the receipt of the block sent (or is not a receipt at all).
func TestSend_RefusesReceiptThatIsNotThisBlocks_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026")
	// The user blocks have their receipts already, so block n is the one to send.
	n := int64(audittest.Preamble + 1)
	if _, err := m.admin.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late)
		SELECT n, alg, code, now(), '\x00'::bytea, false FROM ledger_blocks WHERE n < $1`, n); err != nil {
		t.Fatal(err)
	}
	var code []byte
	if err := m.admin.QueryRow(`SELECT code FROM ledger_blocks WHERE n = $1`, n).Scan(&code); err != nil {
		t.Fatal(err)
	}
	key := audittest.NewECDSA(t)
	cert := audittest.NewCert(t, "auditor")
	var answer []byte
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(answer) }),
		auditor.ServerTLS(cert.TLS, m.cert.FP))
	s := m.sender(t, ts.URL, cert, &key.PublicKey)

	good := ledger.Receipt{N: n, Alg: "SHA-256", CaseRef: "318/2026", CaseSeq: 1, Time: audittest.Time}
	copy(good.Code[:], code)
	marshal := func(r ledger.Receipt) []byte {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, change := range map[string]func(*ledger.Receipt){
		"other n":            func(r *ledger.Receipt) { r.N++ },
		"other code":         func(r *ledger.Receipt) { r.Code[0] ^= 1 },
		"other case":         func(r *ledger.Receipt) { r.CaseRef = "319/2026" },
		"no case":            func(r *ledger.Receipt) { r.CaseRef, r.CaseSeq = "", 0 },
		"other case_seq":     func(r *ledger.Receipt) { r.CaseSeq = 2 },
		"other alg":          func(r *ledger.Receipt) { r.Alg = "SHA-1" },
		"changed after sign": nil,
	} {
		r := good
		if change != nil {
			change(&r)
			answer = marshal(sign(t, key, r))
		} else {
			r = sign(t, key, r)
			r.Late = true
			answer = marshal(r)
		}
		if _, err := s.Send(context.Background()); err == nil || len(m.receipted(t)) != audittest.Preamble {
			t.Fatalf("%s: Send = %v, receipts %v; want refused", name, err, m.receipted(t))
		}
	}
	for name, body := range map[string]string{"empty": "", "not JSON": "ok", "empty object": "{}"} {
		answer = []byte(body)
		if _, err := s.Send(context.Background()); err == nil || len(m.receipted(t)) != audittest.Preamble {
			t.Fatalf("%s: Send = %v, want refused", name, err)
		}
	}
	answer = marshal(sign(t, key, good)) // and the honest receipt is stored
	send(t, s, 1)
}

// A block changed in the main database after it was saved gets no receipt: the
// Auditor's code is over the bytes it received, not over the code column.
func TestSend_ChangedBlockGetsNoReceipt_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "318/2026")
	a := newAudit(t, m)
	tx, err := m.admin.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Only a superuser can switch the add-only triggers off; this is the attack.
	for _, q := range []string{
		`SET LOCAL session_replication_role = replica`,
		`UPDATE ledger_blocks SET envelope = convert_to(replace(convert_from(envelope, 'UTF8'), '"text":"n"', '"text":"x"'), 'UTF8')
			WHERE n = (SELECT max(n) FROM ledger_blocks)`,
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// The changed block is the last: every block before it is receipted.
	sendFails(t, m.sender(t, a.ts.URL, a.cert, a.key.Public()), m, upTo(audittest.Preamble+1)...)
}

func TestSend_VerifiesTheAuditorsCertificate_NFR_SEC_02(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026")
	a := newAudit(t, m)
	// The Sender expects another certificate with the same name.
	sendFails(t, m.sender(t, a.ts.URL, audittest.NewCert(t, "auditor"), a.key.Public()), m)
	if a.calls() != 0 {
		t.Fatal("the block was sent to a server that failed verification")
	}
	cfg := feed.ClientTLS(m.cert.TLS, a.cert.FP)
	if cfg.MinVersion != tls.VersionTLS13 {
		t.Errorf("MinVersion = %x, want TLS 1.3", cfg.MinVersion)
	}
	plain := strings.Replace(a.ts.URL, "https:", "http:", 1)
	if _, err := feed.New(m.app, plain, cfg, a.key.Public(), clock); err == nil {
		t.Error("New accepted a plain http address")
	}
}

func TestSend_TwoSendersAtOnce_FR_AUD_01(t *testing.T) {
	t.Parallel()
	m := newMain(t, "318/2026", "318/2026", "", "9/2026", "318/2026", "9/2026")
	a := newAudit(t, m)
	var wg sync.WaitGroup
	for range 2 {
		s := m.sender(t, a.ts.URL, a.cert, a.key.Public())
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Send(context.Background()); err != nil {
				t.Errorf("Send: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := m.receipted(t); !slices.Equal(got, upTo(audittest.Preamble+6)) {
		t.Fatalf("receipts %v", got)
	}
	if count(t, a.admin, "blocks") != audittest.Preamble+6 || count(t, a.admin, "receipts") != audittest.Preamble+6 {
		t.Fatal("the Auditor's copy is wrong")
	}
}

// The Sender sends its own clock with each block, and keeps the Auditor's late
// mark with the receipt (SDS §3.6 check 6).
func TestSend_SendsTheMainServersClock_FR_AUD_11(t *testing.T) {
	t.Parallel()
	ist := time.FixedZone("IST", 5*3600+1800) // sent in UTC whatever the zone of the clock
	for name, v := range map[string]struct {
		drift  time.Duration
		header string
		late   bool
	}{
		"right":        {0, "2026-12-15T09:00:00Z", false},
		"two min fast": {2 * time.Minute, "2026-12-15T09:02:00Z", true},
	} {
		m := newMain(t, "318/2026")
		a := newAudit(t, m)
		s, err := feed.New(m.app, a.ts.URL, feed.ClientTLS(m.cert.TLS, a.cert.FP), a.key.Public(),
			func() time.Time { return audittest.Time.Add(v.drift).In(ist) })
		if err != nil {
			t.Fatal(err)
		}
		send(t, s, audittest.Preamble+1)
		if got := a.clocks[len(a.clocks)-1]; got != v.header {
			t.Errorf("%s: Cms-Server-Time = %q, want %q", name, got, v.header)
		}
		var late bool
		if err := m.admin.QueryRow(`SELECT late FROM receipts ORDER BY n DESC LIMIT 1`).Scan(&late); err != nil {
			t.Fatal(err)
		}
		if late != v.late {
			t.Errorf("%s: stored late = %v, want %v", name, late, v.late)
		}
	}
}

// The main server's program holds only the Auditor's public key: it is not even
// built with the package that holds the private one.
func TestMainServerIsNotBuiltWithTheAuditorPackage_FR_AUD_01(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("go", "list", "-deps", ".", "../../cmd/cms-server").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := strings.Fields(string(out))
	if !slices.ContainsFunc(deps, func(p string) bool { return strings.HasSuffix(p, "/internal/feed") }) {
		t.Fatal("go list did not name package feed")
	}
	for _, p := range deps {
		if strings.Contains(p, "/internal/auditor") {
			t.Errorf("the main server depends on %s", p)
		}
	}
}
