package workflow

// The order to erase the files of a closed case (FR-RET-02, ADR-037). The Lab Manager and then a Team Lead sign one
// block, on the ground that the retention period is over or on a court order. The block removes nothing: the
// erasure job does (erase.go). The record and the fingerprints stay.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ErrErased refuses a file of an erased case.
var ErrErased = fmt.Errorf("%w: the files of the case were erased", ErrOutOfOrder)

const (
	groundPeriod = "period_over"
	groundCourt  = "court_order"
)

// ErasureOrder is the data of erasure.ordered.
type ErasureOrder struct {
	Ground string // period_over or court_order
	Reason string
	// Method is what the order says is to be done with the media, after NIST SP 800-88, and MediaBy who does it.
	// The software only deletes files: it does not clear, purge or destroy a disk.
	Method  string
	MediaBy string
	// TeamLead signs the order after the Lab Manager.
	TeamLead string
	// OrderNo and Order are given for a court order only: its number and the fingerprint of its stored file.
	OrderNo string
	Order   *[32]byte
}

func parseErasure(data json.RawMessage) (o ErasureOrder, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return o, fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", []string{"ground", "reason", "method", "media_by", "team_lead"},
		[]string{"order_no", "order"})
	if err != nil {
		return o, err
	}
	for key, to := range map[string]*string{"ground": &o.Ground, "reason": &o.Reason, "method": &o.Method,
		"media_by": &o.MediaBy, "team_lead": &o.TeamLead} {
		if *to, err = cases.Text(m[key], key); err != nil {
			return o, err
		}
	}
	if !slices.Contains([]string{"clear", "purge", "destroy"}, o.Method) {
		return o, fmt.Errorf("%w: method must be clear, purge or destroy", ErrInvalid)
	}
	_, hasNo := m["order_no"]
	_, hasFile := m["order"]
	switch o.Ground {
	case groundPeriod:
		if hasNo || hasFile {
			return o, fmt.Errorf("%w: an erasure after the period names no court order", ErrInvalid)
		}
	case groundCourt:
		if !hasNo || !hasFile {
			return o, fmt.Errorf("%w: an erasure by court order needs order_no and order", ErrInvalid)
		}
		if o.OrderNo, err = cases.Text(m["order_no"], "order_no"); err != nil {
			return o, err
		}
		sha, err := cases.ReadHash(m["order"], "order")
		if err != nil {
			return o, err
		}
		o.Order = &sha
	default:
		return o, fmt.Errorf("%w: ground must be period_over or court_order", ErrInvalid)
	}
	return o, nil
}

// checkErasure judges who orders and on what ground. Both officers act for themselves: an acting officer orders no
// erasure.
func checkErasure(ctx context.Context, files fileStore, c cases.Content, savedAt time.Time, prior *cases.Log, who userLookup) error {
	if c.For != "" {
		return fmt.Errorf("%w: an erasure is ordered by the Lab Manager, not by an acting officer", ErrRole)
	}
	o, err := parseErasure(c.Data)
	if err != nil {
		return err
	}
	if err := checkUserRole(ctx, who, o.TeamLead, auth.TeamLead); err != nil {
		return err
	}
	if o.Order != nil {
		return invalid(files.check(ctx, []cases.Document{{SHA256: *o.Order, Alg: "SHA-256"}}))
	}
	r, err := RetentionOf(prior)
	switch {
	case err != nil:
		return err
	case r == nil:
		return fmt.Errorf("%w: no retention period is set for the case", ErrOutOfOrder)
	case savedAt.In(india).Format(time.DateOnly) <= r.KeepUntil:
		return fmt.Errorf("%w: the files are kept until %s", ErrOutOfOrder, r.KeepUntil)
	}
	return nil
}

// OrderCounts reports whether an erasure order can have removed files (FR-RET-02, ADR-037). A court order can.
// An order on the ground of the period can only when the day of the Auditor's receipt, in India, is after the last
// day the files are kept: the day of saving is that of the main server's clock, which can be ahead. prior holds the
// blocks of the case up to the order, and receipt is the time that the Auditor signed; zero when there is none.
// cms-server erase, put-back and the Auditor's check of the files all go by this.
func OrderCounts(o ErasureOrder, prior *cases.Log, receipt time.Time) (bool, error) {
	if o.Ground != groundPeriod {
		return true, nil
	}
	r, err := RetentionOf(prior)
	if err != nil {
		return false, err
	}
	return r != nil && receipt.In(india).Format(time.DateOnly) > r.KeepUntil, nil
}

// ReadErasure is the order that the block carries, or nil for a block of another action.
func ReadErasure(raw ledger.Block) (*ErasureOrder, error) {
	b, err := cases.ReadBlock(raw)
	if err != nil {
		return nil, fmt.Errorf("workflow: block %d: %w", raw.N, err)
	}
	if b.Content.Action != actionErasure {
		return nil, nil
	}
	o, err := parseErasure(b.Content.Data)
	if err != nil {
		return nil, damaged(b.N, err)
	}
	return &o, nil
}
