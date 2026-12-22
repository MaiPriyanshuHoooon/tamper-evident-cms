package main_test

import (
	"context"
	"crypto/x509"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

const signs = x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment

// refusesToStart expects check and serve to refuse with a message that holds
// every one of words, in any letter case.
func refusesToStart(t *testing.T, s *site, words ...string) {
	t.Helper()
	path := s.write(t)
	for _, command := range []string{"check", "serve"} {
		code, out := run(t, command, "-config", path)
		if code != 1 {
			t.Errorf("%s: exit code %d, want 1:\n%s", command, code, out)
		}
		for _, w := range words {
			if !strings.Contains(strings.ToLower(out), strings.ToLower(w)) {
				t.Errorf("%s: the message does not say %q:\n%s", command, w, out)
			}
		}
		s.noSecrets(t, out)
	}
}

// allButLast are the migrations of the release before this one.
func allButLast(t *testing.T) fs.FS {
	t.Helper()
	names, err := fs.Glob(db.Migrations, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	m := fstest.MapFS{}
	for _, n := range names[:len(names)-1] {
		b, err := fs.ReadFile(db.Migrations, n)
		if err != nil {
			t.Fatal(err)
		}
		m[n] = &fstest.MapFile{Data: b}
	}
	return m
}

func TestStart_RefusesASchemaThatIsNotTheNewest(t *testing.T) {
	// behind returns a site whose database has had only these migrations.
	behind := func(t *testing.T, migrations fs.FS) *site {
		t.Helper()
		s := newFiles(t)
		s.dbURL, s.super = dbtest.New(t)
		if migrations != nil {
			if err := db.Migrate(context.Background(), s.super, migrations); err != nil {
				t.Fatal(err)
			}
		}
		s.config["database"] = appURL(t, s.dbURL, "cms_app")
		return s
	}
	t.Run("no tables", func(t *testing.T) { refusesToStart(t, behind(t, nil), "migrat") })
	t.Run("one migration behind", func(t *testing.T) { refusesToStart(t, behind(t, allButLast(t)), "migrat") })
	t.Run("a newer release has been here", func(t *testing.T) {
		s := behind(t, db.Migrations)
		if _, err := s.super.Exec(`INSERT INTO schema_migrations (version, alg, sha256, applied_at)
			VALUES ('9999_from_a_newer_release', 'SHA-256', repeat('a', 64), now())`); err != nil {
			t.Fatal(err)
		}
		refusesToStart(t, s, "migrat", "9999_from_a_newer_release")
	})
	t.Run("an applied migration differs", func(t *testing.T) {
		s := behind(t, db.Migrations)
		if _, err := s.super.Exec(`ALTER TABLE schema_migrations DISABLE TRIGGER schema_migrations_add_only`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.super.Exec(`UPDATE schema_migrations SET sha256 = repeat('0', 64) WHERE version LIKE '0001%'`); err != nil {
			t.Fatal(err)
		}
		refusesToStart(t, s, "migrat", "0001")
	})
}

func TestStart_RefusesAChangedLedger_FR_LED_03(t *testing.T) {
	for name, change := range map[string]string{
		"a block's bytes are changed": `UPDATE ledger_blocks SET envelope = envelope || '\x20'::bytea WHERE n = 2`,
		"a block's code is changed":   `UPDATE ledger_blocks SET code = decode(repeat('00', 32), 'hex') WHERE n = 2`,
		"a block is removed":          `DELETE FROM ledger_blocks WHERE n = 2`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			for range 3 {
				s.appendBlock(t)
			}
			// One who owns the tables can switch the triggers off.
			if _, err := s.super.Exec(`ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.super.Exec(change); err != nil {
				t.Fatal(err)
			}
			// After a removed block the first wrong place holds block 3.
			number := "block 2"
			if name == "a block is removed" {
				number = "block 3"
			}
			refusesToStart(t, s, "ledger", number)
			if s.auditor.calls.Load() != 0 {
				t.Error("blocks of a changed ledger were sent")
			}
		})
	}
}

func (s *site) putList(t *testing.T, name string, der []byte) {
	t.Helper()
	// Written beside and renamed, as a careful copy would be.
	tmp := s.file(t, "incoming.tmp", der, 0o644)
	if err := os.Rename(tmp, filepath.Join(s.crlDir, name)); err != nil {
		t.Fatal(err)
	}
}

func (s *site) stored(t *testing.T) int {
	return s.count(t, `SELECT count(*) FROM revocation_lists`)
}

func TestLists_RevokedCertificateCannotSignIn_FR_AUTH_01(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	good, gone := s.addOfficer(t, "u-good", signs), s.addOfficer(t, "u-gone", signs)
	encrypts := s.addOfficer(t, "u-encrypts", x509.KeyUsageKeyEncipherment)
	s.putList(t, "dsc.crl", s.dscCA.revocationList(t, 2, time.Now().Add(-time.Hour), gone.cert))
	s.start(t)

	if res := s.signIn(t, good, s.url); res.StatusCode != http.StatusNoContent {
		t.Fatalf("an officer in good standing: %d", res.StatusCode)
	}
	for _, o := range []officer{gone, encrypts} {
		if res := s.signIn(t, o, s.url); res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: %d, want 401", o.id, res.StatusCode)
		}
		if got := s.lastResult(t, o); got != "refused:certificate" {
			t.Fatalf("%s: recorded as %q", o.id, got)
		}
	}
}

func TestLists_NewListIsUsedWithoutARestartAndABadOneNeverReplacesIt_FR_SIG_01(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	gone, other := s.addOfficer(t, "u-gone", signs), s.addOfficer(t, "u-other", signs)
	p := s.start(t)
	eventually(t, 10*time.Second, "the list of the folder is stored", func() bool { return s.stored(t) == 1 })

	s.putList(t, "dsc.crl", s.dscCA.revocationList(t, 2, time.Now().Add(-30*time.Minute), gone.cert))
	eventually(t, 30*time.Second, "the new list is picked up without a restart", func() bool { return s.stored(t) == 2 })
	if res := s.signIn(t, gone, s.url); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked by the new list: %d, want 401", res.StatusCode)
	}

	// An older list over it, a list that another authority of the same name
	// signed, and last a file that is no list: when that one is reported, the
	// folder has been read with all three in it.
	forger := newAuthority(t, "Test DSC Root")
	s.putList(t, "dsc.crl", s.dscCA.revocationList(t, 1, time.Now().Add(-20*time.Hour)))
	s.putList(t, "forged.crl", forger.revocationList(t, 9, time.Now().Add(-time.Minute)))
	s.putList(t, "broken.crl", []byte("half a file"))
	eventually(t, 30*time.Second, "the broken file is reported", func() bool { return strings.Contains(p.out.String(), "broken.crl") })
	time.Sleep(2 * time.Second) // the rest of that reading

	if res := s.signIn(t, gone, s.url); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after the older and bad lists: %d, want 401", res.StatusCode)
	}
	if got := s.lastResult(t, gone); got != "refused:certificate" {
		t.Fatalf("recorded as %q", got)
	}
	if res := s.signIn(t, other, s.url); res.StatusCode != http.StatusNoContent {
		t.Fatalf("an officer no list revokes: %d", res.StatusCode)
	}
	if p.exited(0) {
		t.Fatalf("the server ended:\n%s", p.out)
	}
}

func TestLists_WarnsWhenPastItsNextUpdate(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	s.putList(t, "dsc.crl", s.dscCA.revocationList(t, 1, time.Now().Add(-8*24*time.Hour))) // due yesterday

	code, out := run(t, "check", "-config", s.write(t))
	if code != 0 || !strings.Contains(out, "past its next update") {
		t.Fatalf("check: exit code %d, want 0 and a warning:\n%s", code, out)
	}
	p := s.start(t) // an old list does not stop the server
	eventually(t, 10*time.Second, "the warning", func() bool { return strings.Contains(p.out.String(), "past its next update") })
}

func TestLists_NoWarningForACurrentList(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	code, out := run(t, "check", "-config", s.write(t))
	if code != 0 || strings.Contains(out, "past its next update") {
		t.Fatalf("check: exit code %d:\n%s", code, out)
	}
}
