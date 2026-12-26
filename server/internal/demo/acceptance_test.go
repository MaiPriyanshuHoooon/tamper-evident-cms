//go:build acceptance

// The acceptance run of the finished system (E.3; docs/05-delivery/mvp.md §3). It drives the built programs over
// HTTPS, with the real sign-in, the signing program with software tokens, real files and PostgreSQL clusters of
// its own. It calls no function of the system. It is run by "make acceptance" and is no part of "make test".
//
// Every line says what was done, what was expected, what was seen, and PASS or FAIL. A failed line does not stop
// the run. The lines go to CMS_ACCEPTANCE_OUT too.

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const (
	ref       = "311/2026"
	pinDots   = "258147369" // the lock pattern of item A, as dot numbers of the 3 x 3 grid
	signerURL = "http://" + signerAddr
)

type scenario struct {
	t                               *testing.T
	s                               *stack
	out                             io.Writer
	sharma, mehta, verma, khan, rao *officer
	kapoor, batra, iyer             *officer
	io, lm, tl, an, an2, sa, au     *actor
	atSigner                        *actor // whose token is in and paired
	bearer                          string
	link                            string // the signing program's window
	folder                          string // the officers' own files
	files                           map[string][]byte
	adminDB, emergency, readerPass  string
	uploaded                        string // the fingerprint of the file of item C
	report                          map[string]map[string]any
}

// ---- the lines

type stepError struct{ error }

// must ends the present line with FAIL.
func must(err error) {
	if err != nil {
		panic(stepError{err})
	}
}

func (r *scenario) line(step, did, expected string, f func() (string, bool)) {
	seen, ok := func() (seen string, ok bool) {
		defer func() {
			if p := recover(); p != nil {
				seen, ok = fmt.Sprintf("%v", p), false
			}
		}()
		return f()
	}()
	mark := "PASS"
	if !ok {
		mark = "FAIL"
		r.t.Fail()
	}
	text := fmt.Sprintf("%s  %-5s %s | expected: %s | seen: %s", mark, step, did, expected,
		strings.Join(strings.Fields(seen), " "))
	fmt.Fprintln(r.out, text)
	r.t.Log(text)
}

// refused is what a call that must be refused gave. It passes only on the refusal that the rule gives: 403, 409
// or 422 unless codes names others, so that a missing case or an ended sign-in does not pass for a refusal.
func refused(err error, codes ...int) (string, bool) {
	if len(codes) == 0 {
		codes = []int{http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity}
	}
	var s status
	if errors.As(err, &s) && slices.Contains(codes, s.code) {
		return "refused (" + s.Error() + ")", true
	}
	if err == nil {
		return "it was done", false
	}
	return err.Error(), false
}

// ---- the signing program

func (r *scenario) signerCall(method, path string, body []byte, contentType string) ([]byte, error) {
	req, err := http.NewRequest(method, signerURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Origin", r.atSigner.origin)
	req.Header.Set("Authorization", "Bearer "+r.bearer)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode >= 300 {
		err = fmt.Errorf("signing program %s %s: %w", method, path, status{res.StatusCode, strings.TrimSpace(string(b))})
	}
	return b, err
}

type signerAnswer struct {
	ID, State, Session, SHA256 string
	Chain                      [][]byte
	Signature                  []byte
	Signatures                 [][]byte
	Files                      []struct{ Mark, SHA256 string }
}

func (r *scenario) signerAsk(path string, form any) (signerAnswer, error) {
	var out signerAnswer
	body, err := json.Marshal(form)
	if err != nil {
		return out, err
	}
	b, err := r.signerCall("POST", path, body, "application/json")
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	return out, err
}

// window is the officer's click in the signing program's window.
func (r *scenario) window(values url.Values) error {
	if r.link == "" {
		res, err := http.Get("http://" + deskAddr + "/")
		if err != nil {
			return err
		}
		page, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		r.link = regexp.MustCompile(regexp.QuoteMeta(signerURL) + `/\?key=[A-Za-z0-9]+`).FindString(string(page))
		if r.link == "" {
			return errors.New("the demo's page does not link to the signing window")
		}
	}
	req, err := http.NewRequest("POST", r.link, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", signerURL)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// done polls a request of the signing program until it is done.
func (r *scenario) done(path string, want ...string) (signerAnswer, error) {
	var out signerAnswer
	for end := time.Now().Add(time.Minute); ; time.Sleep(200 * time.Millisecond) {
		b, err := r.signerCall("GET", path, nil, "")
		if err == nil {
			err = json.Unmarshal(b, &out)
		}
		if err != nil || slices.Contains(want, out.State) {
			return out, err
		}
		if time.Now().After(end) {
			page := ""
			if res, gerr := http.Get(r.link); gerr == nil {
				p, _ := io.ReadAll(res.Body)
				res.Body.Close()
				page = regexp.MustCompile(`<[^>]*>`).ReplaceAllString(string(p), " ")
			}
			return out, fmt.Errorf("the signing program is at %q after a minute; its window says: %.600s", out.State,
				strings.Join(strings.Fields(page), " "))
		}
	}
}

// use puts the officer's token in and pairs the signing program with the officer's server, and signs in there
// when the officer is not signed in: the pairing's signature is the sign-in's.
func (r *scenario) use(a *actor) error {
	if r.atSigner == a && a.csrf != "" {
		return nil
	}
	req, err := http.NewRequest("POST", "http://"+deskAddr+"/token",
		strings.NewReader(url.Values{"officer": {a.o.id}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+deskAddr)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	// The program sees within a second that another token is in, and ends the sitting of the one before.
	time.Sleep(1100 * time.Millisecond)
	var c challenge
	if err := a.call("POST", "/api/sign-in/challenge", map[string]any{}, &c); err != nil {
		return err
	}
	r.atSigner, r.bearer = a, ""
	asked, err := r.signerAsk("/v1/pair", map[string]any{"challenge": c.Challenge})
	if err != nil {
		return err
	}
	if err := r.window(url.Values{"do": {"confirm"}, "request": {asked.ID}, "pin": {a.o.pin}}); err != nil {
		return err
	}
	paired, err := r.done("/v1/pair/"+asked.ID, "done")
	if err != nil {
		return err
	}
	r.bearer = paired.Session
	if a.csrf != "" {
		if err := a.call("GET", "/api/me", nil, nil); err == nil {
			return nil
		}
		a.csrf = ""
	}
	err = a.signedIn(c, paired.Chain, paired.Signature)
	if err != nil && a.origin == mainURL {
		time.Sleep(5 * time.Second) // for the audit log to arrive
		var reason string
		if serr := r.scan(r.s.in.auditorDB, "cms_auditor", `SELECT result FROM public.audit_log WHERE user_id = '`+a.o.id+
			`' AND action = 'signin' ORDER BY event_no DESC LIMIT 1`, &reason); serr == nil {
			err = fmt.Errorf("%w (audit log: %s)", err, reason)
		}
	}
	return err
}

// sign is the officer's signature over the content, with the click in the window.
func (r *scenario) sign(a *actor, content []byte) (chain [][]byte, sig []byte, err error) {
	if err := r.use(a); err != nil {
		return nil, nil, err
	}
	asked, err := r.signerAsk("/v1/sign", map[string]any{"contents": [][]byte{content}})
	if err != nil {
		return nil, nil, err
	}
	if err := r.window(url.Values{"do": {"confirm"}, "request": {asked.ID}, "pin": {a.o.pin}}); err != nil {
		return nil, nil, err
	}
	got, err := r.done("/v1/sign/"+asked.ID, "done")
	if err != nil {
		return nil, nil, err
	}
	return got.Chain, got.Signatures[0], nil
}

// pick writes a file into the officer's folder, picks it in the signing program, which makes its fingerprint,
// and, with upload, sends to the server the bytes that the program hands back.
func (r *scenario) pick(a *actor, name string, upload bool) (map[string]any, error) {
	if err := r.use(a); err != nil {
		return nil, err
	}
	content := []byte("%PDF-1.4\nACCEPTANCE RUN, made up: " + name + "\n" + secret() + "\n")
	path := filepath.Join(r.folder, strings.NewReplacer(" ", "-", "/", "-").Replace(name)+".pdf")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return nil, err
	}
	asked, err := r.signerAsk("/v1/files", map[string]any{})
	if err != nil {
		return nil, err
	}
	if err := r.window(url.Values{"do": {"pick"}, "request": {asked.ID}, "path": {path}}); err != nil {
		return nil, err
	}
	got, err := r.done("/v1/files/"+asked.ID, "done")
	if err != nil {
		return nil, err
	}
	if want := fmt.Sprintf("%x", sha256.Sum256(content)); got.SHA256 != want {
		return nil, fmt.Errorf("the signing program's fingerprint of %s is %s, the file's is %s", name, got.SHA256, want)
	}
	r.files[got.SHA256] = content
	if !upload {
		return printOf(got.SHA256), nil
	}
	bytes, err := r.signerCall("GET", "/v1/files/"+asked.ID+"/content", nil, "")
	if err != nil {
		return nil, err
	}
	return a.upload(filepath.Base(path), bytes)
}

func (r *scenario) file(a *actor, name string, upload bool) map[string]any {
	p, err := r.pick(a, name, upload)
	must(err)
	return p
}

// ---- actions

type madeAction struct {
	ID      string
	Content []byte
}

func (r *scenario) prepare(a *actor, caseRef, action string, data any) (madeAction, error) {
	var made madeAction
	if err := r.use(a); err != nil {
		return made, err
	}
	err := a.call("POST", "/api/actions/prepare", map[string]any{"action": action, "case_ref": caseRef, "data": data}, &made)
	return made, err
}

// act prepares, signs in the signing program and saves one action, and returns its block number.
func (r *scenario) act(a *actor, action string, data any, more ...any) (int64, error) {
	made, err := r.prepare(a, ref, action, data)
	if err != nil {
		return 0, err
	}
	chain, sig, err := r.sign(a, made.Content)
	if err != nil {
		return 0, err
	}
	form := map[string]any{"actions": []any{map[string]any{"id": made.ID, "chain": chain, "signature": sig}}}
	if len(more) > 0 {
		form["draft"] = more[0]
	}
	var saved struct{ Blocks []struct{ Block int64 } }
	if err := a.call("POST", "/api/actions/commit", form, &saved); err != nil {
		return 0, err
	}
	return saved.Blocks[0].Block, nil
}

func (r *scenario) block(a *actor, action string, data any) int64 {
	n, err := r.act(a, action, data)
	must(err)
	return n
}

// userChange prepares, signs and saves one step of a change of a user.
func (r *scenario) userChange(a *actor, form map[string]any) (string, error) {
	if err := r.use(a); err != nil {
		return "", err
	}
	var made madeAction
	if err := a.call("POST", "/api/users/changes/prepare", form, &made); err != nil {
		return "", err
	}
	chain, sig, err := r.sign(a, made.Content)
	if err != nil {
		return made.ID, err
	}
	return made.ID, a.call("POST", "/api/users/changes/commit", map[string]any{"id": made.ID, "chain": chain,
		"signature": sig}, nil)
}

type record struct {
	Status   string
	Hold     bool   `json:"on_hold"`
	Priority string `json:"priority_approved"`
	Items    []struct {
		Mark, Status, Analyst string
		Mine                  bool
	}
}

func get[T any](r *scenario, a *actor, path string) (T, error) {
	var out T
	if err := r.use(a); err != nil {
		return out, err
	}
	err := a.call("GET", path, nil, &out)
	return out, err
}

func (r *scenario) record(a *actor) (record, error) {
	return get[record](r, a, "/api/cases/record?case="+url.QueryEscape(ref))
}

func (r *scenario) raw(a *actor, path string) ([]byte, error) {
	if err := r.use(a); err != nil {
		return nil, err
	}
	b, _, err := a.send("GET", path, "", nil)
	return b, err
}

// ---- the databases and the Auditor's pages

func exec1(ctx context.Context, url string, statements ...string) (int64, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var rows int64
	for _, s := range statements {
		res, err := conn.ExecContext(ctx, s)
		if err != nil {
			return rows, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return rows, err
		}
		rows += n
	}
	return rows, nil
}

func (r *scenario) master(statements ...string) error {
	return r.s.in.main.exec(r.s.ctx, "cms", statements...)
}

func (r *scenario) scan(c *cluster, database, query string, into ...any) error {
	db, err := c.open(database)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.QueryRowContext(r.s.ctx, query).Scan(into...)
}

type alert struct {
	No          int64
	Time        time.Time
	Kind        string
	CaseRef     string `json:"case_ref"`
	Differences []difference
	Lines       []struct{ Account, Command string }
	Reason      string
}

type difference struct {
	Table, Case, Key, Field, What, Right, Found string
	Block                                       int64
}

func (r *scenario) alerts() ([]alert, error) {
	out, err := get[struct{ Alerts []alert }](r, r.au, "/api/alerts")
	return out.Alerts, err
}

func (r *scenario) newest() int64 {
	all, err := r.alerts()
	must(err)
	n := int64(0)
	for _, a := range all {
		n = max(n, a.No)
	}
	return n
}

func about(a alert) string {
	var parts []string
	for _, d := range a.Differences {
		parts = append(parts, fmt.Sprintf("%s block %d %s %s %s", d.Table, d.Block, d.Key, d.Field, d.What))
	}
	for _, l := range a.Lines {
		parts = append(parts, fmt.Sprintf("%s: %.80s", l.Account, l.Command))
	}
	if len(parts) > 5 {
		parts = append(parts[:5], "...")
	}
	return fmt.Sprintf("alert %d %s case %q [%s] %s", a.No, a.Kind, a.CaseRef, strings.Join(parts, "; "), a.Reason)
}

// awaitAlert waits until an alert after number after satisfies ok.
func (r *scenario) awaitAlert(after int64, within time.Duration, ok func(alert) bool) (alert, []string, error) {
	var seen []string
	for end := time.Now().Add(within); ; time.Sleep(2 * time.Second) {
		all, err := r.alerts()
		if err != nil {
			return alert{}, seen, err
		}
		seen = nil
		for _, a := range all {
			if a.No > after {
				if ok(a) {
					return a, seen, nil
				}
				seen = append(seen, about(a))
			}
		}
		if time.Now().After(end) {
			return alert{}, seen, fmt.Errorf("no such alert within %s; the new ones: %s", within, strings.Join(seen, " / "))
		}
	}
}

// The run reads the Auditor's database, which nothing watches, and never the main one: a read by the master
// account there is itself a command that the Auditor alerts, and only the tampering may do that.

// copied gives one number from the Auditor's copy of the blocks.
func (r *scenario) copied(query string) (n int64) {
	must(r.scan(r.s.in.auditorDB, "cms_auditor", query, &n))
	return n
}

// blocks waits until no block has arrived at the Auditor for three seconds and returns how many there are.
func (r *scenario) blocks() int64 {
	n, since := int64(-1), time.Now()
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		now := r.copied(`SELECT coalesce(max(n),0) FROM public.blocks`)
		if now != n {
			n, since = now, time.Now()
		} else if time.Since(since) > 3*time.Second {
			return n
		}
	}
	must(errors.New("blocks are still arriving at the Auditor after 2 minutes"))
	return 0
}

// holding counts the blocks after number after whose content has the text.
func (r *scenario) holding(text string, after int64) int64 {
	return r.copied(fmt.Sprintf(`SELECT count(*) FROM public.blocks WHERE n > %d AND position('%s'::bytea in envelope) > 0`, after, text))
}

type check struct {
	Time           time.Time
	Type, Result   string
	Blocks         int64
	RootCalculated string `json:"root_calculated"`
	RootCopy       string `json:"root_copy"`
}

// fullCheck asks on the Auditor's page for a full check and waits for one made after now.
func (r *scenario) fullCheck() (check, error) {
	if err := r.use(r.au); err != nil {
		return check{}, err
	}
	after := time.Now().Add(-time.Second)
	if err := r.au.call("POST", "/api/checks/run", map[string]any{}, nil); err != nil {
		return check{}, err
	}
	for end := time.Now().Add(2 * time.Minute); ; time.Sleep(time.Second) {
		out, err := get[struct{ Checks []check }](r, r.au, "/api/checks")
		if err != nil {
			return check{}, err
		}
		for _, c := range out.Checks {
			if c.Type == "full" && c.Time.After(after) {
				return c, nil
			}
		}
		if time.Now().After(end) {
			return check{}, errors.New("no full check within 2 minutes")
		}
	}
}

// ---- restore and release (steps 9 and 10)

type incident struct {
	Alert       int64
	CaseRef     string `json:"case_ref"`
	Released    bool
	Differences []difference
}

func (r *scenario) openIncident() (incident, error) {
	out, err := get[struct{ Incidents []incident }](r, r.au, "/api/incidents")
	if err != nil {
		return incident{}, err
	}
	for _, i := range out.Incidents {
		if i.CaseRef == ref && !i.Released {
			return get[incident](r, r.au, fmt.Sprintf("/api/incidents/%d", i.Alert))
		}
	}
	return incident{}, errors.New("there is no open incident of the case")
}

// restore opens the emergency account and puts back every difference from the Auditor's copy (installation
// guide, section 13, "Restoring records after a hold").
func (r *scenario) restore(diffs []difference) (string, error) {
	statements := []string{"SET ROLE cms_owner"}
	var done []string
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	for _, d := range diffs {
		switch {
		case d.Table == "ledger_blocks":
			var envelope, code []byte
			if err := r.scan(r.s.in.auditorDB, "cms_auditor",
				fmt.Sprintf(`SELECT envelope, code FROM public.blocks WHERE n = %d`, d.Block), &envelope, &code); err != nil {
				return "", err
			}
			statements = append(statements, "ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only",
				fmt.Sprintf(`UPDATE ledger_blocks SET envelope = '\x%x'::bytea, code = '\x%x'::bytea WHERE n = %d`, envelope, code, d.Block),
				"ALTER TABLE ledger_blocks ENABLE TRIGGER ledger_blocks_add_only")
			done = append(done, fmt.Sprintf("block %d", d.Block))
		case d.Table == "items" || d.Table == "cases":
			where := "case_ref = " + quote(ref)
			if d.Table == "items" {
				where += " AND mark = " + quote(d.Key)
			}
			statements = append(statements, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s", d.Table, d.Field, quote(d.Right), where))
			done = append(done, fmt.Sprintf("%s %s %s to %q", d.Table, d.Key, d.Field, d.Right))
		default:
			return "", fmt.Errorf("a difference in %s (%s) has no way of restoring here", d.Table, d.What)
		}
	}
	_, err := exec1(r.s.ctx, r.s.in.main.url("cms_emergency", r.emergency, "cms"), statements...)
	return strings.Join(done, ", "), err
}

func (r *scenario) auditorSigns(alert int64) error {
	if err := r.use(r.au); err != nil {
		return err
	}
	path := fmt.Sprintf("/api/incidents/%d", alert)
	if err := r.au.call("PUT", path+"/record", map[string]any{"account": "", "session": "",
		"cause":       "A change made directly in the database by the acceptance run",
		"restoration": "Restored from the Auditor's copy with the emergency account"}, nil); err != nil {
		return err
	}
	var made struct{ Content []byte }
	if err := r.au.call("POST", path+"/prepare", map[string]any{"action": "hold.released"}, &made); err != nil {
		return err
	}
	chain, sig, err := r.sign(r.au, made.Content)
	if err != nil {
		return err
	}
	return r.au.call("POST", path+"/sign", map[string]any{"content": made.Content, "chain": chain, "signature": sig}, nil)
}

func (r *scenario) managerSigns(alert int64) error {
	out, err := get[struct {
		Incidents []struct {
			Alert   int64
			Content []byte
		}
	}](r, r.lm, "/api/alerts")
	if err != nil {
		return err
	}
	for _, i := range out.Incidents {
		if i.Alert == alert {
			if len(i.Content) == 0 {
				return errors.New("the Lab Manager is given nothing to sign for this incident")
			}
			chain, sig, err := r.sign(r.lm, i.Content)
			if err != nil {
				return err
			}
			return r.lm.call("POST", fmt.Sprintf("/api/incidents/%d/release", alert),
				map[string]any{"content": i.Content, "chain": chain, "signature": sig}, nil)
		}
	}
	return fmt.Errorf("the Lab Manager sees no incident %d", alert)
}

func (r *scenario) awaitHold(want bool) (string, error) {
	for end := time.Now().Add(time.Minute); ; time.Sleep(2 * time.Second) {
		c, err := r.record(r.lm)
		var s status
		held := c.Hold || errors.As(err, &s) && s.code == http.StatusConflict
		seen := fmt.Sprintf("on hold: %t", held)
		if err != nil {
			seen += " (" + err.Error() + ")"
		}
		if (err == nil || held) && held == want {
			return seen, nil
		}
		if time.Now().After(end) {
			return seen, errors.New(seen)
		}
	}
}

// restoreAndRelease is steps 9 and 10 for the open incident of the case.
func (r *scenario) restoreAndRelease(round string) {
	var inc incident
	r.line("9."+round, "the Lab Manager and the Auditor open the emergency account and restore from the Auditor's copy",
		"the ledger root equals the Auditor's value exactly; the check matches", func() (string, bool) {
			var err error
			inc, err = r.openIncident()
			must(err)
			done, err := r.restore(inc.Differences)
			must(err)
			c, err := r.fullCheck()
			must(err)
			return fmt.Sprintf("restored %s; full check of %d blocks: %s, root %s, Auditor's %s", done, c.Blocks, c.Result,
				c.RootCalculated, c.RootCopy), c.Result == "match" && c.RootCalculated == c.RootCopy
		})
	r.line("10."+round, "the Auditor signs the incident record", "the case is still on hold", func() (string, bool) {
		must(r.auditorSigns(inc.Alert))
		time.Sleep(7 * time.Second) // longer than the main server takes to fetch new hold blocks
		seen, err := r.awaitHold(true)
		return "signed; " + seen, err == nil
	})
	r.line("10."+round, "the Lab Manager signs too", "released, as one new block", func() (string, bool) {
		before := r.blocks()
		must(r.managerSigns(inc.Alert))
		seen, err := r.awaitHold(false)
		must(err)
		r.blocks()
		released := r.holding(`"action":"hold.released"`, before)
		return fmt.Sprintf("%s; new hold.released blocks: %d", seen, released), released == 1
	})
}

// ---- the run

// uploadedCondition is the state of an uploaded file, which has no power and no bag. Every item has a photograph.
func uploadedCondition(print map[string]any) map[string]any {
	return map[string]any{"power": "not_applicable", "isolation": "none", "photographs": []any{print}}
}

func TestAcceptance_MVP_Section3(t *testing.T) {
	r := &scenario{t: t, files: map[string][]byte{}, report: map[string]map[string]any{}}
	r.setUp() // before the file is made, so that a run that cannot start leaves the last lines alone
	outPath := os.Getenv("CMS_ACCEPTANCE_OUT")
	if outPath == "" {
		outPath = "acceptance.txt"
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	r.out = out
	commit, _ := exec.Command("git", "rev-parse", "--short=12", "HEAD").Output()
	dirty, _ := exec.Command("git", "status", "--porcelain").Output()
	note := ""
	if len(dirty) > 0 {
		note = " with uncommitted changes"
	}
	fmt.Fprintf(out, "Acceptance run of mvp.md §3, %s, commit %s%s\n", time.Now().UTC().Format(time.RFC3339),
		strings.TrimSpace(string(commit)), note)

	r.line("0", "the system is installed and its users added and set up", "no alert", func() (string, bool) {
		r.blocks()
		all, err := r.alerts()
		must(err)
		var said []string
		for _, a := range all {
			said = append(said, about(a))
		}
		return fmt.Sprintf("%d alerts. %s", len(all), strings.Join(said, " / ")), len(all) == 0
	})
	r.intake()
	r.assignment()
	r.selfReview()
	r.superAdmin()
	r.twoPersons()
	r.databaseAccess()
	r.tamperAsApp()
	r.tamperAsMaster()
	r.examination()
	r.auditorAway()
	r.collect()
	r.tamperFile()
	r.returnAndClose()
	r.courtPackage()

	result := "RESULT: PASSED"
	if t.Failed() {
		result = "RESULT: FAILED"
	}
	fmt.Fprintln(out, result)
	t.Log(result + ", lines in " + outPath)
}

// setUp installs the system with the people of the example story.
func (r *scenario) setUp() {
	t := r.t
	// As at an installation (installation guide 6.2 and 7): the database account of R. Batra, the password of the
	// emergency account in two halves, and in the Auditor's configuration where R. Batra signs in from. The demo
	// does none of the three.
	r.adminDB, r.emergency = secret(), secret()+secret()
	r.s = startStack(t, []string{"CREATE ROLE cms_admin_batra LOGIN CONNECTION LIMIT 5 PASSWORD '" + r.adminDB + "'",
		"GRANT cms_health TO cms_admin_batra", "ALTER ROLE cms_emergency PASSWORD '" + r.emergency + "'"},
		map[string]string{"cms_admin_batra": "127.0.0.1"})
	r.folder = filepath.Join(r.s.dir, "officers-files")
	fail := func(err error) {
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	fail(os.MkdirAll(r.folder, 0o700))
	var all []*officer
	add := func(into **officer, id, name string, role auth.Role) {
		o, err := newOfficer(r.s.in.dscRoot, id, name, role)
		fail(err)
		*into, all = o, append(all, o)
	}
	add(&r.kapoor, "vkapoor", "V. Kapoor", auth.SuperAdmin)
	add(&r.mehta, "smehta", "S. Mehta", auth.LabManager)
	add(&r.iyer, "auditor", "N. Iyer", auth.Auditor)
	add(&r.sharma, "rsharma", "R. Sharma", auth.IO)
	add(&r.verma, "averma", "A. Verma", auth.TeamLead)
	add(&r.khan, "akhan", "A. Khan", auth.Analyst)
	add(&r.rao, "prao", "P. Rao", auth.Analyst)
	add(&r.batra, "rbatra", "R. Batra", auth.SuperAdmin)
	fail(r.s.install(all, r.kapoor, r.mehta, r.iyer))
	// The signing program as the demo runs it, with a software token for each officer.
	fail(r.s.in.signingProgram(r.s.ctx, r.s.r, func(err error) { t.Error(err) }))
	for _, a := range []struct {
		into   **actor
		o      *officer
		origin string
	}{{&r.io, r.sharma, mainURL}, {&r.lm, r.mehta, mainURL}, {&r.tl, r.verma, mainURL}, {&r.an, r.khan, mainURL},
		{&r.an2, r.rao, mainURL}, {&r.sa, r.kapoor, mainURL}, {&r.au, r.iyer, auditorURL}} {
		x, err := r.s.actor(a.o, a.origin)
		fail(err)
		*a.into = x
	}
}

func (r *scenario) startAuditor() error {
	stop, err := r.s.r.keep(exec.Command(r.s.r.path("bin", "cms-auditor"), "serve", "-config",
		r.s.r.path("auditor", "cms-auditor.json")), syscall.SIGTERM)
	if err != nil {
		return err
	}
	r.s.in.stopAuditor = stop
	ctx, cancel := context.WithTimeout(r.s.ctx, time.Minute)
	defer cancel()
	for _, a := range []string{linkAddr, auditorAddr, officersAddr} {
		if err := listening(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

func (r *scenario) intake() {
	r.line("1", "IO R. Sharma registers case 311/2026 with 3 items, item A's lock pattern, the CCTV clips without a second file left out, and one DSC signature",
		"1 ledger block for the case, 3 file fingerprints", func() (string, bool) {
			now := time.Now().UTC().Truncate(time.Second)
			day := func(n int) string {
				return now.In(time.FixedZone("IST", 5*3600+1800)).AddDate(0, 0, n).Format(time.DateOnly)
			}
			letter := r.file(r.io, "request letter", true)
			clips := r.file(r.io, "bank CCTV clips", true)
			partA := r.file(r.io, "Part A certificate of the bank", true)
			photo := r.file(r.io, "photograph at seizure", true)
			r.uploaded = clips["sha256"].(string)
			item := func(mark, kind, seal string, locked bool, c map[string]any) map[string]any {
				m := map[string]any{"mark": mark, "type": kind, "seal_no": seal,
					"seized_at": now.Add(-48 * time.Hour).Format(time.RFC3339), "seized_place": "Demo bank branch",
					"seized_by": "Demo constable", "type_fields": map[string]any{}, "condition_seized": c, "lock_held": locked}
				if kind != "digital_files" {
					m["make"], m["model"], m["serial_no"] = "Demo", "Model "+mark, "SN-"+mark
				}
				return m
			}
			phone := item("A", "mobile", "S-A1", true, condition(photo))
			phone["imei"] = "490154203237518"
			data := map[string]any{
				"case": map[string]any{"registered_on": day(0), "unit": "Cyber unit", "offence": "Made-up fraud",
					"exam_required": "Extract the chats and the clips", "fir": map[string]any{"no": "311/2026", "date": day(-3)},
					"police_station": "Demo police station", "sections": []any{"Demo section"}, "court": "Demo court",
					"pending_before_2024_07_01": false, "due_date": day(20), "due_reason": "Court date",
					"priority_requested": "critical", "priority_reason": "Accused in custody"},
				"documents": []any{
					map[string]any{"kind": "request_letter", "name": "request letter.pdf", "sha256": letter["sha256"], "alg": "SHA-256"},
					map[string]any{"kind": "other", "name": "bank CCTV clips.pdf", "sha256": clips["sha256"], "alg": "SHA-256", "mark": "C"},
					map[string]any{"kind": "source_part_a", "name": "Part A.pdf", "sha256": partA["sha256"], "alg": "SHA-256", "mark": "C"}},
				"items": []any{phone, item("B", "storage_media", "S-B1", false, condition(photo)),
					item("C", "digital_files", "S-C1", false, uploadedCondition(photo))},
			}
			var draft struct{ ID string }
			must(r.use(r.io))
			must(r.io.call("POST", "/api/drafts", map[string]any{"case_ref": ref, "case": data["case"],
				"documents": data["documents"], "items": data["items"]}, &draft))
			body, err := json.Marshal(map[string]any{"kind": "pattern", "value": pinDots})
			must(err)
			_, header, err := r.io.send("PUT", "/api/drafts/"+draft.ID+"/items/A/lock", "application/json", body)
			must(err)
			before := r.blocks()
			n, err := r.act(r.io, "case.registered", data, map[string]any{"id": draft.ID,
				"locks": map[string]string{"A": header.Get("Cms-Lock")}})
			must(err)
			after := r.blocks()
			blocks := r.holding(`"`+ref+`"`, before)
			var documents int
			for _, name := range []string{"request letter.pdf", "bank CCTV clips.pdf", "Part A.pdf"} {
				documents += int(r.holding(name, before))
			}
			return fmt.Sprintf("block %d (the ledger had %d, now %d), %d block of the case, %d document fingerprints (request letter, clips, Part A) and the photograph of the items", n, before, after, blocks, documents),
				blocks == 1 && documents == 3
		})
	r.line("1", "the Lab Manager and the Team Lead open the case (the analysts have no item yet)", "the PIN is held and not shown; no block holds it", func() (string, bool) {
		var seen []string
		ok := true
		for _, a := range []*actor{r.lm, r.tl} {
			b, err := r.raw(a, "/api/cases/record?case="+url.QueryEscape(ref))
			if err != nil {
				seen = append(seen, a.o.name+": not opened ("+err.Error()+")")
				ok = false
				continue
			}
			shown := bytes.Contains(b, []byte(pinDots))
			seen = append(seen, fmt.Sprintf("%s: lock held %t, PIN in the answer %t", a.o.name, bytes.Contains(b, []byte(`"lock_held":true`)), shown))
			ok = ok && !shown && bytes.Contains(b, []byte(`"lock_held":true`))
		}
		n := r.holding(pinDots, 0)
		return strings.Join(seen, "; ") + fmt.Sprintf("; blocks with the PIN: %d", n), ok && n == 0
	})
}

func (r *scenario) reveal(a *actor) (string, error) {
	made, err := r.prepare(a, ref, "secret.revealed", map[string]any{"items": []any{"A"}})
	if err != nil {
		return "", err
	}
	chain, sig, err := r.sign(a, made.Content)
	if err != nil {
		return "", err
	}
	var out struct {
		Block  int64
		Secret []byte
	}
	err = a.call("POST", "/api/actions/"+made.ID+"/reveal", map[string]any{"chain": chain, "signature": sig}, &out)
	return fmt.Sprintf("%s (block %d)", out.Secret, out.Block), err
}

// receive is the receipt of one device by its analyst.
func (r *scenario) receive(a *actor, mark, seal string) (int64, error) {
	return r.act(a, "items.received", map[string]any{"items": []any{mark}, "handed_over_by": map[string]any{"name": "Demo custodian"},
		"receipts": []any{map[string]any{"mark": mark, "seal": map[string]any{"intact": true, "seen": seal, "registered": seal}}}})
}

// examine images a received device and signs its report.
func (r *scenario) examine(a *actor, mark string) string {
	var said []string
	if mark != "C" {
		image := r.file(a, "device image "+mark, false)
		said = append(said, fmt.Sprintf("imaged in block %d", r.block(a, "item.imaged",
			map[string]any{"items": []any{mark}, "imaged": image, "verified": image})))
	}
	report := r.file(a, "report "+mark, true)
	log := r.file(a, "tool log "+mark, true)
	r.report[mark] = report
	n := r.block(a, "report.signed", map[string]any{"items": []any{mark}, "reports": []any{map[string]any{"mark": mark,
		"report": report, "log": log, "tool": "Demo tool", "tool_version": "1.0"}}})
	return fmt.Sprintf("item %s: %s report signed in block %d", mark, strings.Join(said, ""), n)
}

func (r *scenario) assignment() {
	r.line("2", "Lab Manager S. Mehta accepts the case as Urgent", "Critical requested and Urgent approved are both shown; one block",
		func() (string, bool) {
			photo := r.file(r.lm, "photograph on arrival", true)
			n := r.block(r.lm, "case.accepted", map[string]any{
				"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
				"handed_over_by": map[string]any{"name": "Demo constable"}, "received_by": map[string]any{"name": "Demo custodian"},
				"priority": "urgent", "items": []any{
					map[string]any{"mark": "A", "condition_arrived": condition(photo)},
					map[string]any{"mark": "B", "condition_arrived": condition(photo)},
					map[string]any{"mark": "C", "condition_arrived": uploadedCondition(photo)}}})
			b, err := r.raw(r.lm, "/api/cases/record?case="+url.QueryEscape(ref))
			must(err)
			both := bytes.Contains(b, []byte(`"priority_requested":"critical"`)) && bytes.Contains(b, []byte(`"priority_approved":"urgent"`))
			return fmt.Sprintf("block %d; both priorities in the record: %t", n, both), both
		})
	r.line("2", "Team Lead A. Verma assigns A and B to A. Khan and C to P. Rao", "one block; each analyst's items are only their own",
		func() (string, bool) {
			before := r.blocks()
			n := r.block(r.tl, "items.assigned", map[string]any{"items": []any{"A", "B", "C"}, "assignments": []any{
				map[string]any{"mark": "A", "analyst": r.khan.id}, map[string]any{"mark": "B", "analyst": r.khan.id},
				map[string]any{"mark": "C", "analyst": r.rao.id}}})
			mine := func(a *actor) string {
				c, err := r.record(a)
				must(err)
				var marks []string
				for _, i := range c.Items {
					if i.Mine {
						marks = append(marks, i.Mark)
					}
				}
				return strings.Join(marks, "")
			}
			toReceive := func(a *actor) string {
				out, err := get[struct{ Items []struct{ Mark string } }](r, a, "/api/cases/receive?case="+url.QueryEscape(ref))
				must(err)
				var marks []string
				for _, i := range out.Items {
					marks = append(marks, i.Mark)
				}
				return strings.Join(marks, "")
			}
			k, p, kr, pr := mine(r.an), mine(r.an2), toReceive(r.an), toReceive(r.an2)
			shown := false
			for _, a := range []*actor{r.an, r.an2} {
				b, err := r.raw(a, "/api/cases/record?case="+url.QueryEscape(ref))
				must(err)
				shown = shown || bytes.Contains(b, []byte(pinDots))
			}
			added := r.blocks() - before
			return fmt.Sprintf("block %d, %d new; A. Khan: own %s, to receive %s; P. Rao: own %s, to receive %s; PIN in what the analysts see: %t", n, added, k, kr, p, pr, shown),
				added == 1 && k == "AB" && kr == "AB" && p == "C" && pr == "C" && !shown
		})
	r.line("2", "P. Rao tries to reveal item A's lock PIN", "refused", func() (string, bool) {
		_, err := r.reveal(r.an2)
		return refused(err)
	})
	r.line("2", "A. Khan receives item A and reveals its PIN (only after receipt, as built; B is left for step 8)",
		"the PIN is shown once to A. Khan, and the reveal is a signed block", func() (string, bool) {
			_, err := r.receive(r.an, "A", "S-A1")
			must(err)
			seen, err := r.reveal(r.an)
			must(err)
			r.blocks()
			n := r.holding(`"action":"secret.revealed"`, 0)
			return fmt.Sprintf("shown %s; secret.revealed blocks: %d", strings.Replace(seen, pinDots, "[the right PIN]", 1), n),
				strings.HasPrefix(seen, pinDots+" ") && n == 1
		})
}

func (r *scenario) selfReview() {
	approval := func() map[string]any {
		return map[string]any{"items": []any{map[string]any{"mark": "C", "report": r.report["C"]}}}
	}
	r.line("3", "P. Rao receives the file of item C and signs its report; A and B have none",
		"signed", func() (string, bool) {
			must(r.use(r.an2))
			computed := r.file(r.an2, "bank CCTV clips as received", false)
			// The officer's own copy is the same file as the registered one.
			path := filepath.Join(r.folder, "copy-of-the-clips.pdf")
			must(os.WriteFile(path, r.files[r.uploaded], 0o600))
			asked, err := r.signerAsk("/v1/files", map[string]any{})
			must(err)
			must(r.window(url.Values{"do": {"pick"}, "request": {asked.ID}, "path": {path}}))
			got, err := r.done("/v1/files/"+asked.ID, "done")
			must(err)
			computed = printOf(got.SHA256)
			r.block(r.an2, "items.received", map[string]any{"items": []any{"C"}, "upload": true,
				"handed_over_by": map[string]any{"name": "Demo custodian"}, "receipts": []any{map[string]any{"mark": "C",
					"seal":        map[string]any{"intact": true, "seen": "S-C1", "registered": "S-C1"},
					"fingerprint": map[string]any{"computed": computed, "registered": printOf(r.uploaded)}}}})
			return r.examine(r.an2, "C"), true
		})
	r.line("3", "P. Rao is made a Team Lead: the Super Admin proposes, the Lab Manager confirms", "two blocks", func() (string, bool) {
		before := r.blocks()
		id, err := r.userChange(r.sa, map[string]any{"action": "user.proposed", "record": map[string]any{"user_id": r.rao.id,
			"name": r.rao.name, "role": auth.TeamLead, "chain": [][]byte{r.rao.cert.Raw, r.s.in.dscRoot.cert.Raw}, "active": true}})
		must(err)
		_, err = r.userChange(r.lm, map[string]any{"action": "user.confirmed", "proposal": id})
		must(err)
		added := r.blocks() - before
		r.rao.role, r.an2.csrf = auth.TeamLead, ""
		// A change of a user ends the sign-ins and uses up one code step, so the next code is the one after.
		r.an2.step++
		return fmt.Sprintf("%d new blocks", added), added == 2
	})
	r.line("3", "P. Rao, now Team Lead, opens the technical review of item C's report", "refused: A and B have no report",
		func() (string, bool) {
			_, err := r.prepare(r.an2, ref, "review.approved", approval())
			return refused(err)
		})
}

func (r *scenario) superAdmin() {
	r.line("4", "V. Kapoor tries to open case 311/2026 and then its activity log", "both refused and logged", func() (string, bool) {
		_, e1 := r.raw(r.sa, "/api/cases/record?case="+url.QueryEscape(ref))
		_, e2 := r.raw(r.sa, "/api/cases/timeline?case="+url.QueryEscape(ref))
		s1, ok1 := refused(e1)
		s2, ok2 := refused(e2)
		var logged []string
		for end := time.Now().Add(30 * time.Second); len(logged) < 2 && time.Now().Before(end); time.Sleep(time.Second) {
			out, err := get[struct {
				Entries []struct {
					UserID                 string `json:"user_id"`
					Action, Target, Result string
				}
			}](r, r.au, "/api/audit?user="+r.kapoor.id)
			must(err)
			logged = nil
			for _, e := range out.Entries {
				if e.UserID == r.kapoor.id && strings.HasPrefix(e.Result, "refused") {
					logged = append(logged, fmt.Sprintf("%s %s %s", e.Action, e.Target, e.Result))
				}
			}
		}
		return fmt.Sprintf("case: %s; log: %s; audit log on the Auditor server: %s", s1, s2, strings.Join(logged, ", ")),
			ok1 && ok2 && len(logged) >= 2
	})
}

func (r *scenario) twoPersons() {
	old := *r.khan
	fresh := *r.khan
	var id string
	r.line("5", "the Super Admin proposes a new certificate for A. Khan and tries to confirm it", "the proposal is a block; the confirmation is refused",
		func() (string, bool) {
			key, err := newKey()
			must(err)
			fresh.key = key
			fresh.cert, err = certify(&x509.Certificate{Subject: old.cert.Subject, KeyUsage: old.cert.KeyUsage}, &r.s.in.dscRoot, key.Public(), nil)
			must(err)
			before := r.blocks()
			id, err = r.userChange(r.sa, map[string]any{"action": "user.proposed", "record": map[string]any{"user_id": old.id,
				"name": old.name, "role": old.role, "chain": [][]byte{fresh.cert.Raw, r.s.in.dscRoot.cert.Raw}, "active": true}})
			must(err)
			added := r.blocks() - before
			_, err = r.userChange(r.sa, map[string]any{"action": "user.confirmed", "proposal": id})
			seen, ok := refused(err)
			return fmt.Sprintf("%d block; confirmation by the same Super Admin: %s", added, seen), ok && added == 1
		})
	signIn := func(o *officer) error {
		a, err := r.s.actor(o, mainURL)
		must(err)
		a.step = r.an.step
		err = a.signInDirect(o)
		r.an.step = a.step
		return err
	}
	r.line("5", "before the confirmation A. Khan signs in with the new certificate", "refused: the change has not taken effect",
		func() (string, bool) { return refused(signIn(&fresh), http.StatusUnauthorized) })
	r.line("5", "the Lab Manager confirms", "the change takes effect and is a block: the new certificate signs in, the old does not",
		func() (string, bool) {
			before := r.blocks()
			_, err := r.userChange(r.lm, map[string]any{"action": "user.confirmed", "proposal": id})
			must(err)
			added := r.blocks() - before
			r.khan.key, r.khan.cert, r.an.csrf = fresh.key, fresh.cert, ""
			r.an.step++ // as for any change of a user
			if r.atSigner == r.an {
				r.atSigner = nil
			}
			newer := signIn(r.khan)
			older, refusedOld := refused(signIn(&old), http.StatusUnauthorized)
			return fmt.Sprintf("%d block; new certificate: %v; old certificate: %s", added, newer, older),
				added == 1 && newer == nil && refusedOld
		})
}

func (r *scenario) databaseAccess() {
	admin := func(database string) string {
		return "postgres://cms_admin_batra:" + r.adminDB + "@127.0.0.1:" + strconv.Itoa(mainDBPort) + "/" + database + "?sslmode=require"
	}
	var before int64
	r.line("6", "R. Batra signs in with their own database account and reads the health figures", "allowed, and no alert", func() (string, bool) {
		before = r.newest()
		n, err := exec1(r.s.ctx, admin("postgres"), "SELECT * FROM public.cms_health()")
		must(err)
		return fmt.Sprintf("%d row", n), n > 0
	})
	r.line("6", "R. Batra runs SELECT and then UPDATE on the items table", "both refused", func() (string, bool) {
		_, e1 := exec1(r.s.ctx, admin("cms"), "SELECT * FROM items")
		_, e2 := exec1(r.s.ctx, admin("cms"), "UPDATE items SET seal_no = 'X'")
		return fmt.Sprintf("SELECT: %v; UPDATE: %v", e1, e2), e1 != nil && e2 != nil
	})
	r.line("6", "the Auditor's alerts after those attempts", "a live alert within 60 seconds", func() (string, bool) {
		start := time.Now()
		a, _, err := r.awaitAlert(before, time.Minute, func(a alert) bool {
			return slices.ContainsFunc(a.Lines, func(l struct{ Account, Command string }) bool { return l.Account == "cms_admin_batra" })
		})
		must(err)
		return fmt.Sprintf("after %.0f s: %s", time.Since(start).Seconds(), about(a)), true
	})
}

// detect is what step 7 expects after a change.
func (r *scenario) detect(round string, after int64, changed time.Time, account string, want func([]difference) bool) {
	r.line("7."+round, "the alert after the change made as "+account, "a live alert within 60 seconds", func() (string, bool) {
		a, _, err := r.awaitAlert(after, time.Minute-time.Since(changed), func(alert) bool { return true })
		must(err)
		return fmt.Sprintf("after %.0f s: %s", time.Since(changed).Seconds(), about(a)), true
	})
	r.line("7."+round, "the immediate check", "it pinpoints the block and the record", func() (string, bool) {
		a, _, err := r.awaitAlert(after, 2*time.Minute, func(a alert) bool { return want(a.Differences) })
		must(err)
		return about(a), true
	})
	r.line("7."+round, "the case after the change", "placed on hold", func() (string, bool) {
		seen, err := r.awaitHold(true)
		return seen, err == nil
	})
}

func has(diffs []difference, table, key, field string) bool {
	return slices.ContainsFunc(diffs, func(d difference) bool {
		return d.Table == table && (key == "" || d.Key == key) && (field == "" || d.Field == field)
	})
}

func (r *scenario) tamperAsApp() {
	var config struct{ Database string }
	var after int64
	var changed time.Time
	r.line("7.a", "a script signed in as the application's own account changes item A's seal number and a block of the case",
		"the item changes; the block is add-only for this account", func() (string, bool) {
			b, err := os.ReadFile(r.s.r.path("server", "cms-server.json"))
			must(err)
			must(json.Unmarshal(b, &config))
			after, changed = r.newest(), time.Now()
			n, err := exec1(r.s.ctx, config.Database, "UPDATE items SET seal_no = 'S-FALSE-APP' WHERE case_ref = '"+ref+"' AND mark = 'A'")
			must(err)
			_, berr := exec1(r.s.ctx, config.Database, "UPDATE ledger_blocks SET case_ref = case_ref WHERE case_ref = '"+ref+"'")
			return fmt.Sprintf("item rows changed: %d; block: %v", n, berr), n == 1 && berr != nil
		})
	r.detect("a", after, changed, "the application's account", func(d []difference) bool { return has(d, "items", "A", "seal_no") })
	r.restoreAndRelease("a")
}

func (r *scenario) tamperAsMaster() {
	var after int64
	var changed time.Time
	var n int64
	r.line("7.b", "a script with the database's master account changes item A's seal number and the block of the acceptance",
		"both changes are made in the database", func() (string, bool) {
			r.blocks()
			n = r.copied(`SELECT coalesce(min(n),0) FROM public.blocks WHERE position('"action":"case.accepted"'::bytea in envelope) > 0`)
			var envelope []byte
			must(r.scan(r.s.in.auditorDB, "cms_auditor", fmt.Sprintf(`SELECT envelope FROM public.blocks WHERE n = %d`, n), &envelope))
			at := bytes.Index(envelope, []byte("Demo custodian"))
			if at < 0 {
				return "the block does not hold the expected name", false
			}
			envelope[at] = 'F'
			after, changed = r.newest(), time.Now()
			must(r.master("SET session_replication_role = replica",
				"UPDATE items SET seal_no = 'S-FALSE-MASTER' WHERE case_ref = '"+ref+"' AND mark = 'A'",
				fmt.Sprintf(`UPDATE ledger_blocks SET envelope = '\x%x'::bytea WHERE n = %d`, envelope, n)))
			return fmt.Sprintf("changed item A and block %d", n), true
		})
	r.detect("b", after, changed, "the master account", func(d []difference) bool {
		return has(d, "items", "A", "seal_no") && slices.ContainsFunc(d, func(x difference) bool { return x.Table == "ledger_blocks" && x.Block == n })
	})
	r.line("8", "what the main database holds of the hold is removed by hand (there is no hold flag: the stored answers of the Auditor, hold_lists)",
		"the case stays on hold", func() (string, bool) {
			must(r.master("SET session_replication_role = replica", "DELETE FROM hold_lists"))
			seen, err := r.awaitHold(true)
			return seen, err == nil
		})
	r.line("8", "A. Khan tries to receive item B", "refused", func() (string, bool) {
		_, err := r.receive(r.an, "B", "S-B1")
		seen, ok := refused(err)
		return seen, ok
	})
	r.restoreAndRelease("b")
}

// examination finishes A and B up to the Lab Manager's review.
func (r *scenario) examination() {
	r.line("-", "A. Khan images item A, receives, images and reports B, and reports A", "the case waits for the technical review",
		func() (string, bool) {
			_, err := r.receive(r.an, "B", "S-B1")
			must(err)
			said := r.examine(r.an, "A") + "; " + r.examine(r.an, "B")
			c, err := r.record(r.lm)
			must(err)
			return said + "; case " + c.Status, c.Status == "tech_review"
		})
	approval := func() map[string]any {
		var items []any
		for _, m := range []string{"A", "B", "C"} {
			items = append(items, map[string]any{"mark": m, "report": r.report[m]})
		}
		return map[string]any{"items": items}
	}
	r.line("3", "P. Rao, now Team Lead, tries the technical review again, every item having a signed report", "refused: no self-review",
		func() (string, bool) {
			_, err := r.prepare(r.an2, ref, "review.approved", approval())
			return refused(err)
		})
	r.line("-", "A. Verma approves the technical review", "the case waits for the Lab Manager", func() (string, bool) {
		n := r.block(r.tl, "review.approved", approval())
		c, err := r.record(r.lm)
		must(err)
		return fmt.Sprintf("block %d; case %s", n, c.Status), c.Status == "final_review"
	})
}

func (r *scenario) release() map[string]any {
	var items []any
	for _, m := range []string{"A", "B", "C"} {
		item := map[string]any{"mark": m, "report": r.report[m]}
		if m == "C" {
			item["kept"] = true
		}
		items = append(items, item)
	}
	return map[string]any{"items": items}
}

type timeline struct {
	Steps []struct {
		Step, Action, Officer string
		Block                 int64 `json:"ledger_block"`
		Receipt               bool
	}
	Handovers []struct {
		Kind    string
		Block   int64 `json:"ledger_block"`
		Code    string
		Receipt bool
		Items   []struct{ Mark string }
	}
	Checks map[string]any
}

func (r *scenario) timeline(a *actor) (timeline, error) {
	return get[timeline](r, a, "/api/cases/timeline?case="+url.QueryEscape(ref))
}

func (r *scenario) auditorAway() {
	var off time.Time
	r.line("11", "the Auditor server is switched off and a record of the case is signed (the Lab Manager sets the retention period)",
		"saved, and awaiting the Auditor", func() (string, bool) {
			must(r.use(r.lm))
			r.blocks()
			must(r.s.in.stopAuditor())
			off = time.Now()
			n := r.block(r.lm, "case.retention_set", map[string]any{"keep_until": off.AddDate(8, 0, 0).Format(time.DateOnly),
				"reason": "Acceptance run"})
			t, err := r.timeline(r.lm)
			must(err)
			waiting := 0
			for _, s := range t.Steps {
				if !s.Receipt {
					waiting++
				}
			}
			return fmt.Sprintf("block %d; steps without a receipt: %d", n, waiting), waiting == 1
		})
	r.line("11", "the Lab Manager tries to release the report", "refused", func() (string, bool) {
		_, err := r.act(r.lm, "report.released", r.release())
		return refused(err)
	})
	r.line("11", "5 minutes without a receipt pass", "the main server records an alert, and the signing program's window warns",
		func() (string, bool) {
			must(pause(r.s.ctx, time.Until(off.Add(5*time.Minute+40*time.Second))))
			// The main server's alert is an entry of its audit log, which reaches the Auditor when it is back; here
			// it is read where it waits. The main database is read by the application's account.
			var config struct{ Database string }
			b, err := os.ReadFile(r.s.r.path("server", "cms-server.json"))
			must(err)
			must(json.Unmarshal(b, &config))
			db, err := sql.Open("pgx", config.Database)
			must(err)
			defer db.Close()
			var recorded int
			must(db.QueryRowContext(r.s.ctx, `SELECT count(*) FROM receipt_alerts`).Scan(&recorded))
			res, err := http.Get(r.link)
			must(err)
			page, err := io.ReadAll(res.Body)
			res.Body.Close()
			must(err)
			warned := bytes.Contains(page, []byte("The Auditor server could not be reached")) || bytes.Contains(page, []byte("no receipt"))
			return fmt.Sprintf("records alerted by the main server: %d; the signing program's window warns: %t", recorded, warned), recorded > 0 && warned
		})
	r.line("11", "the Auditor server is switched on again", "the receipts arrive, and the Auditor raises its alert of the overdue receipt",
		func() (string, bool) {
			must(r.startAuditor())
			r.au.csrf, r.atSigner = "", nil
			r.blocks()
			a, _, err := r.awaitAlert(0, 3*time.Minute, func(a alert) bool { return a.Kind == "receipt_overdue" })
			must(err)
			return about(a), true
		})
	r.line("11", "the Lab Manager releases the report", "it succeeds; the custody timeline shows every step with its block number",
		func() (string, bool) {
			var n int64
			var err error
			for end := time.Now().Add(2 * time.Minute); ; time.Sleep(5 * time.Second) {
				if n, err = r.act(r.lm, "report.released", r.release()); err == nil || time.Now().After(end) {
					break
				}
			}
			must(err)
			t, err := r.timeline(r.lm)
			must(err)
			var steps []string
			numbered := len(t.Steps) > 0
			for _, s := range t.Steps {
				steps = append(steps, fmt.Sprintf("%s %s #%d", s.Step, s.Action, s.Block))
				numbered = numbered && s.Block > 0
			}
			c, err := r.record(r.lm)
			must(err)
			return fmt.Sprintf("released in block %d; case %s; timeline: %s", n, c.Status, strings.Join(steps, ", ")),
				numbered && c.Status == "released"
		})
}

// collect is step 10 of the pipeline: the IO takes the report through the signing program only (FR-AUD-12).
func (r *scenario) collect() {
	r.line("-", "R. Sharma downloads the released reports through the signing program, which checks them with the Auditor",
		"each report is taken as the released one", func() (string, bool) {
			must(r.use(r.io))
			r.blocks()
			asked, err := r.signerAsk("/v1/reports", map[string]any{"case": ref})
			must(err)
			must(r.window(url.Values{"do": {"confirm"}, "request": {asked.ID}, "pin": {r.sharma.pin}}))
			got, err := r.done("/v1/reports/"+asked.ID, "ready", "refused", "failed")
			must(err)
			if got.State != "ready" {
				return "the signing program answers " + got.State, false
			}
			var taken []string
			for _, f := range got.Files {
				b, err := r.raw(r.io, "/api/cases/report?case="+url.QueryEscape(ref)+"&mark="+f.Mark)
				must(err)
				_, err = r.signerCall("POST", "/v1/reports/"+asked.ID+"/file?mark="+f.Mark, b, "application/octet-stream")
				must(err)
				taken = append(taken, f.Mark)
			}
			return "taken: " + strings.Join(taken, ", "), len(taken) == 3
		})
}

// tamperFile changes one stored evidence file on disk and puts it back.
func (r *scenario) tamperFile() {
	path := filepath.Join(r.s.dir, "evidence")
	var whole []byte
	r.line("+", "one evidence file (the bank CCTV clips) is changed on disk, and the IO asks for the court package",
		"the export is refused and an alert is raised", func() (string, bool) {
			var found string
			must(filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
				if err == nil && info.Mode().IsRegular() && strings.Contains(p, r.uploaded) {
					found = p
				}
				return err
			}))
			if found == "" {
				return "the stored file of item C is not found", false
			}
			path = found
			var err error
			whole, err = os.ReadFile(path)
			must(err)
			before := r.newest()
			must(os.Chmod(path, 0o600))
			bad := slices.Clone(whole)
			bad[len(bad)-2] ^= 1
			must(os.WriteFile(path, bad, 0o600))
			var got error
			for end := time.Now().Add(2 * time.Minute); ; time.Sleep(5 * time.Second) {
				_, got = r.raw(r.io, "/api/cases/court-package?case="+url.QueryEscape(ref))
				// Without a checkpoint of after the release the server refuses for that first and asks for a check.
				if got == nil || !strings.Contains(got.Error(), "check") || strings.Contains(got.Error(), "file") || time.Now().After(end) {
					break
				}
			}
			seen, ok := refused(got)
			a, _, err := r.awaitAlert(before, 90*time.Second, func(a alert) bool { return true })
			if err != nil {
				return seen + "; " + err.Error(), false
			}
			return seen + "; " + about(a), ok
		})
	r.line("+", "the file is put back as it was", "the stored bytes are the registered ones again", func() (string, bool) {
		if whole == nil {
			return "nothing was changed", false
		}
		must(os.WriteFile(path, whole, 0o600))
		must(os.Chmod(path, 0o400))
		return "put back", true
	})
}

func (r *scenario) returnAndClose() {
	r.line("12", "A. Khan re-seals items A and B (C is an uploaded file, kept by the release)", "two signed blocks; the case is re-sealed",
		func() (string, bool) {
			var said []string
			for _, m := range []string{"A", "B"} {
				impression := r.file(r.an, "impression of the new seal "+m, true)
				photo := r.file(r.an, "photograph at re-sealing "+m, true)
				n := r.block(r.an, "items.resealed", map[string]any{"items": []any{m}, "reseals": []any{map[string]any{
					"mark": m, "new_seal_no": "S-" + m + "2", "seal_impression": impression, "condition_resealed": condition(photo)}}})
				said = append(said, fmt.Sprintf("%s in block %d", m, n))
			}
			c, err := r.record(r.lm)
			must(err)
			return strings.Join(said, ", ") + "; case " + c.Status, c.Status == "resealed"
		})
	r.line("12", "R. Sharma signs for each returned item", "the case closes", func() (string, bool) {
		n := r.block(r.io, "items.returned", map[string]any{"items": []any{"A", "B"}, "handed_over_by": map[string]any{"name": "Demo custodian"},
			"returns": []any{map[string]any{"mark": "A", "seal_no": "S-A2"}, map[string]any{"mark": "B", "seal_no": "S-B2"}}})
		c, err := r.record(r.io)
		must(err)
		return fmt.Sprintf("block %d; case %s", n, c.Status), c.Status == "closed"
	})
	r.line("12", "the printed receipts of the hand-overs (what the page prints)", "one for the acceptance and one for the return, each with its block, code and receipt",
		func() (string, bool) {
			r.blocks()
			t, err := r.timeline(r.io)
			must(err)
			var said []string
			kinds, ok := "", true
			for _, h := range t.Handovers {
				var code []byte
				must(r.scan(r.s.in.auditorDB, "cms_auditor", fmt.Sprintf(`SELECT code FROM public.blocks WHERE n = %d`, h.Block), &code))
				same := hex.EncodeToString(code) == h.Code
				kinds += h.Kind + " "
				ok = ok && same && h.Receipt
				said = append(said, fmt.Sprintf("%s: block %d, %d items, code as the Auditor's %t, receipt %t", h.Kind, h.Block, len(h.Items), same, h.Receipt))
			}
			return strings.Join(said, "; "), ok && strings.Contains(kinds, "in ") && strings.Contains(kinds, "out ")
		})
}

func (r *scenario) courtPackage() {
	var zipped []byte
	r.line("+", "the court package of the closed case is exported by the IO", "a ZIP file", func() (string, bool) {
		var err error
		for end := time.Now().Add(3 * time.Minute); ; time.Sleep(5 * time.Second) {
			if zipped, err = r.raw(r.io, "/api/cases/court-package?case="+url.QueryEscape(ref)); err == nil || time.Now().After(end) {
				break
			}
		}
		must(err)
		return fmt.Sprintf("%d bytes", len(zipped)), bytes.HasPrefix(zipped, []byte("PK"))
	})
	verify := func(pkg []byte) (string, int) {
		path := filepath.Join(r.folder, "package.zip")
		must(os.WriteFile(path, pkg, 0o600))
		b, err := os.ReadFile(r.s.r.path("server", "auditor-signing.pub"))
		must(err)
		block, _ := pem.Decode(b)
		cmd := exec.Command(r.s.r.path("bin", "cms-verify"), "-auditor", fmt.Sprintf("%x", sha256.Sum256(block.Bytes)),
			"-root", fmt.Sprintf("%x", sha256.Sum256(r.s.in.dscRoot.cert.Raw)), path)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			must(err)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}
	r.line("+", "the built cms-verify checks the package", "RESULT: PASSED", func() (string, bool) {
		out, code := verify(zipped)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		var bad []string
		for _, l := range lines {
			if strings.HasPrefix(l, "FAIL") {
				bad = append(bad, l)
			}
		}
		return fmt.Sprintf("exit %d, %s %s", code, lines[len(lines)-1], strings.Join(bad, "; ")), code == 0 && strings.Contains(out, "RESULT: PASSED")
	})
	r.line("+", "one byte of a block in a copy of the package is changed, and cms-verify checks the copy", "RESULT: FAILED", func() (string, bool) {
		in, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
		must(err)
		var copied bytes.Buffer
		out := zip.NewWriter(&copied)
		changed := ""
		for _, f := range in.File {
			rc, err := f.Open()
			must(err)
			b, err := io.ReadAll(rc)
			rc.Close()
			must(err)
			if changed == "" && strings.HasPrefix(f.Name, "blocks/") && len(b) > 20 {
				b[len(b)/2] ^= 1
				changed = f.Name
			}
			w, err := out.Create(f.Name)
			must(err)
			_, err = w.Write(b)
			must(err)
		}
		must(out.Close())
		said, code := verify(copied.Bytes())
		first := regexp.MustCompile(`(?m)^FAIL.*$`).FindString(said)
		return fmt.Sprintf("changed %s; exit %d; %s", changed, code, first), changed != "" && code == 1
	})
	r.line("+", "the certificate of the case is printed", "the certificate under section 63, naming the case", func() (string, bool) {
		b, err := r.raw(r.io, "/api/cases/certificate?case="+url.QueryEscape(ref))
		must(err)
		return fmt.Sprintf("%d bytes, begins: %.160s", len(b), b), bytes.Contains(b, []byte(ref)) && bytes.Contains(b, []byte("63"))
	})
}
