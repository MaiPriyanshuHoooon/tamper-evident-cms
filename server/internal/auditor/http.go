package auditor

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/pin"
)

// ServerTLS is the Auditor's TLS set-up: TLS 1.3, its own certificate, and no
// client but the main server's certificate, named by its SHA-256.
func ServerTLS(cert tls.Certificate, mainFingerprint [32]byte) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		// No authority is consulted: VerifyConnection accepts one certificate only.
		ClientAuth:       tls.RequireAnyClientCert,
		VerifyConnection: pin.Verify(mainFingerprint),
		// Every connection makes a full handshake.
		SessionTicketsDisabled: true,
	}
}

// Handler serves POST /blocks: one envelope in, its receipt out (SDS §11).
// It must be served with ServerTLS; a request without a client certificate is refused.
func (a *Auditor) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /blocks", a.postBlock)
	return mux
}

func (a *Auditor) postBlock(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "a client certificate is required", http.StatusForbidden)
		return
	}
	envelope, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBlockBytes))
	if err != nil {
		status := http.StatusBadRequest
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		log.Printf("auditor: read block: %v", err)
		http.Error(w, "the block could not be read", status)
		return
	}
	receipt, err := a.Receive(r.Context(), envelope)
	switch {
	case errors.Is(err, ErrRefused):
		log.Print(err)
		http.Error(w, err.Error(), http.StatusConflict)
		return
	case err != nil:
		log.Print(err)
		http.Error(w, "the block could not be stored", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(receipt); err != nil {
		log.Printf("auditor: answer for block %d: %v", receipt.N, err) // the block is sent again
	}
}
