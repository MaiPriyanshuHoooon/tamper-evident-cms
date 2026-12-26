// Command cms-setup sets up the signing program on an officer's Windows computer, checks it and takes it out again,
// and starts it when the officer signs in to Windows (F10.8, ADR-053). It uses no network and keeps no secret.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const usage = `Set-up of CMS Signing Program on an officer's computer.

Run these from a command prompt opened as administrator, in the folder that holds this program:
  cms-setup.exe install   sets up, or brings up to date, from station.json and the files beside this program;
                          before it first trusts the laboratory's certificate it shows it and waits for yes
  cms-setup.exe check     says whether everything is as it should be
  cms-setup.exe remove    takes it out again
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cms-setup:", err)
		// Started at sign-in the window would close at once, and nobody could read why.
		if len(os.Args) > 1 && os.Args[1] == "start" {
			fmt.Fprintln(os.Stderr, "The signing program is not running. Tell your IT staff, then press Enter.")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // only holds the window open
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	if runtime.GOOS != "windows" {
		return errors.New("this program sets up Windows computers only")
	}
	programs, windows := os.Getenv("ProgramFiles"), os.Getenv("SystemRoot")
	if programs == "" || windows == "" {
		return errors.New("Windows did not say where its folders are (ProgramFiles, SystemRoot)")
	}
	// The folder is fixed: under Program Files only an administrator can change what is in it.
	s := &station{dir: filepath.Join(programs, "CMS Signing Program"), system32: filepath.Join(windows, "System32"), run: runProgram, out: os.Stdout, in: os.Stdin}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	from := filepath.Dir(self)
	switch args[0] {
	case "install":
		flags := flag.NewFlagSet("install", flag.ContinueOnError)
		config := flags.String("config", filepath.Join(from, configName), "the settings file prepared by the IT staff")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		return s.install(from, *config)
	case "check":
		return s.check()
	case "remove":
		if strings.EqualFold(from, s.dir) {
			return errors.New("Windows cannot delete a running program: run remove from the folder you installed from")
		}
		return s.remove()
	case "start":
		program, signerArgs, err := s.command()
		if err != nil {
			return err
		}
		cmd := exec.Command(program, signerArgs...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	return fmt.Errorf("unknown command %q\n%s", args[0], usage)
}

// runProgram runs a program of Windows. A program that ran and refused gives its exit code, not an error.
func runProgram(program string, args ...string) (string, int, error) {
	out, err := exec.Command(program, args...).CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(out), exit.ExitCode(), nil
	}
	return string(out), 0, err
}
