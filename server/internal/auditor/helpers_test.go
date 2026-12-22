package auditor_test

import (
	"context"
	"database/sql"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

func migrateMain(conn *sql.DB) error { return db.Migrate(context.Background(), conn, db.Migrations) }
