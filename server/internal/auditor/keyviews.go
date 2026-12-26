package auditor

// What the main server, the signing programs and this server's own page are told of the keys (F6.21, ADR-049).

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// getKeyChange answers the main server's pages.
func (a *Auditor) getKeyChange(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	change, err := a.waitingKeyChange(r.Context())
	if err != nil {
		log.Print(err)
		http.Error(w, "the change of key could not be read", http.StatusInternalServerError)
		return
	}
	answerJSON(w, "the change of key", map[string]any{"change": change})
}

// getKeyChangeBlock answers the main server with the block to save; its content is null when none waits.
func (a *Auditor) getKeyChangeBlock(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	s, err := a.KeyChangeBlock(r.Context())
	if err != nil {
		log.Print(err)
		http.Error(w, "the change of key could not be read", http.StatusInternalServerError)
		return
	}
	var out struct {
		Content    []byte             `json:"content"`
		Signatures []ledger.Signature `json:"signatures"`
	}
	if s != nil {
		out.Content, out.Signatures = s.Content, s.Signatures
	}
	answerJSON(w, "the block of the change of key", out)
}

// routeKeys is the audit entry of a signing program that asks for the changes of key.
const routeKeys = "GET /keys"

// SentKeyChange is a change of key as a signing program gets it: the block and this server's receipt of it.
type SentKeyChange struct {
	Envelope []byte         `json:"envelope"`
	Receipt  ledger.Receipt `json:"receipt"`
}

// getKeys answers a signing program whose installed key no longer checks an answer: every change, oldest first.
func (a *Auditor) getKeys(w http.ResponseWriter, r *http.Request) {
	call, ok := a.caller(w, r, routeKeys)
	if !ok {
		return
	}
	out := []SentKeyChange{}
	err := each(r.Context(), a.conn, func(rows *sql.Rows) error {
		var n int64
		var envelope []byte
		if err := rows.Scan(&n, &envelope); err != nil {
			return err
		}
		out = append(out, SentKeyChange{Envelope: envelope, Receipt: ledger.Receipt{N: n}})
		return nil
	}, `SELECT n, envelope FROM (SELECT n, envelope FROM public.blocks WHERE case_ref IS NULL
		AND position('"content":{"action":"auditor.key_changed"'::bytea in envelope) > 0) c ORDER BY n`)
	for i := range out {
		if err != nil {
			break
		}
		out[i].Receipt, err = storedReceipt(r.Context(), a.conn, out[i].Receipt.N)
		if errors.Is(err, sql.ErrNoRows) {
			err = errors.New("a change of key has no receipt")
		}
	}
	if err != nil {
		call.fault(err)
		return
	}
	if len(out) == 0 {
		call.sendNothing()
		return
	}
	call.send(out)
}

func (a *Auditor) pageKeys(r *http.Request) (any, error) {
	ctx := r.Context()
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return nil, err
	}
	change, err := a.waitingKeyChange(ctx)
	if err != nil {
		return nil, err
	}
	// The new key that the command made and no block brings in yet.
	ready := ""
	if a.ownChange(keys, ledger.KeyChange{Old: keys.Last(), New: a.key.Public()}) == nil {
		ready = ledger.Fingerprint(a.key.Public())
	}
	// The old private key can be destroyed once a planned change is recorded: no record of it waits then.
	made := keys.Changes()
	canGo := len(made) > 0 && made[len(made)-1].Reason == ledger.KeyPlanned && a.private(made[len(made)-1].Old) != nil
	return map[string]any{"keys": keys.Ranges(), "new_key": ready, "old_key_here": a.private(keys.Last()) != nil,
		"old_key_can_go": canGo, "change": change}, nil
}

func (a *Auditor) postKeyChange(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		Reason string `json:"reason"`
	}
	if !readBody(w, r, &f) {
		return
	}
	content, err := a.ProposeKeyChange(r.Context(), sess.UserID, f.Reason)
	if err != nil {
		answerError(w, err)
		return
	}
	answer(w, map[string]any{"content": content})
}

func (a *Auditor) signKeyPage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	a.signPrepared(w, r, sess, func(p prepared) error {
		if p.action != ledger.ActionKeyChanged {
			return refusedf("this content is not of a change of key")
		}
		return nil
	})
}

// Keys reads which key counts for what, from this server's own blocks.
func (a *Auditor) Keys(ctx context.Context) (ledger.Keys, error) { return a.keys(ctx, a.conn) }
