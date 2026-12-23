package main

// -crl: the lists of cancelled certificates that the person checking obtained.

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func listFile(t *testing.T, name string, der []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, der, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// note tells whether one NOTE line holds every one of parts.
func note(out string, parts ...string) bool {
	for _, line := range strings.Split(out, "\n") {
		all := strings.HasPrefix(line, "NOTE: ")
		for _, p := range parts {
			all = all && strings.Contains(line, p)
		}
		if all {
			return true
		}
	}
	return false
}

func TestVerify_EveryListGivenWithCRLIsJudged_FR_VER_01(t *testing.T) {
	x := export(t)
	path := x.f.Folder(t)
	cancels := listFile(t, "cancels.crl", x.s.PKI.List(audittest.Time.Add(2*time.Hour),
		x.s.PKI.Revoked(audittest.LM.Cert, audittest.Time.Add(-30*time.Minute))))
	clean := listFile(t, "clean.crl", x.s.PKI.List(audittest.Time.Add(3*time.Hour)))
	other := listFile(t, "other.crl", audittest.NewPKI(t).List(audittest.Time.Add(3*time.Hour)))

	code, out := x.check(path, "-crl", cancels, "-crl", clean)
	failed(t, code, out, "the cancelling list first", "blocks/", "revoked")

	code, out = x.check(path, "-crl", cancels, "-crl", other)
	failed(t, code, out, "a list of another authority last", "blocks/", "revoked")
	if !note(out, "other.crl", "no issuer") || note(out, "cancels.crl", "no issuer") {
		t.Errorf("the list that was not used is not named:\n%s", out)
	}

	older := listFile(t, "older.crl", x.s.PKI.List(audittest.Time.Add(-2*time.Hour)))
	code, out = x.check(path, "-crl", older)
	passed(t, code, out, "an older list")
	if !note(out, "older.crl", "older than the one in the package") {
		t.Errorf("nothing says that the older list was not used:\n%s", out)
	}

	// A cancellation that an older list names still counts; one that was only a suspension does not.
	entry := x.s.PKI.Revoked(audittest.LM.Cert, audittest.Time.Add(-3*time.Hour))
	code, out = x.check(path, "-crl", listFile(t, "older.crl", x.s.PKI.List(audittest.Time.Add(-2*time.Hour), entry)))
	failed(t, code, out, "cancelled in an older list", "blocks/", "revoked")
	entry = x509.RevocationListEntry{SerialNumber: entry.SerialNumber, RevocationTime: entry.RevocationTime, ReasonCode: 6}
	code, out = x.check(path, "-crl", listFile(t, "older.crl", x.s.PKI.List(audittest.Time.Add(-2*time.Hour), entry)))
	passed(t, code, out, "suspended in an older list")
}

// An authority may leave an expired certificate out of its later lists, so such a list proves nothing about it.
func TestVerify_SaysWhenAListIsFromAfterACertificateExpired_FR_SIG_02(t *testing.T) {
	x := export(t)
	path := x.f.Folder(t)
	// The Lab Manager's certificate ends one hour after the signing.
	late := listFile(t, "late.crl", x.s.PKI.List(audittest.Time.Add(2*time.Hour)))
	code, out := x.check(path, "-crl", late)
	passed(t, code, out, "a list from after the expiry")
	if !note(out, "late.crl", audittest.LM.ID, "expired", "from before") {
		t.Errorf("nothing says that the list may no longer name the certificate:\n%s", out)
	}
	if strings.Count(out, "had expired") != 1 {
		t.Errorf("said more than once, or of a certificate in date:\n%s", out)
	}
	early := listFile(t, "early.crl", x.s.PKI.List(audittest.Time.Add(30*time.Minute)))
	code, out = x.check(path, "-crl", late, "-crl", early)
	passed(t, code, out, "with a list from before the expiry")
	if strings.Contains(out, "had expired") {
		t.Errorf("a list from before the expiry was given:\n%s", out)
	}
}
