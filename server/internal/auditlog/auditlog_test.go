package auditlog_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func queueDB(t *testing.T) (super, app *sql.DB) {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	return super, dbtest.As(t, u, "cms_app")
}

var ist = time.FixedZone("IST", 5*3600+1800)

// Expected bytes are written by hand: keys sorted, no spaces (RFC 8785), time in UTC whole seconds.
const wantJSON = `{"action":"signin","ip":"10.0.0.5","result":"ok","role":"analyst","target":"","time":"2026-06-01T12:00:00Z","user_id":"u-1"}`

func event() auditlog.Event {
	return auditlog.Event{
		Time: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC), UserID: "u-1", Role: "analyst",
		IP: "10.0.0.5", Action: "signin", Target: "", Result: "ok",
	}
}

func queued(t *testing.T, app *sql.DB) []string {
	t.Helper()
	rows, err := app.Query(`SELECT event FROM audit_queue ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

func TestQueue_StoresCanonicalJSON_FR_LOG_01(t *testing.T) {
	_, app := queueDB(t)
	if err := auditlog.Queue(context.Background(), app, event()); err != nil {
		t.Fatal(err)
	}
	got := queued(t, app)
	if len(got) != 1 || got[0] != wantJSON {
		t.Fatalf("queued %q\nwant   %q", got, wantJSON)
	}
}

func TestQueue_TimeStoredAsUTC_FR_LOG_01(t *testing.T) {
	_, app := queueDB(t)
	e := event()
	e.Time = time.Date(2026, 6, 1, 17, 30, 0, 999, ist) // 12:00:00 UTC
	if err := auditlog.Queue(context.Background(), app, e); err != nil {
		t.Fatal(err)
	}
	if got := queued(t, app); len(got) != 1 || got[0] != wantJSON {
		t.Fatalf("queued %q\nwant   %q", got, wantJSON)
	}
}

func TestQueue_WorksInsideTransaction_FR_LOG_01(t *testing.T) {
	_, app := queueDB(t)
	ctx := context.Background()
	tx, err := app.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := auditlog.Queue(ctx, tx, event()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := queued(t, app); len(got) != 0 {
		t.Fatalf("rolled-back event is queued: %q", got)
	}
}

func TestQueue_EmptyActionOrResultRefused_FR_LOG_01(t *testing.T) {
	_, app := queueDB(t)
	for name, mod := range map[string]func(*auditlog.Event){
		"empty action": func(e *auditlog.Event) { e.Action = "" },
		"empty result": func(e *auditlog.Event) { e.Result = "" },
	} {
		e := event()
		mod(&e)
		if err := auditlog.Queue(context.Background(), app, e); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := queued(t, app); len(got) != 0 {
		t.Fatalf("refused events were queued: %q", got)
	}
}

func TestQueue_TableRights_FR_LOG_01(t *testing.T) {
	super, _ := queueDB(t)
	cases := []struct {
		role, priv string
		want       bool
	}{
		{"cms_app", "SELECT", true}, {"cms_app", "INSERT", true}, {"cms_app", "DELETE", true},
		{"cms_app", "UPDATE", false},
		{"cms_auditor_ro", "SELECT", true}, {"cms_auditor_ro", "INSERT", false},
		{"cms_auditor_ro", "UPDATE", false}, {"cms_auditor_ro", "DELETE", false},
		{"cms_backup", "SELECT", true}, {"cms_backup", "INSERT", false},
	}
	for _, c := range cases {
		var got bool
		if err := super.QueryRow(`SELECT has_table_privilege($1, 'audit_queue', $2)`, c.role, c.priv).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s %s = %v, want %v", c.role, c.priv, got, c.want)
		}
	}
	var public int
	if err := super.QueryRow(`SELECT count(*) FROM pg_class c, aclexplode(c.relacl) a
		WHERE c.relname = 'audit_queue' AND a.grantee = 0`).Scan(&public); err != nil {
		t.Fatal(err)
	}
	if public != 0 {
		t.Errorf("PUBLIC holds %d rights on audit_queue", public)
	}
}
