package main_test

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/netcheck"
)

func (s *site) receipts(t *testing.T) int { return s.count(t, `SELECT count(*) FROM receipts`) }

func TestFeed_SendsEveryBlockAndKeepsItsReceipt_FR_AUD_01(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t) // saved before the server started
	p := s.start(t)
	eventually(t, 15*time.Second, "the waiting block has a receipt", func() bool { return s.receipts(t) == 1 })
	s.appendBlock(t) // saved while it runs
	eventually(t, 15*time.Second, "the new block has a receipt", func() bool { return s.receipts(t) == 2 })
	if n := p.out.lines("Auditor cannot be reached"); n != 0 {
		t.Errorf("a working feed was reported as failing %d times:\n%s", n, p.out)
	}
}

func TestFeed_AuditorAwayIsSaidOncePerChange_FR_AUD_01(t *testing.T) {
	s := newSite(t)
	s.auditor.mode.Store(auditorDown)
	s.appendBlock(t)
	p := s.start(t)

	const lost, back = "Auditor cannot be reached", "Auditor reached again"
	for round := 1; round <= 2; round++ {
		from := s.auditor.calls.Load()
		eventually(t, 40*time.Second, "three attempts", func() bool { return s.auditor.calls.Load() >= from+3 })
		if n := p.out.lines(lost); n != round {
			t.Fatalf("round %d: %d lines say the Auditor cannot be reached, want %d:\n%s", round, n, round, p.out)
		}
		// The server goes on.
		if res, _ := s.do(t, "GET", "/", nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("GET / with the Auditor away: %d", res.StatusCode)
		}
		s.auditor.mode.Store(auditorOK)
		eventually(t, 20*time.Second, "the waiting blocks are sent", func() bool { return s.receipts(t) == round })
		eventually(t, 5*time.Second, "the return is logged", func() bool { return p.out.lines(back) == round })
		if round == 1 {
			s.auditor.mode.Store(auditorDown)
			s.appendBlock(t)
		}
	}
}

func TestServe_StartsWhenNothingListensAtTheAuditor_FR_AUD_01(t *testing.T) {
	s := newSite(t)
	s.config["auditor_url"] = "https://" + freeAddress(t)
	s.appendBlock(t)
	p := s.start(t)
	eventually(t, 15*time.Second, "it is logged", func() bool { return p.out.lines("Auditor cannot be reached") == 1 })
	if res, _ := s.do(t, "GET", "/", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("GET /: %d", res.StatusCode)
	}
	p.signal(t)
	p.wantStopped(t, 20*time.Second)
}

// halfARequest sends a sign-in whose body is not complete, so that its handler is running.
func (s *site) halfARequest(t *testing.T) (conn *tls.Conn, rest string) {
	t.Helper()
	body := `{"id":"x","user_id":"u","password":"p","otp":"1","chain":[],"signature":""}`
	c := s.dialTLS(t)
	head := "POST /api/sign-in HTTP/1.1\r\nHost: " + s.addr + "\r\nContent-Type: application/json\r\nContent-Length: " +
		strconv.Itoa(len(body)) + "\r\n\r\n"
	if _, err := c.Write([]byte(head + body[:10])); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // the server has read the header
	return c, body[10:]
}

func TestStop_RunningRequestFinishesAndNoNewOneIsTaken(t *testing.T) {
	s := newSite(t)
	p := s.start(t)
	c, rest := s.halfARequest(t)
	p.signal(t)
	eventually(t, 5*time.Second, "no new connection is taken", func() bool {
		n, err := net.DialTimeout("tcp", s.addr, time.Second)
		if err == nil {
			n.Close()
		}
		return err != nil
	})
	if p.exited(0) {
		t.Fatalf("the program ended with a request still running:\n%s", p.out)
	}
	if _, err := c.Write([]byte(rest)); err != nil {
		t.Fatal(err)
	}
	if err := c.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatalf("the running request got no answer: %v\n%s", err, p.out)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the running request: %d, want 401", res.StatusCode)
	}
	p.wantStopped(t, 20*time.Second)
	if n := s.count(t, `SELECT count(*) FROM audit_queue`); n != 1 {
		t.Fatalf("%d events for the finished request, want 1", n)
	}
}

func TestStop_ARequestThatNeverEndsDoesNotHoldTheProgram(t *testing.T) {
	s := newSite(t)
	p := s.start(t)
	s.halfARequest(t)
	p.signal(t)
	if !p.exited(45 * time.Second) {
		t.Fatalf("still running 45 seconds after SIGTERM:\n%s", p.out)
	}
}

func TestStop_TheFeedStopsCleanly_FR_AUD_01(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	s.auditor.mode.Store(auditorHang)
	p := s.start(t)
	eventually(t, 15*time.Second, "a block is on its way", func() bool { return s.auditor.calls.Load() == 1 })
	p.signal(t)
	p.wantStopped(t, 20*time.Second) // sooner than the feed's own limit for one block
	if n := s.receipts(t); n != 0 {
		t.Fatalf("%d receipts for a block the Auditor never answered", n)
	}
}

// NFR-OPS-01: the running server connects to what its configuration names and
// to nothing else, on this machine or any other.
func TestServe_ConnectsOnlyToWhatTheConfigurationNames_NFR_OPS_01(t *testing.T) {
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Fatalf("strace is needed for the network test (Linux): %v", err)
	}
	s := newSite(t)
	s.appendBlock(t)
	o := s.addOfficer(t, "u-analyst", signs)
	trace := filepath.Join(t.TempDir(), "trace.log")
	p := &process{out: &output{}, done: make(chan struct{})}
	p.cmd = exec.Command(strace, "-f", "-qq", "--kill-on-exit", "-e", "trace=execve,connect,sendto,sendmsg,sendmmsg",
		"-o", trace, "--", binary, "serve", "-config", s.write(t))
	p.cmd.Stdout, p.cmd.Stderr = p.out, p.out
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { _ = p.cmd.Process.Kill(); <-p.done })
	s.waitListening(t, p)

	eventually(t, 15*time.Second, "the block is sent", func() bool { return s.receipts(t) == 1 })
	s.signIn(t, o, s.url)

	log, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	// The first line is the execve of the server: signal the server, not strace.
	pid, err := strconv.Atoi(strings.Fields(string(log))[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if !p.exited(30 * time.Second) {
		t.Fatalf("the traced server did not stop:\n%s", p.out)
	}
	if log, err = os.ReadFile(trace); err != nil {
		t.Fatal(err)
	}

	if out := netcheck.Outside(string(log)); len(out) != 0 {
		t.Errorf("connected outside the internal network: %v", out)
	}
	allowed := map[string]bool{strings.TrimPrefix(s.auditor.url, "https://"): true}
	if u := s.config["database"].(string); strings.Contains(u, "@127.0.0.1:") {
		host := u[strings.Index(u, "@")+1:]
		allowed[host[:strings.Index(host, "/")]] = true
	}
	ipv4 := regexp.MustCompile(`sin_port=htons\((\d+)\), sin_addr=inet_addr\("([^"]+)"\)`)
	sawAuditor := false
	for _, line := range strings.Split(string(log), "\n") {
		if strings.Contains(line, "AF_INET6") && strings.Contains(line, "connect(") {
			t.Errorf("an address the configuration does not name: %s", line)
		}
		m := ipv4.FindStringSubmatch(line)
		if m == nil || strings.Contains(line, "accept") {
			continue
		}
		port, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatal(err)
		}
		to := netip.AddrPortFrom(netip.MustParseAddr(m[2]), uint16(port)).String()
		if !allowed[to] {
			t.Errorf("connected to %s, which the configuration does not name", to)
		}
		sawAuditor = sawAuditor || to == strings.TrimPrefix(s.auditor.url, "https://")
	}
	if !sawAuditor {
		t.Error("the trace did not see the connection to the Auditor, so nothing was watched")
	}
}
