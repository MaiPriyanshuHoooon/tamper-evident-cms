package auditor_test

// F6.4 (FR-AUD-02, NFR-PERF-02, SDS §5.3): the full check of chain, Merkle root,
// signatures, case tables and the Auditor's copy, and the signed checkpoint.
//
// Interface, on top of compare_test.go:
//
//	(*Auditor).Check(ctx, main *sql.DB) (Result, error)
//	  The full check. An error means it could not finish. It signs and stores one
//	  checkpoint of the Auditor's own copy, also when the main server differs (SDS
//	  §5.3 step 7). No checkpoint is signed when the Auditor's own copy fails: its
//	  differences have Table "auditor_copy".
//	(*Auditor).Checkpoints(ctx) ([]Checkpoint, error), oldest first.
//	Checkpoint{Size int64; Root [32]byte; Time time.Time; Sig []byte}
//	  Sig is ECDSA P-256 over SHA-256 of the canonical JSON of
//	  {"alg":"SHA-256","root":<hex>,"size":<n>,"time":<UTC, whole seconds>}.
//	Auditor database, add-only: checkpoints.
//	A comparison that finds a new difference runs the full check before it returns.

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// rfcRoot is RFC 6962 §2.1, written here so that the checkpoint is not compared
// with the code that made it.
func rfcRoot(leaves [][32]byte) [32]byte {
	if len(leaves) == 1 {
		return sha256.Sum256(append([]byte{0}, leaves[0][:]...))
	}
	k := 1
	for k*2 < len(leaves) {
		k *= 2
	}
	l, r := rfcRoot(leaves[:k]), rfcRoot(leaves[k:])
	return sha256.Sum256(append(append([]byte{1}, l[:]...), r[:]...))
}

func codes(blocks []ledger.Block) [][32]byte {
	out := make([][32]byte, len(blocks))
	for i, b := range blocks {
		out[i] = b.Code
	}
	return out
}

func (s *site) check(t *testing.T) auditor.Result {
	t.Helper()
	res, err := s.aud.Check(context.Background(), s.ro)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return res
}

func (s *site) checkpoints(t *testing.T) []auditor.Checkpoint {
	t.Helper()
	got, err := s.aud.Checkpoints(context.Background())
	if err != nil {
		t.Fatalf("Checkpoints: %v", err)
	}
	return got
}

// wantCheckpoint checks size, root, time and signature of one checkpoint against
// the blocks it must cover.
func (s *site) wantCheckpoint(t *testing.T, got auditor.Checkpoint, blocks []ledger.Block) {
	t.Helper()
	root := rfcRoot(codes(blocks))
	if got.Size != int64(len(blocks)) || got.Root != root {
		t.Fatalf("checkpoint = %d blocks, root %x; want %d, %x", got.Size, got.Root, len(blocks), root)
	}
	if d := got.Time.Sub(s.clk.Now()); d > time.Second || d < -time.Second {
		t.Fatalf("checkpoint time = %s, want the Auditor's clock %s", got.Time, s.clk.Now())
	}
	signed := fmt.Sprintf(`{"alg":"SHA-256","root":"%s","size":%d,"time":"%s"}`,
		hex.EncodeToString(root[:]), len(blocks), got.Time.UTC().Format("2006-01-02T15:04:05Z"))
	sum := sha256.Sum256([]byte(signed))
	if !ecdsa.VerifyASN1(s.key.Public(), sum[:], got.Sig) {
		t.Fatalf("checkpoint signature is not the Auditor's over %s", signed)
	}
}

func TestCheck_HonestMainMatchesAndSignsACheckpoint_FR_AUD_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	before := mainDump(t, s)
	res := s.check(t)
	if len(res.Differences) != 0 || res.Waiting != 0 || res.Blocks != int64(len(s.c.Blocks)) {
		t.Fatalf("Check = %+v, want a match of %d blocks", res, len(s.c.Blocks))
	}
	cps := s.checkpoints(t)
	if len(cps) != 1 {
		t.Fatalf("%d checkpoints, want 1", len(cps))
	}
	s.wantCheckpoint(t, cps[0], s.c.Blocks)
	want := rfcRoot(codes(s.c.Blocks))
	var rootMain, rootAuditor []byte
	var result string
	var blocks int
	if err := s.admin.QueryRow(`SELECT blocks, root_main, root_auditor, result FROM checks WHERE kind = 'full'`).
		Scan(&blocks, &rootMain, &rootAuditor, &result); err != nil {
		t.Fatalf("the check is not stored: %v", err)
	}
	if blocks != len(s.c.Blocks) || string(rootMain) != string(want[:]) || string(rootAuditor) != string(want[:]) || result != "match" {
		t.Fatalf("stored check = %d blocks, %x, %x, %q", blocks, rootMain, rootAuditor, result)
	}
	if len(s.alerts(t)) != 0 {
		t.Fatal("an honest check raised an alert")
	}
	if got := mainDump(t, s); fmt.Sprint(got) != fmt.Sprint(before) {
		t.Fatal("the check changed the main database")
	}
}

func TestCheck_EachCheckpointFollowsTheOneBefore_FR_AUD_02(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	ordinary(s.c)
	s.loadMain(t)
	first := len(s.c.Blocks) - 3
	s.deliverFirst(t, first)
	if res := s.check(t); len(res.Differences) != 0 || res.Waiting != 3 {
		t.Fatalf("Check = %+v, want a match with 3 waiting", res)
	}
	s.clk.advance(time.Hour)
	s.clock.T = audittest.Time
	s.deliverFirst(t, len(s.c.Blocks))
	s.check(t)
	cps := s.checkpoints(t)
	if len(cps) != 2 {
		t.Fatalf("%d checkpoints, want 2", len(cps))
	}
	if cps[1].Size != int64(len(s.c.Blocks)) || cps[0].Size != int64(first) {
		t.Fatalf("sizes %d, %d", cps[0].Size, cps[1].Size)
	}
	s.wantCheckpoint(t, cps[1], s.c.Blocks)
	if cps[0].Root != rfcRoot(codes(s.c.Blocks[:first])) {
		t.Fatal("the later ledger does not start with the earlier checkpoint")
	}
	for _, q := range []string{`UPDATE checkpoints SET size = 1`, `DELETE FROM checkpoints`, `TRUNCATE checkpoints`} {
		for name, conn := range map[string]*sql.DB{"superuser": s.admin, "cms_auditor": s.svc} {
			if _, err := conn.Exec(q); err == nil {
				t.Errorf("%s as %s succeeded: the table is add-only", q, name)
			}
		}
	}
}

// FR-AUD-02 names a tampered table, block and signature. The checkpoint is of the
// Auditor's own copy, so a changed main server does not stop it (gap S-18).
func TestCheck_TamperedTableBlockAndSignature_FR_AUD_02(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]struct {
		table  string
		tamper func(t *testing.T, s *site)
	}{
		"table": {"items", func(t *testing.T, s *site) {
			s.tamper(t, `UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, caseA)
		}},
		"block": {"ledger_blocks", func(t *testing.T, s *site) {
			b := s.c.Blocks[midBlock]
			s.writeEnvelope(t, b.N, resigned(t, b, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) }))
		}},
		"signature": {"ledger_blocks", func(t *testing.T, s *site) {
			b := s.c.Blocks[midBlock]
			s.writeEnvelope(t, b.N, resigned(t, b, func(e *ledger.Envelope) {
				e.Signatures = []ledger.Signature{s.pki.Sign(audittest.TL.Cert, e.Signatures[0].By, e.Content)}
			}))
		}},
		"signature of a waiting block": {"ledger_blocks", func(t *testing.T, s *site) {
			signed := s.c.DSC(audittest.LM, caseB, "case.accepted", audittest.AcceptData())
			signed.Signatures[0].Sig = s.c.DSC(audittest.LM, caseB, "case.accepted", audittest.AcceptData()).Signatures[0].Sig
			insertMainBlock(t, replica{s, t}, s.c.Make(signed))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			v.tamper(t, s)
			if res := s.check(t); !inTable(res, v.table) {
				t.Fatalf("Check = %+v, want a difference in %s", res.Differences, v.table)
			}
			if len(ofKind(s.alerts(t), auditor.AlertMismatch)) != 1 {
				t.Fatalf("alerts = %+v, want one mismatch", s.alerts(t))
			}
			var result string
			if err := s.admin.QueryRow(`SELECT result FROM checks WHERE kind = 'full'`).Scan(&result); err != nil || result != "mismatch" {
				t.Fatalf("stored result = %q (%v), want mismatch", result, err)
			}
			cps := s.checkpoints(t)
			if len(cps) != 1 {
				t.Fatalf("%d checkpoints, want 1: the Auditor's own copy is sound", len(cps))
			}
			s.wantCheckpoint(t, cps[0], s.c.Blocks)
			// The same difference found again raises no second alert.
			s.clk.advance(time.Hour)
			s.check(t)
			if n := len(s.alerts(t)); n != 1 {
				t.Fatalf("%d alerts, want 1", n)
			}
		})
	}
}

// The Auditor's own copy is checked against its chain and its last checkpoint.
// When it fails, nothing new is signed.
func TestCheck_AuditorsOwnCopyChangedGivesNoCheckpoint_FR_AUD_02(t *testing.T) {
	t.Parallel()
	for name, tamper := range map[string]func(t *testing.T, s *site){
		"one block changed": func(t *testing.T, s *site) {
			b := s.c.Blocks[midBlock]
			later := resigned(t, b, func(e *ledger.Envelope) { e.SavedAt = e.SavedAt.Add(time.Second) })
			asReplica(t, s.admin, func(tx *sql.Tx) {
				if _, err := tx.Exec(`UPDATE blocks SET envelope = $2, code = $3 WHERE n = $1`, b.N, later.Envelope, later.Code[:]); err != nil {
					t.Fatal(err)
				}
			})
		},
		"last block removed": func(t *testing.T, s *site) {
			asReplica(t, s.admin, func(tx *sql.Tx) {
				for _, table := range []string{"receipts", "blocks"} {
					if _, err := tx.Exec(`DELETE FROM `+table+` WHERE n = $1`, len(s.c.Blocks)); err != nil {
						t.Fatal(err)
					}
				}
			})
		},
		// Both copies rewritten so that each chain is sound: only the signed
		// checkpoint can tell.
		"both copies rewritten alike": func(t *testing.T, s *site) {
			prev := s.c.Blocks[midBlock-1].Code
			for _, b := range s.c.Blocks[midBlock:] {
				forged := resigned(t, b, func(e *ledger.Envelope) {
					e.Prev = prev
					if b.N == midBlock+1 {
						e.SavedAt = e.SavedAt.Add(time.Second)
					}
				})
				prev = forged.Code
				s.writeEnvelope(t, b.N, forged)
				asReplica(t, s.admin, func(tx *sql.Tx) {
					if _, err := tx.Exec(`UPDATE blocks SET envelope = $2, code = $3 WHERE n = $1`, b.N, forged.Envelope, forged.Code[:]); err != nil {
						t.Fatal(err)
					}
				})
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.check(t)
			tamper(t, s)
			s.clk.advance(time.Hour)
			res, err := s.aud.Check(context.Background(), s.ro)
			if err != nil {
				t.Fatalf("Check: %v (a failed own copy is a finding)", err)
			}
			if !inTable(res, "auditor_copy") {
				t.Fatalf("Check = %+v, want a difference in auditor_copy", res.Differences)
			}
			if n := len(s.checkpoints(t)); n != 1 {
				t.Fatalf("%d checkpoints, want only the one from before", n)
			}
			if len(ofKind(s.alerts(t), auditor.AlertMismatch)) == 0 {
				t.Fatal("no alert")
			}
		})
	}
}

func TestCheck_MainDatabaseUnreachableIsAnError_FR_AUD_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	gone := dbtest.As(t, dbtest.WithDatabase(t, s.murl, "cms_no_such_database"), "cms_auditor_ro")
	if res, err := s.aud.Check(context.Background(), gone); err == nil {
		t.Fatalf("Check = %+v, nil; want an error", res)
	}
	var matches int
	if err := s.admin.QueryRow(`SELECT count(*) FROM checks WHERE result = 'match'`).Scan(&matches); err != nil || matches != 0 {
		t.Fatalf("stored matches = %d (%v), want 0", matches, err)
	}
}

// SDS §5.3: a difference found by the 30-second comparison starts the full check.
func TestCompare_ADifferenceStartsTheFullCheck_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	full := func() int { return s.countRows(t, `checks WHERE kind = 'full'`) }
	s.clean(t)
	if full() != 0 {
		t.Fatal("a matching comparison ran the full check")
	}
	s.tamper(t, `UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, caseA)
	s.compare(t)
	if full() != 1 {
		t.Fatalf("%d full checks after a difference, want 1", full())
	}
	s.clk.advance(30 * time.Second)
	s.compare(t)
	if full() != 1 || len(s.alerts(t)) != 1 {
		t.Fatalf("%d full checks and %d alerts for one incident, want 1 and 1", full(), len(s.alerts(t)))
	}
}

func TestWatch_RunsTheFullCheckEveryHour_FR_AUD_02(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	until := watch(t, s, s.ro)
	until("the first full check", func() bool { return len(s.checkpoints(t)) == 1 })
	s.clk.advance(time.Hour)
	until("the next one", func() bool { return len(s.checkpoints(t)) == 2 })
}

// bigSite is a ledger of at least n blocks of whole cases, nearly all signed. The
// Auditor's copy is written directly, with its receipts: Receive is not measured.
func bigSite(t *testing.T, n int) *site {
	t.Helper()
	path, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	s := newUnloadedSite(t)
	s.key = key
	s.aud = auditor.New(s.svc, key, s.clk.Now, s.pki.Pool)
	for i := 1; len(s.c.Blocks) < n; i++ {
		s.c.Case(fmt.Sprintf("%d/2026", i), audittest.Released)
	}
	s.loadMain(t)
	tx, err := s.admin.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, b := range s.c.Blocks {
		r := ledger.Receipt{N: b.N, Code: b.Code, Alg: b.Alg, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq, Time: audittest.Time}
		signed, err := r.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(signed)
		sig, err := ecdsa.SignASN1(rand.Reader, private, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		var ref, seq any
		if b.CaseRef != "" {
			ref, seq = b.CaseRef, b.CaseSeq
		}
		if _, err := tx.Exec(`INSERT INTO blocks (n, case_ref, case_seq, alg, code, envelope, received_at, action_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, b.N, ref, seq, b.Alg, b.Code[:], b.Envelope, r.Time, b.ActionID); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO receipts (n, alg, code, received_at, late, sig) VALUES ($1, $2, $3, $4, false, $5)`,
			b.N, b.Alg, b.Code[:], r.Time, sig); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return s
}

// NFR-PERF-02: 100,000 blocks in under 5 minutes. A normal run takes a small
// ledger; CMS_PERF_BLOCKS=100000 takes the full one:
//
//	CMS_PERF_BLOCKS=100000 go test -count=1 -timeout 60m -run NFR_PERF_02 -v ./internal/auditor/
func TestCheck_100000BlocksInUnder5Minutes_NFR_PERF_02(t *testing.T) {
	n := 300
	if v := os.Getenv("CMS_PERF_BLOCKS"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil {
			t.Fatalf("CMS_PERF_BLOCKS: %v", err)
		}
	}
	start := time.Now()
	s := bigSite(t, n)
	t.Logf("set up %d blocks (signing, inserting, rebuilding the tables) in %s", len(s.c.Blocks), time.Since(start))
	start = time.Now()
	res := s.check(t)
	took := time.Since(start)
	t.Logf("full check of %d blocks: %s", len(s.c.Blocks), took)
	if len(res.Differences) != 0 || res.Blocks != int64(len(s.c.Blocks)) {
		t.Fatalf("Check = %d blocks, %d differences", res.Blocks, len(res.Differences))
	}
	if took >= 5*time.Minute {
		t.Fatalf("full check took %s, want under 5 minutes", took)
	}
	s.wantCheckpoint(t, s.checkpoints(t)[0], s.c.Blocks)
}
