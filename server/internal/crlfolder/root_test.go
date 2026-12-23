package crlfolder_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/crlfolder"
)

func rootOf(t *testing.T, p *audittest.PKI) *x509.Certificate {
	t.Helper()
	certs := p.Sign(1, "x", []byte("x")).Certs
	der, err := base64.StdEncoding.DecodeString(certs[len(certs)-1])
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Without a list of a root, a cancelled issuing authority is not noticed, so the log says that there is none.
func TestLoad_WarnsOnceWhenNoListOfARootIsHeld_FR_SIG_02(t *testing.T) {
	held, missing := audittest.NewPKI(t), audittest.NewPKI(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.crl"), held.ListUntil(now, month), 0o600); err != nil {
		t.Fatal(err)
	}
	s := store(t)
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(before)
	f := &crlfolder.Folder{Dir: dir, Program: "cms-test", Roots: []*x509.Certificate{rootOf(t, held)}}
	f.Load(context.Background(), s, now)
	if strings.Contains(out.String(), "root") && strings.Contains(out.String(), "no revocation list") {
		t.Errorf("warned of a root whose list is held: %s", out.String())
	}
	f.Roots = append(f.Roots, rootOf(t, missing)) // the same name, another key: its list is not held
	f.Load(context.Background(), s, now)
	f.Load(context.Background(), s, now)
	if got := strings.Count(out.String(), "no revocation list of a root"); got != 1 {
		t.Errorf("warned %d times, want once: %s", got, out.String())
	}
}
