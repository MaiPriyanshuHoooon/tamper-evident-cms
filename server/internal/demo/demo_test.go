// Tests of the demo (M10 F10.9, ADR-048). The first runs the whole demo once: its own PostgreSQL, the built
// servers, the signing program with its software tokens and the made-up cases, then signs in as two officers as
// the pages do, stops the demo and looks for what is left. It needs PostgreSQL 16 and uses the fixed addresses of
// the demo, so it cannot run beside a running demo.
package main_test

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type info struct {
	Main, Auditor, Desk, Signer, CA string
	Officers                        []struct{ ID, Role, Password, PIN, TOTP, AuditorTOTP string }
	Cases                           map[string]string
}

func build(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "demo")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// base is a folder that the database's own account can pass through when the test runs as root.
func base(t *testing.T) string {
	t.Helper()
	// In /tmp, as the demo itself: the temporary folder of macOS is too long for a socket of PostgreSQL.
	d, err := os.MkdirTemp("/tmp", "cms-demo-test-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	if err := os.Chmod(d, 0o711); err != nil {
		t.Fatal(err)
	}
	return d
}

func demo(bin, dir string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	// A shell without a locale: PostgreSQL on macOS does not start in one by itself.
	cmd.Env = append(os.Environ(), "CMS_DEMO_DIR="+dir, "LC_ALL=", "LC_CTYPE=", "LANG=")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// stubPages stands for the built web pages, which only npm can make.
func stubPages(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	page := "<!doctype html><html><head><title>Case Management System</title></head><body><div id=\"root\"></div></body></html>"
	if err := os.WriteFile(filepath.Join(d, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDemo_StartSignInSeeAndStop(t *testing.T) {
	bin, root := build(t), base(t)
	dir := filepath.Join(root, "demo")
	web := stubPages(t)
	out, err := demo(bin, dir, "start", "-web", web, "-web-auditor", web)
	t.Cleanup(func() {
		if b, rerr := os.ReadFile(filepath.Join(dir, "demo.log")); rerr == nil && t.Failed() {
			t.Logf("demo.log:\n%s", b)
		}
		if out, err := demo(bin, dir, "stop"); err != nil {
			t.Errorf("stop: %v\n%s", err, out)
		}
	})
	if err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "demo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var in info
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	roles := []string{}
	for _, o := range in.Officers {
		roles = append(roles, o.Role)
		if !strings.Contains(out, o.ID) || !strings.Contains(out, o.Password) {
			t.Errorf("the start does not say how to sign in as %s", o.ID)
		}
	}
	for _, r := range auth.Roles() {
		if !slices.Contains(roles, string(r)) {
			t.Errorf("no officer for the role %s", r)
		}
	}
	for _, address := range []string{in.Main, in.Auditor, in.Desk} {
		if !strings.HasPrefix(address, "https://127.0.0.1:") && !strings.HasPrefix(address, "http://127.0.0.1:") ||
			!strings.Contains(out, address) {
			t.Errorf("the address %q is not on 127.0.0.1 or is not printed", address)
		}
	}

	again, err := demo(bin, dir, "start", "-web", web, "-web-auditor", web)
	if err == nil || !strings.Contains(again, "already") {
		t.Fatalf("a second start: %v\n%s", err, again)
	}

	io1 := signIn(t, in, "demo-io", in.Main, false)
	for _, base := range []string{in.Main, in.Auditor} {
		if page := io1.get(t, base+"/", http.StatusOK); !strings.Contains(page, "demo-band") || !strings.Contains(page, "/demo-fill.js") {
			t.Errorf("the pages of %s do not say that this is a demo:\n%s", base, page)
		}
	}
	for _, name := range []string{"demo-fill.js", "demo-list.crl", "demo-new-officer.pem", "demo-dsc-root.pem"} {
		io1.get(t, in.Main+"/"+name, http.StatusOK)
	}
	if list := io1.get(t, in.Main+"/api/dashboard", http.StatusOK); !strings.Contains(list, in.Cases["registered"]) ||
		!strings.Contains(list, in.Cases["examination"]) || !strings.Contains(list, in.Cases["released"]) {
		t.Errorf("the IO does not see the cases: %s", list)
	}
	record := func(which string) string {
		return io1.get(t, in.Main+"/api/cases/record?case="+url.QueryEscape(in.Cases[which]), http.StatusOK)
	}
	for which, status := range map[string]string{"registered": "submitted", "examination": "in_examination", "released": "released"} {
		if r := record(which); !strings.Contains(r, `"status":"`+status+`"`) {
			t.Errorf("case %s is not %s: %s", which, status, r)
		}
	}
	io1.do(t, "GET", in.Main+"/api/cases/record?case="+url.QueryEscape(in.Cases["changed"]), nil, http.StatusConflict)

	manager := signIn(t, in, "demo-manager", in.Main, false)
	if alerts := manager.get(t, in.Main+"/api/alerts", http.StatusOK); !strings.Contains(alerts, in.Cases["changed"]) {
		t.Errorf("the Lab Manager sees no hold of case %s: %s", in.Cases["changed"], alerts)
	}
	signIn(t, in, "demo-auditor", in.Auditor, true)
	// The demo's own set-up raises no alert: these come from the one change in the database, and from the test
	// opening the changed case.
	var shown struct {
		Alerts []struct{ Kind string }
	}
	kinds := func() string {
		if err := json.Unmarshal([]byte(manager.get(t, in.Main+"/api/alerts", http.StatusOK)), &shown); err != nil {
			t.Fatal(err)
		}
		var all []string
		for _, a := range shown.Alerts {
			all = append(all, a.Kind)
		}
		slices.Sort(all)
		return strings.Join(all, " ")
	}
	for end := time.Now().Add(20 * time.Second); strings.Count(kinds(), "command") < 1 && time.Now().Before(end); {
		time.Sleep(time.Second)
	}
	if got := kinds(); got != "case_check command mismatch" {
		t.Errorf("the alerts are %q, want one of each: the command, the mismatch and the case check", got)
	}

	// A file of more than one part waits in the demo's own folder, not in that of an installation.
	sendLargeFile(t, io1, in.Main, dir)

	// Stop, and nothing is left: no folder, no process of the demo, no listener.
	if out, err := demo(bin, dir, "stop"); err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder of the demo is left: %v", err)
	}
	ps, err := exec.Command("ps", "ax", "-o", "command").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(ps), "\n") {
		if strings.Contains(line, dir) {
			t.Errorf("a process of the demo is left: %s", line)
		}
	}
	for _, address := range []string{in.Main, in.Auditor, in.Desk, in.Signer} {
		host := address[strings.Index(address, "//")+2:]
		if c, err := net.DialTimeout("tcp", host, time.Second); err == nil {
			c.Close()
			t.Errorf("something still listens on %s", host)
		}
	}
	if out, err := demo(bin, dir, "stop"); err != nil || !strings.Contains(out, "No demo") {
		t.Errorf("a second stop: %v\n%s", err, out)
	}
}

// sendLargeFile sends a file of one part and a little, as the pages do (ADR-050).
func sendLargeFile(t *testing.T, b *browser, server, dir string) {
	t.Helper()
	data := bytes.Repeat([]byte("demo file "), (8<<20)/10+100)
	sum := sha256.Sum256(data)
	var up struct {
		ID       string
		PartSize int `json:"part_size"`
	}
	start := marshal(t, map[string]any{"name": "large.dd", "size": len(data), "sha256": hex.EncodeToString(sum[:]), "type": "application/octet-stream"})
	if err := json.Unmarshal([]byte(b.do(t, "POST", server+"/api/uploads", start, 200)), &up); err != nil {
		t.Fatal(err)
	}
	b.do(t, "POST", server+"/api/uploads/"+up.ID+"/part?offset=0", data[:up.PartSize], 200)
	if _, err := os.Stat(filepath.Join(dir, "server", "uploads", up.ID+".part")); err != nil {
		t.Errorf("the part does not wait in the demo's folder: %v", err)
	}
	b.do(t, "POST", server+"/api/uploads/"+up.ID+"/part?offset="+strconv.Itoa(up.PartSize), data[up.PartSize:], 200)
	if got := b.do(t, "POST", server+"/api/uploads/"+up.ID+"/finish", nil, 200); !strings.Contains(got, hex.EncodeToString(sum[:])) {
		t.Errorf("finish: %s", got)
	}
}

// stop removes only a folder that the demo made.
func TestDemo_StopLeavesAFolderThatIsNotItsOwn(t *testing.T) {
	bin, dir := build(t), t.TempDir()
	keep := filepath.Join(dir, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := demo(bin, dir, "stop"); err == nil {
		t.Errorf("stop took a folder that is not a demo's:\n%s", out)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("a file of another folder is gone: %v", err)
	}
}

// ---- an officer at the pages

type browser struct {
	client *http.Client
	csrf   string
	origin string
}

func (b *browser) do(t *testing.T, method, address string, body []byte, want int) string {
	t.Helper()
	req, err := http.NewRequest(method, address, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", b.origin)
	req.Header.Set("X-CSRF-Token", b.csrf)
	res, err := b.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, address, err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s: %d, want %d: %s", method, address, res.StatusCode, want, out)
	}
	return string(out)
}

func (b *browser) get(t *testing.T, address string, want int) string {
	t.Helper()
	return b.do(t, "GET", address, nil, want)
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// signIn puts the officer's token in at the demo's page, unlocks it in the signing program's window with the PIN
// and signs in to the server, as a person does.
func signIn(t *testing.T, in info, id, server string, atAuditor bool) *browser {
	t.Helper()
	ca, err := os.ReadFile(in.CA)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{origin: server, client: &http.Client{Jar: jar, Timeout: 30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}}
	i := slices.IndexFunc(in.Officers, func(o struct{ ID, Role, Password, PIN, TOTP, AuditorTOTP string }) bool { return o.ID == id })
	if i < 0 {
		t.Fatalf("no officer %s", id)
	}
	o := in.Officers[i]

	desk := &browser{origin: in.Desk, client: &http.Client{Timeout: 10 * time.Second}}
	form := url.Values{"officer": {id}}
	req, err := http.NewRequest("POST", in.Desk+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", in.Desk)
	res, err := desk.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("put the token of %s in: %d", id, res.StatusCode)
	}

	var c struct {
		ID        string
		Challenge []byte
	}
	if err := json.Unmarshal([]byte(b.do(t, "POST", server+"/api/sign-in/challenge", nil, 200)), &c); err != nil {
		t.Fatal(err)
	}
	signer := &browser{origin: server, client: desk.client}
	var asked struct{ ID string }
	if err := json.Unmarshal([]byte(signer.do(t, "POST", in.Signer+"/v1/pair", marshal(t, map[string]any{"challenge": c.Challenge}), 200)), &asked); err != nil {
		t.Fatal(err)
	}
	link := regexp.MustCompile(regexp.QuoteMeta(in.Signer) + `/\?key=[A-Za-z0-9]+`).FindString(desk.get(t, in.Desk+"/", 200))
	if link == "" {
		t.Fatal("the demo's page does not link to the signing window")
	}
	// As a browser opens it: with no Origin.
	opened, err := desk.client.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	window, err := io.ReadAll(opened.Body)
	opened.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(window), "demo-band") {
		t.Errorf("the signing window does not say that this is a demo:\n%s", window)
	}
	click := url.Values{"do": {"confirm"}, "request": {asked.ID}, "pin": {o.PIN}}
	req, err = http.NewRequest("POST", link, strings.NewReader(click.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", in.Signer)
	if res, err = desk.client.Do(req); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	var paired struct {
		State     string
		Chain     [][]byte
		Signature []byte
	}
	if err := json.Unmarshal([]byte(signer.get(t, in.Signer+"/v1/pair/"+asked.ID, 200)), &paired); err != nil {
		t.Fatal(err)
	}
	if paired.State != "done" {
		t.Fatalf("the signing program did not unlock the token of %s: %s", id, paired.State)
	}

	secret := o.TOTP
	if atAuditor {
		secret = o.AuditorTOTP
	}
	key, err := decodeBase32(secret)
	if err != nil {
		t.Fatal(err)
	}
	// The next code: the demo's own sign-in may have used the present one, and no code works twice.
	b.do(t, "POST", server+"/api/sign-in", marshal(t, map[string]any{"id": c.ID, "user_id": id, "password": o.Password,
		"otp": auth.TOTPCode(key, time.Now().Add(30*time.Second)), "chain": paired.Chain, "signature": paired.Signature}), 204)
	var me struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal([]byte(b.get(t, server+"/api/me", 200)), &me); err != nil {
		t.Fatal(err)
	}
	b.csrf = me.CSRF
	return b
}

func decodeBase32(s string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
}
