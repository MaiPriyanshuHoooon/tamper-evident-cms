package feed

// What the main server asks about the holds (SDS §7, §11).

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func newNonce() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(random[:]), nil
}

// Holds asks the Auditor for the signed list of what is on hold. It returns a list only when the Auditor's key
// signed it and it carries the nonce of this request. ErrNoAnswer tells that none came.
func (s *Sender) Holds(ctx context.Context) (ledger.HoldList, error) {
	fail := func(err error) (ledger.HoldList, error) { return ledger.HoldList{}, fmt.Errorf("feed: holds: %w", err) }
	nonce, err := newNonce()
	if err != nil {
		return fail(err)
	}
	status, answer, err := s.ask(ctx, http.MethodGet, "nonce="+nonce, nil, "holds")
	if err != nil {
		return fail(err)
	}
	if status != http.StatusOK {
		return fail(fmt.Errorf("the Auditor answered status %d: %.300q", status, answer))
	}
	var w struct {
		Body []byte `json:"body"`
		Sig  []byte `json:"sig"`
	}
	if err := json.Unmarshal(answer, &w); err != nil {
		return fail(fmt.Errorf("the answer is not a signed list: %w", err))
	}
	list, err := s.VerifyHolds(w.Body, w.Sig)
	if err != nil {
		return fail(err)
	}
	if list.Nonce != nonce {
		return fail(errors.New("the answer is not to this request"))
	}
	return list, nil
}

// VerifyHolds checks a signed list of holds, as received or as stored, with the Auditor's key.
func (s *Sender) VerifyHolds(body, sig []byte) (ledger.HoldList, error) {
	list, err := ledger.ParseHoldList(body, sig)
	if err != nil {
		return ledger.HoldList{}, err
	}
	if err := list.Verify(s.auditorKey); err != nil {
		return ledger.HoldList{}, err
	}
	return list, nil
}
