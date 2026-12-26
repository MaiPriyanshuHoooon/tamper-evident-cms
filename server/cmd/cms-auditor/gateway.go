package main

// The addresses that each take one thing with a certificate of its own: the recordings of the access gateway
// (FR-GW-01, ADR-038) and the database's command log (FR-ALR-02). And the command that writes the recordings out
// again.

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// checkOwnAddress checks the two settings of an address with a certificate of its own, name_listen and
// name_fingerprint, when either is there.
func checkOwnAddress(c config, name, listen, fingerprint string, others ...string) error {
	if listen == "" && fingerprint == "" {
		return nil
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		return fmt.Errorf("%s_listen must be an address with a port, and goes with %s_fingerprint", name, name)
	}
	for _, other := range append(others, c.Listen, c.ScreensListen, c.OfficersListen) {
		if _, taken, err := net.SplitHostPort(other); err == nil && taken == port {
			return fmt.Errorf("%s_listen must have a port of its own, not %s", name, port)
		}
	}
	if raw, err := hex.DecodeString(fingerprint); err != nil || len(raw) != 32 {
		return fmt.Errorf("%s_fingerprint must be 64 hex characters, and goes with %s_listen", name, name)
	}
	if strings.EqualFold(fingerprint, c.MainFingerprint) {
		return fmt.Errorf("%s_fingerprint must be that of a certificate of its own, not main_fingerprint", name)
	}
	return nil
}

func checkGateway(c config) error {
	return checkOwnAddress(c, "gateway", c.GatewayListen, c.GatewayFingerprint)
}

func checkDBLog(c config) error {
	if c.DBLogFingerprint != "" && strings.EqualFold(c.DBLogFingerprint, c.GatewayFingerprint) {
		return errors.New("dblog_fingerprint must be that of a certificate of its own, not gateway_fingerprint")
	}
	return checkOwnAddress(c, "dblog", c.DBLogListen, c.DBLogFingerprint, c.GatewayListen)
}

// serveOwnAddress starts an address that only the certificate with the given SHA-256 reaches; a failure of it
// afterwards is sent to failed. The caller closes the server.
func serveOwnAddress(name, listen, fingerprint string, handler http.Handler, cert tls.Certificate,
	failed chan<- error) (*http.Server, error) {
	var pin [32]byte
	if _, err := hex.Decode(pin[:], []byte(fingerprint)); err != nil { // checked by checkOwnAddress
		return nil, fmt.Errorf("%s_fingerprint: %w", name, err)
	}
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("configuration: %s_listen: %w", name, err)
	}
	server := &http.Server{
		Handler:           handler,
		TLSConfig:         auditor.ServerTLS(cert, pin),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("cms-auditor: %s_listen: listening on %s", name, listen)
	go func() {
		if err := server.ServeTLS(listener, "", ""); !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("%s_listen: %w", name, err)
		}
	}()
	return server, nil
}

// serveGateway starts the gateway's address. Without the settings nothing is started and the server is nil.
func serveGateway(c config, aud *auditor.Auditor, cert tls.Certificate, failed chan<- error) (*http.Server, error) {
	if c.GatewayListen == "" {
		log.Print("cms-auditor: warning: gateway_listen is not set: no recording of administrators' sessions is kept")
		return nil, nil
	}
	return serveOwnAddress("gateway", c.GatewayListen, c.GatewayFingerprint, aud.Gateway(), cert, failed)
}

// serveDBLog starts the address of the command log, in the same way.
func serveDBLog(c config, aud *auditor.Auditor, cert tls.Certificate, failed chan<- error) (*http.Server, error) {
	if c.DBLogListen == "" {
		log.Print("cms-auditor: warning: dblog_listen is not set: the database's command log is not received")
		return nil, nil
	}
	return serveOwnAddress("dblog", c.DBLogListen, c.DBLogFingerprint, aud.LogHandler(), cert, failed)
}

// recordings writes what the Auditor holds of the gateway's sessions into a new folder, and lists them.
func recordings(ctx context.Context, path string, args []string) (err error) {
	if path == "" || len(args) != 1 {
		return errors.New("recordings: give -config and one new folder")
	}
	c, err := readConfig(path)
	if err != nil {
		return err
	}
	conn, err := sql.Open("pgx", c.Database)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	// Reading recordings signs nothing and checks no signature: no key and no roots are needed.
	list, err := auditor.New(conn, nil, time.Now, nil).ExportRecordings(ctx, args[0])
	if err != nil {
		return err
	}
	for _, s := range list {
		state := "ended"
		if !s.Ended {
			state = "not ended"
		}
		fmt.Printf("%s  %s  %s\n", s.Session, s.Who, state)
	}
	fmt.Printf("%d recordings written; replay one with: sudoreplay -d %s <name>\n", len(list), args[0])
	return nil
}
