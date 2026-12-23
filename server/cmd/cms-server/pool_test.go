package main_test

// The server holds a limited number of database connections, so that a flood cannot use up those of PostgreSQL
// and leave no room for the other accounts or for the audit log (M7 security audit, A2).

import (
	"fmt"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
)

func TestServe_OpenConnectionsAreLimited_NFR_AVL(t *testing.T) {
	s := newSite(t)
	s.start(t)
	// Every request waits on the sessions table, and so holds its connection.
	lock, err := s.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.Exec(`LOCK TABLE sessions IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	for range 60 {
		if _, err := fmt.Fprintf(s.dialTLS(t), "GET /api/me HTTP/1.1\r\nHost: cms.test\r\nCookie: %s=none\r\n\r\n", api.CookieName); err != nil {
			t.Fatal(err)
		}
	}
	held := func() int {
		return s.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND usename = 'cms_app'`)
	}
	eventually(t, 10*time.Second, "the requests hold their connections", func() bool { return held() >= 40 })
	time.Sleep(time.Second)
	if got := held(); got != 40 {
		t.Fatalf("%d connections of cms_app, want at most 40", got)
	}
}
