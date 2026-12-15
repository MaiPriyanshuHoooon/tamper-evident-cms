// Package netcheck finds every network address a program tries to reach, so a
// test can prove that no program connects outside the internal network
// (NFR-OPS-01). It watches the program's system calls with strace (Linux), so
// it sees every connection, whichever library makes it.
package netcheck

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Internal reports whether a is an address of the organisation's own network:
// this machine (loopback, unspecified), private IPv4 ranges (RFC 1918) or IPv6
// unique local addresses (RFC 4193). Link-local addresses are not internal:
// cloud metadata services answer there.
//
// limit: an organisation that numbers its internal network with public
// addresses would see false alarms; the upgrade is a configured list of
// internal ranges.
func Internal(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLoopback() || a.IsUnspecified() || a.IsPrivate()
}

var (
	ipv4 = regexp.MustCompile(`sa_family=AF_INET, sin_port=htons\((\d+)\), sin_addr=inet_addr\("([^"]+)"\)`)
	ipv6 = regexp.MustCompile(`sa_family=AF_INET6, sin6_port=htons\((\d+)\),.*?inet_pton\(AF_INET6, "([^"]+)"`)
)

// Outside returns, in order, every address in an strace log that is not
// internal, as host:port.
func Outside(log string) []string {
	var out []string
	for _, line := range strings.Split(log, "\n") {
		for _, re := range []*regexp.Regexp{ipv4, ipv6} {
			m := re.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			addr, err := netip.ParseAddr(m[2])
			port, perr := strconv.ParseUint(m[1], 10, 16)
			if err != nil || perr != nil {
				// An address strace printed but we cannot read is reported, not ignored.
				out = append(out, m[2]+":"+m[1])
				continue
			}
			if !Internal(addr) {
				out = append(out, netip.AddrPortFrom(addr, uint16(port)).String())
			}
		}
	}
	return out
}

// Trace runs the program under strace until it exits or ctx ends, and returns
// every outside address it tried to reach (connect, sendto, sendmsg, sendmmsg).
// The program's own exit code is not its concern; but if strace did not see the
// program start, nothing was watched and Trace returns an error.
func Trace(ctx context.Context, name string, args ...string) ([]string, error) {
	strace, err := exec.LookPath("strace")
	if err != nil {
		return nil, fmt.Errorf("strace is needed for the network test (Linux): %w", err)
	}
	f, err := os.CreateTemp("", "netcheck-*.log")
	if err != nil {
		return nil, fmt.Errorf("trace %s: %w", name, err)
	}
	logFile := f.Name()
	f.Close()
	defer os.Remove(logFile)

	argv := append([]string{"-f", "-qq", "--kill-on-exit", "-e", "trace=execve,connect,sendto,sendmsg,sendmmsg", "-o", logFile, "--", name}, args...)
	runErr := exec.CommandContext(ctx, strace, argv...).Run()
	var exit *exec.ExitError
	if runErr != nil && ctx.Err() == nil && !errors.As(runErr, &exit) {
		return nil, fmt.Errorf("trace %s: %w", name, runErr)
	}
	b, err := os.ReadFile(logFile)
	if err != nil {
		return nil, fmt.Errorf("trace %s: read strace log: %w", name, err)
	}
	log := string(b)
	started := regexp.MustCompile(`execve\("` + regexp.QuoteMeta(name) + `", .*\) = 0`)
	if !started.MatchString(log) {
		return nil, fmt.Errorf("trace %s: strace did not see the program start, so nothing was watched (%v)", name, runErr)
	}
	return Outside(log), nil
}
