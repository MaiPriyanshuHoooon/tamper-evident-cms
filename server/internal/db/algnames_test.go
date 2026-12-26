package db_test

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// NFR-INT-01: in both databases, a table that keeps a hash keeps the name of its algorithm beside it.
// file_uploads is left out: its fingerprint is a reference to files, where the name is kept.
func TestSchema_EveryStoredHashHasItsAlgorithmName_NFR_INT_01(t *testing.T) {
	for name, migrations := range map[string]fs.FS{"main": db.Migrations, "Auditor": auditor.Migrations} {
		_, conn := dbtest.New(t)
		if err := db.Migrate(context.Background(), conn, migrations); err != nil {
			t.Fatal(err)
		}
		rows, err := conn.Query(`SELECT c.table_name, c.column_name FROM information_schema.columns c
			WHERE c.table_schema = 'public' AND c.data_type = 'bytea'
			  AND (c.column_name LIKE '%sha256' OR c.column_name IN ('code', 'audit_code', 'root', 'root_main', 'root_auditor'))
			  AND c.table_name <> 'file_uploads'
			  AND NOT EXISTS (SELECT 1 FROM information_schema.columns a WHERE a.table_schema = c.table_schema
			      AND a.table_name = c.table_name AND a.column_name IN ('alg', 'cert_alg'))
			ORDER BY 1, 2`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var table, column sql.NullString
			if err := rows.Scan(&table, &column); err != nil {
				t.Fatal(err)
			}
			t.Errorf("%s database: %s.%s has no algorithm name beside it", name, table.String, column.String)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
}
