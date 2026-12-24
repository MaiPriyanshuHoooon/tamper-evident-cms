package main_test

// F9.1, FR-GW-01: the Auditor's address for the gateway (gateway_listen, gateway_fingerprint: both or none) and
// "cms-auditor recordings", which writes the recordings it holds into a new folder.

import (
	"context"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestConfig_TheGatewaysAddress_FR_GW_01(t *testing.T) {
	gw := audittest.NewCert(t, "gateway")
	fp := hex.EncodeToString(gw.FP[:])
	for name, set := range map[string]func(c map[string]any){
		"listen alone":      func(c map[string]any) { c["gateway_listen"] = freePort(t) },
		"fingerprint alone": func(c map[string]any) { c["gateway_fingerprint"] = fp },
		"short fingerprint": func(c map[string]any) { c["gateway_listen"], c["gateway_fingerprint"] = freePort(t), "ab" },
		"the main server's": func(c map[string]any) {
			c["gateway_listen"], c["gateway_fingerprint"] = freePort(t), c["main_fingerprint"]
		},
		"the port of the link": func(c map[string]any) { c["gateway_listen"], c["gateway_fingerprint"] = c["listen"], fp },
	} {
		t.Run(name, func(t *testing.T) {
			s := newInstall(t)
			set(s.config)
			listening, _, out := s.serve(t)
			if listening || !strings.Contains(out.String(), "gateway_") {
				t.Errorf("listening %v:\n%s", listening, out)
			}
		})
	}
	t.Run("both", func(t *testing.T) {
		s := newInstall(t)
		address := freePort(t)
		s.config["gateway_listen"], s.config["gateway_fingerprint"] = address, fp
		listening, _, out := s.serve(t)
		if !listening {
			t.Fatalf("it does not start:\n%s", out)
		}
		eventually := time.Now().Add(10 * time.Second)
		for {
			c, err := net.DialTimeout("tcp", address, time.Second)
			if err == nil {
				c.Close()
				break
			}
			if time.Now().After(eventually) {
				t.Fatalf("nothing listens on gateway_listen:\n%s", out)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
}

func TestRecordings_AreWrittenIntoANewFolder_FR_GW_01(t *testing.T) {
	s := newInstall(t)
	if _, err := s.admin.Exec(`INSERT INTO gateway_parts (received_at, session, number, file, at, data, sha256, ended)
		VALUES (now(), '1800000000-000001', 1, 'log', 0, '1800000000:asha:cms-gwssh', sha256('1800000000:asha:cms-gwssh'), false),
		       (now(), '1800000000-000001', 1, 'ttyout', 0, 'whoami', sha256('whoami'), false)`); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "out")
	command := func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, binary, "recordings", "-config", s.file(t), dir).CombinedOutput()
		return string(out), err
	}
	out, err := command()
	if err != nil || !strings.Contains(out, "1800000000-000001") || !strings.Contains(out, "asha") || !strings.Contains(out, "not ended") {
		t.Fatalf("%v: %s", err, out)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "1800000000-000001", "ttyout")); err != nil || string(got) != "whoami" {
		t.Errorf("ttyout: %q, %v", got, err)
	}
	if out, err = command(); err == nil {
		t.Errorf("a folder that exists was written into: %s", out)
	}
}
