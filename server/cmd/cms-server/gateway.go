package main

// The access gateway (FR-GW-01, ADR-038). "gatewaylog" runs on the gateway and copies sudo's recordings to the
// Auditor server. "gateway-check" runs on an administrator's computer and tries the direct ways in.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"syscall"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
)

// forwardRecordings sends the gateway's recordings to the Auditor until ctx ends. Its configuration is that of
// "dblog": log_dir is sudo's folder of recordings, and the certificate is the gateway's own.
func forwardRecordings(ctx context.Context, path string) error {
	c, tlsCfg, err := readForwarding(path)
	if err != nil {
		return err
	}
	recorder, err := dblog.NewRecorder(c.LogDir, c.Place, c.AuditorURL, tlsCfg)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	slog.Info("cms-server: sending the gateway's recordings", "from", c.LogDir)
	return keepSending(ctx, "the gateway's recordings", recorder.Forward)
}

// How long one address is tried. A firewall that drops gives no answer at all.
const dialFor = 3 * time.Second

// gatewayCheck fails when an address of refused takes a connection, and when one of open does not: without that,
// a computer off the network would pass. What cannot be read as an address is a failure, never a refusal.
func gatewayCheck(ctx context.Context, open, refused string) error {
	var faults []error
	try := func(address string) (answered bool, ok bool) {
		conn, err := (&net.Dialer{Timeout: dialFor}).DialContext(ctx, "tcp", address)
		if err == nil {
			conn.Close()
			return true, true
		}
		var dns *net.DNSError
		var addr *net.AddrError
		var timeout net.Error
		switch {
		case errors.As(err, &dns), errors.As(err, &addr):
		case errors.As(err, &timeout) && timeout.Timeout(), errors.Is(err, syscall.ECONNREFUSED),
			errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EACCES),
			errors.Is(err, syscall.EPERM):
			return false, true
		}
		faults = append(faults, fmt.Errorf("%s could not be tried: %w", address, err))
		return false, false
	}
	for _, address := range strings.Split(open, ",") {
		if answered, ok := try(address); ok && !answered {
			faults = append(faults, fmt.Errorf("%s does not answer: this check must run on the network, with the servers on", address))
		} else if answered {
			fmt.Println("answers, as it must:", address)
		}
	}
	for _, address := range strings.Split(refused, ",") {
		switch answered, ok := try(address); {
		case answered:
			faults = append(faults, fmt.Errorf("%s answers: a direct way in is open", address))
		case ok:
			fmt.Println("refused:", address)
		}
	}
	return errors.Join(faults...)
}
