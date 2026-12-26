package auditor

import (
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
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

// Handler serves the calls of the main server (SDS §11): GET /cases/{ref}, the signed
// count of a case; POST /checks, a case that failed its check; POST /checks/full, a full check asked for at
// once, answered before the check runs; POST /dblog, records of the command log (SDS §6); POST /events, audit
// events (FR-LOG-01); GET and POST /clock, the time and how far the main server is off (FR-AUD-08); GET /heads, the
// signed heads of the audit log and the alerts (FR-AUD-13); and POST
// /blocks, one envelope in, its receipt out. The
// header Cms-Server-Time holds the main server's clock (RFC 3339). A refusal is
// status 409 with {"check": n, "error": text}, and "next": the number this server waits for, when the block is ahead
// of its copy. The header Cms-Receipt holds the receipt that the main server already has for the block. A block of a held case is stored and answered with 423.
// Every signed count lists what is on hold; GET /holds is the one with no case. GET /system-blocks gives the hold
// blocks to add to the ledger, GET /incidents the holds that last, GET /maintenance the maintenance window, and POST /incidents/{alert}/sign takes the
// Lab Manager's signature. GET /key-change gives the change of this server's key that waits, and GET
// /key-change/block the one that both signed and that has not arrived as a block (ADR-049).
// It must be served with ServerTLS; a request without a client certificate is refused. With LogHasItsOwnAddress,
// POST /dblog is not here but at LogHandler.
func (a *Auditor) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /blocks", a.postBlock)
	if !a.LogHasItsOwnAddress {
		mux.HandleFunc("POST /dblog", a.postLog)
	}
	mux.HandleFunc("POST /events", a.postEvents)
	mux.HandleFunc("GET /clock", a.getClock)
	mux.HandleFunc("POST /clock", a.postClock)
	mux.HandleFunc("GET /cases/{ref}", a.getCase)
	mux.HandleFunc("POST /cases/{ref}/export", a.postExport) // the court package's part (court.go)
	mux.HandleFunc("POST /checks", a.postCheck)
	mux.HandleFunc("POST /checks/full", a.postFullCheck)
	mux.HandleFunc("GET /holds", a.getCase) // the same answer, with no case
	mux.HandleFunc("GET /heads", a.getHeads)
	mux.HandleFunc("GET /system-blocks", a.getSystemBlocks)
	mux.HandleFunc("GET /alerts", a.getAlerts)
	mux.HandleFunc("GET /incidents", a.getIncidents)
	mux.HandleFunc("GET /maintenance", a.getMaintenance)
	mux.HandleFunc("POST /incidents/{alert}/sign", a.postSign)
	mux.HandleFunc("GET /key-change", a.getKeyChange)
	mux.HandleFunc("GET /key-change/block", a.getKeyChangeBlock)
	return mux
}

// LogHandler serves POST /dblog alone, on the address of the command log. It must be served with ServerTLS and
// the certificate of the program that forwards the log, so that the account of the web server cannot post lines.
func (a *Auditor) LogHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /dblog", a.postLog)
	return mux
}

// fromMain refuses a request without a client certificate. ServerTLS has already refused every certificate but
// the main server's.
func fromMain(w http.ResponseWriter, r *http.Request) bool {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "a client certificate is required", http.StatusForbidden)
		return false
	}
	return true
}

func (a *Auditor) postBlock(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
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
	// A missing or unreadable clock is the zero time: the block is marked late.
	mainClock, err := time.Parse(time.RFC3339, r.Header.Get("Cms-Server-Time"))
	if err != nil {
		mainClock = time.Time{}
	}
	receipt, err := a.receive(r.Context(), envelope, mainClock, heldReceipt(r))
	var refused *Refusal
	switch {
	case errors.Is(err, ErrHeld):
		http.Error(w, err.Error(), http.StatusLocked)
		return
	case errors.As(err, &refused):
		log.Print(err)
		// The main server sent a block that is not accepted: an alert at once (D-54). If it cannot be stored, the
		// answer is not a refusal, so the block is sent again and the alert with it.
		if aerr := a.refusedAlert(r.Context(), envelope, refused.Check); aerr != nil {
			log.Print(aerr)
			http.Error(w, "the block could not be stored", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		answer := struct {
			Check int    `json:"check"`
			Error string `json:"error"`
			Next  int64  `json:"next,omitempty"`
		}{refused.Check, refused.Error(), refused.Next}
		if err := json.NewEncoder(w).Encode(answer); err != nil {
			log.Printf("auditor: answer a refusal: %v", err) // the block is sent again
		}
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

// heldReceipt is the receipt that the main server says it holds for the block: the header Cms-Receipt, its JSON in
// base64. nil when there is none that can be read; receive checks its signature.
func heldReceipt(r *http.Request) *ledger.Receipt {
	header := r.Header.Get("Cms-Receipt")
	if header == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(header)
	var out ledger.Receipt
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		log.Printf("auditor: the header Cms-Receipt could not be read, the block is taken as a new one: %v", err)
		return nil
	}
	return &out
}

func (a *Auditor) postFullCheck(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	a.askFullCheck()
	w.WriteHeader(http.StatusAccepted)
}
