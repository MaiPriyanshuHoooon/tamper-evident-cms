package auditor_test

// F6.17: an update that changes the tables. The Auditor's program is updated with the main server's: without its
// own migration the comparison at the end of the window finds the new column.

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

// withExtra is the real migrations and one more.
func withExtra(t *testing.T, real fs.FS, sql string) fs.FS {
	t.Helper()
	out := fstest.MapFS{"0999_extra.sql": {Data: []byte(sql)}}
	names, err := fs.Glob(real, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := fs.ReadFile(real, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestWindow_AnUpdateWithANewMigration_FR_AUD_10(t *testing.T) {
	for _, auditorToo := range []bool{true, false} {
		t.Run(map[bool]string{true: "both updated", false: "the Auditor not updated"}[auditorToo], func(t *testing.T) {
			ctx := context.Background()
			s := newSite(t)
			s.clean(t)
			p := s.openWindow(t)
			main := withExtra(t, db.Migrations, `ALTER TABLE cases ADD COLUMN extra_note text`)
			if err := db.Migrate(ctx, s.main, main); err != nil {
				t.Fatal(err)
			}
			if auditorToo {
				own := withExtra(t, auditor.Migrations,
					`ALTER TABLE expected.cases ADD COLUMN extra_note text; ALTER TABLE rebuilt.cases ADD COLUMN extra_note text`)
				if err := db.Migrate(ctx, s.admin, own); err != nil {
					t.Fatal(err)
				}
				s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool) // started again
			}
			s.clk.advance(p.Until.Sub(s.clk.Now()) + time.Second)
			s.end(t)
			res := s.check(t)
			if matched := !s.windows(t)[0].Matched.IsZero(); matched != auditorToo {
				t.Fatalf("closed %v with %+v", matched, res.Differences)
			}
		})
	}
}
