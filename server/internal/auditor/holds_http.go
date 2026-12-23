package auditor

// The addresses of the holds (SDS §11). Every one answers the main server only.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func answerJSON(w http.ResponseWriter, what string, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("auditor: answer %s: %v", what, err) // the main server asks again
	}
}

func (a *Auditor) getHolds(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	nonce := r.URL.Query().Get("nonce")
	if nonce == "" || len(nonce) > maxNonce {
		http.Error(w, "a nonce of at most 64 characters is required", http.StatusBadRequest)
		return
	}
	list, err := a.holdList(r.Context(), nonce)
	if err != nil {
		log.Print(err)
		http.Error(w, "the holds could not be read", http.StatusInternalServerError)
		return
	}
	body, err := list.Bytes()
	if err != nil {
		log.Print(err)
		http.Error(w, "the holds could not be read", http.StatusInternalServerError)
		return
	}
	answerJSON(w, "the holds", struct {
		Body []byte `json:"body"`
		Sig  []byte `json:"sig"`
	}{body, list.Sig})
}

func (a *Auditor) getSystemBlocks(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	blocks, err := a.SystemBlocks(r.Context())
	if err != nil {
		log.Print(err)
		http.Error(w, "the blocks could not be read", http.StatusInternalServerError)
		return
	}
	// The content goes as bytes: a JSON encoder would write some characters of a text another way.
	type block struct {
		Content    []byte             `json:"content"`
		Signatures []ledger.Signature `json:"signatures"`
	}
	out := make([]block, len(blocks))
	for i, b := range blocks {
		out[i] = block{b.Content, b.Signatures}
	}
	answerJSON(w, "the system blocks", out)
}

// waitingIncident is one hold that lasts, as the main server is told of it. Content is the release to sign; it
// is empty until the Auditor has signed it.
type waitingIncident struct {
	Alert   int64     `json:"alert"`
	Case    string    `json:"case"`
	Since   time.Time `json:"since"`
	Content []byte    `json:"content"`
}

func (a *Auditor) waitingIncidents(ctx context.Context) ([]waitingIncident, error) {
	holds, err := a.Holds(ctx)
	if err != nil {
		return nil, err
	}
	out := []waitingIncident{}
	for _, h := range holds {
		if !h.Released.IsZero() {
			continue
		}
		w := waitingIncident{Alert: h.Alert, Case: h.CaseRef, Since: h.Since}
		p, known, err := a.newestPrepared(ctx, h, actionReleased)
		if err != nil {
			return nil, err
		}
		if known && len(p.signatures) > 0 {
			current, err := a.current(ctx, p)
			if err != nil {
				return nil, err
			}
			if current {
				w.Content = p.content
			}
		}
		out = append(out, w)
	}
	return out, nil
}

func (a *Auditor) getIncidents(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	incidents, err := a.waitingIncidents(r.Context())
	if err != nil {
		log.Print(err)
		http.Error(w, "the incidents could not be read", http.StatusInternalServerError)
		return
	}
	answerJSON(w, "the incidents", incidents)
}

// postSign takes a signature of a release that the main server passes on: the Lab Manager's.
func (a *Auditor) postSign(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	var body struct {
		Content   []byte           `json:"content"`
		Signature ledger.Signature `json:"signature"`
	}
	alert, err := strconv.ParseInt(r.PathValue("alert"), 10, 64)
	if err == nil {
		err = json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBlockBytes)).Decode(&body)
	}
	if err != nil {
		http.Error(w, "the request could not be read", http.StatusBadRequest)
		return
	}
	// The address names the incident, so the content must be of it.
	p, known, err := a.readPrepared(r.Context(), `content = $1`, body.Content)
	if err == nil && (!known || p.alert != alert || p.action != actionReleased) {
		err = refusedf("this content is not the release of incident %d", alert)
	}
	if err == nil {
		err = a.Sign(r.Context(), body.Content, body.Signature)
	}
	switch {
	case errors.Is(err, ErrRefused):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		log.Print(err)
		http.Error(w, "the signature could not be stored", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
