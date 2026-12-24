package api_test

// M10 audit S7: the slow requests are kept small. One request for the figures is worked out at a time, and one
// request reads the appointment of its officer once.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestFigures_AreWorkedOutForOneRequestAtATime_FR_DASH_04(t *testing.T) {
	w := newWorld(t)
	w.as(uLM) // signed in before the ledger is locked
	held, err := w.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback()
	if _, err := held.Exec(`LOCK TABLE ledger_blocks IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	ask := func() <-chan *httptest.ResponseRecorder {
		out := make(chan *httptest.ResponseRecorder, 1)
		req := request(w.as(uLM), "GET", "/api/figures", "", nil)
		go func() { out <- w.serveReq(req) }()
		return out
	}
	first := ask()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waiting bool
		if err := w.super.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted
			AND relation = 'ledger_blocks'::regclass)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first request did not reach the ledger")
		}
	}
	select {
	case rec := <-ask():
		w.wantError(rec, http.StatusServiceUnavailable, "busy", "a second request for the figures")
	case <-time.After(5 * time.Second):
		t.Error("the second request waits beside the first")
	}
	if err := held.Rollback(); err != nil {
		t.Fatal(err)
	}
	for _, rec := range []*httptest.ResponseRecorder{<-first, <-ask()} {
		if rec.Code != http.StatusOK {
			t.Errorf("status %d %s", rec.Code, rec.Body)
		}
	}
}

// looks counts the look-ups of an appointment that the database is asked for.
type looks struct{ n atomic.Int32 }

func (l *looks) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.Contains(q.SQL, "SELECT EXISTS (SELECT 1 FROM ledger_blocks WHERE case_ref IS NULL") {
		l.n.Add(1)
	}
	return ctx
}

func (*looks) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestActing_OneRequestReadsTheAppointmentOnce_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	w.toFinalReview(caseA, uIO)
	w.toTechReview(caseB, uIO)
	w.appoint(uAN2, uTL)
	from, _ := w.actingTimes(w.now)
	w.at(from)

	conf, err := pgx.ParseConfig(w.url)
	if err != nil {
		t.Fatal(err)
	}
	conf.User = "cms_app"
	count := &looks{}
	conf.Tracer = count
	db := stdlib.OpenDB(*conf)
	t.Cleanup(func() { db.Close() })
	cfg := w.config()
	cfg.DB = db
	w.serve(cfg)

	for _, path := range []string{"/api/cases/record" + q(caseB), "/api/cases/timeline" + q(caseB)} {
		w.as(uAN2)
		count.n.Store(0)
		if rec := w.call(uAN2, "GET", path, nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body)
		}
		if got := count.n.Load(); got != 1 {
			t.Errorf("%s: the appointment was read %d times, want once", path, got)
		}
	}
}
