package main_test

// F9.1, FR-GW-01: "cms-server gatewaylog" runs on the gateway with a configuration of its own, the same six
// entries as "dblog" with log_dir naming sudo's folder of recordings. "cms-server gateway-check" is run on an
// administrator's computer and fails when a direct way in is open.

import (
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGatewaylog_StartsAndStops_FR_GW_01(t *testing.T) {
	dir, config := dblogConfig(t)
	p := &process{cmd: exec.Command(binary, "gatewaylog", "-config", writeConfig(t, dir, config, 0o600)),
		out: &output{}, done: make(chan struct{})}
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.out
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { p.cmd.Process.Kill(); <-p.done })
	eventually(t, 10*time.Second, "the start message", func() bool {
		return strings.Contains(p.out.String(), "sending the gateway's recordings")
	})
	p.signal(t)
	p.wantStopped(t, 10*time.Second)
}

func TestGatewaylog_ConfigurationIsRefused_FR_GW_01(t *testing.T) {
	for _, missing := range []string{"log_dir", "place", "auditor_url", "auditor_fingerprint", "tls_cert", "tls_key"} {
		t.Run(missing, func(t *testing.T) {
			dir, config := dblogConfig(t)
			delete(config, missing)
			code, out := run(t, "gatewaylog", "-config", writeConfig(t, dir, config, 0o600))
			if code == 0 || !strings.Contains(out, missing) {
				t.Errorf("exit %d, output %q", code, out)
			}
		})
	}
}

func TestGatewayCheck_ADirectWayInFails_FR_GW_01(t *testing.T) {
	listener := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		return l.Addr().String()
	}
	open, other, closed := listener(), listener(), freeAddress(t)

	code, out := run(t, "gateway-check", "-open", open, "-refused", closed)
	if code != 0 || !strings.Contains(out, "refused") {
		t.Errorf("a closed way: exit %d, %q", code, out)
	}
	code, out = run(t, "gateway-check", "-open", open, "-refused", closed+","+other)
	if code == 0 || !strings.Contains(out, other) {
		t.Errorf("an open way: exit %d, %q; want a failure that names %s", code, out, other)
	}
	// Without the open address nothing shows that this computer reaches the network at all.
	code, out = run(t, "gateway-check", "-open", closed, "-refused", freeAddress(t))
	if code == 0 || !strings.Contains(out, closed) {
		t.Errorf("an unreachable control: exit %d, %q", code, out)
	}
	// An address that cannot be read is not a refusal.
	for _, bad := range []string{"server1", "server1:", "no-such-host.invalid:22"} {
		if code, out = run(t, "gateway-check", "-open", open, "-refused", bad); code == 0 {
			t.Errorf("-refused %q passed: %q", bad, out)
		}
	}
}

func TestRelease_CarriesTheGatewayFiles_FR_GW_01(t *testing.T) {
	cmd := exec.Command("make", "-n", "release")
	cmd.Dir = "../../.."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n release: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "deploy/gateway") {
		t.Errorf("make release does not carry deploy/gateway:\n%s", out)
	}
}
