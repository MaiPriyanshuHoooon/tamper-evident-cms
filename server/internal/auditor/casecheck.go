package auditor

// What the main server asks about one case (SDS §5.1, §11): the signed count, and the report of a case that
// failed its check.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// AlertCaseCheck is a case that the main server found wrong (FR-AUD-05).
const AlertCaseCheck = "case_check"

const (
	maxNonce      = 64
	maxCaseReport = 4 << 10 // {"case": ref}
)

// caseCount is the signed count of the case, from the Auditor's own blocks and clock.
func (a *Auditor) caseCount(ctx context.Context, caseRef, nonce string) (ledger.CaseCount, error) {
	c := ledger.CaseCount{CaseRef: caseRef, Alg: ledger.Alg, Time: a.now().UTC().Truncate(time.Second), Nonce: nonce}
	// One statement, so that the number and the code are of the same moment. With no case they are of the newest
	// block of the whole ledger, which the erasure of files compares with the main server's (ADR-037).
	query, args := `SELECT count(*) OVER (), code FROM blocks WHERE case_ref = $1 ORDER BY case_seq DESC LIMIT 1`,
		[]any{caseRef}
	if caseRef == "" {
		query, args = `SELECT n, code FROM blocks ORDER BY n DESC LIMIT 1`, nil
	}
	var code []byte
	err := a.conn.QueryRowContext(ctx, query, args...).Scan(&c.Count, &code)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return c, fmt.Errorf("auditor: count of case %q: %w", caseRef, err)
	}
	copy(c.LastCode[:], code)
	held, err := heldScopes(ctx, a.conn)
	if err != nil {
		return c, err
	}
	c.Held = slices.Contains(held, caseRef) || slices.Contains(held, wholeLedger)
	c.Holds = held
	ws, err := readWindows(ctx, a.conn)
	if err != nil {
		return c, err
	}
	// The window that is agreed or open: the main server saves no case action inside it.
	if w, ok := unfinished(ws); ok && w.Ended.IsZero() && a.now().Before(w.Until) {
		c.WindowFrom, c.WindowUntil = w.From, w.Until
	}
	// The answer stays within what the main server reads. This many holds are told as one of everything.
	if len(held) > maxListedHolds {
		c.Holds = []string{wholeLedger}
	}
	signed, err := c.Bytes()
	if err != nil {
		return c, fmt.Errorf("auditor: count of case %q: %w", caseRef, err)
	}
	key, err := a.signer(ctx)
	if err != nil {
		return c, err
	}
	if c.Sig, err = key.sign(signed); err != nil {
		return c, fmt.Errorf("auditor: sign the count of case %q: %w", caseRef, err)
	}
	return c, nil
}

// caseFailed stores the alert for a case that failed its check on the main server, and asks for a full check
// (SDS §5.1 step 5). A case that is reported again
// before a full check has matched raises no second one (as record does for a difference).
func (a *Auditor) caseFailed(ctx context.Context, caseRef string) error {
	detail, err := json.Marshal([]Difference{{Case: caseRef, What: whatChanged, Field: "case check",
		Right: "passes", Found: "failed on the main server"}})
	if err != nil {
		return err
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO public.alerts (time, kind, detail, after_check)
		SELECT $1::timestamptz, $2::text, $3::text, (SELECT coalesce(max(id), 0) FROM public.checks)
		WHERE NOT EXISTS (SELECT 1 FROM public.alerts WHERE kind = $2::text AND detail = $3::text AND after_check >=
			(SELECT coalesce(max(id), 0) FROM public.checks WHERE `+matched+` AND kind = 'full'))`,
		a.now().UTC(), AlertCaseCheck, string(detail))
	if err != nil {
		return err
	}
	stored, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if stored > 0 {
		a.alerted([]string{fmt.Sprintf("case %q failed its check on the main server", caseRef)})
	}
	return nil
}

// maxListedHolds is the most held cases that one count lists, about 1 MiB of it.
const maxListedHolds = 50_000

func (a *Auditor) getCase(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	nonce := r.URL.Query().Get("nonce")
	if nonce == "" || len(nonce) > maxNonce {
		http.Error(w, "a nonce of at most 64 characters is required", http.StatusBadRequest)
		return
	}
	count, err := a.caseCount(r.Context(), r.PathValue("ref"), nonce)
	if err != nil {
		log.Print(err)
		http.Error(w, "the case could not be counted", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(count); err != nil {
		log.Printf("auditor: answer for case %q: %v", count.CaseRef, err) // the main server asks again
	}
}

func (a *Auditor) postCheck(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	var body struct {
		Case string `json:"case"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCaseReport)).Decode(&body); err != nil || body.Case == "" {
		http.Error(w, `the body must be {"case": "<case number>"}`, http.StatusBadRequest)
		return
	}
	if err := a.caseFailed(r.Context(), body.Case); err != nil {
		log.Printf("auditor: alert for case %q: %v", body.Case, err)
		http.Error(w, "the alert could not be stored", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
