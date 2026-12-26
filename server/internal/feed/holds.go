package feed

// What the main server asks about the holds (SDS §7, §11).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// VerifyAnswer reads a signed answer as it was stored, and checks the Auditor's signature.
func (s *Sender) VerifyAnswer(ctx context.Context, raw []byte) (ledger.CaseCount, error) {
	var c ledger.CaseCount
	if err := json.Unmarshal(raw, &c); err != nil {
		return ledger.CaseCount{}, fmt.Errorf("feed: stored answer: %w", err)
	}
	if s.auditorKey == nil {
		return ledger.CaseCount{}, errors.New("feed: stored answer: no key of the Auditor")
	}
	// An answer stored before a change of key was signed with the key of then (ADR-049).
	keys, err := s.Keys(ctx)
	if err != nil {
		return ledger.CaseCount{}, fmt.Errorf("feed: stored answer: %w", err)
	}
	signed, err := c.Bytes()
	if err != nil {
		return ledger.CaseCount{}, fmt.Errorf("feed: stored answer: %w", err)
	}
	if c.Alg != ledger.Alg || !keys.Signed(signed, c.Sig, math.MaxInt64, c.Time) {
		return ledger.CaseCount{}, errors.New("feed: stored answer: the signature is not the Auditor's")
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

// Incident is one hold that is not released. Ended is set when it ended by itself: work goes on and the signatures
// are missing (D-74). Content is the release to sign, empty until the Auditor has signed it.
type Incident struct {
	Alert       int64     `json:"alert"`
	CaseRef     string    `json:"case"` // "" is the whole ledger
	Since       time.Time `json:"since"`
	Differences []any     `json:"differences"`
	More        int       `json:"more_differences,omitempty"`
	Content     []byte    `json:"content"`
	// Ended is nil while the hold refuses work.
	Ended *time.Time `json:"ended,omitempty"`
}

// Incidents asks for the holds that are not released.
func (s *Sender) Incidents(ctx context.Context) ([]Incident, error) {
	var out []Incident
	if err := s.get(ctx, &out, "incidents"); err != nil {
		return nil, fmt.Errorf("feed: incidents: %w", err)
	}
	return out, nil
}

// Window is the maintenance window that the Auditor tells of (FR-AUD-10). Content is the text for the Lab
// Manager to sign: the opening, or the closing when Closing is true.
type Window struct {
	What     string     `json:"what"`
	Workers  string     `json:"workers"`
	Versions string     `json:"versions"`
	From     time.Time  `json:"from"`
	Until    time.Time  `json:"until"`
	Open     bool       `json:"open"`
	Ended    *time.Time `json:"ended,omitempty"`
	Closing  bool       `json:"closing"`
	Signers  []string   `json:"signers,omitempty"`
	Content  []byte     `json:"content,omitempty"`
}

// Maintenance asks for the window that is agreed, open or waiting for the Lab Manager; nil when there is none.
func (s *Sender) Maintenance(ctx context.Context) (*Window, error) {
	var out struct {
		Window *Window `json:"window"`
	}
	if err := s.get(ctx, &out, "maintenance"); err != nil {
		return nil, fmt.Errorf("feed: maintenance window: %w", err)
	}
	return out.Window, nil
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

// SignedByAuditor tells whether sig is the Auditor server's signature over content of block n, as on hold.placed.
func (s *Sender) SignedByAuditor(ctx context.Context, content []byte, sig ledger.Signature, n int64) (bool, error) {
	keys, err := s.Keys(ctx)
	if err != nil {
		return false, err
	}
	return keys.SignedBy(content, sig, n), nil
}
