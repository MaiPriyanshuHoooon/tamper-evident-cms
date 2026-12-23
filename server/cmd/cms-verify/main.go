// Command cms-verify checks a court package without any connection to the system (FR-VER-01, FR-CRT-05,
// SDS §11). It trusts only what is given to it on the command line, from the paper signed at installation: the
// fingerprint of the Auditor's key and of the root certificate.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// The exit codes: the package passed, a check failed, or the check could not be made.
const (
	exitPassed = 0
	exitFailed = 1
	exitNoRun  = 2
)

const usage = "usage: cms-verify -auditor <sha256> -root <sha256> [-root <sha256>] [-crl <file>]... <package.zip or folder>"

// fingerprints is the values of -root.
type fingerprints [][32]byte

func (f *fingerprints) String() string { return "" }

func (f *fingerprints) Set(s string) error {
	h, err := fingerprint(s)
	*f = append(*f, h)
	return err
}

// files is the values of -crl.
type files []string

func (f *files) String() string { return "" }

func (f *files) Set(s string) error {
	*f = append(*f, s)
	return nil
}

// fingerprint reads a SHA-256 as paper gives it: 64 hex characters, with colons or spaces allowed.
func fingerprint(s string) ([32]byte, error) {
	raw, err := hex.DecodeString(strings.NewReplacer(":", "", " ", "").Replace(s))
	if err != nil || len(raw) != sha256.Size {
		return [32]byte{}, errors.New("a fingerprint is 64 hexadecimal characters")
	}
	return [32]byte(raw), nil
}

func run(args []string, stdout, stderr io.Writer) int {
	refuse := func(format string, a ...any) int {
		fmt.Fprintln(stderr, "cms-verify: "+courtpkg.Clean(fmt.Sprintf(format, a...)))
		return exitNoRun
	}
	flags := flag.NewFlagSet("cms-verify", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // its messages repeat what was typed, unchecked
	var roots fingerprints
	auditor := flags.String("auditor", "", "")
	flags.Var(&roots, "root", "")
	var lists files
	flags.Var(&lists, "crl", "")
	if err := flags.Parse(args); err != nil {
		return refuse("%v\n%s", err, usage)
	}
	if *auditor == "" || len(roots) == 0 || flags.NArg() != 1 {
		return refuse("-auditor, -root and one package are needed. %s", usage)
	}
	key, err := fingerprint(*auditor)
	if err != nil {
		return refuse("-auditor: %v", err)
	}
	var given []givenList
	for _, path := range lists {
		g, err := readList(path)
		if err != nil {
			return refuse("-crl %s: %v", path, err)
		}
		given = append(given, g)
	}
	pkg, err := open(flags.Arg(0))
	if err != nil {
		return refuse("the package could not be opened: %v", err)
	}
	defer pkg.close()
	if !pkg.looksLikeOne() {
		return refuse("this is not a court package: it has no %s and no block", courtpkg.StatementFile)
	}

	v := &verifier{pkg: pkg, out: stdout}
	v.check(key, roots, given)
	v.summary()
	if v.failed {
		v.line("RESULT: FAILED")
		return exitFailed
	}
	v.line("RESULT: PASSED")
	return exitPassed
}
