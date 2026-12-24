// Command cms-signer is the signing program on the officer's computer
// (ADR-017). It listens on 127.0.0.1 only and signs with the DSC token through
// the PKCS#11 driver that came with the token.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/token"
)

func main() {
	driver := flag.String("driver", "", "path of the PKCS#11 driver of the DSC token")
	origin := flag.String("origin", "", "address of the Case Management System, for example https://cms.lab.example")
	auditorOrigin := flag.String("auditor-origin", "", "address of the Auditor server's pages, only on the Auditor's computer")
	port := flag.Int("port", 47615, "port on 127.0.0.1")
	var auditor auditorFlags
	auditor.register(flag.CommandLine)
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *driver, *origin, *auditorOrigin, *port, auditor); err != nil {
		fmt.Fprintln(os.Stderr, "cms-signer:", err)
		os.Exit(1)
	}
}

// run serves until ctx ends. Closing the token locks it.
func run(ctx context.Context, driver, origin, auditorOrigin string, port int, auditor auditorFlags) (err error) {
	link, err := auditor.link()
	if err != nil {
		return err
	}
	tk, err := token.Open(driver)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tk.Close()) }()

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	p, err := signer.New(signer.Config{Token: tk, Origin: origin, AuditorOrigin: auditorOrigin, Addr: addr, Now: wallClock, Open: openBrowser, Auditor: link})
	if err != nil {
		return err
	}
	defer p.Close() // an unfinished download leaves nothing behind
	l, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	// Only now: a second copy of the program cannot take the port, so it removes nothing of the first one.
	if err := p.RemoveLeftovers(); err != nil {
		return fmt.Errorf("reports folder: %w", err)
	}
	if link == nil {
		slog.Warn("cms-signer: no Auditor server is set, so receipts are not checked and reports cannot be collected")
	}
	// limit: no WriteTimeout, because reading and sending a large evidence file
	// takes as long as it takes. Only programs on this computer can connect.
	srv := &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()
	slog.Info("cms-signer is running", "address", addr, "origin", origin)

	// Apart from the tick below: asking the Auditor can take a while, and the idle lock must not wait for it.
	go func() {
		every := time.NewTicker(time.Second)
		defer every.Stop()
		for {
			select {
			case <-every.C:
				p.CheckReceipts()
			case <-ctx.Done():
				return
			}
		}
	}()

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := ""
	for {
		select {
		case now := <-tick.C:
			msg := ""
			if err := p.Tick(now); err != nil {
				msg = err.Error()
			}
			if msg != "" && msg != last { // once, not every second
				slog.Error("cms-signer: check the token", "err", msg)
			}
			last = msg
		case err := <-served:
			return err
		case <-ctx.Done():
			wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := srv.Shutdown(wait); err != nil {
				return errors.Join(err, srv.Close())
			}
			return nil
		}
	}
}

// wallClock is the computer's clock without Go's monotonic reading, which on Linux stands still while the
// computer sleeps: the 30 idle minutes (FR-AUTH-05) count the time asleep too.
func wallClock() time.Time { return time.Now().Round(0) }

// openBrowser shows the window in the officer's browser. Its output is thrown
// away: it could repeat the address, which holds the window's secret.
//
// limit: the address is an argument of the opener, so another account on the
// same computer could read it from the process list. Officers' computers have
// one user at a time; a shared computer needs another way to hand it over.
func openBrowser(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		name = "open"
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			slog.Error("cms-signer: the browser did not open", "opener", name, "err", err)
		}
	}()
	return nil
}
