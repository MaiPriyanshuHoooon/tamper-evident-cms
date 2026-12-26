package auditor

// The address for the officers' signing programs (F6.15, FR-AUD-12, FR-SIG-04; SDS 5.2 step 4, 11). It is not the
// main server's: the main server is not trusted, so the officer's program asks the Auditor directly. A program
// shows the officer's DSC certificate in the TLS handshake. It can read the receipt of a block that officer signed
// and, for an IO, the release of the officer's own case, and report a report that differs; it can give the Auditor
// no block and change nothing. Every call is in the audit log, with the officer as user.

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// AlertReportMismatch is a report that reached an IO and is not the one that was released.
const AlertReportMismatch = "report_mismatch"

const (
	// mismatchLimit is how many such alerts one officer raises in an hour.
	mismatchLimit = 5
	// releaseLimit is how often one officer is given an answer about releases in an hour.
	releaseLimit     = 60
	maxMismatchBody  = 4 << 10
	logWait          = 10 * time.Second // to write an entry of no one call
	actionRelease    = "report.released"
	actionSignReport = "report.signed"
	routeReleases    = "GET /releases"
	routeMismatch    = "POST /alerts/report-mismatch"
	routeReceipts    = "GET /receipts"
)

// OfficerTLS is the TLS setting of the officers' address: TLS 1.3, and a client certificate is required. No
// authority is consulted in the handshake, which only proves that the caller holds the certificate's key: each
// call then judges the certificate against the Auditor's own user records and revocation lists.
func OfficerTLS(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{cert},
		ClientAuth:             tls.RequireAnyClientCert,
		SessionTicketsDisabled: true,
	}
}

// Officers serves the signing programs. Nothing of Handler is on it.
func (a *Auditor) Officers() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /receipts/{action}", a.getReceipt)
	mux.HandleFunc("GET /releases/{case}", a.getRelease)
	mux.HandleFunc("POST /alerts/report-mismatch", a.postMismatch)
	mux.HandleFunc("GET /keys", a.getKeys)
	return mux
}

// officeCall is one call of an officer's program, as the audit log will have it.
type officeCall struct {
	a     *Auditor
	w     http.ResponseWriter
	r     *http.Request
	event auditlog.Event
}

// answerError stores the entry of a call that is not answered with what it asked for, and answers.
func (c *officeCall) answerError(status int, result, words string) {
	c.event.Result = "refused:" + result
	if err := c.a.logCall(context.WithoutCancel(c.r.Context()), c.event); err != nil {
		log.Printf("auditor: an officer's call was not recorded in the audit log: %v", err)
		status, words = http.StatusInternalServerError, "the call could not be recorded"
	}
	http.Error(c.w, words, status)
}

// admit tells whether a call that gets nothing has its entry. A registered certificate is counted by user, so
// that strangers who fill the limit do not hide the use of an officer's withdrawn DSC.
func (c *officeCall) admit() bool {
	if c.event.UserID != "unknown" {
		return c.a.limit.AdmitUser(c.event.UserID)
	}
	return c.a.limit.Admit(c.event.IP)
}

// refuseCertificate answers a call without a good certificate. Anyone can make such calls, so their entries are
// limited (auditlog.Limit).
func (c *officeCall) refuseCertificate() {
	const status, words = http.StatusForbidden, "this certificate may not ask"
	if !c.admit() {
		http.Error(c.w, words, status)
		return
	}
	c.answerError(status, "certificate", words)
}

func (c *officeCall) fault(err error) {
	const words = "the Auditor could not answer"
	log.Printf("auditor: %s: %v", c.event.Action, err)
	// A caller whom nothing has named yet is under the limit after a fault too.
	if c.event.UserID == "unknown" && !c.a.limit.Admit(c.event.IP) {
		http.Error(c.w, words, http.StatusInternalServerError)
		return
	}
	c.answerError(http.StatusInternalServerError, "fault", words)
}

// logCall adds one event of the Auditor's own to the audit log.
func (a *Auditor) logCall(ctx context.Context, e auditlog.Event) error {
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockEvents); err != nil {
		return err
	}
	if err := a.logOwn(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}

// send records the call and answers it with v. What cannot be recorded is not shown.
func (c *officeCall) send(v any) {
	body, err := json.Marshal(v)
	if err != nil {
		c.fault(err)
		return
	}
	c.event.Result = "ok"
	record := c.a.logCall
	if c.event.Action == routeReleases {
		record = c.a.logRelease
	}
	err = record(context.WithoutCancel(c.r.Context()), c.event)
	if errors.Is(err, errTooMany) {
		c.answerError(http.StatusTooManyRequests, "limit", errTooMany.Error())
		return
	}
	if err != nil {
		log.Printf("auditor: an officer's call was not recorded in the audit log: %v", err)
		http.Error(c.w, "the call could not be recorded", http.StatusInternalServerError)
		return
	}
	c.w.Header().Set("Content-Type", "application/json")
	c.w.Header().Set("Cache-Control", "no-store")
	if _, err := c.w.Write(body); err != nil {
		log.Printf("auditor: answer %s: %v", c.event.Action, err)
	}
}

// sendNothing records the call and answers that there is nothing to give.
func (c *officeCall) sendNothing() {
	c.event.Result = "ok"
	if err := c.a.logCall(context.WithoutCancel(c.r.Context()), c.event); err != nil {
		log.Printf("auditor: an officer's call was not recorded in the audit log: %v", err)
		http.Error(c.w, "the call could not be recorded", http.StatusInternalServerError)
		return
	}
	c.w.WriteHeader(http.StatusNoContent)
}

// ioCaller takes the call only from an IO, who alone collects reports.
func (a *Auditor) ioCaller(w http.ResponseWriter, r *http.Request, action string) (*officeCall, bool) {
	c, ok := a.caller(w, r, action)
	if ok && c.event.Role != string(auth.IO) {
		c.answerError(http.StatusForbidden, "certificate", "this certificate may not ask")
		return c, false
	}
	return c, ok
}

// caller takes the call only from an active officer whose DSC certificate is good now. ok is false when the call
// has been answered.
func (a *Auditor) caller(w http.ResponseWriter, r *http.Request, action string) (c *officeCall, ok bool) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	c = &officeCall{a: a, w: w, r: r, event: auditlog.Event{Time: a.now(), IP: ip, Action: action, UserID: "unknown"}}
	a.limit.Flush()
	refused := func() (*officeCall, bool) {
		c.refuseCertificate()
		return c, false
	}
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return refused()
	}
	registered := sha256.Sum256(r.TLS.PeerCertificates[0].Raw)
	// Who it is, is found out to the end even if the caller hangs up: the entry and its limit rest on it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), logWait)
	defer cancel()
	blocks, _, err := a.userRecords(ctx, a.conn)
	var list []users.User
	if err == nil {
		list, err = users.Project(blocks)
	}
	if err != nil {
		c.fault(fmt.Errorf("stored user blocks: %w", err))
		return c, false
	}
	i := slices.IndexFunc(list, func(u users.User) bool { return u.CertSHA256 == registered })
	if i < 0 {
		return refused()
	}
	c.event.UserID, c.event.Role = list[i].UserID, string(list[i].Role)
	if !list[i].Active {
		return refused()
	}
	_, err = auth.CurrentList(ctx, a.conn, r.TLS.PeerCertificates, a.roots, registered, a.now())
	if errors.Is(err, auth.ErrSignInRefused) {
		return refused()
	}
	if err != nil {
		c.fault(err)
		return c, false
	}
	// An officer with a good certificate is known: every call is recorded, also a refused one.
	return c, true
}

// ownCaseBlocks returns the blocks of the case when the officer of the call is its IO now. No case and another
// officer's case get the same answer.
func (a *Auditor) ownCaseBlocks(c *officeCall, ref string) ([]ledger.Block, bool) {
	var blocks []ledger.Block
	var io string
	var err error
	if cases.ValidRef(ref) {
		c.event.Target = ref
		blocks, err = a.blocksOf(c.r.Context(), `case_ref = $1 ORDER BY case_seq`, ref)
		if err == nil && len(blocks) > 0 {
			io, _, err = workflow.Officers(blocks)
		}
	}
	switch {
	case err != nil:
		c.fault(err)
	case io == "" || io != c.event.UserID:
		c.answerError(http.StatusNotFound, "not_found", "there is no such case of yours")
	default:
		return blocks, true
	}
	return nil, false
}

// shownBlock is a block of the case with its receipt, and the name of who signed it (for the screen only).
type shownBlock struct {
	Envelope []byte         `json:"envelope"`
	Receipt  ledger.Receipt `json:"receipt"`
	By       string         `json:"by"`
}

type releaseAnswer struct {
	Count   ledger.CaseCount `json:"count"`
	Release shownBlock       `json:"release"`
	Reports []shownBlock     `json:"reports"`
}

var errNotReleased = errors.New("the case is not released")

func (a *Auditor) getRelease(w http.ResponseWriter, r *http.Request) {
	c, ok := a.ioCaller(w, r, routeReleases)
	if !ok {
		return
	}
	nonce := r.URL.Query().Get("nonce")
	if nonce == "" || len(nonce) > maxNonce {
		c.answerError(http.StatusBadRequest, "bad_request", "a number used once is required")
		return
	}
	// Every call counts, also one for no case of the officer's.
	asked, err := a.asked(r.Context(), a.conn, c.event.UserID)
	if err != nil {
		c.fault(err)
		return
	}
	if asked >= releaseLimit {
		c.answerError(http.StatusTooManyRequests, "limit", errTooMany.Error())
		return
	}
	ref := r.PathValue("case")
	blocks, ok := a.ownCaseBlocks(c, ref)
	if !ok {
		return
	}
	// The count is taken after the blocks, so it is never behind the release that is sent with it.
	count, err := a.caseCount(r.Context(), ref, nonce)
	if err != nil {
		c.fault(err)
		return
	}
	if count.Held {
		c.answerError(http.StatusLocked, "held", "the case is on hold")
		return
	}
	out, err := a.release(r.Context(), blocks)
	if errors.Is(err, errNotReleased) {
		c.answerError(http.StatusConflict, "out_of_order", "the case is not released")
		return
	}
	if err != nil {
		c.fault(err)
		return
	}
	out.Count = count
	c.send(out)
}

// getReceipt answers with the block of an action that the officer of the call signed, and its receipt. No such
// block, another officer's and one still without a receipt (stored during a hold) get the same answer.
func (a *Auditor) getReceipt(w http.ResponseWriter, r *http.Request) {
	c, ok := a.caller(w, r, routeReceipts)
	if !ok {
		return
	}
	c.event.Target = r.PathValue("action")
	out, err := a.receiptOf(r.Context(), c.event.Target, c.event.UserID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		c.answerError(http.StatusNotFound, "not_found", "there is no receipt of such a block of yours")
	case err != nil:
		c.fault(err)
	default:
		c.send(out)
	}
}

type receiptAnswer struct {
	Envelope []byte         `json:"envelope"`
	Receipt  ledger.Receipt `json:"receipt"`
}

// receiptOf is sql.ErrNoRows when the action is in no block that user signed, or the block has no receipt. The
// signatures of a stored block were checked against the officers they name when it was received.
func (a *Auditor) receiptOf(ctx context.Context, action, user string) (out receiptAnswer, err error) {
	// Only the form of a one-time ID reaches the database.
	if raw, err := hex.DecodeString(action); err != nil || len(raw) != 16 {
		return out, sql.ErrNoRows
	}
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback() // nothing is written
	var n int64
	if err := tx.QueryRowContext(ctx, `SELECT n, envelope FROM public.blocks WHERE action_id = $1`, action).
		Scan(&n, &out.Envelope); err != nil {
		return out, err
	}
	e, err := ledger.ParseEnvelope(out.Envelope)
	if err != nil {
		return out, fmt.Errorf("stored block %d: %w", n, err)
	}
	if !slices.ContainsFunc(e.Signatures, func(s ledger.Signature) bool { return s.By == user }) {
		return out, sql.ErrNoRows
	}
	out.Receipt, err = storedReceipt(ctx, tx, n)
	return out, err
}

// asked counts the officer's calls about releases in the last hour, without those refused for being too many.
func (a *Auditor) asked(ctx context.Context, q rowQuerier, userID string) (n int, err error) {
	err = q.QueryRowContext(ctx, `SELECT count(*) FROM public.audit_log
			WHERE main_no IS NULL AND user_id = $1 AND action = $2 AND result <> 'refused:limit' AND received > $3`,
		userID, routeReleases, a.now().UTC().Add(-time.Hour)).Scan(&n)
	return n, err
}

var errTooMany = errors.New("too many calls from this officer in the last hour")

// logRelease is logCall of a release that is answered. It is errTooMany when the officer has had as many answers
// as one may: calls made at the same time are counted here one by one.
func (a *Auditor) logRelease(ctx context.Context, e auditlog.Event) error {
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockEvents); err != nil {
		return err
	}
	n, err := a.asked(ctx, tx, e.UserID)
	if err != nil {
		return err
	}
	if n >= releaseLimit {
		return errTooMany
	}
	if err := a.logOwn(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}

// release picks the last report.released block of the case and the report.signed blocks that hold the reports it
// names, in ledger order.
func (a *Auditor) release(ctx context.Context, blocks []ledger.Block) (releaseAnswer, error) {
	out := releaseAnswer{Reports: []shownBlock{}}
	var released ledger.Block
	wanted := map[string]*[32]byte{}
	var named []ledger.Block
	// Backwards, so that the release comes first and each report is taken from its latest block.
	for _, b := range slices.Backward(blocks) {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return out, fmt.Errorf("stored block %d: %w", b.N, err)
		}
		action, _, data, err := ledger.Said(e.Content)
		if err != nil {
			return out, fmt.Errorf("stored block %d: %w", b.N, err)
		}
		switch {
		case released.N == 0 && action == actionRelease:
			released = b
			if wanted, err = ledger.ReleasedReports(data); err != nil {
				return out, fmt.Errorf("stored block %d: %w", b.N, err)
			}
		case released.N != 0 && action == actionSignReport:
			signed, err := ledger.SignedReports(data)
			if err != nil {
				return out, fmt.Errorf("stored block %d: %w", b.N, err)
			}
			used := false
			for mark, sha := range signed {
				if want := wanted[mark]; want != nil && *want == sha {
					delete(wanted, mark)
					used = true
				}
			}
			if used {
				named = append(named, b)
			}
		}
	}
	if released.N == 0 {
		return out, errNotReleased
	}
	for mark, sha := range wanted {
		if sha != nil {
			return out, fmt.Errorf("block %d releases report %s of item %q, which no stored block signs", released.N, hex.EncodeToString(sha[:]), mark)
		}
	}
	slices.Reverse(named)
	noCase, _, err := a.userRecords(ctx, a.conn)
	if err != nil {
		return out, err
	}
	people, err := users.Project(noCase)
	if err != nil {
		return out, fmt.Errorf("stored user blocks: %w", err)
	}
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback() // nothing is written
	for i, b := range append([]ledger.Block{released}, named...) {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return out, err
		}
		if len(e.Signatures) == 0 {
			return out, fmt.Errorf("stored block %d has no signature", b.N)
		}
		v := shownBlock{Envelope: b.Envelope, By: e.Signatures[0].By}
		if j := slices.IndexFunc(people, func(u users.User) bool { return u.UserID == v.By }); j >= 0 {
			v.By = people[j].Name
		}
		// A block without a receipt was stored during a hold, so the release is not yet complete.
		v.Receipt, err = storedReceipt(ctx, tx, b.N)
		if errors.Is(err, sql.ErrNoRows) {
			return out, errNotReleased
		}
		if err != nil {
			return out, fmt.Errorf("receipt of block %d: %w", b.N, err)
		}
		if i == 0 {
			out.Release = v
		} else {
			out.Reports = append(out.Reports, v)
		}
	}
	return out, nil
}

func (a *Auditor) postMismatch(w http.ResponseWriter, r *http.Request) {
	c, ok := a.ioCaller(w, r, routeMismatch)
	if !ok {
		return
	}
	var in struct {
		Case     string `json:"case"`
		Mark     string `json:"mark"`
		Expected string `json:"expected"`
		Computed string `json:"computed"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMismatchBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Mark == "" || len(in.Mark) > 64 || !isSHA256(in.Expected) || !isSHA256(in.Computed) {
		c.answerError(http.StatusBadRequest, "bad_request", "the alert could not be read")
		return
	}
	if _, ok := a.ownCaseBlocks(c, in.Case); !ok {
		return
	}
	reason := fmt.Sprintf("the report of item %q of case %s that reached officer %s is not the one released",
		in.Mark, in.Case, c.event.UserID)
	stored, err := a.raiseMismatch(context.WithoutCancel(r.Context()), c.event,
		Difference{Table: tableBlocks, Case: in.Case, Key: in.Mark, Field: "report", What: whatChanged, Right: in.Expected, Found: in.Computed}, reason)
	switch {
	case err != nil:
		c.fault(err)
	case !stored:
		c.answerError(http.StatusTooManyRequests, "limit", "too many alerts from this officer in the last hour")
	default:
		log.Printf("cms-auditor: alert: %s", reason)
		w.WriteHeader(http.StatusNoContent)
	}
}

func isSHA256(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}

// raiseMismatch stores the alert and the entry of the call together, unless the officer has raised as many in the
// last hour as one may. It raises no hold: a hold rests only on what the Auditor found itself (SDS 7.1).
func (a *Auditor) raiseMismatch(ctx context.Context, e auditlog.Event, d Difference, reason string) (bool, error) {
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockEvents); err != nil {
		return false, err
	}
	var recent int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM public.audit_log
			WHERE main_no IS NULL AND user_id = $1 AND action = $2 AND result = 'ok' AND received > $3`,
		e.UserID, routeMismatch, a.now().UTC().Add(-time.Hour)).Scan(&recent); err != nil {
		return false, err
	}
	if recent >= mismatchLimit {
		return false, nil
	}
	if _, err := a.raise(ctx, tx, AlertReportMismatch, []Difference{d}, reason); err != nil {
		return false, err
	}
	e.Result = "ok"
	if err := a.logOwn(ctx, tx, e); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
