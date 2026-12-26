package feed

// The questions about one case (SDS §5.1, §11).

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// CaseCount asks the Auditor for the signed count of the case. It returns an answer only when the Auditor's key
// signed it, it is for this case and it carries the nonce of this request. ErrNoAnswer tells that none came.
// The answer also lists what is on hold; with caseRef "" it says only that.
func (s *Sender) CaseCount(ctx context.Context, caseRef string) (ledger.CaseCount, error) {
	var c ledger.CaseCount
	fail := func(err error) (ledger.CaseCount, error) {
		return ledger.CaseCount{}, fmt.Errorf("feed: count of case %q: %w", caseRef, err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fail(err)
	}
	nonce := hex.EncodeToString(random[:])
	path := []string{"holds"} // no case: only what is on hold
	if caseRef != "" {
		path = []string{"cases", url.PathEscape(caseRef)}
	}
	status, body, err := s.ask(ctx, http.MethodGet, "nonce="+nonce, nil, path...)
	if err != nil {
		return fail(err)
	}
	if status != http.StatusOK {
		return fail(fmt.Errorf("the Auditor answered status %d: %.300q", status, body))
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return fail(fmt.Errorf("the answer is not a signed count: %w", err))
	}
	if err := s.verifyNow(ctx, c.Verify); err != nil {
		return fail(err)
	}
	if c.CaseRef != caseRef || c.Nonce != nonce {
		return fail(errors.New("the answer is not to this request"))
	}
	return c, nil
}

// ReportCase tells the Auditor that the case failed its check, so that it raises an alert.
func (s *Sender) ReportCase(ctx context.Context, caseRef string) error {
	body, err := json.Marshal(map[string]string{"case": caseRef})
	if err != nil {
		return fmt.Errorf("feed: report case %q: %w", caseRef, err)
	}
	status, answer, err := s.ask(ctx, http.MethodPost, "", body, "checks")
	if err == nil && status/100 != 2 {
		err = fmt.Errorf("the Auditor answered status %d: %.300q", status, answer)
	}
	if err != nil {
		return fmt.Errorf("feed: report case %q: %w", caseRef, err)
	}
	return nil
}

// AskFullCheck asks the Auditor to check everything now, which also signs a new checkpoint. It answers before the
// check runs. The Auditor keeps at most one such wish waiting, so asking again does not queue checks.
func (s *Sender) AskFullCheck(ctx context.Context) error {
	status, answer, err := s.ask(ctx, http.MethodPost, "", nil, "checks", "full")
	if err == nil && status/100 != 2 {
		err = fmt.Errorf("the Auditor answered status %d: %.300q", status, answer)
	}
	if err != nil {
		return fmt.Errorf("feed: ask for a full check: %w", err)
	}
	return nil
}

// Offline is a Sender of a program that has no connection to the Auditor: it checks receipts with the key, and
// every question gets ErrNoAnswer. It cannot send blocks.
func Offline(auditorKey *ecdsa.PublicKey) *Sender {
	return &Sender{auditorKey: auditorKey, now: time.Now}
}

// ask makes one short request. Its error wraps ErrNoAnswer when the connection failed or the status is 5xx.
func (s *Sender) ask(ctx context.Context, method, query string, body []byte, path ...string) (status int, answer []byte, err error) {
	if s.base == nil {
		return 0, nil, fmt.Errorf("%w: no address is configured", ErrNoAnswer)
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	address := s.base.JoinPath(path...)
	address.RawQuery = query
	req, err := http.NewRequestWithContext(ctx, method, address.String(), bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	defer res.Body.Close()
	answer, err = io.ReadAll(io.LimitReader(res.Body, maxHolds))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: read the answer: %w", ErrNoAnswer, err)
	}
	if res.StatusCode >= http.StatusInternalServerError {
		return 0, nil, fmt.Errorf("%w: status %d: %.300q", ErrNoAnswer, res.StatusCode, answer)
	}
	return res.StatusCode, answer, nil
}
