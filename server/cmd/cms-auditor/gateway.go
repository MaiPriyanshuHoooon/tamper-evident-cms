package main

// The access gateway (FR-GW-01, ADR-038): the address that takes its recordings, and the command that writes
// them out again.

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
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// checkGateway checks the two settings of the gateway, when either is there.
func checkGateway(c config) error {
	if c.GatewayListen == "" && c.GatewayFingerprint == "" {
		return nil
	}
	_, port, err := net.SplitHostPort(c.GatewayListen)
	if err != nil || port == "" {
		return errors.New("gateway_listen must be an address with a port, and goes with gateway_fingerprint")
	}
	for _, other := range []string{c.Listen, c.ScreensListen, c.OfficersListen} {
		if _, taken, err := net.SplitHostPort(other); err == nil && taken == port {
			return fmt.Errorf("gateway_listen must have a port of its own, not %s", port)
		}
	}
	if raw, err := hex.DecodeString(c.GatewayFingerprint); err != nil || len(raw) != 32 {
		return errors.New("gateway_fingerprint must be 64 hex characters, and goes with gateway_listen")
	}
	if c.GatewayFingerprint == c.MainFingerprint {
		return errors.New("gateway_fingerprint must be that of the gateway's own certificate, not main_fingerprint")
	}
	return nil
}

// serveGateway starts the gateway's address; a failure of it afterwards is sent to failed. The caller closes the
// server. Without the settings nothing is started and the server is nil.
func serveGateway(c config, aud *auditor.Auditor, cert tls.Certificate, failed chan<- error) (*http.Server, error) {
	if c.GatewayListen == "" {
		log.Print("cms-auditor: warning: gateway_listen is not set: no recording of administrators' sessions is kept")
		return nil, nil
	}
	var fingerprint [32]byte
	if _, err := hex.Decode(fingerprint[:], []byte(c.GatewayFingerprint)); err != nil { // checked by checkGateway
		return nil, fmt.Errorf("gateway_fingerprint: %w", err)
	}
	listener, err := net.Listen("tcp", c.GatewayListen)
	if err != nil {
		return nil, fmt.Errorf("configuration: gateway_listen: %w", err)
	}
	server := &http.Server{
		Handler:           aud.Gateway(),
		TLSConfig:         auditor.ServerTLS(cert, fingerprint),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("cms-auditor: listening for the gateway on %s", c.GatewayListen)
	go func() {
		if err := server.ServeTLS(listener, "", ""); !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("gateway_listen: %w", err)
		}
	}()
	return server, nil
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
