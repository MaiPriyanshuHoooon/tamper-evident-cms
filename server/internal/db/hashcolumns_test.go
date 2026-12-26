package db_test

import (
	"context"
	"io/fs"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// NFR-INT-01: the same as algnames_test.go, for a column of any name that says it holds a hash, so that a later
// table cannot keep one without its algorithm. Exempt: file_uploads.sha256 is a reference to files, where the name
// is kept; a password hash names its algorithm in its own text; and sessions.id_hash is the key of a live session,
// removed at sign-out, in a table whose columns SDS §2.1 fixes (auth/session_test.go).
func TestSchema_AColumnNamedAsAHashHasItsAlgorithmName_NFR_INT_01(t *testing.T) {
	for name, migrations := range map[string]fs.FS{"main": db.Migrations, "Auditor": auditor.Migrations} {
		_, conn := dbtest.New(t)
		if err := db.Migrate(context.Background(), conn, migrations); err != nil {
			t.Fatal(err)
		}
		rows, err := conn.Query(`SELECT c.table_schema || '.' || c.table_name || '.' || c.column_name
			FROM information_schema.columns c
			WHERE c.table_schema NOT IN ('pg_catalog', 'information_schema') AND c.data_type IN ('bytea', 'text')
			  AND c.column_name ~ '(sha256|hash|code|root)'
			  AND c.column_name <> 'password_hash'
			  AND NOT (c.table_name = 'file_uploads' AND c.column_name = 'sha256')
			  AND NOT (c.table_name = 'sessions' AND c.column_name = 'id_hash')
			  AND NOT EXISTS (SELECT 1 FROM information_schema.columns a WHERE a.table_schema = c.table_schema
			      AND a.table_name = c.table_name AND a.column_name IN ('alg', 'cert_alg'))
			ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var column string
			if err := rows.Scan(&column); err != nil {
				t.Fatal(err)
			}
			t.Errorf("%s database: %s has no algorithm name beside it", name, column)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
}
