package netcheck_test

import (
	"context"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/netcheck"
)

func TestInternal(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1": true, "127.8.9.10": true, "::1": true, "0.0.0.0": true,
		"10.1.2.3": true, "172.16.0.1": true, "172.31.255.254": true, "192.168.1.1": true,
		"fd00::1": true, "fc12::7": true,
		"172.32.0.1": false, "8.8.8.8": false, "1.1.1.1": false, "2001:4860::8888": false,
		"169.254.169.254": false, // link-local: cloud metadata services live here
		"fe80::1":         false,
		"::ffff:8.8.8.8":  false, "::ffff:10.0.0.1": true,
	}
	for s, want := range cases {
		if got := netcheck.Internal(netip.MustParseAddr(s)); got != want {
			t.Errorf("Internal(%s) = %v, want %v", s, got, want)
		}
	}
}

func TestOutside_ParsesStraceLines(t *testing.T) {
	// Lines as strace 6 writes them with -f.
	log := `1201  connect(3, {sa_family=AF_UNIX, sun_path="/tmp/.s.PGSQL.5432"}, 110) = 0
1201  connect(4, {sa_family=AF_INET, sin_port=htons(5432), sin_addr=inet_addr("127.0.0.1")}, 16) = 0
1202  connect(5, {sa_family=AF_INET, sin_port=htons(443), sin_addr=inet_addr("142.250.1.1")}, 16) = -1 EINPROGRESS (Operation now in progress)
1202  connect(6, {sa_family=AF_INET6, sin6_port=htons(53), sin6_flowinfo=htonl(0), inet_pton(AF_INET6, "2001:4860::8888", &sin6_addr), sin6_scope_id=0}, 28) = 0
1203  sendto(7, "\x01", 1, 0, {sa_family=AF_INET, sin_port=htons(123), sin_addr=inet_addr("10.0.0.5")}, 16) = 1
1203  sendto(8, "\x01", 1, 0, {sa_family=AF_INET, sin_port=htons(123), sin_addr=inet_addr("162.159.200.1")}, 16) = 1
1204  connect(9, {sa_family=AF_NETLINK, nl_pid=0, nl_groups=00000000}, 12) = 0
`
	got := netcheck.Outside(log)
	want := []string{"142.250.1.1:443", "[2001:4860::8888]:53", "162.159.200.1:123"}
	if !slices.Equal(got, want) {
		t.Fatalf("Outside = %v, want %v", got, want)
	}
}

func build(t *testing.T, pkg string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), filepath.Base(pkg))
	cmd := exec.Command("go", "build", "-o", out, pkg)
	cmd.Dir = moduleRoot(t)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", pkg, err, b)
	}
	return out
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	b, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(string(b[:len(b)-1]))
}

func TestTrace_SeesOutsideDialAndIgnoresInternal(t *testing.T) {
	dialer := build(t, "./internal/netcheck/testdata/dialer")
	ctx := context.Background()

	outside, err := netcheck.Trace(ctx, dialer, "8.8.8.8:53")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(outside, "8.8.8.8:53") {
		t.Fatalf("Trace missed a connect to 8.8.8.8:53: outside = %v", outside)
	}

	outside, err = netcheck.Trace(ctx, dialer, "127.0.0.1:53")
	if err != nil {
		t.Fatal(err)
	}
	if len(outside) != 0 {
		t.Fatalf("Trace flagged an internal address: %v", outside)
	}
}

func TestTrace_FailsWhenNothingWasWatched(t *testing.T) {
	if _, err := netcheck.Trace(context.Background(), filepath.Join(t.TempDir(), "no-such-program")); err == nil {
		t.Fatal("Trace of a program that never started returned no error; an unwatched run must not pass")
	}
}

// NFR-OPS-01: no program makes an outside network connection at run time.
// limit: the programs have no features yet, so they only start and stop. As
// each program gains a run mode, this test must run it through start-up with a
// test configuration (database, Auditor address) for the traced seconds.
func TestPrograms_NoOutsideConnection_NFR_OPS_01(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(moduleRoot(t), "cmd"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no programs found under cmd/")
	}
	for _, e := range entries {
		bin := build(t, "./cmd/"+e.Name())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		outside, err := netcheck.Trace(ctx, bin)
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if len(outside) != 0 {
			t.Errorf("%s connected outside the internal network: %v (NFR-OPS-01)", e.Name(), outside)
		}
	}
}
