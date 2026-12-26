package main

// The set-up program of the officers' computers (F10.8). The registry and the certificate store are Windows's own:
// here fake reg.exe and certutil.exe stand for them, and the folders are temporary ones.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	cmsOrigin = "https://cms.lab.example:8443"
	chrome    = `HKLM\SOFTWARE\Policies\Google\Chrome\LoopbackNetworkAllowedForUrls`
	edge      = `HKLM\SOFTWARE\Policies\Microsoft\Edge\LoopbackNetworkAllowedForUrls`
	runAt     = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	folders   = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`
)

// windows is the registry and the machine's root store.
type windows struct {
	t     *testing.T
	reg   map[string]map[string]string
	roots map[string]bool // by thumbprint
}

func (w *windows) run(program string, args ...string) (string, int, error) {
	switch filepath.Base(program) {
	case "reg.exe":
		verb, key := args[0], args[1]
		switch verb {
		case "query":
			values, ok := w.reg[key]
			if !ok {
				return "ERROR: not found", 1, nil
			}
			out := "\r\n" + key + "\r\n"
			for _, name := range slices.Sorted(maps.Keys(values)) {
				out += fmt.Sprintf("    %s    REG_SZ    %s\r\n", name, values[name])
			}
			return out + "\r\n", 0, nil
		case "add":
			if w.reg[key] == nil {
				w.reg[key] = map[string]string{}
			}
			w.reg[key][args[3]] = args[7]
			return "", 0, nil
		case "delete":
			delete(w.reg[key], args[3])
			return "", 0, nil
		}
	case "certutil.exe":
		args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "-f" })
		switch args[0] {
		case "-store":
			if w.roots[args[2]] {
				return "", 0, nil
			}
			return "not found", 1, nil
		case "-addstore":
			data, err := os.ReadFile(args[2])
			if err != nil {
				return err.Error(), 1, nil
			}
			block, _ := pem.Decode(data)
			w.roots[fmt.Sprintf("%x", sha1.Sum(block.Bytes))] = true
			return "", 0, nil
		case "-delstore":
			delete(w.roots, args[2])
			return "", 0, nil
		}
	}
	w.t.Fatalf("unexpected call %s %v", program, args)
	return "", 0, nil
}

type machine struct {
	t      *testing.T
	media  string // the folder the IT staff brings
	win    *windows
	out    *strings.Builder
	s      *station
	config map[string]string
	print  string // the thumbprint of ca.crt
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	media, programs := t.TempDir(), t.TempDir()
	m := &machine{t: t, media: media, out: &strings.Builder{},
		win: &windows{t: t, reg: map[string]map[string]string{}, roots: map[string]bool{}}}
	// The person at the computer answers the one question of a first install.
	m.s = &station{dir: filepath.Join(programs, "CMS Signing Program"), system32: "System32", run: m.win.run, out: m.out,
		in: strings.NewReader("yes\n")}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Lab CA"}, IsCA: true,
		BasicConstraintsValid: true, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	m.print = fmt.Sprintf("%x", sha1.Sum(der))
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(media, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	write(t, filepath.Join(media, "auditor-signing.pub"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))
	driver := filepath.Join(t.TempDir(), "token.dll")
	write(t, driver, []byte("driver"))
	write(t, filepath.Join(media, "cms-signer.exe"), []byte("the signing program"))
	write(t, filepath.Join(media, "cms-setup.exe"), []byte("the set-up program"))
	m.list("cms-signer.exe", "cms-setup.exe")
	m.config = map[string]string{"origin": cmsOrigin, "driver": driver, "auditor": "https://auditor.lab.example:8446",
		"auditor_fingerprint": strings.Repeat("ab", 32), "auditor_key": "auditor-signing.pub", "ca_cert": "ca.crt"}
	return m
}

// list writes the release's list of fingerprints for the named files as they are now.
func (m *machine) list(names ...string) {
	m.t.Helper()
	out := ""
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(m.media, n))
		if err != nil {
			m.t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		out += hex.EncodeToString(sum[:]) + "  " + n + "\n"
	}
	write(m.t, filepath.Join(m.media, "SHA256SUMS"), []byte(out))
}

func (m *machine) install() error {
	m.t.Helper()
	data, err := json.Marshal(m.config)
	if err != nil {
		m.t.Fatal(err)
	}
	path := filepath.Join(m.media, "station.json")
	write(m.t, path, data)
	m.out.Reset()
	return m.s.install(m.media, path)
}

func (m *machine) mustInstall() {
	m.t.Helper()
	if err := m.install(); err != nil {
		m.t.Fatalf("install: %v\n%s", err, m.out)
	}
}

func (m *machine) untouched(what string) {
	m.t.Helper()
	if _, err := os.Stat(m.s.dir); !os.IsNotExist(err) {
		m.t.Errorf("%s: the program folder was made: %v", what, err)
	}
	if len(m.win.reg) != 0 || len(m.win.roots) != 0 {
		m.t.Errorf("%s: Windows was changed: %v %v", what, m.win.reg, m.win.roots)
	}
}

func TestInstall_PutsEverythingInPlaceAndCanBeRunAgain_F10_8(t *testing.T) {
	m := newMachine(t)
	m.mustInstall()
	m.mustInstall()
	for _, f := range []string{"cms-signer.exe", "cms-setup.exe", "station.json", "ca.crt", "auditor-signing.pub", "SHA256SUMS"} {
		if _, err := os.Stat(filepath.Join(m.s.dir, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	for _, key := range []string{chrome, edge} {
		if !maps.Equal(m.win.reg[key], map[string]string{"1": cmsOrigin}) {
			t.Errorf("%s = %v", key, m.win.reg[key])
		}
	}
	want := `"` + filepath.Join(m.s.dir, "cms-setup.exe") + `" start`
	if m.win.reg[runAt]["CMSSigningProgram"] != want {
		t.Errorf("run at sign-in = %q, want %q", m.win.reg[runAt]["CMSSigningProgram"], want)
	}
	if !m.win.roots[m.print] {
		t.Error("the laboratory's certificate is not trusted")
	}
	m.out.Reset()
	if err := m.s.check(); err != nil || strings.Contains(m.out.String(), "NOT OK") || !strings.Contains(m.out.String(), "OK") {
		t.Errorf("check: %v\n%s", err, m.out)
	}
}

func TestInstall_KeepsWhatTheOrganisationSetAndRemoveTakesOutOnlyItsOwn_F10_8(t *testing.T) {
	m := newMachine(t)
	m.win.reg[chrome] = map[string]string{"1": "https://portal.example"}
	m.win.reg[edge] = map[string]string{"1": cmsOrigin} // set by group policy already
	m.mustInstall()
	if !maps.Equal(m.win.reg[chrome], map[string]string{"1": "https://portal.example", "2": cmsOrigin}) {
		t.Errorf("chrome = %v", m.win.reg[chrome])
	}
	m.mustInstall()
	if err := m.s.remove(); err != nil {
		t.Fatalf("remove: %v\n%s", err, m.out)
	}
	if !maps.Equal(m.win.reg[chrome], map[string]string{"1": "https://portal.example"}) || !maps.Equal(m.win.reg[edge], map[string]string{"1": cmsOrigin}) {
		t.Errorf("policies after remove: %v %v", m.win.reg[chrome], m.win.reg[edge])
	}
	if len(m.win.reg[runAt]) != 0 || len(m.win.roots) != 0 {
		t.Errorf("left: %v %v", m.win.reg[runAt], m.win.roots)
	}
	if _, err := os.Stat(m.s.dir); !os.IsNotExist(err) {
		t.Errorf("program folder left: %v", err)
	}
}

// An exchanged ca.crt would become a trusted root: its SHA-256 and owner are shown, to be compared with the signed
// release paper, and nothing is changed without a typed yes.
func TestInstall_ShowsTheCertificateAndWaitsForATypedYes_F10_8(t *testing.T) {
	m := newMachine(t)
	data, err := os.ReadFile(filepath.Join(m.media, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	sum := sha256.Sum256(block.Bytes) // as openssl x509 -outform DER | sha256sum
	for _, answer := range []string{"", "\n", "no\n", "y\n", "yes please\n"} {
		m.s.in = strings.NewReader(answer)
		if err := m.install(); err == nil {
			t.Errorf("answer %q: installed", answer)
		}
		m.untouched("answer " + answer)
		for _, want := range []string{hex.EncodeToString(sum[:]), "CN=Lab CA"} {
			if !strings.Contains(m.out.String(), want) {
				t.Errorf("answer %q: no %q in:\n%s", answer, want, m.out)
			}
		}
	}
	m.s.in = strings.NewReader("yes\r\n") // as Windows ends a line
	m.mustInstall()
	if !m.win.roots[m.print] {
		t.Error("the certificate is not trusted after yes")
	}
	// Trusted already: an update asks nothing.
	m.s.in = strings.NewReader("")
	m.mustInstall()
}

func TestInstall_ACertificateThatWasThereBeforeStays_F10_8(t *testing.T) {
	m := newMachine(t)
	m.win.roots[m.print] = true
	m.mustInstall()
	if err := m.s.remove(); err != nil {
		t.Fatal(err)
	}
	if !m.win.roots[m.print] {
		t.Error("remove took out a certificate the set-up did not add")
	}
}

func TestInstall_ANewAddressReplacesTheOld_F10_8(t *testing.T) {
	m := newMachine(t)
	m.mustInstall()
	m.config["origin"] = "https://cms2.lab.example"
	m.config["auditor_origin"] = "https://auditor.lab.example:8445"
	m.mustInstall()
	got := slices.Sorted(maps.Values(m.win.reg[chrome]))
	if !slices.Equal(got, []string{"https://auditor.lab.example:8445", "https://cms2.lab.example"}) {
		t.Errorf("chrome = %v", m.win.reg[chrome])
	}
}

func TestInstall_AProgramThatIsNotTheReleasedOneIsNotInstalled_F10_8(t *testing.T) {
	m := newMachine(t)
	write(t, filepath.Join(m.media, "cms-signer.exe"), []byte("another program"))
	if err := m.install(); err == nil || !strings.Contains(err.Error(), "cms-signer.exe") {
		t.Errorf("changed program: %v", err)
	}
	m.untouched("changed program")
	m.list("cms-setup.exe")
	if err := m.install(); err == nil {
		t.Error("a program that the list does not name was installed")
	}
	m.untouched("not listed")
}

func TestInstall_AWrongConfigurationChangesNothing_F10_8(t *testing.T) {
	for name, change := range map[string]func(*machine){
		"http":                    func(m *machine) { m.config["origin"] = "http://cms.lab.example" },
		"a path":                  func(m *machine) { m.config["origin"] = cmsOrigin + "/x" },
		"a key that is not known": func(m *machine) { m.config["pin"] = "1234" },
		"no driver":               func(m *machine) { m.config["driver"] = filepath.Join(m.media, "none.dll") },
		"part of the Auditor":     func(m *machine) { delete(m.config, "auditor_key") },
		"short fingerprint":       func(m *machine) { m.config["auditor_fingerprint"] = "abcd" },
		"a private key": func(m *machine) {
			write(m.t, filepath.Join(m.media, "auditor-signing.pub"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("secret")}))
		},
		"a key with the certificate": func(m *machine) {
			data, _ := os.ReadFile(filepath.Join(m.media, "ca.crt"))
			write(m.t, filepath.Join(m.media, "ca.crt"), append(data, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("secret")})...))
		},
	} {
		m := newMachine(t)
		change(m)
		if err := m.install(); err == nil {
			t.Errorf("%s: installed", name)
		}
		m.untouched(name)
	}
}

// The record of what was added is never written over in place: a stop in the middle would leave half a record, and
// remove would not know what to take out.
func TestInstall_TheRecordIsWrittenWholeOrNotAtAll_F10_8(t *testing.T) {
	m := newMachine(t)
	m.mustInstall()
	record := filepath.Join(m.s.dir, "installed.json")
	before, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	// A second name of the same file on the disk shows whether that file was written over.
	same := filepath.Join(t.TempDir(), "same")
	if err := os.Link(record, same); err != nil {
		t.Fatal(err)
	}
	m.config["origin"] = "https://cms2.lab.example"
	m.mustInstall()
	if old, err := os.ReadFile(same); err != nil || string(old) != string(before) {
		t.Errorf("the old record was written over: %v\n%s", err, old)
	}
	if now, err := os.ReadFile(record); err != nil || string(now) == string(before) {
		t.Errorf("no new record: %v\n%s", err, now)
	}
	// What a stop left of a new record does not keep remove from taking the folder out.
	write(t, record+".new", []byte("{"))
	if err := m.s.remove(); err != nil {
		t.Fatalf("remove: %v\n%s", err, m.out)
	}
}

// Without the program folder nothing says what was added, so remove says what may be left and where to look.
func TestRemove_WithoutTheProgramFolderSaysWhatMayBeLeft_F10_8(t *testing.T) {
	m := newMachine(t)
	m.mustInstall()
	if err := os.RemoveAll(m.s.dir); err != nil {
		t.Fatal(err)
	}
	m.out.Reset()
	if err := m.s.remove(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Nothing is installed", "certlm.msc", "Trusted Root Certification Authorities", chrome, edge} {
		if !strings.Contains(m.out.String(), want) {
			t.Errorf("no %q in:\n%s", want, m.out)
		}
	}
}

func TestCheck_SaysWhatIsNotAsItShouldBe_F10_8(t *testing.T) {
	m := newMachine(t)
	m.mustInstall()
	write(t, filepath.Join(m.s.dir, "cms-signer.exe"), []byte("changed"))
	delete(m.win.reg[edge], "1")
	m.out.Reset()
	if err := m.s.check(); err == nil {
		t.Error("check passed")
	}
	for _, want := range []string{"NOT OK  cms-signer.exe", "NOT OK  Edge"} {
		if !strings.Contains(m.out.String(), want) {
			t.Errorf("no %q in:\n%s", want, m.out)
		}
	}
}

func TestStart_MakesTheReportsFolderAndGivesTheProgramItsSettings_F10_8(t *testing.T) {
	m := newMachine(t)
	m.mustInstall()
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	if err := os.Mkdir(filepath.Join(profile, "Documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.win.reg[folders] = map[string]string{"Personal": "%USERPROFILE%" + string(filepath.Separator) + "Documents"}
	program, args, err := m.s.command()
	if err != nil {
		t.Fatal(err)
	}
	reports := filepath.Join(profile, "Documents", "CMS Reports")
	if info, err := os.Stat(reports); err != nil || !info.IsDir() {
		t.Errorf("reports folder: %v", err)
	}
	want := []string{"-driver", m.config["driver"], "-origin", cmsOrigin, "-auditor", m.config["auditor"],
		"-auditor-fingerprint", m.config["auditor_fingerprint"], "-auditor-key", filepath.Join(m.s.dir, "auditor-signing.pub"), "-reports", reports}
	if program != filepath.Join(m.s.dir, "cms-signer.exe") || !slices.Equal(args, want) {
		t.Errorf("%s %q", program, args)
	}
	if _, _, err := m.s.command(); err != nil { // the folder is there now
		t.Error(err)
	}
}
