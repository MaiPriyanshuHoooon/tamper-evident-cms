package workflow

// The order to erase the files of a closed case (FR-RET-02, ADR-037). The Lab Manager and then a Team Lead sign one
// block, on the ground that the retention period is over or on a court order. The block removes nothing: the
// erasure job does (erase.go). The record and the fingerprints stay.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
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

// periodByAuditor gives the check that an order on the ground of the period passes before it is signed or saved,
// besides checkErasure: the day by the Auditor's clock, from an answer that it signs now, is after the last day the
// files are kept. checkErasure goes by the clock of this server; with that clock ahead, the order would never count
// (OrderCounts) and yet leave the case erased for good. Without an answer there is no order. The check is nil for
// any other action and for a court order.
func (g Guard) periodByAuditor(ctx context.Context, c cases.Content) (ledger.CheckFunc, error) {
	if c.Action != actionErasure {
		return nil, nil
	}
	o, err := parseErasure(c.Data)
	if err != nil || o.Ground != groundPeriod {
		return nil, err
	}
	count, err := g.Auditor.CaseCount(ctx, c.Case)
	switch {
	case errors.Is(err, feed.ErrNoAnswer):
		return nil, fmt.Errorf("%w: %w", ErrNoAuditor, err)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrCheckFailed, err)
	}
	return func(ctx context.Context, tx *sql.Tx, _ ledger.Block) error {
		blocks, err := ledger.CaseBlocks(ctx, tx, c.Case)
		if err != nil {
			return err
		}
		_, prior, err := readCase(blocks)
		if err != nil {
			return err
		}
		counts, err := OrderCounts(o, prior, count.Time)
		if err == nil && !counts {
			err = fmt.Errorf("%w: by the Auditor's clock it is %s, which is not after the last day the files are kept "+
				"(is the clock of this server ahead?)", ErrOutOfOrder, count.Time.In(india).Format(time.DateOnly))
		}
		return err
	}, nil
}

// PeriodPassed refuses, before anybody signs, what periodByAuditor refuses at saving. content is what is to be
// signed and has passed Check.
func (g Guard) PeriodPassed(ctx context.Context, content []byte) error {
	c, err := cases.ReadContent(content)
	if err != nil {
		return err
	}
	check, err := g.periodByAuditor(ctx, c)
	if check == nil {
		return err
	}
	tx, err := g.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("workflow: retention period: %w", err)
	}
	defer tx.Rollback() // read only
	return check(ctx, tx, ledger.Block{})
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
