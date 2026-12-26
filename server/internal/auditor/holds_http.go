package auditor

// The addresses of the holds (SDS §11). Every one answers the main server only.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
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

// answerBudget is the most bytes of one list given to the main server, below the 4 MiB that it reads (feed).
const answerBudget = 3 << 20

// fitting keeps the first items whose JSON together stays within budget, and at least one. The rest are given
// when the first are done with.
//
// limit: an incident left out of the list cannot be signed on the main server until an earlier one is released.
func fitting[T any](items []T, budget int) []T {
	size := 0
	for i, item := range items {
		raw, err := json.Marshal(item)
		if err != nil {
			return items // the encoding of the answer reports it
		}
		if size += len(raw) + 1; i > 0 && size > budget {
			return items[:i]
		}
	}
	return items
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
	answerJSON(w, "the system blocks", fitting(out, answerBudget))
}

// waitingIncident is one hold that lasts, as the main server is told of it. Content is the release to sign; it
// is empty until the Auditor has signed it.
type waitingIncident struct {
	Alert       int64     `json:"alert"`
	Case        string    `json:"case"`
	Since       time.Time `json:"since"`
	Differences []any     `json:"differences"`
	More        int64     `json:"more_differences,omitempty"`
	Content     []byte    `json:"content"`
	// Ended is set when the hold ended by itself: work goes on, and the signatures are missing (D-74).
	Ended *time.Time `json:"ended,omitempty"`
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
		w := waitingIncident{Alert: h.Alert, Case: h.CaseRef, Since: h.Since, Ended: endedAt(h)}
		if w.Differences, w.More, err = a.signedDifferences(ctx, h); err != nil {
			return nil, err
		}
		p, known, err := a.newestPrepared(ctx, h, actionReleased)
		if err != nil {
			return nil, err
		}
		if known && len(p.signatures) > 0 {
			current, err := a.current(ctx, a.conn, p)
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
	// Those that wait for the second signature come first, then those of the whole ledger.
	rank := func(w waitingIncident) int {
		switch {
		case w.Content != nil:
			return 0
		case w.Case == wholeLedger:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(incidents, func(a, b waitingIncident) int { return cmp.Compare(rank(a), rank(b)) })
	answerJSON(w, "the incidents", fitting(incidents, answerBudget))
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
	p, known, err := a.readPrepared(r.Context(), a.conn, `content = $1`, body.Content)
	// A text of a maintenance window is of no incident: its number is 0.
	if err == nil && (!known || p.alert != alert || p.action != actionReleased && !isWindowAction(p.action) &&
		p.action != ledger.ActionKeyChanged) {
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
