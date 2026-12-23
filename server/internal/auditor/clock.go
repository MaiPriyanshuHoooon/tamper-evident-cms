package auditor

// The Auditor is the clock for all servers (FR-AUD-08, SDS §12). The main server asks for the time, works out how
// far its own clock is off with the delay of the line taken out, and reports it. A difference of more than 60
// seconds, either way, is an alert.
//
// limit: the difference is what the main server reports. A main server in wrong hands can report none; each block
// is still marked late when the clock it was sent with is off (SDS §3.6).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"
)

const (
	// AlertClock is a server clock that is off by more than 60 seconds.
	AlertClock = "clock"
	lockClock  = 5 // one clock report at a time
)

// recordClock stores one measured difference. One alert is raised for as long as it stays over the limit.
func (a *Auditor) recordClock(ctx context.Context, difference time.Duration) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockClock); err != nil {
		return err
	}
	var before int64
	err = tx.QueryRowContext(ctx, `SELECT difference_ms FROM public.clock_checks ORDER BY id DESC LIMIT 1`).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.clock_checks (time, server, difference_ms) VALUES ($1, 'main', $2)`,
		a.now().UTC(), difference.Milliseconds()); err != nil {
		return err
	}
	reason := ""
	if difference.Abs() > clockLimit && (time.Duration(before)*time.Millisecond).Abs() <= clockLimit {
		way := "ahead of"
		if difference < 0 {
			way = "behind"
		}
		reason = fmt.Sprintf("the clock of the main server is %s %s the clock of the Auditor server (more than %s)",
			difference.Abs().Round(time.Second), way, clockLimit)
		if err := a.raise(ctx, tx, AlertClock, nil, reason); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if reason != "" {
		log.Printf("cms-auditor: alert: %s", reason)
	}
	return nil
}

func (a *Auditor) getClock(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]time.Time{"time": a.now().UTC()}); err != nil {
		log.Printf("auditor: answer the time: %v", err) // the main server asks again
	}
}

func (a *Auditor) postClock(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	var body struct {
		Difference *int64 `json:"difference_ms"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil || body.Difference == nil {
		http.Error(w, `the body must be {"difference_ms": <number>}`, http.StatusBadRequest)
		return
	}
	// A difference too large to hold is still far over the limit.
	const most = int64(100 * 365 * 24 * time.Hour / time.Millisecond)
	if err := a.recordClock(r.Context(), time.Duration(min(max(*body.Difference, -most), most))*time.Millisecond); err != nil {
		log.Printf("auditor: record the clock: %v", err)
		http.Error(w, "the clock could not be recorded", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
