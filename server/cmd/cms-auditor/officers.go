package main

// The address for the officers' signing programs (F6.15): its own port, with its own TLS setting and its own calls.
// Nothing of the main server's link is served there.

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// checkOfficersListen refuses an officers_listen whose port is also the port of another of this program's addresses.
func checkOfficersListen(officers string, others ...string) error {
	if officers == "" {
		return nil
	}
	_, port, err := net.SplitHostPort(officers)
	if err != nil || port == "" {
		return errors.New("officers_listen must be an address with a port, such as \":8446\"")
	}
	for _, other := range others {
		if _, taken, err := net.SplitHostPort(other); err == nil && taken == port {
			return fmt.Errorf("officers_listen must have a port of its own, not %s", port)
		}
	}
	return nil
}

// serveOfficers starts the officers' address. A failure of it afterwards is sent to failed. The caller closes the
// server. Without the setting nothing is started and the server is nil.
func serveOfficers(address string, aud *auditor.Auditor, cert tls.Certificate, failed chan<- error) (*http.Server, error) {
	if address == "" {
		log.Print("cms-auditor: warning: officers_listen is not set: Investigating Officers cannot collect reports")
		return nil, nil
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("officers_listen: %w", err)
	}
	server := &http.Server{
		Handler:           aud.Officers(),
		TLSConfig:         auditor.OfficerTLS(cert),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      time.Minute,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("cms-auditor: listening for signing programs on %s", address)
	go func() {
		if err := server.ServeTLS(listener, "", ""); !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("officers_listen: %w", err)
		}
	}()
	return server, nil
}
