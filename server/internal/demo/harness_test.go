//go:build acceptance || loadtest

package main

// What the acceptance run and the load test share: the whole system as "make demo" sets it up (its own two
// PostgreSQL clusters, the built programs, their own configuration), with officers of their own, and an officer's
// calls over HTTPS. Both use the fixed addresses of the demo, so neither runs beside a demo.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const (
	mainURL    = "https://" + mainAddr
	auditorURL = "https://" + auditorAddr
)

type stack struct {
	ctx       context.Context
	dir       string
	r         *running
	in        *installation
	transport *http.Transport
	log       string // what the programs of the system print
}

func newOfficer(root authority, id, name string, role auth.Role) (*officer, error) {
	o := &officer{id: id, name: name, role: role, password: "Demo-" + secret()[:12], pin: "482913"}
	var err error
	if o.key, err = newKey(); err != nil {
		return nil, err
	}
	o.cert, err = certify(&x509.Certificate{Subject: pkix.Name{CommonName: name},
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment}, &root, o.key.Public(), nil)
	return o, err
}

// startStack builds the programs and starts them in a new folder. Everything is removed when the test ends,
// unless CMS_KEEP is set.
func startStack(t *testing.T, statements []string, admins map[string]string) *stack {
	t.Helper()
	fail := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := notAnInstallation("/"); err != nil {
		t.Fatal(err)
	}
	for _, a := range listeners {
		l, err := net.Listen("tcp4", a)
		if err != nil {
			t.Fatalf("%s is in use (is a demo running?): %v", a, err)
		}
		l.Close()
	}
	web, err := filepath.Abs("../../../web")
	fail(err)
	// Not below TMPDIR of the caller: the account of PostgreSQL must pass through.
	dir, err := os.MkdirTemp("/tmp", "cms-run-*")
	fail(err)
	fail(os.Chmod(dir, 0o711))
	s := &stack{ctx: context.Background(), dir: dir, log: filepath.Join(dir, "programs.log")}
	t.Cleanup(func() {
		if os.Getenv("CMS_KEEP") != "" {
			t.Logf("kept: %s", dir)
			return
		}
		os.RemoveAll(dir)
	})
	for _, p := range []string{"cms-server", "cms-auditor", "cms-verify"} {
		out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "bin", p), module+"/cmd/"+p).CombinedOutput()
		if err != nil {
			t.Fatalf("go build %s: %v\n%s", p, err, out)
		}
	}
	ctx, failed := context.WithCancelCause(context.Background())
	s.ctx = ctx
	lock, err := os.Create(filepath.Join(dir, lockName))
	fail(err)
	s.r = &running{dir: dir, lock: lock, failed: failed, statements: statements, admins: admins}
	s.r.pgBin, err = postgresBin()
	fail(err)
	if os.Getuid() == 0 {
		u, err := user.Lookup("postgres")
		fail(err)
		uid, _ := strconv.ParseUint(u.Uid, 10, 32)
		gid, _ := strconv.ParseUint(u.Gid, 10, 32)
		s.r.owner = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
	}
	// The programs and the demo's parts print to os.Stderr: all of it goes to one file.
	logFile, err := os.Create(s.log)
	fail(err)
	saved := os.Stderr
	os.Stderr = logFile
	t.Cleanup(func() {
		failed(nil)
		if err := s.r.stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
		os.Stderr = saved
		if t.Failed() {
			b, _ := os.ReadFile(s.log)
			t.Logf("end of programs.log:\n%s", b[max(0, len(b)-6000):])
		}
	})
	// At its own time limit "go test" kills the test without clearing up, and the programs would stay: stop them
	// a minute before.
	if deadline, ok := t.Deadline(); ok {
		early := time.AfterFunc(time.Until(deadline)-time.Minute, func() {
			fmt.Println("FAIL: the run is at its time limit; the programs are stopped")
			if err := s.r.stop(); err != nil {
				fmt.Println(err)
			}
			os.Exit(1)
		})
		t.Cleanup(func() { early.Stop() })
	}
	s.in, err = s.r.install(ctx, filepath.Join(web, "dist"), filepath.Join(web, "dist-auditor"))
	fail(err)
	roots := x509.NewCertPool()
	roots.AddCert(s.in.ca.cert)
	s.transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, MaxIdleConnsPerHost: 200}
	return s
}

func (s *stack) seeder() *seeder {
	return &seeder{ctx: s.ctx, in: s.in, transport: s.transport, year: time.Now().Year()}
}

// install makes the first Super Admin, Lab Manager and Auditor by the installation procedure and every other
// user by the two-person change, and sets a password and an authenticator for each. admin, manager and auditor
// must be among the officers. It returns each officer's authenticator secret on the officer.
func (s *stack) install(officers []*officer, admin, manager, auditor *officer) error {
	s.in.officers = officers
	sd := s.seeder()
	propose := func(by, whom *officer) string {
		p := sd.page(by, mainAddr)
		var made prepared
		p.post("/api/setup/installation/prepare", map[string]any{"action": "user.proposed", "actor": by.id, "role": by.role,
			"record": map[string]any{"user_id": whom.id, "name": whom.name, "role": whom.role,
				"chain": [][]byte{whom.cert.Raw, s.in.dscRoot.cert.Raw}}}, &made)
		p.commit("/api/setup/installation/commit", made, one)
		return made.ID
	}
	confirm := func(by *officer, proposal string) {
		p := sd.page(by, mainAddr)
		var made prepared
		p.post("/api/setup/installation/prepare", map[string]any{"action": "user.confirmed", "actor": by.id,
			"role": by.role, "proposal": proposal}, &made)
		p.commit("/api/setup/installation/commit", made, one)
	}
	ofAdmin, ofManager, ofAuditor := propose(admin, admin), propose(manager, manager), propose(admin, auditor)
	confirm(manager, ofAuditor)
	confirm(auditor, ofAdmin)
	confirm(auditor, ofManager)
	sa, lm := sd.setUp(admin, mainAddr, &admin.totp), sd.setUp(manager, mainAddr, &manager.totp)
	change := func(by *page, form map[string]any) string {
		var made prepared
		by.post("/api/users/changes/prepare", form, &made)
		by.commit("/api/users/changes/commit", made, one)
		return made.ID
	}
	// A change of a Super Admin is proposed by the Lab Manager, any other by the Super Admin; the Auditor confirms
	// that of a Super Admin or Lab Manager, the Lab Manager any other.
	au := sd.setUp(auditor, mainAddr, &auditor.totp)
	var rest []*officer
	for _, o := range officers {
		if o != admin && o != manager && o != auditor {
			rest = append(rest, o)
			by, then := sa, lm
			switch o.role {
			case auth.SuperAdmin:
				by, then = lm, au
			case auth.LabManager:
				then = au
			}
			id := change(by, map[string]any{"action": "user.proposed", "record": map[string]any{"user_id": o.id,
				"name": o.name, "role": o.role, "chain": [][]byte{o.cert.Raw, s.in.dscRoot.cert.Raw}, "active": true}})
			change(then, map[string]any{"action": "user.confirmed", "proposal": id})
		}
	}
	for _, o := range rest {
		sd.setUp(o, mainAddr, &o.totp)
	}
	sd.received()
	sd.setUp(auditor, auditorAddr, &auditor.auditorTOTP)
	return sd.err
}

// actor is one officer at one server.
type actor struct {
	st     *stack
	o      *officer
	origin string
	client *http.Client
	csrf   string
	step   int64         // the step of the last authenticator code used here: no code works twice
	signIn time.Duration // how long the server took to answer the last sign-in
}

// actor is made just after install, whose set-up used the present code.
func (s *stack) actor(o *officer, origin string) (*actor, error) {
	jar, err := cookiejar.New(nil)
	return &actor{st: s, o: o, origin: origin, step: time.Now().Unix() / 30,
		client: &http.Client{Jar: jar, Timeout: 3 * time.Minute, Transport: s.transport}}, err
}

// code waits for a code that was not used yet and gives it.
func (a *actor) code() (string, error) {
	key := a.o.totp
	if a.origin == auditorURL {
		key = a.o.auditorTOTP
	}
	now := time.Now().Unix() / 30
	want := max(now, a.step+1)
	if want > now+1 {
		if err := pause(a.st.ctx, time.Until(time.Unix((want-1)*30, 0))+100*time.Millisecond); err != nil {
			return "", err
		}
	}
	a.step = want
	return auth.TOTPCode(key, time.Unix(want*30, 0)), nil
}

// status is an answer that is not a success.
type status struct {
	code int
	body string
}

func (e status) Error() string { return fmt.Sprintf("%d %s", e.code, e.body) }

func (a *actor) send(method, path, contentType string, body []byte) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(a.st.ctx, method, a.origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Origin", a.origin)
	req.Header.Set("X-CSRF-Token", a.csrf)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := a.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode >= 300 {
		err = fmt.Errorf("%s %s by %s: %w", method, path, a.o.id, status{res.StatusCode, string(bytes.TrimSpace(answer))})
	}
	return answer, res.Header, err
}

// call sends in as JSON, when it is not nil, and reads the answer into out, when that is not nil.
func (a *actor) call(method, path string, in, out any) error {
	var body []byte
	contentType := ""
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
		contentType = "application/json"
	}
	answer, _, err := a.send(method, path, contentType, body)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(answer, out)
}

type challenge struct {
	ID        string
	Challenge []byte
}

// signedIn finishes a sign-in with the signature over the challenge.
func (a *actor) signedIn(c challenge, chain [][]byte, sig []byte) error {
	code, err := a.code()
	if err != nil {
		return err
	}
	start := time.Now()
	err = a.call("POST", "/api/sign-in", map[string]any{"id": c.ID, "user_id": a.o.id, "password": a.o.password,
		"otp": code, "chain": chain, "signature": sig}, nil)
	a.signIn = time.Since(start)
	if err != nil {
		return err
	}
	var me struct {
		CSRF string `json:"csrf_token"`
	}
	err = a.call("GET", "/api/me", nil, &me)
	a.csrf = me.CSRF
	return err
}

// signInDirect signs in with a key in memory, without the signing program.
func (a *actor) signInDirect(o *officer) error {
	var c challenge
	if err := a.call("POST", "/api/sign-in/challenge", map[string]any{}, &c); err != nil {
		return err
	}
	sig, err := o.sign(c.Challenge)
	if err != nil {
		return err
	}
	return a.signedIn(c, [][]byte{o.cert.Raw, a.st.in.dscRoot.cert.Raw}, sig)
}

// upload sends one file and returns how a record names it.
func (a *actor) upload(name string, content []byte) (map[string]any, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="` + name + `"`}, "Content-Type": {"application/pdf"}})
	if err == nil {
		_, err = part.Write(content)
	}
	if err = errors.Join(err, form.Close()); err != nil {
		return nil, err
	}
	answer, _, err := a.send("POST", "/api/files", form.FormDataContentType(), body.Bytes())
	var stored struct{ SHA256 string }
	if err == nil {
		err = json.Unmarshal(answer, &stored)
	}
	if err == nil && stored.SHA256 != fmt.Sprintf("%x", sha256.Sum256(content)) {
		err = fmt.Errorf("the server's fingerprint of %s is not that of the file", name)
	}
	return printOf(stored.SHA256), err
}

func printOf(sha string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": sha} }
