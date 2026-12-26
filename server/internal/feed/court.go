package feed

// What the main server asks for a court package (SDS §11).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ErrNoCheckpoint is in the error when the Auditor has no signed checkpoint that covers every block asked about.
var ErrNoCheckpoint = errors.New("feed: the Auditor has not yet checked every block; try after its next full check")

// maxCourtAnswer bounds the answer: one audit path is under 3 KiB.
const maxCourtAnswer = 64 << 20

// Court asks the Auditor for what a court package of the case needs, for the ledger blocks numbered ns. by and role
// are the officer who asks, for the Auditor's audit log. It
// returns an answer only when the Auditor's key signed the statement and the checkpoint. ErrHeld and
// ErrNoCheckpoint say why there is none; ErrNoAnswer tells that none came.
func (s *Sender) Court(ctx context.Context, caseRef, by, role string, ns []int64) (ledger.CourtAnswer, error) {
	var a ledger.CourtAnswer
	fail := func(err error) (ledger.CourtAnswer, error) {
		return ledger.CourtAnswer{}, fmt.Errorf("feed: statement of case %q: %w", caseRef, err)
	}
	if s.base == nil {
		return fail(fmt.Errorf("%w: no address is configured", ErrNoAnswer))
	}
	body, err := json.Marshal(map[string]any{"blocks": ns, "by": by, "role": role})
	if err != nil {
		return fail(err)
	}
	// Longer than a question about a case: the Auditor hashes its whole copy. The client's timeout holds.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.base.JoinPath("cases", url.PathEscape(caseRef), "export").String(), bytes.NewReader(body))
	if err != nil {
		return fail(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return fail(fmt.Errorf("%w: %w", ErrNoAnswer, err))
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxCourtAnswer))
	if err != nil {
		return fail(fmt.Errorf("%w: read the answer: %w", ErrNoAnswer, err))
	}
	switch {
	case res.StatusCode == http.StatusLocked:
		return fail(ErrHeld)
	case res.StatusCode == http.StatusConflict:
		return fail(ErrNoCheckpoint)
	case res.StatusCode >= http.StatusInternalServerError:
		return fail(fmt.Errorf("%w: status %d: %.300q", ErrNoAnswer, res.StatusCode, answer))
	case res.StatusCode != http.StatusOK:
		return fail(fmt.Errorf("the Auditor answered status %d: %.300q", res.StatusCode, answer))
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		return fail(fmt.Errorf("the answer could not be read: %w", err))
	}
	// Both are of now: the Auditor signs a checkpoint with its new key before it answers after a change (ADR-049).
	keys, err := s.Keys(ctx)
	if err != nil {
		return fail(err)
	}
	if !ledger.VerifyECDSA(keys.Last(), a.Statement, a.StatementSig) ||
		!ledger.VerifyECDSA(keys.Last(), a.Checkpoint, a.CheckpointSig) {
		return fail(errors.New("the answer is not signed with the Auditor's key"))
	}
	if len(a.LedgerProofs) != len(ns) {
		return fail(errors.New("the answer is not to this request"))
	}
	return a, nil
}
