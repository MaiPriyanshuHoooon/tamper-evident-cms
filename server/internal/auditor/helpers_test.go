package auditor_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

func migrateMain(conn *sql.DB) error { return db.Migrate(context.Background(), conn, db.Migrations) }

// contentID is the one-time ID in a signed content, which a confirmation names.
func contentID(t *testing.T, content []byte) string {
	t.Helper()
	var v struct{ ID string }
	if err := json.Unmarshal(content, &v); err != nil {
		t.Fatal(err)
	}
	return v.ID
}
