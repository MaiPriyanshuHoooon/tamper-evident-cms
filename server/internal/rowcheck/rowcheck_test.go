package rowcheck_test

// Finding C7 of the code review of the whole system: the package is used by the restore drill of the main server
// too, so what it logs is not said to be the Auditor's.

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/rowcheck"
)

// Not parallel: it takes the output of the log.
func TestReadRows_LogsARowThatCannotBeReadUnderItsOwnName(t *testing.T) {
	_, conn := dbtest.New(t)
	// Nested deeper than Go's JSON reader takes.
	deep := strings.Repeat("[", 10001) + strings.Repeat("]", 10001)
	if _, err := conn.Exec(`CREATE TABLE public.t (k text, v jsonb)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO public.t VALUES ('a', $1::jsonb)`, deep); err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	if _, err := rowcheck.ReadRows(context.Background(), tx, "public", "t", "", "k"); err != nil {
		t.Fatal(err)
	}
	if got := said.String(); !strings.Contains(got, "rowcheck: a row of public.t cannot be read") || strings.Contains(got, "cms-auditor") {
		t.Fatalf("logged: %.300q", got)
	}
}
