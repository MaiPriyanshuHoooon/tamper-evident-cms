// Command demo starts the whole system on one computer with made-up officers and cases, and stops it again
// (M10 F10.9, ADR-048; "make demo"). It is not part of an installation: "make release" does not build it.
//
//	demo start -web <folder> -web-auditor <folder>
//	demo stop
//
// Everything it makes lies in one new folder: CMS_DEMO_DIR, or cms-demo-<user number> in /tmp.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// The addresses of the demo, all on this computer only. The web pages call the signing program on 47615.
	mainAddr        = "127.0.0.1:18443"
	linkAddr        = "127.0.0.1:18444" // the Auditor's link with the main server
	auditorAddr     = "127.0.0.1:18445" // the Auditor's pages
	officersAddr    = "127.0.0.1:18446" // the Auditor's address for signing programs
	logAddr         = "127.0.0.1:18441" // the Auditor's address for the database's command log
	deskAddr        = "127.0.0.1:18440" // the demo's own page: the tokens and the codes
	signerAddr      = "127.0.0.1:47615"
	mainDBPort      = 15432
	auditorDBPort   = 15433
	markerName      = "made-by-cms-demo"
	lockName        = "lock"
	pidName         = "pid"
	infoName        = "demo.json"
	logName         = "demo.log"
	startingAtMost  = 4 * time.Minute
	stoppingAtMost  = 40 * time.Second
	module          = "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server"
	alreadyMessage  = "a demo is already here, in %s: stop it first with \"make demo-stop\""
	notMineMessage  = "%s is not a folder that this demo made, so nothing in it is touched"
	installedFolder = "this computer holds an installation of the system (/%s): the demo is not started on it"
)

var listeners = []string{mainAddr, linkAddr, logAddr, auditorAddr, officersAddr, deskAddr, signerAddr,
	"127.0.0.1:" + strconv.Itoa(mainDBPort), "127.0.0.1:" + strconv.Itoa(auditorDBPort)}

func main() {
	// Settings of PostgreSQL from the shell could send a connection to another database: none is kept.
	for _, e := range os.Environ() {
		if name, _, _ := strings.Cut(e, "="); strings.HasPrefix(name, "PG") && name != "PG_BIN" {
			os.Unsetenv(name)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("give start or stop")
	}
	dir := os.Getenv("CMS_DEMO_DIR")
	if dir == "" {
		dir = "/tmp/cms-demo-" + strconv.Itoa(os.Getuid())
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	web := flags.String("web", "", "folder of the built web pages")
	webAuditor := flags.String("web-auditor", "", "folder of the built pages of the Auditor")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "start":
		return start(ctx, dir, *web, *webAuditor)
	case "serve": // started by start, in the background
		return serve(ctx, dir, *web, *webAuditor)
	case "stop":
		removed, err := stopDemo(dir)
		switch {
		case err != nil:
		case removed:
			fmt.Printf("The demo is stopped and its folder %s is removed.\n", dir)
		default:
			fmt.Printf("No demo is running: there is no folder %s.\n", dir)
		}
		return err
	}
	return errors.New("give start or stop")
}

// notAnInstallation refuses a computer that holds the programs or the settings of an installation, as the
// installation guide places them. root is "/" but in tests.
func notAnInstallation(root string) error {
	for _, folder := range []string{"opt/cms", "etc/cms", "etc/cms-auditor", "etc/cms-dblog", "etc/cms-backup", "etc/cms-gateway"} {
		if _, err := os.Lstat(filepath.Join(root, folder)); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf(installedFolder, folder)
		}
	}
	return nil
}

// start makes the folder, builds the two servers into it and runs "serve" in the background until it is ready.
func start(ctx context.Context, dir, web, webAuditor string) (err error) {
	if err := notAnInstallation("/"); err != nil {
		return err
	}
	if web == "" || webAuditor == "" {
		return errors.New("start: give -web and -web-auditor")
	}
	if web, err = filepath.Abs(web); err != nil {
		return err
	}
	if webAuditor, err = filepath.Abs(webAuditor); err != nil {
		return err
	}
	for _, folder := range []string{web, webAuditor} {
		if _, err := os.Stat(filepath.Join(folder, "index.html")); err != nil {
			return fmt.Errorf("the web pages are not built (make demo builds them): %w", err)
		}
	}
	if _, err := postgresBin(); err != nil {
		return err
	}
	// The folder must be new: the demo never takes over a database or a file that is there.
	if err := os.Mkdir(dir, 0o700); errors.Is(err, fs.ErrExist) {
		return fmt.Errorf(alreadyMessage, dir)
	} else if err != nil {
		return err
	}
	ready := false
	defer func() {
		if !ready {
			_, serr := stopDemo(dir)
			err = errors.Join(err, serr)
		}
	}()
	if err := os.WriteFile(filepath.Join(dir, markerName), nil, 0o600); err != nil {
		return err
	}
	// As root, PostgreSQL runs as the account postgres, which must pass through this folder to reach its own.
	if os.Getuid() == 0 {
		if err := os.Chmod(dir, 0o711); err != nil {
			return err
		}
	}
	for _, address := range listeners {
		l, err := net.Listen("tcp4", address)
		if err != nil {
			return fmt.Errorf("the address %s is in use, so the demo cannot start: close the program that uses it (%w)", address, err)
		}
		if err := l.Close(); err != nil {
			return err
		}
	}

	fmt.Println("Starting the demo. This takes about a minute.")
	bin := filepath.Join(dir, "bin") + string(filepath.Separator)
	build := exec.CommandContext(ctx, "go", "build", "-o", bin,
		module+"/cmd/cms-server", module+"/cmd/cms-auditor", module+"/internal/demo")
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %w\n%s", err, out)
	}

	// Every process of the demo keeps this file open and so keeps its lock: stop knows from it whether one is left.
	lock, err := os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, logName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	server := exec.Command(filepath.Join(bin, "demo"), "serve", "-web", web, "-web-auditor", webAuditor)
	server.Env = append(os.Environ(), "CMS_DEMO_DIR="+dir)
	server.Stdout, server.Stderr, server.ExtraFiles = logFile, logFile, []*os.File{lock}
	server.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // goes on when this command and the terminal end
	if err := server.Start(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, pidName), []byte(strconv.Itoa(server.Process.Pid)), 0o600); err != nil {
		return errors.Join(err, server.Process.Signal(syscall.SIGTERM))
	}
	ended := make(chan error, 1)
	go func() { ended <- server.Wait() }()
	wait, cancel := context.WithTimeout(ctx, startingAtMost)
	defer cancel()
	for {
		select {
		case <-ended:
			return fmt.Errorf("the demo did not start:\n%s", tail(filepath.Join(dir, logName)))
		case <-wait.Done():
			return fmt.Errorf("the demo did not start in time:\n%s", tail(filepath.Join(dir, logName)))
		case <-time.After(200 * time.Millisecond):
		}
		raw, err := os.ReadFile(filepath.Join(dir, infoName))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var in info
		if err == nil {
			err = json.Unmarshal(raw, &in)
		}
		if err != nil {
			return err
		}
		ready = true
		in.print(os.Stdout, dir)
		return nil
	}
}

// tail is the end of the log, for the message of a start that failed.
func tail(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	if len(b) > 4000 {
		b = b[len(b)-4000:]
	}
	return string(b)
}

// stopDemo ends the processes of the demo and removes its folder, and nothing else.
func stopDemo(dir string) (removed bool, err error) {
	fi, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	owner, ok := fi.Sys().(*syscall.Stat_t)
	_, markerErr := os.Lstat(filepath.Join(dir, markerName))
	if !fi.IsDir() || !ok || int(owner.Uid) != os.Getuid() || markerErr != nil {
		return false, fmt.Errorf(notMineMessage, dir)
	}
	if err := endProcesses(dir); err != nil {
		return false, err
	}
	return true, os.RemoveAll(dir)
}

func endProcesses(dir string) error {
	lock, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // nothing was started
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	free := func(within time.Duration) bool {
		for end := time.Now().Add(within); ; time.Sleep(100 * time.Millisecond) {
			if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
				return true
			}
			if time.Now().After(end) {
				return false
			}
		}
	}
	if free(0) {
		return nil // no process of the demo is left
	}
	raw, err := os.ReadFile(filepath.Join(dir, pidName))
	if err != nil {
		return fmt.Errorf("processes of the demo are running and their number is not known: %w", err)
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil || pid <= 1 {
		return fmt.Errorf("%s does not hold a process number", pidName)
	}
	// The lock is held, so the number is still that of the demo: first ask, then end its whole group.
	for _, step := range []struct {
		to     int
		signal syscall.Signal
		wait   time.Duration
	}{{pid, syscall.SIGTERM, stoppingAtMost}, {-pid, syscall.SIGQUIT, 5 * time.Second}, {-pid, syscall.SIGKILL, 5 * time.Second}} {
		if err := syscall.Kill(step.to, step.signal); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("stop the demo: %w", err)
		}
		if free(step.wait) {
			return nil
		}
	}
	return errors.New("a process of the demo does not end")
}

// info is what a person needs to use the demo. It is written to the folder of the demo, which only its user reads.
type info struct {
	Main, Auditor, Desk, Signer, CA string
	Officers                        []officerInfo
	Cases                           map[string]string
}

type officerInfo struct {
	ID, Name, Role, Password, PIN, TOTP, AuditorTOTP string
}

func (in info) print(w io.Writer, dir string) {
	fmt.Fprintf(w, `
The demo is running. It is made up: never put real case data into it.

1. Open the demo's page. It shows each officer's password and one-time code, and puts an officer's DSC token in:
     %s
2. Open the system (the Auditor has pages of its own):
     Main server:    %s
     Auditor server: %s
   The browser warns that it does not know the certificate. Choose "Advanced", then go on to the page. Use Chrome,
   Edge or Firefox.
3. To sign in: put the officer's token in on the demo's page, then give the user ID, password and code on the
   sign-in page. The signing program's window asks for the token PIN. If a sign-in is refused just after the
   start, wait for the next code.

`, in.Desk, in.Main, in.Auditor)
	fmt.Fprintf(w, "   %-14s %-12s %-20s %s\n", "User ID", "Role", "Password", "Token PIN")
	for _, o := range in.Officers {
		fmt.Fprintf(w, "   %-14s %-12s %-20s %s\n", o.ID, o.Role, o.Password, o.PIN)
	}
	fmt.Fprintf(w, `
   Authenticator keys, to add to an authenticator app if you prefer it to the demo's page:
`)
	for _, o := range in.Officers {
		fmt.Fprintf(w, "   %-14s %s", o.ID, o.TOTP)
		if o.AuditorTOTP != "" {
			fmt.Fprintf(w, "   (Auditor server: %s)", o.AuditorTOTP)
		}
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, `
Cases: %s just registered, %s in examination, %s released, and %s where a record was changed
directly in the database, so that it is on hold and there is an alert.

Stop the demo and remove everything it made (%s):
     make demo-stop

`, in.Cases["registered"], in.Cases["examination"], in.Cases["released"], in.Cases["changed"], dir)
}
