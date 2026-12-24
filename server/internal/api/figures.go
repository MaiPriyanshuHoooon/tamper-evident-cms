package api

// GET /api/figures?month=YYYY-MM (FR-DASH-04): the Lab Manager's figures of one month of India Standard Time,
// worked out from the ledger blocks and not from the working rows. No officer is named.

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const monthLayout = "2006-01"

var figuresDamaged = refusal{http.StatusConflict, "record_damaged",
	"A stored record of a case cannot be read, so the figures cannot be worked out; tell the Auditor."}

// monthBlocks reads every block of each case that has a block saved from $1 up to $2. The expression is that of
// the index ledger_blocks_saved.
//
// limit: the blocks of those cases are read and replayed on each call. The upgrade path is to keep the figures of
// a month once it has ended.
const monthBlocks = `SELECT n, case_ref, case_seq, action_id, alg, code, envelope FROM ledger_blocks
	WHERE case_ref = ANY(ARRAY(
		SELECT DISTINCT case_ref FROM ledger_blocks WHERE case_ref IS NOT NULL
			AND substring(envelope from position('","saved_at":"'::bytea in envelope) + 14 for 20) >= $1
			AND substring(envelope from position('","saved_at":"'::bytea in envelope) + 14 for 20) < $2))
	ORDER BY case_ref, case_seq`

// The figures replay every block of a month's cases, so they are worked out for one request at a time.
var figuresBusy = refusal{http.StatusServiceUnavailable, "busy",
	"The figures are being worked out for another request. Try again in a moment."}

func (l *lists) figures(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	month := r.URL.Query().Get("month")
	if month == "" {
		month = l.cfg.Now().In(ist).Format(monthLayout)
	}
	from, err := time.ParseInLocation(monthLayout, month, ist)
	if err != nil || from.Format(monthLayout) != month {
		refuse(w, invalidData)
		return
	}
	to := from.AddDate(0, 1, 0)
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		if !l.figured.TryLock() {
			return nil, figuresBusy
		}
		defer l.figured.Unlock()
		var blocks []ledger.Block
		bound := func(t time.Time) []byte { return []byte(t.UTC().Format(stamp)) }
		err := rows(ctx, tx, func(r *sql.Rows) error {
			var b ledger.Block
			var code []byte
			if err := r.Scan(&b.N, &b.CaseRef, &b.CaseSeq, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
				return err
			}
			copy(b.Code[:], code)
			blocks = append(blocks, b)
			return nil
		}, monthBlocks, bound(from), bound(to))
		if err != nil {
			return nil, err
		}
		figures, err := workflow.MonthFigures(blocks, from, to)
		// One record that cannot be read stops all the figures: a part of them would be wrong. The page says why;
		// which record it is goes to the server's log.
		if errors.Is(err, ledger.ErrDamagedBlock) {
			slog.Error("api: figures", "err", err)
			return nil, figuresDamaged
		}
		if err != nil {
			return nil, err
		}
		return struct {
			Month string `json:"month"`
			workflow.Figures
		}{month, figures}, nil
	})
}
