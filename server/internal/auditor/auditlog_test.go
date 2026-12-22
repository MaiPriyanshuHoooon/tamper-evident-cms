package auditor_test

// The audit log on the Auditor server (FR-LOG-01, FR-ADM-02, SDS §2.5, §11). The main server is not trusted:
// what it sends is stored once, is never changed, and a missing or reused number is an alert.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	POST /events (only the main server's certificate): {"events":[{"no": 1, "event": {action, ip, result, role,
//	    target, time, user_id}}]}, the object being the one that auditlog.Queue writes. 204 once all are stored;
//	    400 for a body that is not that, and then nothing is stored.
//	type AuditEntry struct { No int64; Received time.Time; auditlog.Event }
//	func (a *Auditor) AuditLog(ctx) ([]AuditEntry, error)  // in the order received
//	AlertAuditLog = "audit_log", with Alert.Reason saying what is wrong
//	a table audit_log in the Auditor's database (SDS §2.5), with a column event_no of its own key and the columns
//	    time, user_id, role, ip, action, target, result; add-only
//	Check(ctx, main) also verifies the audit log: a changed, removed or added row is a Difference with Table
//	    "audit_log".

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// wire is one entry as the main server sends it.
func wire(no int, user, result string) map[string]any {
	return map[string]any{"no": no, "event": map[string]any{
		"action": "comment.added", "ip": "10.0.0.5", "result": result, "role": "analyst",
		"target": fmt.Sprintf("%d/2026", no), "time": "2026-12-15T08:59:00Z", "user_id": user}}
}

type logLink struct {
	url    string
	client *http.Client
}

// linkTo serves a over TLS and returns the main server's side of it.
func linkTo(t *testing.T, a *auditor.Auditor) logLink {
	t.Helper()
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, a.Handler(), auditor.ServerTLS(server.TLS, main.FP))
	h := httpEnv{server: server, main: main}
	return logLink{ts.URL, h.client(t, 0, main.TLS)}
}

func (l logLink) post(t *testing.T, events ...map[string]any) int {
	t.Helper()
	body, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		t.Fatal(err)
	}
	status, _ := do(t, l.client, "POST", l.url+"/events", body)
	return status
}

func (l logLink) stored(t *testing.T, events ...map[string]any) {
	t.Helper()
	if status := l.post(t, events...); status != http.StatusNoContent {
		t.Fatalf("POST /events = %d, want 204", status)
	}
}

func auditLog(t *testing.T, a *auditor.Auditor) []auditor.AuditEntry {
	t.Helper()
	got, err := a.AuditLog(context.Background())
	if err != nil {
		t.Fatalf("AuditLog: %v", err)
	}
	return got
}

func TestPostEvents_StoresEveryFieldAndTheAuditorsOwnTime_FR_LOG_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	clk := &fakeClock{t: audittest.Time}
	a := auditor.New(e.svc, e.key, clk.Now, e.pki.Pool)
	l := linkTo(t, a)
	l.stored(t, wire(1, "u-an", "ok"))
	clk.advance(48 * time.Hour)
	l.stored(t, wire(2, "u-sa", "refused:role"))                       // an old time in the entry does not hide when it came
	got := auditLog(t, auditor.New(e.svc, e.key, clk.Now, e.pki.Pool)) // after a restart
	if len(got) != 2 {
		t.Fatalf("%d entries, want 2", len(got))
	}
	for i, want := range []struct {
		user, result, target string
		received             time.Time
	}{{"u-an", "ok", "1/2026", audittest.Time}, {"u-sa", "refused:role", "2/2026", audittest.Time.Add(48 * time.Hour)}} {
		g := got[i]
		if g.No != int64(i+1) || g.UserID != want.user || g.Result != want.result || g.Target != want.target ||
			g.Role != "analyst" || g.IP != "10.0.0.5" || g.Action != "comment.added" ||
			!g.Time.Equal(time.Date(2026, 12, 15, 8, 59, 0, 0, time.UTC)) || g.Received.Sub(want.received).Abs() > time.Second {
			t.Errorf("entry %d = %+v", i, g)
		}
	}
}

func TestPostEvents_TheSameEntriesAgainAreStoredOnce_FR_LOG_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	l := linkTo(t, e.a)
	l.stored(t, wire(1, "u-an", "ok"), wire(2, "u-an", "ok"))
	l.stored(t, wire(1, "u-an", "ok"), wire(2, "u-an", "ok"))
	l.stored(t, wire(2, "u-an", "ok"), wire(3, "u-an", "ok"))
	if got := auditLog(t, e.a); len(got) != 3 {
		t.Fatalf("%d entries, want 3: %+v", len(got), got)
	}
	if n := count(t, e.admin, `alerts WHERE kind = 'audit_log'`); n != 0 {
		t.Fatalf("%d alerts for entries sent again", n)
	}
}

// A main database put back, or a main server that writes another entry under a used number: both are kept.
func TestPostEvents_ANumberUsedAgainWithOtherContentIsKeptAndAlerted_FR_LOG_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	l := linkTo(t, e.a)
	l.stored(t, wire(1, "u-an", "ok"), wire(2, "u-an", "refused:role"))
	l.stored(t, wire(2, "u-an", "ok"))
	got := auditLog(t, e.a)
	if len(got) != 3 || got[1].Result != "refused:role" || got[2].Result != "ok" {
		t.Fatalf("entries %+v, want the first one kept and the other one added", got)
	}
	l.stored(t, wire(2, "u-an", "ok")) // the same again raises nothing more
	alerts, err := e.a.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ofKind(alerts, auditor.AlertAuditLog); len(got) != 1 || got[0].Reason == "" {
		t.Fatalf("alerts %+v, want one with its reason", alerts)
	}
}

func TestPostEvents_AMissingNumberIsAlertedOnce_FR_LOG_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	l := linkTo(t, e.a)
	l.stored(t, wire(1, "u-an", "ok"), wire(2, "u-an", "ok"))
	l.stored(t, wire(4, "u-an", "ok"))
	l.stored(t, wire(4, "u-an", "ok"))
	l.stored(t, wire(5, "u-an", "ok"))
	alerts, err := e.a.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := ofKind(alerts, auditor.AlertAuditLog)
	if len(got) != 1 || !strings.Contains(got[0].Reason, "3") {
		t.Fatalf("alerts %+v, want one that names the missing entry 3", alerts)
	}
	if n := len(auditLog(t, e.a)); n != 4 {
		t.Fatalf("%d entries, want 4", n)
	}
}

func TestPostEvents_RefusesWhatIsNoEntryAndStoresNothing_FR_LOG_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	l := linkTo(t, e.a)
	without := func(field string) map[string]any {
		v := wire(2, "u-an", "ok")
		delete(v["event"].(map[string]any), field)
		return v
	}
	extra := wire(2, "u-an", "ok")
	extra["event"].(map[string]any)["password"] = "x"
	badTime := wire(2, "u-an", "ok")
	badTime["event"].(map[string]any)["time"] = "yesterday"
	for name, second := range map[string]map[string]any{
		"no action": without("action"), "no result": without("result"), "no time": without("time"),
		"a field of its own": extra, "a time that is none": badTime,
		"no number": {"event": wire(2, "u-an", "ok")["event"]}, "number zero": {"no": 0, "event": wire(2, "u-an", "ok")["event"]},
		"no event": {"no": 2}, "an event that is text": {"no": 2, "event": "text"},
	} {
		if status := l.post(t, wire(1, "u-an", "ok"), second); status != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", name, status)
		}
	}
	if status, _ := do(t, l.client, "POST", l.url+"/events", []byte("not JSON")); status != http.StatusBadRequest {
		t.Errorf("not JSON: %d, want 400", status)
	}
	if got := auditLog(t, e.a); len(got) != 0 {
		t.Fatalf("stored %+v", got)
	}
}

func TestPostEvents_OnlyTheMainServer_FR_LOG_01(t *testing.T) {
	t.Parallel()
	h := newHTTPEnv(t)
	body, err := json.Marshal(map[string]any{"events": []any{wire(1, "u-an", "ok")}})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := h.client(t, 0, audittest.NewCert(t, "main").TLS).Post(h.ts.URL+"/events", "application/json", strings.NewReader(string(body))); err == nil {
		res.Body.Close()
		t.Errorf("another certificate: %d", res.StatusCode)
	}
	if status, _ := do(t, h.client(t, 0, h.main.TLS), "POST", h.ts.URL+"/events", body); status != http.StatusNoContent {
		t.Fatalf("the main server: %d, want 204", status)
	}
	if n := len(auditLog(t, h.a)); n != 1 {
		t.Fatalf("%d entries, want 1", n)
	}
}

func TestAuditLogDatabase_IsAddOnly_FR_LOG_01(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	linkTo(t, e.a).stored(t, wire(1, "u-an", "refused:role"))
	for _, priv := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var has bool
		if err := e.admin.QueryRow(`SELECT has_table_privilege('cms_auditor', 'audit_log', $1)`, priv).Scan(&has); err != nil {
			t.Fatal(err)
		}
		if has {
			t.Errorf("cms_auditor has %s on audit_log", priv)
		}
	}
	// Refused even for the superuser, by the trigger.
	for _, q := range []string{`UPDATE audit_log SET result = 'ok'`, `DELETE FROM audit_log`, `TRUNCATE audit_log`} {
		if _, err := e.admin.Exec(q); err == nil {
			t.Errorf("%s was allowed", q)
		}
	}
}

// Somebody with the Auditor's database owner changes the log with the triggers off: the next full check says so.
func TestCheck_AChangedRemovedOrAddedAuditEntryIsFound_FR_LOG_01(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"changed":        `UPDATE audit_log SET result = 'ok' WHERE user_id = 'u-2'`,
		"user changed":   `UPDATE audit_log SET user_id = 'u-9' WHERE user_id = 'u-2'`,
		"time changed":   `UPDATE audit_log SET time = time - interval '1 hour' WHERE user_id = 'u-2'`,
		"removed":        `DELETE FROM audit_log WHERE user_id = 'u-2'`,
		"newest removed": `DELETE FROM audit_log WHERE user_id = 'u-3'`,
		"all removed":    `DELETE FROM audit_log`,
		"added": `INSERT INTO audit_log OVERRIDING SYSTEM VALUE SELECT (jsonb_populate_record(a, '{"event_no": 100000, "user_id": "u-9"}')).*
			FROM audit_log a WHERE user_id = 'u-2'`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			l := linkTo(t, s.aud)
			l.stored(t, wire(1, "u-1", "ok"), wire(2, "u-2", "refused:role"))
			l.stored(t, wire(3, "u-3", "ok"))
			if res := s.check(t); len(res.Differences) != 0 {
				t.Fatalf("an honest log: %+v", res.Differences)
			}
			asReplica(t, s.admin, func(tx *sql.Tx) {
				if _, err := tx.Exec(change); err != nil {
					t.Fatalf("tamper: %v", err)
				}
			})
			if res := s.check(t); !inTable(res, "audit_log") {
				t.Fatalf("not found: %+v", res.Differences)
			}
			if len(ofKind(s.alerts(t), auditor.AlertMismatch)) == 0 {
				t.Fatal("no alert")
			}
		})
	}
}

// FR-ADM-02: the log is on the Auditor server. No account of the main server or of an administrator of it
// connects to that database, and the link between the servers gives nothing of the log back.
func TestAuditLogDatabase_NoAccountOfTheMainServerReadsIt_FR_ADM_02(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var tables int
	if err := e.admin.QueryRow(`SELECT count(*) FROM pg_class WHERE relname = 'audit_log' AND relkind IN ('r', 'p')`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 1 {
		t.Fatal("the Auditor's database has no table audit_log")
	}
	rows, err := e.admin.Query(`SELECT rolname FROM pg_roles WHERE NOT rolsuper AND rolname <> 'cms_auditor' AND rolname <> 'cms_owner'
		AND (rolname IN ('cms_app', 'cms_auditor_ro', 'cms_backup', 'cms_emergency') OR rolname LIKE 'cms\_admin\_%')
		AND (has_database_privilege(rolname, current_database(), 'CONNECT') OR has_table_privilege(rolname, 'audit_log', 'SELECT,INSERT'))`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		t.Errorf("%s can reach the audit log", name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestEvents_TheLinkGivesTheLogToNobody_FR_ADM_02(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	l := linkTo(t, e.a)
	l.stored(t, wire(1, "u-sa-secret-marker", "refused:role"))
	for _, path := range []string{"/events", "/events?user=u-sa", "/audit-log", "/audit_log"} {
		status, body := do(t, l.client, "GET", l.url+path, nil)
		if status == http.StatusOK || strings.Contains(string(body), "secret-marker") {
			t.Errorf("GET %s: %d %q", path, status, body)
		}
	}
}
