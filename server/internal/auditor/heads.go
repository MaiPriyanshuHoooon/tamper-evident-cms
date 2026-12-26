package auditor

// The newest heads of the audit log and of the alerts, signed for the main server each hour (FR-AUD-13). The alerts
// are chained by the database (migration 0397). A head tells nothing of what the entries say.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// The newest place of each chain, and the code at a place.
const (
	auditEnd  = `SELECT count(*), (SELECT code FROM public.audit_log ORDER BY event_no DESC LIMIT 1) FROM public.audit_log`
	auditAt   = `SELECT code FROM public.audit_log ORDER BY event_no OFFSET $1 LIMIT 1`
	alertsEnd = `SELECT count(*), (SELECT code FROM public.alert_chain ORDER BY no DESC LIMIT 1) FROM public.alert_chain`
	alertsAt  = `SELECT code FROM public.alert_chain ORDER BY no OFFSET $1 LIMIT 1`
)

// heads signs the statement for a main server that keeps the heads at keptAudit and keptAlerts (0 for none).
func (a *Auditor) heads(ctx context.Context, keptAudit, keptAlerts int64) (ledger.HeadsAnswer, error) {
	var out ledger.HeadsAnswer
	// One snapshot, so that the newest head and the kept one are of one moment.
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback() // no effect after Commit
	s := ledger.HeadsStatement{Kind: ledger.HeadsKind, Alg: ledger.Alg, Time: a.now().UTC().Format(time.RFC3339),
		KeptAudit: ledger.Head{Number: keptAudit}, KeptAlerts: ledger.Head{Number: keptAlerts}}
	for _, chain := range []struct {
		end, at       string
		newest, asked *ledger.Head
	}{{auditEnd, auditAt, &s.Audit, &s.KeptAudit}, {alertsEnd, alertsAt, &s.Alerts, &s.KeptAlerts}} {
		var code []byte
		if err := tx.QueryRowContext(ctx, chain.end).Scan(&chain.newest.Number, &code); err != nil {
			return out, err
		}
		chain.newest.Code = hex.EncodeToString(code)
		if chain.asked.Number == 0 {
			continue
		}
		var at []byte
		if err := tx.QueryRowContext(ctx, chain.at, chain.asked.Number-1).Scan(&at); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
		chain.asked.Code = hex.EncodeToString(at)
	}
	key, err := a.signer(ctx)
	if err != nil {
		return out, err
	}
	if out.Statement, err = s.Bytes(); err != nil {
		return out, err
	}
	out.Sig, err = key.sign(out.Statement)
	return out, err
}

func (a *Auditor) getHeads(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	var kept [2]int64
	for i, name := range []string{"audit_log", "alerts"} {
		n, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
		if err != nil || n < 0 {
			http.Error(w, "the numbers of the kept heads are required", http.StatusBadRequest)
			return
		}
		kept[i] = n
	}
	out, err := a.heads(r.Context(), kept[0], kept[1])
	if err != nil {
		log.Printf("auditor: the statement of the heads: %v", err)
		http.Error(w, "the heads could not be stated", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		log.Printf("auditor: answer with the heads: %v", err) // the main server asks again
	}
}
