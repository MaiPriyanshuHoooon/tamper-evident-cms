package feed

// What the main server asks about the holds (SDS §7, §11).

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// VerifyAnswer reads a signed answer as it was stored, and checks the Auditor's signature.
func (s *Sender) VerifyAnswer(raw []byte) (ledger.CaseCount, error) {
	var c ledger.CaseCount
	if err := json.Unmarshal(raw, &c); err != nil {
		return ledger.CaseCount{}, fmt.Errorf("feed: stored answer: %w", err)
	}
	if s.auditorKey == nil {
		return ledger.CaseCount{}, errors.New("feed: stored answer: no key of the Auditor")
	}
	if err := c.Verify(s.auditorKey); err != nil {
		return ledger.CaseCount{}, fmt.Errorf("feed: stored answer: %w", err)
	}
	return c, nil
}

// SystemBlocks asks for the hold blocks that the Auditor made and does not yet hold as blocks. The caller checks
// them before it saves them.
func (s *Sender) SystemBlocks(ctx context.Context) ([]ledger.Signed, error) {
	var list []struct {
		Content    []byte             `json:"content"`
		Signatures []ledger.Signature `json:"signatures"`
	}
	if err := s.get(ctx, &list, "system-blocks"); err != nil {
		return nil, fmt.Errorf("feed: hold blocks: %w", err)
	}
	out := make([]ledger.Signed, len(list))
	for i, b := range list {
		out[i] = ledger.Signed{Content: b.Content, Signatures: b.Signatures}
	}
	return out, nil
}

// Incident is one hold that lasts. Content is the release to sign, empty until the Auditor has signed it.
type Incident struct {
	Alert   int64     `json:"alert"`
	CaseRef string    `json:"case"` // "" is the whole ledger
	Since   time.Time `json:"since"`
	Content []byte    `json:"content"`
}

// Incidents asks for the holds that last.
func (s *Sender) Incidents(ctx context.Context) ([]Incident, error) {
	var out []Incident
	if err := s.get(ctx, &out, "incidents"); err != nil {
		return nil, fmt.Errorf("feed: incidents: %w", err)
	}
	return out, nil
}

func (s *Sender) get(ctx context.Context, into any, path string) error {
	status, answer, err := s.ask(ctx, http.MethodGet, "", nil, path)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("the Auditor answered status %d: %.300q", status, answer)
	}
	if err := json.Unmarshal(answer, into); err != nil {
		return fmt.Errorf("the answer could not be read: %w", err)
	}
	return nil
}

// SignRelease passes the Lab Manager's signature over a release to the Auditor. ErrRefused is in the error when
// the Auditor does not take it, ErrNoAnswer when none came.
func (s *Sender) SignRelease(ctx context.Context, content []byte, sig ledger.Signature) error {
	fail := func(err error) error { return fmt.Errorf("feed: sign the release: %w", err) }
	var c struct {
		Data struct {
			AlertNo int64 `json:"alert_no"`
		} `json:"data"`
	}
	if err := json.Unmarshal(content, &c); err != nil {
		return fail(fmt.Errorf("%w: the content could not be read: %w", ErrRefused, err))
	}
	body, err := json.Marshal(struct {
		Content   []byte           `json:"content"`
		Signature ledger.Signature `json:"signature"`
	}{content, sig})
	if err != nil {
		return fail(err)
	}
	status, answer, err := s.ask(ctx, http.MethodPost, "", body, "incidents", strconv.FormatInt(c.Data.AlertNo, 10), "sign")
	switch {
	case err != nil:
		return fail(err)
	case status == http.StatusConflict:
		return fail(fmt.Errorf("%w: %.300q", ErrRefused, answer))
	case status/100 != 2:
		return fail(fmt.Errorf("the Auditor answered status %d: %.300q", status, answer))
	}
	return nil
}

// SignedByAuditor tells whether sig is the Auditor server's signature over content, as on hold.placed.
func (s *Sender) SignedByAuditor(content []byte, sig ledger.Signature) bool {
	raw, err := base64.StdEncoding.DecodeString(sig.Sig)
	sum := sha256.Sum256(content)
	return err == nil && s.auditorKey != nil && ecdsa.VerifyASN1(s.auditorKey, sum[:], raw)
}
