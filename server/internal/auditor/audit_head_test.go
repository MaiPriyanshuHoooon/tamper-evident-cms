package auditor_test

// The kept heads of the audit log (FR-LOG-01). A head is written only with the batch it ends, so that a full
// check that runs while entries arrive cannot put an older head in front of a newer one.

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// holdLock takes the advisory lock in a session of its own and returns the release of it.
func holdLock(t *testing.T, admin *sql.DB, key int) (release func()) {
	t.Helper()
	ctx := context.Background()
	conn, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return func() {
		if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, key); err != nil {
			t.Fatal(err)
		}
	}
}

// waitFor waits until query gives true, or done is closed, when it gives false.
func waitFor(t *testing.T, admin *sql.DB, done <-chan struct{}, query string) bool {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		select {
		case <-done:
			return false
		default:
		}
		var yes bool
		if err := admin.QueryRow(query).Scan(&yes); err != nil {
			t.Fatal(err)
		}
		if yes {
			return true
		}
	}
	t.Fatalf("never true: %s", query)
	return false
}

func TestCheck_EntriesThatArriveWhileItRunsMakeNoDifference_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	l := linkTo(t, s.aud)
	l.stored(t, wire(1, "u-1", "ok"), wire(2, "u-2", "ok"))
	// A head that a check writes waits, before its row gets a number, until the test lets it go. A check is told
	// from a batch by the isolation of its transaction.
	if _, err := s.admin.Exec(`CREATE FUNCTION pause_head() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF current_setting('transaction_isolation') = 'repeatable read' THEN PERFORM pg_advisory_xact_lock(4242); END IF;
			RETURN NULL;
		END $$;
		CREATE TRIGGER pause_head BEFORE INSERT ON audit_heads FOR EACH STATEMENT EXECUTE FUNCTION pause_head()`); err != nil {
		t.Fatal(err)
	}
	release := holdLock(t, s.admin, 4242)
	done := make(chan struct{})
	var res auditor.Result
	var err error
	go func() {
		defer close(done)
		res, err = s.aud.Check(context.Background(), s.ro)
	}()
	// Until the check waits with its head, or has finished without writing one.
	waitFor(t, s.admin, done, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_database d ON d.oid = l.database
		WHERE d.datname = current_database() AND l.locktype = 'advisory' AND l.objid = 4242 AND NOT l.granted)`)
	l.stored(t, wire(3, "u-3", "ok"))
	s.ownEntry(t) // the Auditor writes entries of its own too, and counts on from the newest head
	release()
	<-done
	if err != nil || len(res.Differences) != 0 {
		t.Fatalf("the check that ran meanwhile: %v %+v", err, res.Differences)
	}

	s.ownEntry(t)
	l.stored(t, wire(4, "u-4", "ok"))
	s.ownEntry(t)
	if res := s.check(t); len(res.Differences) != 0 {
		t.Fatalf("a quiet check of an honest log: %+v", res.Differences)
	}
	if got := s.alerts(t); len(got) != 0 {
		t.Fatalf("alerts for an honest log: %+v", got)
	}
	s.wantHeld(t)
	if got := auditLog(t, s.aud); len(got) != 7 {
		t.Fatalf("%d entries, want 4 of the main server and 3 of the Auditor's own: %+v", len(got), got)
	}
}

// ownEntry makes the Auditor write an entry of its own: a call without a certificate on the officers' address.
func (s *site) ownEntry(t *testing.T) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.aud.Officers().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/releases/1%2F2026", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a call without a certificate: %d, want 403", rec.Code)
	}
}

func TestCheck_ALogChangedBetweenTwoBatchesIsFound_FR_LOG_01(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"changed":        `UPDATE audit_log SET user_id = 'u-9' WHERE user_id = 'u-1'`,
		"newest removed": `DELETE FROM audit_log WHERE user_id = 'u-2'`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			l := linkTo(t, s.aud)
			l.stored(t, wire(1, "u-1", "ok"), wire(2, "u-2", "ok"))
			asReplica(t, s.admin, func(tx *sql.Tx) {
				if _, err := tx.Exec(change); err != nil {
					t.Fatalf("tamper: %v", err)
				}
			})
			l.stored(t, wire(3, "u-3", "ok"))
			if res := s.check(t); !inTable(res, "audit_log") {
				t.Fatalf("not found: %+v", res.Differences)
			}
		})
	}
}
