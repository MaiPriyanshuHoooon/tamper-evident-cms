package main

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	signerName = "cms-signer.exe"
	setupName  = "cms-setup.exe"
	listName   = "SHA256SUMS"
	stateName  = "installed.json"
	stateNew   = stateName + ".new" // the record while it is written
	runKey     = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	runName    = "CMSSigningProgram"
	shellKey   = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`
)

// The browser policy that lets the CMS pages call a program on the officer's own computer (installation guide §12).
var browsers = []struct{ name, key string }{
	{"Chrome", `HKLM\SOFTWARE\Policies\Google\Chrome\LoopbackNetworkAllowedForUrls`},
	{"Edge", `HKLM\SOFTWARE\Policies\Microsoft\Edge\LoopbackNetworkAllowedForUrls`},
}

// station is one officer's computer: the program folder and the programs of Windows that change its settings.
type station struct {
	dir, system32 string
	run           func(program string, args ...string) (output string, exit int, err error)
	out           io.Writer
	in            io.Reader // what the person at the computer types
}

// state is what this program added to Windows, so that it takes out that and nothing else.
type state struct {
	Policies []policy `json:"policies"`
	Cert     string   `json:"cert,omitempty"` // thumbprint of a certificate that was not there before
}

type policy struct{ Key, Name, Value string }

func (s *station) say(format string, args ...any) { fmt.Fprintf(s.out, format+"\n", args...) }

func (s *station) path(name string) string { return filepath.Join(s.dir, name) }

func (s *station) startCommand() string { return `"` + s.path(setupName) + `" start` }

// thumbprint is how Windows names a certificate in its store. It is a name, not a check.
func thumbprint(der []byte) string { return fmt.Sprintf("%x", sha1.Sum(der)) }

// released reads the two programs of dir and compares each with the release's list beside them.
func released(dir string) (files map[string][]byte, err error) {
	list, err := os.ReadFile(filepath.Join(dir, listName))
	if err != nil {
		return nil, fmt.Errorf("the release's list of fingerprints: %w", err)
	}
	want := map[string]string{}
	for _, line := range strings.Split(string(list), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			want[strings.TrimPrefix(f[1], "*")] = f[0]
		}
	}
	files = map[string][]byte{listName: list}
	var wrong []error
	for _, name := range []string{signerName, setupName} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			wrong = append(wrong, err)
			continue
		}
		if sum := sha256.Sum256(data); want[name] != hex.EncodeToString(sum[:]) {
			wrong = append(wrong, fmt.Errorf("%s is not the file that the release's list names", name))
		}
		files[name] = data
	}
	return files, errors.Join(wrong...)
}

// install sets up from the folder the IT staff brought. Everything is checked before anything is changed.
func (s *station) install(from, configPath string) error {
	c, err := readConfig(configPath)
	if err != nil {
		return err
	}
	files, err := released(from)
	if err != nil {
		return err
	}
	st, err := s.state()
	if err != nil {
		return err
	}
	there, err := s.trusted(thumbprint(c.ca.Raw))
	if err != nil {
		return err
	}
	if !there {
		if err := s.confirm(c.ca); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("%w (run this from a command prompt opened as administrator)", err)
	}
	files[certName] = c.cert
	c.CACert = certName
	if c.key != nil {
		files[keyName], c.AuditorKey = c.key, keyName
	}
	if files[configName], err = json.MarshalIndent(c, "", "  "); err != nil {
		return err
	}
	for name, data := range files {
		// The same file is left alone: Windows refuses to write over a program that is running.
		if old, err := os.ReadFile(s.path(name)); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.WriteFile(s.path(name), data, 0o644); err != nil {
			return fmt.Errorf("%w (close CMS Signing Program on every account, or restart the computer, and run this again)", err)
		}
		s.say("Put %s in %s", name, s.dir)
	}
	if err := s.trust(&st, c); err != nil {
		return err
	}
	if err := s.allow(&st, c.origins()); err != nil {
		return err
	}
	if err := s.reg("add", runKey, "/v", runName, "/t", "REG_SZ", "/d", s.startCommand(), "/f"); err != nil {
		return err
	}
	s.say("The signing program starts when an officer signs in to Windows.")
	s.say("Checking:")
	return s.check()
}

// confirm shows a certificate that is about to become a trusted root and waits for a typed yes. The media that
// bring it could have been exchanged: the signed release paper is what did not travel with them.
func (s *station) confirm(ca *x509.Certificate) error {
	s.say("This certificate will be added to the computer's trusted certificates:")
	s.say("  Owner:   %s", ca.Subject)
	s.say("  SHA-256: %x", sha256.Sum256(ca.Raw))
	s.say("Compare both with the signed release paper. Type yes and press Enter only if they are the same.")
	answer, err := bufio.NewReader(s.in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if strings.TrimSpace(answer) != "yes" {
		return errors.New("the certificate was not confirmed with yes: nothing was changed")
	}
	return nil
}

// trust adds the certificate of the laboratory's servers to the computer's trusted roots (installation guide §12).
func (s *station) trust(st *state, c config) error {
	thumb := thumbprint(c.ca.Raw)
	if st.Cert != "" && st.Cert != thumb {
		if err := s.distrust(st); err != nil {
			return err
		}
	}
	there, err := s.trusted(thumb)
	if err != nil || there {
		return err
	}
	st.Cert = thumb
	if err := s.save(*st); err != nil {
		return err
	}
	if err := s.certutil("-f", "-addstore", "Root", s.path(certName)); err != nil {
		return err
	}
	s.say("Added the certificate %q to the computer's trusted certificates.", c.ca.Subject.CommonName)
	return nil
}

func (s *station) distrust(st *state) error {
	there, err := s.trusted(st.Cert)
	if err != nil {
		return err
	}
	if there {
		if err := s.certutil("-delstore", "Root", st.Cert); err != nil {
			return err
		}
		s.say("Took the laboratory's certificate out of the trusted certificates.")
	}
	st.Cert = ""
	return s.save(*st)
}

// allow sets the browser policy for the origins, beside whatever the organisation has set, and takes back what an
// earlier run added for another address.
func (s *station) allow(st *state, origins []string) error {
	if err := s.withdraw(st, origins); err != nil {
		return err
	}
	for _, b := range browsers {
		values, err := s.values(b.key)
		if err != nil {
			return err
		}
		for _, origin := range origins {
			if hasValue(values, origin) {
				continue
			}
			n := 1
			for values[strconv.Itoa(n)] != "" {
				n++
			}
			name := strconv.Itoa(n)
			values[name] = origin
			st.Policies = append(st.Policies, policy{b.key, name, origin})
			if err := s.save(*st); err != nil {
				return err
			}
			if err := s.reg("add", b.key, "/v", name, "/t", "REG_SZ", "/d", origin, "/f"); err != nil {
				return err
			}
			s.say("%s now lets the pages of %s reach the signing program.", b.name, origin)
		}
	}
	return nil
}

// withdraw takes out the policy values that this program added, except those for keep.
func (s *station) withdraw(st *state, keep []string) error {
	var left []policy
	for _, p := range st.Policies {
		values, err := s.values(p.Key)
		if err != nil {
			return err
		}
		if values[p.Name] != p.Value {
			continue // somebody changed or removed it: it is not ours any more
		}
		if slices.Contains(keep, p.Value) {
			left = append(left, p)
			continue
		}
		if err := s.reg("delete", p.Key, "/v", p.Name, "/f"); err != nil {
			return err
		}
		s.say("Took back the browser setting for %s.", p.Value)
	}
	st.Policies = left
	return s.save(*st)
}

// check says in one line for each part whether it is as it should be. The error says that one is not.
func (s *station) check() error {
	bad := 0
	line := func(what string, err error) {
		if err != nil {
			bad++
			s.say("NOT OK  %s: %v", what, err)
			return
		}
		s.say("OK      %s", what)
	}
	files, err := released(s.dir)
	for _, name := range []string{signerName, setupName} {
		var wrong error
		if files == nil || err != nil && strings.Contains(err.Error(), name) {
			wrong = err
		}
		line(name+" is the released file", wrong)
	}
	c, err := readConfig(s.path(configName))
	line("the settings and the token's driver", err)
	if err == nil {
		there, err := s.trusted(thumbprint(c.ca.Raw))
		if err == nil && !there {
			err = errors.New("it is not among the computer's trusted certificates")
		}
		line("the certificate of the laboratory's servers", err)
		for _, b := range browsers {
			values, err := s.values(b.key)
			for _, origin := range c.origins() {
				if err == nil && !hasValue(values, origin) {
					err = fmt.Errorf("%s is not allowed", origin)
				}
			}
			line(b.name+" may reach the signing program", err)
		}
	}
	values, err := s.values(runKey)
	if err == nil && values[runName] != s.startCommand() {
		err = errors.New("it is not set")
	}
	line("start at sign-in", err)
	if bad > 0 {
		return fmt.Errorf("%d part(s) are not as they should be; run install again", bad)
	}
	return nil
}

// remove takes out what install put in. The officers' CMS Reports folders are theirs and stay.
func (s *station) remove() error {
	st, err := s.state()
	if err != nil {
		return err
	}
	values, err := s.values(runKey)
	if err != nil {
		return err
	}
	if values[runName] == s.startCommand() {
		if err := s.reg("delete", runKey, "/v", runName, "/f"); err != nil {
			return err
		}
		s.say("The signing program no longer starts at sign-in.")
	}
	if _, err := os.Stat(s.dir); errors.Is(err, fs.ErrNotExist) {
		s.say("Nothing is installed in %s.", s.dir)
		s.leftovers()
		return nil
	}
	if err := s.withdraw(&st, nil); err != nil {
		return err
	}
	if st.Cert != "" {
		if err := s.distrust(&st); err != nil {
			return err
		}
	}
	// The record of what was added goes last, so that a remove that stopped here can be run again.
	for _, name := range []string{signerName, setupName, configName, keyName, certName, listName, stateName, stateNew} {
		if err := os.Remove(s.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w (close CMS Signing Program on every account, or restart the computer, and run this again)", err)
		}
	}
	if err := os.Remove(s.dir); err != nil {
		return err
	}
	s.say("Removed %s. The CMS Reports folders of the officers were not touched.", s.dir)
	return nil
}

// leftovers says where to look when the program folder is gone: with it went the record of what install added.
func (s *station) leftovers() {
	s.say("If it was set up here and the folder was deleted by hand, this may be left, and nothing says which was added:")
	s.say("- The certificate of the laboratory's servers: run certlm.msc and look under Trusted Root Certification Authorities, Certificates.")
	for _, b := range browsers {
		s.say("- The browser setting of %s: run regedit and look in %s.", b.name, b.key)
	}
	s.say("Remove only what belongs to the CMS. Installing again does not take these out: what is there already stays.")
}

// command is the signing program and its settings for the Windows account that runs this: the reports folder is
// that officer's own.
func (s *station) command() (string, []string, error) {
	c, err := readConfig(s.path(configName))
	if err != nil {
		return "", nil, err
	}
	args := []string{"-driver", c.Driver, "-origin", c.Origin}
	if c.AuditorOrigin != "" {
		args = append(args, "-auditor-origin", c.AuditorOrigin)
	}
	if c.Auditor != "" {
		values, err := s.values(shellKey)
		if err != nil {
			return "", nil, err
		}
		documents, err := expand(values["Personal"])
		if err != nil {
			return "", nil, err
		}
		reports := filepath.Join(documents, "CMS Reports")
		if err := os.Mkdir(reports, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", nil, fmt.Errorf("the reports folder: %w", err)
		}
		args = append(args, "-auditor", c.Auditor, "-auditor-fingerprint", c.AuditorFingerprint,
			"-auditor-key", s.path(c.AuditorKey), "-reports", reports)
	}
	return s.path(signerName), args, nil
}

var variable = regexp.MustCompile(`%[^%]+%`)

// expand fills in the %NAME% parts of a folder as the registry writes it.
func expand(folder string) (string, error) {
	out := variable.ReplaceAllStringFunc(folder, func(v string) string { return os.Getenv(strings.Trim(v, "%")) })
	if !filepath.IsAbs(out) {
		return "", fmt.Errorf("Windows did not say where the Documents folder is (%q)", folder)
	}
	return out, nil
}

var regLine = regexp.MustCompile(`(?m)^ {4}(.+?) {4}REG_\w+ {4}(.*?)\r?$`)

// values are the values of a registry key, none when there is no such key (reg.exe ends with 1).
func (s *station) values(key string) (map[string]string, error) {
	out, exit, err := s.run(filepath.Join(s.system32, "reg.exe"), "query", key, "/reg:64")
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	switch exit {
	case 0:
		for _, m := range regLine.FindAllStringSubmatch(out, -1) {
			values[m[1]] = m[2]
		}
	case 1:
	default:
		return nil, fmt.Errorf("reg query %s ended with %d: %s", key, exit, strings.TrimSpace(out))
	}
	return values, nil
}

func hasValue(values map[string]string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func (s *station) reg(args ...string) error { return s.must("reg.exe", append(args, "/reg:64")...) }

func (s *station) certutil(args ...string) error { return s.must("certutil.exe", args...) }

func (s *station) must(program string, args ...string) error {
	out, exit, err := s.run(filepath.Join(s.system32, program), args...)
	if err == nil && exit != 0 {
		err = fmt.Errorf("it ended with %d: %s (run this from a command prompt opened as administrator)", exit, strings.TrimSpace(out))
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", program, strings.Join(args, " "), err)
	}
	return nil
}

// trusted tells whether the computer's root store holds the certificate: certutil ends with 0 only when it does.
func (s *station) trusted(thumb string) (bool, error) {
	_, exit, err := s.run(filepath.Join(s.system32, "certutil.exe"), "-store", "Root", thumb)
	return err == nil && exit == 0, err
}

func (s *station) state() (st state, err error) {
	data, err := os.ReadFile(s.path(stateName))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("%s: %w", s.path(stateName), err)
	}
	return st, nil
}

// save writes the record to a new file and puts that in place of the old one, so that a stop in the middle leaves
// the old record or the new one, never half of one.
func (s *station) save(st state) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.path(stateNew), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(s.path(stateNew), s.path(stateName))
}
