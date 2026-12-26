package auditor

// The Auditor's own screens (FR-AUD-09, FR-DASH-03, FR-ALR-01, FR-ALR-04, SDS §11): what the pages read, the
// full check they ask for, and the Auditor's part of a release. Everything is read from this server's own
// database, so the pages work when the main server is down. Sign-in is package api's, over accounts.go.

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// ScreensConfig is what the Auditor's pages need.
type ScreensConfig struct {
	Secrets auth.Secrets // seals the authenticator secrets; its key is a file of this server only
	Origin  string       // the address of these pages
	Web     *os.Root     // the built pages
}

const (
	ledgerPage = 50
	auditPage  = 100
	// limit: the pages show the newest checks and alerts only. Older ones stay in the database.
	listed = 200
	// maxSigned is the largest request with a signature: a content of up to 1 MiB with its certificates.
	maxSigned = ledger.MaxEnvelopeBytes
)

// Screens returns the handler of the Auditor's pages, to be served on its own port without a client
// certificate. It shares no address with Handler, the link of the main server. It is called once: the open
// sign-in challenges and the counts of wrong attempts belong to it.
func (a *Auditor) Screens(cfg ScreensConfig) (http.Handler, error) {
	switch {
	case cfg.Origin == "":
		return nil, errors.New("auditor: the address of the pages is not set")
	case cfg.Web == nil:
		return nil, errors.New("auditor: the folder of the pages is not set")
	}
	accounts := pageAccounts{a}
	only := []auth.Role{auth.Auditor}
	routes := api.AccountRoutes(api.Config{DB: a.conn, Secrets: cfg.Secrets, Roots: a.roots, Origin: cfg.Origin,
		Now: a.now, Accounts: accounts}, only)
	add := func(method, path string, quiet bool, handle func(http.ResponseWriter, *http.Request, *auth.Session)) {
		routes = append(routes, api.Route{Method: method, Path: path, Roles: only, Quiet: quiet,
			Handle: api.OnlyOwnPages(cfg.Origin, handle)})
	}
	// The lists are quiet, as the lists of the main server are. Opening one incident or alert is on record.
	add("GET", "/api/state", true, read(a.pageState))
	add("GET", "/api/checks", true, read(a.pageChecks))
	add("POST", "/api/checks/run", false, a.runCheck)
	add("GET", "/api/ledger", true, read(a.pageLedger))
	add("GET", "/api/verify", true, read(a.pageVerify)) // read every second while a check runs
	add("POST", "/api/verify", false, a.postVerify)
	add("GET", "/api/alerts", true, read(a.pageAlerts))
	add("GET", "/api/alerts/{no}", false, read(a.pageAlert))
	add("GET", "/api/notices", true, read(a.pageNotices))
	add("GET", "/api/incidents", true, read(a.pageIncidents))
	add("GET", "/api/incidents/{alert}", false, read(a.pageIncident))
	add("PUT", "/api/incidents/{alert}/record", false, a.putRecord)
	add("POST", "/api/incidents/{alert}/prepare", false, a.postPrepare)
	add("POST", "/api/incidents/{alert}/sign", false, a.signPage)
	add("GET", "/api/maintenance", true, read(a.pageMaintenance))
	add("POST", "/api/maintenance/prepare", false, a.postWindow)
	add("POST", "/api/maintenance/sign", false, a.signWindowPage)
	add("GET", "/api/clock-records", true, read(a.pageClockRecords))
	add("POST", "/api/clock-records/prepare", false, a.postClockRecord)
	add("POST", "/api/clock-records/sign", false, a.signClockPage)
	add("GET", "/api/keys", true, read(a.pageKeys))
	add("POST", "/api/keys/prepare", false, a.postKeyChange)
	add("POST", "/api/keys/sign", false, a.signKeyPage)
	add("GET", "/api/audit", true, read(a.pageAudit))
	add("GET", "/api/report", false, a.getReport) // making a report is on record
	handler, err := api.Serve(routes, accounts)
	if err != nil {
		return nil, err
	}
	return api.Pages(handler, cfg.Web), nil
}

// pageError is an answer of a page request that is not the data asked for.
type pageError struct {
	status      int
	code, words string
}

func (e pageError) Error() string { return "auditor: " + e.code }

var (
	noSuchPage   = pageError{http.StatusNotFound, "not_found", "There is no such record."}
	badQuery     = pageError{http.StatusBadRequest, "bad_request", "The server could not read the request."}
	badSignature = pageError{http.StatusUnprocessableEntity, "signature", "The signature was not accepted."}
	noIssuer     = pageError{http.StatusUnprocessableEntity, "signature",
		"The signature was not accepted: your certificate does not lead to an installed root. " + auth.NoIssuerWords}
)

// answerError sends what err stands for. A refusal of something asked about a hold says why; a fault goes to the
// log only.
func answerError(w http.ResponseWriter, err error) {
	var p pageError
	switch {
	case errors.As(err, &p):
	case errors.Is(err, auth.ErrSigner), errors.Is(err, auth.ErrSignInRefused):
		p = badSignature
	case errors.Is(err, ErrRefused):
		_, why, _ := strings.Cut(err.Error(), ErrRefused.Error()+": ")
		p = pageError{http.StatusConflict, "refused", why}
	default:
		slog.Error("cms-auditor: page request", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cms-Error", p.code)
	http.Error(w, p.words, p.status)
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("cms-auditor: the answer did not reach the page", "err", err)
	}
}

// read makes a handler of a function that only reads.
func read(f func(*http.Request) (any, error)) func(http.ResponseWriter, *http.Request, *auth.Session) {
	return func(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
		v, err := f(r)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, v)
	}
}

// pathNumber reads the number in the address.
func pathNumber(r *http.Request, name string) (int64, error) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n < 1 {
		return 0, noSuchPage
	}
	return n, nil
}

// readBody reads exactly one JSON object of known fields.
func readBody(w http.ResponseWriter, r *http.Request, into any) bool {
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && t != "application/json" {
		err = badQuery
	}
	if err == nil {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSigned))
		dec.DisallowUnknownFields()
		if err = dec.Decode(into); err == nil {
			if _, end := dec.Token(); end != io.EOF {
				err = badQuery
			}
		}
	}
	if err != nil {
		answerError(w, badQuery) // err is not sent: it can quote the body
		return false
	}
	return true
}

func nullTime(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

// ---- checks

type lastCheckView struct {
	Time   time.Time `json:"time"`
	Type   string    `json:"type"`
	Result string    `json:"result"`
}

type clockView struct {
	Time         time.Time `json:"time"`
	DifferenceMS int64     `json:"difference_ms"`
}

func (a *Auditor) pageState(r *http.Request) (any, error) {
	ctx := r.Context()
	var out struct {
		LastCheck            *lastCheckView `json:"last_check"`
		LastFull             *lastCheckView `json:"last_full"`
		LastQuick            *lastCheckView `json:"last_quick"`
		LastFileCheck        *time.Time     `json:"last_file_check"` // the last run that finished
		NextFullCheck        *time.Time     `json:"next_full_check"`
		Connected            bool           `json:"connected"`
		LastComparison       *time.Time     `json:"last_comparison"`
		Blocks               int64          `json:"blocks"`
		LatestRoot           string         `json:"latest_root"`
		BlocksWithoutReceipt int            `json:"blocks_without_receipt"`
		OpenIncidents        int            `json:"open_incidents"`
		Clock                *clockView     `json:"clock"`
		ClockMissing         string         `json:"clock_missing"` // the month of the reminder, or ""
	}
	// The newest check, and the newest of each kind: a comparison that matched must not hide a full check that did not.
	lastOf := func(kind string) (*lastCheckView, error) {
		var last lastCheckView
		err := a.conn.QueryRowContext(ctx, `SELECT time, kind, result FROM public.checks WHERE $1 IN ('', kind)
			ORDER BY id DESC LIMIT 1`, kind).Scan(&last.Time, &last.Type, &last.Result)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		last.Time = last.Time.UTC()
		return &last, err
	}
	var err error
	for _, v := range []struct {
		kind string
		into **lastCheckView
	}{{"", &out.LastCheck}, {kindFull, &out.LastFull}, {kindQuick, &out.LastQuick}} {
		if *v.into, err = lastOf(v.kind); err != nil {
			return nil, err
		}
	}
	if out.ClockMissing, err = a.MissingComparison(ctx); err != nil {
		return nil, err
	}
	var files sql.NullTime
	if err := a.conn.QueryRowContext(ctx, `SELECT max(time) FROM public.file_runs WHERE state = $1`, runFinished).
		Scan(&files); err != nil {
		return nil, err
	}
	out.LastFileCheck = nullTime(files)
	var full, quick sql.NullTime
	var root []byte
	if err := a.conn.QueryRowContext(ctx, `SELECT
			(SELECT max(time) FROM public.checks WHERE kind = 'full'),
			(SELECT max(time) FROM public.checks WHERE kind = 'quick'),
			(SELECT coalesce(max(n), 0) FROM public.blocks),
			(SELECT root FROM public.checkpoints ORDER BY id DESC LIMIT 1),
			(SELECT count(*) FROM public.blocks b WHERE NOT EXISTS (SELECT 1 FROM public.receipts r WHERE r.n = b.n)),
			(SELECT count(DISTINCT h.alert_no) FROM public.holds h WHERE NOT EXISTS
				(SELECT 1 FROM public.releases r WHERE r.alert_no = h.alert_no AND r.case_ref = h.case_ref))`).
		Scan(&full, &quick, &out.Blocks, &root, &out.BlocksWithoutReceipt, &out.OpenIncidents); err != nil {
		return nil, err
	}
	out.LatestRoot = hex.EncodeToString(root)
	if full.Valid {
		next := full.Time.UTC().Add(fullEvery)
		out.NextFullCheck = &next
	}
	out.LastComparison = nullTime(quick)
	out.Connected = quick.Valid && a.now().Sub(quick.Time) <= overdueAfter
	var clock clockView
	err = a.conn.QueryRowContext(ctx, `SELECT time, difference_ms FROM public.clock_checks ORDER BY id DESC LIMIT 1`).
		Scan(&clock.Time, &clock.DifferenceMS)
	switch {
	case err == nil:
		clock.Time = clock.Time.UTC()
		out.Clock = &clock
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}
	return out, nil
}

type checkView struct {
	Time           time.Time `json:"time"`
	Type           string    `json:"type"`
	Blocks         int64     `json:"blocks"`
	RootCalculated string    `json:"root_calculated"`
	RootCopy       string    `json:"root_copy"`
	Result         string    `json:"result"`
	AlertNo        int64     `json:"alert_no"`
}

func (a *Auditor) pageChecks(r *http.Request) (any, error) {
	out := []checkView{}
	err := each(r.Context(), a.conn, func(rows *sql.Rows) error {
		var v checkView
		var main, own []byte
		if err := rows.Scan(&v.Time, &v.Type, &v.Blocks, &main, &own, &v.Result, &v.AlertNo); err != nil {
			return err
		}
		v.Time, v.RootCalculated, v.RootCopy = v.Time.UTC(), hex.EncodeToString(main), hex.EncodeToString(own)
		out = append(out, v)
		return nil
	}, `SELECT time, kind, blocks, root_main, root_auditor, result, coalesce(alert_no, 0) FROM public.checks
		ORDER BY id DESC LIMIT $1`, listed)
	return map[string]any{"checks": out}, err
}

// runCheck asks the running watch for a full check. The answer does not wait for it.
func (a *Auditor) runCheck(w http.ResponseWriter, _ *http.Request, _ *auth.Session) {
	a.askFullCheck()
	w.WriteHeader(http.StatusAccepted)
}

// ---- ledger

type blockView struct {
	N        int64     `json:"n"`
	Time     time.Time `json:"time"`
	CaseRef  string    `json:"case_ref"`
	Action   string    `json:"action"`
	SignedBy string    `json:"signed_by"` // empty for a session block
	PrevCode string    `json:"prev_code"`
	Code     string    `json:"code"`
	Received bool      `json:"received"` // a receipt was given
}

func (a *Auditor) pageLedger(r *http.Request) (any, error) {
	before, err := beforeNumber(r)
	if err != nil {
		return nil, err
	}
	out := []blockView{}
	err = each(r.Context(), a.conn, func(rows *sql.Rows) error {
		var v blockView
		var code, envelope []byte
		if err := rows.Scan(&v.N, &v.CaseRef, &code, &envelope, &v.Received); err != nil {
			return err
		}
		e, err := ledger.ParseEnvelope(envelope)
		if err != nil {
			return err
		}
		var signers []string
		for _, s := range e.Signatures {
			signers = append(signers, s.By)
		}
		v.Time, v.Action, v.SignedBy = e.SavedAt.UTC(), actionName(e.Content), strings.Join(signers, ", ")
		v.PrevCode, v.Code = hex.EncodeToString(e.Prev[:]), hex.EncodeToString(code)
		out = append(out, v)
		return nil
	}, `SELECT b.n, coalesce(b.case_ref, ''), b.code, b.envelope, EXISTS (SELECT 1 FROM public.receipts r WHERE r.n = b.n)
		FROM public.blocks b WHERE b.n < $1 ORDER BY b.n DESC LIMIT $2`, before, ledgerPage)
	return map[string]any{"blocks": out}, err
}

// ---- alerts

type lineView struct {
	Time    time.Time `json:"time"`
	Account string    `json:"account"`
	Address string    `json:"address"`
	Program string    `json:"program"`
	Command string    `json:"command"`
}

type alertView struct {
	No          int64        `json:"no"`
	Time        time.Time    `json:"time"`
	Kind        string       `json:"kind"`
	CaseRef     string       `json:"case_ref"` // the cases of its differences; empty when they name none
	Differences []Difference `json:"differences"`
	Lines       []lineView   `json:"lines"`
	Reason      string       `json:"reason"`
}

func casesOf(diffs []Difference) string {
	var refs []string
	for _, d := range diffs {
		if d.Case != "" && !slices.Contains(refs, d.Case) {
			refs = append(refs, d.Case)
		}
	}
	slices.Sort(refs)
	return strings.Join(refs, ", ")
}

// alertViews returns the alerts, the newest first.
// alertViews gives the newest alerts below the number before, at most limit, the newest first.
func (a *Auditor) alertViews(ctx context.Context, before int64, limit int) ([]alertView, error) {
	return a.viewAlerts(ctx, `WHERE alert_no < $1 ORDER BY alert_no DESC LIMIT $2`, before, limit)
}

func (a *Auditor) viewAlerts(ctx context.Context, tail string, args ...any) ([]alertView, error) {
	all, err := a.readAlerts(ctx, tail, args...)
	if err != nil {
		return nil, err
	}
	out := []alertView{}
	for _, v := range all {
		view := alertView{No: v.No, Time: v.Time, Kind: v.Kind, CaseRef: casesOf(v.Differences), Differences: v.Differences,
			Lines: []lineView{}, Reason: v.Reason}
		if view.Differences == nil {
			view.Differences = []Difference{}
		}
		for _, l := range v.Lines {
			view.Lines = append(view.Lines, lineView{l.Time, l.Account, l.Address, l.Program, l.Command})
		}
		out = append(out, view)
	}
	return out, nil
}

// noLimit is above every number of an alert, a notice or a block.
const noLimit = int64(1) << 62

// beforeNumber is the number in the address below which a list starts; with none, the newest.
func beforeNumber(r *http.Request) (int64, error) {
	q := r.URL.Query().Get("before")
	if q == "" {
		return noLimit, nil
	}
	n, err := strconv.ParseInt(q, 10, 64)
	if err != nil || n < 1 {
		return 0, badQuery
	}
	return n, nil
}

func (a *Auditor) pageAlerts(r *http.Request) (any, error) {
	before, err := beforeNumber(r)
	if err != nil {
		return nil, err
	}
	// One more than is shown tells whether there are older ones.
	all, err := a.alertViews(r.Context(), before, listed+1)
	if err != nil {
		return nil, err
	}
	return map[string]any{"alerts": all[:min(len(all), listed)], "older": len(all) > listed}, nil
}

func (a *Auditor) pageAlert(r *http.Request) (any, error) {
	no, err := pathNumber(r, "no")
	if err != nil {
		return nil, err
	}
	all, err := a.viewAlerts(r.Context(), `WHERE alert_no = $1`, no)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, noSuchPage
	}
	v := all[0]
	if v.CaseRef != "" {
		auditlog.About(r.Context(), "", strings.Split(v.CaseRef, ", ")...)
	}
	return v, nil
}

// ---- notices

type noticeView struct {
	ID int64 `json:"id"`
	lineView
}

// userChanges are the newest changes of users, from this server's own copy (FR-ADM-04).
//
// limit: every block of no case is read, as for a court package, and only the newest changes are listed.
func (a *Auditor) userChanges(ctx context.Context) ([]users.Change, error) {
	blocks, err := a.blocksOf(ctx, `case_ref IS NULL ORDER BY n`)
	if err != nil {
		return nil, err
	}
	all, err := users.Changes(blocks)
	if err != nil {
		return nil, err
	}
	slices.Reverse(all)
	return append([]users.Change{}, all[:min(len(all), ledgerPage)]...), nil
}

// pageNotices lists the notices of the command log (FR-ALR-02), the newest first, and the changes of users.
func (a *Auditor) pageNotices(r *http.Request) (any, error) {
	before, err := beforeNumber(r)
	if err != nil {
		return nil, err
	}
	out := []noticeView{}
	err = each(r.Context(), a.conn, func(rows *sql.Rows) error {
		var v noticeView
		if err := rows.Scan(&v.ID, &v.Time, &v.Account, &v.Address, &v.Program, &v.Command); err != nil {
			return err
		}
		v.Time = v.Time.UTC()
		out = append(out, v)
		return nil
	}, `SELECT id, time, account, address, program, command FROM public.db_log WHERE notice AND id < $1
		ORDER BY id DESC LIMIT $2`, before, ledgerPage+1)
	if err != nil {
		return nil, err
	}
	changes, err := a.userChanges(r.Context())
	return map[string]any{"notices": out[:min(len(out), ledgerPage)], "older": len(out) > ledgerPage, "user_changes": changes}, err
}

// ---- incidents

// endedAt is when the hold h ended by itself and still waits for the signatures; nil otherwise.
func endedAt(h Hold) *time.Time {
	if h.Ended.IsZero() || !h.Released.IsZero() {
		return nil
	}
	return &h.Ended
}

type incidentView struct {
	Alert    int64     `json:"alert"`
	CaseRef  string    `json:"case_ref"` // "" is the whole ledger
	Since    time.Time `json:"since"`
	Released bool      `json:"released"`
	// Ended is set when the hold ended by itself and the signatures are still missing (D-74).
	Ended *time.Time `json:"ended,omitempty"`
}

type recordView struct {
	Account     string `json:"account"`
	Session     string `json:"session"`
	Cause       string `json:"cause"`
	Restoration string `json:"restoration"`
}

type signatureView struct {
	Action string    `json:"action"`
	UserID string    `json:"user_id"`
	Role   auth.Role `json:"role"`
}

// incidentOf is the line of one incident: its case is the first that is still held.
func incidentOf(holds []Hold) incidentView {
	h := holds[0]
	released := true
	for _, x := range holds {
		// A hold that still refuses work is shown before one that has ended.
		if x.Released.IsZero() && (released || !h.Ended.IsZero() && x.Ended.IsZero()) {
			h, released = x, false
		}
	}
	return incidentView{Alert: h.Alert, CaseRef: h.CaseRef, Since: h.Since, Released: released, Ended: endedAt(h)}
}

func (a *Auditor) pageIncidents(r *http.Request) (any, error) {
	holds, err := a.Holds(r.Context())
	if err != nil {
		return nil, err
	}
	var order []int64
	byAlert := map[int64][]Hold{}
	for _, h := range holds {
		if byAlert[h.Alert] == nil {
			order = append(order, h.Alert)
		}
		byAlert[h.Alert] = append(byAlert[h.Alert], h)
	}
	out := []incidentView{}
	for i := len(order) - 1; i >= 0; i-- {
		out = append(out, incidentOf(byAlert[order[i]]))
	}
	return map[string]any{"incidents": out}, nil
}

// holdsAsked returns the holds of the incident in the address, or noSuchPage.
func (a *Auditor) holdsAsked(r *http.Request) ([]Hold, error) {
	alert, err := pathNumber(r, "alert")
	if err != nil {
		return nil, err
	}
	holds, err := holdsOf(r.Context(), a.conn, alert)
	if errors.Is(err, ErrRefused) {
		return nil, noSuchPage
	}
	if err != nil {
		return nil, err
	}
	for _, h := range holds {
		if h.CaseRef != wholeLedger {
			auditlog.About(r.Context(), "", h.CaseRef)
		}
	}
	return holds, nil
}

func (a *Auditor) pageIncident(r *http.Request) (any, error) {
	ctx := r.Context()
	holds, err := a.holdsAsked(r)
	if err != nil {
		return nil, err
	}
	alert := holds[0].Alert
	inc, err := a.Incident(ctx, alert)
	if err != nil {
		return nil, err
	}
	out := struct {
		incidentView
		Differences []Difference    `json:"differences"`
		Record      *recordView     `json:"record"`
		Signatures  []signatureView `json:"signatures"`
	}{incidentView: incidentOf(holds), Differences: inc.Differences, Signatures: []signatureView{}}
	shown, err := a.shownHold(ctx, holds)
	if err != nil {
		return nil, err
	}
	out.CaseRef, out.Since, out.Ended = shown.CaseRef, shown.Since, endedAt(shown)
	if out.Differences == nil {
		out.Differences = []Difference{}
	}
	record, id, err := a.newestRecord(ctx, a.conn, alert)
	if err != nil {
		return nil, err
	}
	if id != 0 {
		out.Record = &recordView{record.Account, record.Session, record.Cause, record.Restoration}
	}
	// The signatures that count: those of the hold shown, over the newest content made from the newest record.
	// Those of another case of the incident say nothing about this one.
	for _, action := range []string{actionRestored, actionReleased} {
		p, known, err := a.newestPrepared(ctx, shown, action)
		if err != nil {
			return nil, err
		}
		if !known || p.record != id {
			continue
		}
		for i, s := range p.signatures {
			role := auth.Auditor
			if i == 1 {
				role = auth.LabManager
			}
			out.Signatures = append(out.Signatures, signatureView{action, s.By, role})
		}
	}
	return out, nil
}

// shownHold is the hold of an incident that its page is about: the one that Prepare would now take for a
// release. When none can be taken, it is the first that still lasts, and after that the first.
func (a *Auditor) shownHold(ctx context.Context, holds []Hold) (Hold, error) {
	lasting := slices.DeleteFunc(slices.Clone(holds), func(h Hold) bool { return !h.Released.IsZero() })
	if len(lasting) == 0 {
		return holds[0], nil
	}
	h, err := a.nextHold(ctx, lasting, actionReleased)
	if errors.Is(err, ErrRefused) {
		return lasting[0], nil
	}
	return h, err
}

func (a *Auditor) putRecord(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f recordView
	holds, err := a.holdsAsked(r)
	if err != nil {
		answerError(w, err)
		return
	}
	if !readBody(w, r, &f) {
		return
	}
	err = a.RecordIncident(r.Context(), holds[0].Alert, sess.UserID,
		Record{Account: f.Account, Session: f.Session, Cause: f.Cause, Restoration: f.Restoration})
	if err != nil {
		answerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auditor) postPrepare(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		Action string `json:"action"`
	}
	holds, err := a.holdsAsked(r)
	if err != nil {
		answerError(w, err)
		return
	}
	if !readBody(w, r, &f) {
		return
	}
	content, err := a.Prepare(r.Context(), holds[0].Alert, f.Action, sess.UserID)
	if err != nil {
		answerError(w, err)
		return
	}
	answer(w, map[string]any{"content": content})
}

type signedForm struct {
	Content   []byte   `json:"content"`
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

// signPage takes the signature of the officer who is signed in, over content prepared here for this incident.
func (a *Auditor) signPage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	holds, err := a.holdsAsked(r)
	if err != nil {
		answerError(w, err)
		return
	}
	a.signPrepared(w, r, sess, func(p prepared) error {
		if p.alert != holds[0].Alert {
			return refusedf("this content was not prepared for this incident")
		}
		return nil
	})
}

// signPrepared reads a signed form and takes the signature of the officer who is signed in. of tells whether the
// content is of what the address names.
func (a *Auditor) signPrepared(w http.ResponseWriter, r *http.Request, sess *auth.Session, of func(prepared) error) {
	var f signedForm
	ctx := r.Context()
	if !readBody(w, r, &f) {
		return
	}
	p, known, err := a.readPrepared(ctx, a.conn, `content = $1 AND action NOT IN ('hold.placed', 'hold.ended')`, f.Content)
	if err == nil && !known {
		err = refusedf("this content was not prepared here")
	}
	if err == nil {
		err = of(p)
	}
	if err != nil {
		answerError(w, err)
		return
	}
	signature, err := a.signatureOf(ctx, sess.UserID, f.Chain, f.Signature)
	if err == nil {
		err = a.Sign(ctx, f.Content, signature)
	}
	if err != nil {
		answerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// signatureOf puts together the signature of userID as a block carries it, with the list of cancelled
// certificates in force. The signer is always the signed-in officer, never one that the request names.
func (a *Auditor) signatureOf(ctx context.Context, userID string, der [][]byte, sig []byte) (ledger.Signature, error) {
	out := ledger.Signature{By: userID, Sig: base64.StdEncoding.EncodeToString(sig)}
	u, _, err := a.userNow(ctx, a.conn, userID)
	if err != nil {
		return out, err
	}
	var chain []*x509.Certificate
	for _, d := range der {
		c, err := x509.ParseCertificate(d)
		if err != nil {
			return out, badSignature
		}
		chain = append(chain, c)
	}
	now := a.now().UTC()
	certs, _, pathErr := auth.SignatureCerts(chain, a.roots, now)
	if auth.NoPathToRoot(pathErr) {
		return out, noIssuer
	}
	list, err := auth.CurrentList(ctx, a.conn, chain, a.roots, u.CertSHA256, now)
	if err != nil {
		return out, err
	}
	// CurrentList has verified the same path.
	out.Certs, out.CRLs = certs, []string{hex.EncodeToString(list[:])}
	return out, pathErr
}
