package signer

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

var (
	//go:embed window.html
	windowHTML string
	//go:embed style.css
	styleCSS []byte

	windowPage = template.Must(template.New("window").Parse(windowHTML))
)

// Times are stored in UTC and shown in IST (CLAUDE.md 6). IST has no summer time.
var ist = time.FixedZone("IST", 5*60*60+30*60)

func showTime(t time.Time) string { return t.In(ist).Format("02 Jan 2006, 15:04:05 IST") }

// part is a piece of shown text. Esc marks a character written as its code.
type part struct {
	S   string
	Esc bool
}

// blank are the characters that count as printable and show nothing: the braille blank, the musical null
// notehead, the Khitan small script filler and the Egyptian full and half blank.
//
// limit: a list by hand. A font may show another character as nothing too.
var blank = &unicode.RangeTable{
	R16: []unicode.Range16{{Lo: 0x2800, Hi: 0x2800, Stride: 1}},
	R32: []unicode.Range32{{Lo: 0x13441, Hi: 0x13442, Stride: 1}, {Lo: 0x16fe4, Hi: 0x16fe4, Stride: 1},
		{Lo: 0x1d159, Hi: 0x1d159, Stride: 1}},
}

// visible writes characters that cannot be seen, or that change the order of
// what is around them, as their code, so the officer reads what is signed.
func visible(s string) (out []part) {
	start := 0
	for i, r := range s {
		if unicode.IsPrint(r) && !unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector, blank) {
			continue
		}
		if i > start {
			out = append(out, part{S: s[start:i]})
		}
		out = append(out, part{S: fmt.Sprintf(`\u%04x`, r), Esc: true})
		start = i + len(string(r))
	}
	if start < len(s) {
		out = append(out, part{S: s[start:]})
	}
	return out
}

// row is one field of what is signed.
type row struct{ Name, Value []part }

func plain(name, value string) row { return row{visible(name), visible(value)} }

// fieldLabels and roleNames are the program's own plain words: it does not take them from the web page. The name
// in the content is kept beside its label, so no label stands for a field the officer cannot check.
var fieldLabels = map[string]string{
	"new_io": "New Investigating Officer", "reason": "Reason", "lab_manager": "Lab Manager", "analyst": "Analyst",
	"absent_reason": "Reason the present analyst does not sign", "items": "Items", "mark": "Item", "block": "Corrects ledger block",
	"changes": "Changes", "field": "What is corrected", "value": "New value",
	"user_id": "User", "for": "Acts for", "role": "Role", "from": "From", "until": "Until, not including",
	"ends": "Appointment that ends early", "proposal": "Proposal confirmed", "reset": "What is reset",
	"hold_ended": "The hold ended by itself on",
}

var roleNames = map[string]string{
	"io": "Investigating Officer", "lab_manager": "Lab Manager", "team_lead": "Team Lead", "analyst": "Analyst",
	"auditor": "Auditor", "super_admin": "Super Admin",
}

// resetNames are the words for the values of "reset".
var resetNames = map[string]string{"password": "Password only", "authenticator": "Authenticator device only",
	"both": "Password and authenticator device"}

// named is the plain label of a key with the key beside it. A key with no label is shown as it is.
func named(key string) string {
	// A key cannot pass itself off as a field inside another one.
	raw := strings.ReplaceAll(key, "›", `\u203a`)
	if l, ok := fieldLabels[key]; ok {
		return l + " (" + raw + ")"
	}
	return raw
}

func role(code string) string {
	if n, ok := roleNames[code]; ok {
		return n + " (" + code + ")"
	}
	return code
}

// rows lists every value of v with the names that lead to it. Nothing is left
// out, whatever the field is called.
func rows(out []row, name []string, v any) []row {
	leaf := func(value string) []row {
		return append(out, plain(strings.Join(name, " › "), value))
	}
	switch v := v.(type) {
	case map[string]any:
		if len(v) == 0 && len(name) > 0 {
			return leaf("(empty group)")
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			out = rows(out, append(slices.Clip(name), named(k)), v[k])
		}
	case []any:
		if len(v) == 0 {
			return leaf("(empty list)")
		}
		for i, e := range v {
			out = rows(out, append(slices.Clip(name), fmt.Sprint(i+1)), e)
		}
	case string:
		if n, ok := resetNames[v]; ok && len(name) == 1 && name[0] == named("reset") {
			return leaf(n + " (" + v + ")")
		}
		if v == "" {
			return leaf("(empty text)")
		}
		return leaf(v)
	case bool, json.Number:
		return leaf(fmt.Sprint(v))
	}
	return out
}

// shown is one content in the window.
type shown struct{ Head, Data []row }

func show(c signed) shown {
	head := []row{plain("Action", title(c)+" ("+c.action+")")}
	switch {
	case c.caseRef != "":
		head = append(head, plain("Case", c.caseRef))
	case c.action == "incident.restored" || c.action == "hold.released":
		// The content of an incident names no case when the hold is of everything (FR-AUD-13).
		head = append(head, plain("Covers", "The whole ledger: every case"))
	}
	if c.severalSigners() {
		head = append(head, plain("Signatures", "Signed by more than one officer. The officer below signs first."))
	}
	head = append(head,
		plain("Officer", c.actor), plain("Role", role(c.role)))
	if c.actingFor != "" {
		head = append(head, plain("Acting for", c.actingFor))
	}
	head = append(head, append(period(c.data), keyPrints(c.data)...)...)
	head = append(head,
		plain("Time", showTime(c.when)), plain("Time as signed (UTC)", c.when.Format(time.RFC3339)),
		plain("One-time ID", c.id))
	var data any = c.data
	if c.action == mismatch {
		data = unchecked(c.data, false)
	}
	return shown{Head: head, Data: rows(nil, nil, data)}
}

// unchecked is v with each fingerprint under "registered" marked as one that no file was compared with.
func unchecked(v any, registered bool) any {
	switch v := v.(type) {
	case string:
		if registered && fingerprintForm.MatchString(v) {
			return v + " (not checked by this program)"
		}
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = unchecked(e, registered)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = unchecked(e, registered || k == "registered")
		}
		return out
	}
	return v
}

// title is the name of the action. An appointment of an acting officer, and its early end, are confirmed by the
// same action as a change of a user, so the data says which it is.
func title(c signed) string {
	_, appointment := c.data["for"]
	_, ends := c.data["ends"]
	what, _ := c.data["reset"].(string)
	reset := map[string]string{"password": "a password reset", "authenticator": "an authenticator reset",
		"both": "a reset of password and authenticator"}[what]
	switch {
	case c.action == "user.proposed" && reset != "":
		return "Proposal of " + reset
	case c.action == "user.confirmed" && reset != "":
		return "Confirmation of " + reset
	case c.action == "acting.proposed" && ends:
		return "Proposal to end the appointment of an acting officer early"
	case c.action == "user.confirmed" && ends:
		return "Confirmation of the early end of an acting officer's appointment"
	case c.action == "user.confirmed" && appointment:
		return "Confirmation of an acting officer"
	}
	return actionName(c.action)
}

// period gives the two times of an appointment in IST beside the data, which holds them in UTC.
func period(data map[string]any) (out []row) {
	for _, f := range []struct{ key, name string }{{"from", "Acting from (IST)"}, {"until", "Acting until, not including (IST)"},
		{"planned_start", "Window starts (IST)"}, {"planned_end", "Window ends at the latest (IST)"},
		{"read_at", "Time read at the source (IST)"}, {"server_time", "Time of the Auditor server (IST)"}} {
		text, _ := data[f.key].(string)
		if t, err := time.Parse(time.RFC3339, text); err == nil {
			out = append(out, plain(f.name, showTime(t)))
		}
	}
	return out
}

// keyPrints gives the SHA-256 of the two keys of a change of the Auditor's key, beside the data, which holds the
// keys themselves: the fingerprint is what stands on the installation paper (ADR-049).
func keyPrints(data map[string]any) (out []row) {
	for _, f := range []struct{ key, name string }{{"old_key", "Old key of the Auditor (SHA-256)"},
		{"new_key", "New key of the Auditor (SHA-256)"}} {
		text, _ := data[f.key].(string)
		if der, err := base64.StdEncoding.DecodeString(text); err == nil && text != "" {
			sum := sha256.Sum256(der)
			out = append(out, plain(f.name, hex.EncodeToString(sum[:])))
		}
	}
	return out
}

// fileRow is a picked file whose fingerprint is being signed.
type fileRow struct {
	Name, Path []part
	Size       int64
	SHA256     string
	ReadAt     string // empty when the file is read again at the click
}

// readingView is a reading that is going on.
type readingView struct {
	Name     []part
	Read, Of int64
}

type link struct {
	Name []part
	URL  string
	Path string
}

// view is what the window template is given.
type view struct {
	Kind    string // pair, sign, file, signed or idle
	Key     string
	Action  string // address the forms are posted to
	Request string
	Problem []part
	NeedPIN bool
	Holder  []part
	Cert    []part
	Asked   string
	// Of the sign-in: what the challenge is for, and of which server.
	Purpose string
	Server  string

	Contents []shown
	Files    []fileRow

	Folder  string
	Up      string
	Folders []link
	Entries []link

	Signed []signedView
	At     string

	Warnings []warning
	Unsaved  bool // the list of signed records is only in memory
	Checks   bool // an Auditor server is set, so receipts are checked

	Reading    *readingView
	Report     *reportView
	Refresh    bool // the page is read again every two seconds
	Unreadable bool // the sitting ended because the token could not be read
}

func (p *Program) showWindow(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+p.cfg.Addr {
		http.Error(w, "wrong origin", http.StatusForbidden)
		return
	}
	if !p.windowAllowed(w, r) {
		return
	}
	v, pickFrom := p.look()
	if pickFrom {
		v.list(r.URL.Query().Get("dir"))
	}
	var page bytes.Buffer
	if err := windowPage.Execute(&page, v); err != nil {
		slog.Error("signer: draw the window", "err", err)
		http.Error(w, "the window cannot be drawn", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write(page.Bytes()); err != nil {
		slog.Warn("signer: the window was not sent", "err", err)
	}
}

// signedView is one record of the last signature, with what is known of its receipt.
type signedView struct {
	What  []part
	Block int64 // of the receipt seen; 0 until then
	Waits bool  // no receipt yet
}

// warning is about one record without a good receipt.
type warning struct {
	ID    string
	Words []part
}

// what names a content in a few words.
func (c signed) what() string {
	if c.caseRef == "" {
		return actionName(c.action)
	}
	return actionName(c.action) + " · Case " + c.caseRef
}

// viewer is the SHA-256 of the certificate of who is at the computer: that of the sitting, or else of the token
// that is in; nil if neither can be told. p.mu is held.
func (p *Program) viewer() []byte {
	var cert *x509.Certificate
	if p.sitting != nil {
		cert = p.sitting.cert
	} else if chain, err := p.cfg.Token.Chain(); err == nil && len(chain) > 0 {
		cert = chain[0]
	}
	if cert == nil {
		return nil
	}
	sum := sha256.Sum256(cert.Raw)
	return sum[:]
}

// canDismiss reports whether the officer who signed a is signed in: only then is its warning put aside. p.mu is
// held.
func (p *Program) canDismiss(a *awaited) bool {
	return p.sitting != nil && bytes.Equal(a.Cert, p.viewer())
}

// warnings are the records to warn about, oldest first. Of a record that another officer signed, only that it
// waits is said. p.mu is held.
func (p *Program) warnings() (out []warning) {
	now := p.cfg.Now()
	var viewer []byte
	var others bool
	for _, a := range p.awaiting {
		if !a.warns(now) {
			continue
		}
		if viewer == nil {
			viewer = p.viewer()
		}
		if !bytes.Equal(a.Cert, viewer) {
			others = true
			continue
		}
		words := "No receipt from the Auditor after 5 minutes: " + a.What + ", signed " + showTime(a.Signed) + ". "
		if a.wrong {
			words = "Check the Auditor's receipt of " + a.What + ", signed " + showTime(a.Signed) + ". "
		}
		problem := a.problem
		if !a.wrong && !p.canAsk(a) {
			problem = receiptNotAsked
		}
		if problem != "" {
			words += problem + " "
		}
		if a.Several {
			words += "This record is signed by more than one officer: it is saved, and gets a receipt, only when all have signed. "
		}
		words += "If the page said that it was saved, tell the Auditor."
		w := warning{Words: visible(words)}
		if p.canDismiss(a) {
			w.ID = a.ID
		}
		out = append(out, w)
	}
	if others {
		out = append(out, warning{Words: visible("A record signed by another officer on this computer waits for the Auditor's receipt. That officer must sign in here to see it.")})
	}
	return out
}

// look describes the newest waiting request. It reports whether a file is to be
// picked: only then may a folder be listed.
func (p *Program) look() (v view, pickFrom bool) {
	p.enter()
	defer p.mu.Unlock()
	v = view{Kind: "idle", Key: p.secret, Action: "/?key=" + p.secret, Warnings: p.warnings(), Unsaved: p.unsaved,
		Unreadable: p.unreadable}

	var q *request
	for _, o := range slices.Backward(p.requests) {
		if o.state == waiting {
			q = o
			break
		}
	}
	if q == nil {
		if r := p.report; r != nil && r.state != cancelled && (p.signed == nil || !p.signed.at.After(r.at)) {
			v.Kind, v.Report = "download", showReport(r)
			v.Refresh = r.state == ready || r.report.alert == alertSending
			return v, false
		}
		if p.signed != nil {
			v.Kind, v.At = "signed", showTime(p.signed.at)
			for _, c := range p.signed.contents {
				s := signedView{What: visible(c.what()), Block: p.received[c.id]}
				i := slices.IndexFunc(p.awaiting, func(a *awaited) bool { return a.ID == c.id })
				s.Waits = i >= 0
				v.Signed = append(v.Signed, s)
				// Read again while a receipt is on its way.
				v.Refresh = v.Refresh || s.Waits && !p.awaiting[i].warns(p.cfg.Now())
			}
			v.Checks = p.cfg.Auditor != nil
		}
		return v, false
	}
	v.Request, v.Problem = q.id, visible(q.problem)
	if r := q.reading; r != nil {
		v.Kind, v.Reading, v.Refresh = "reading", &readingView{visible(r.name), r.read.Load(), r.of}, true
		return v, false
	}
	switch q.kind {
	case kindPair:
		v.Kind, v.NeedPIN, v.Asked = "pair", true, showTime(q.at)
		if m := challengeForm.FindSubmatch(q.challenge); m != nil { // askPair took no other form
			v.Purpose, v.Server = string(m[1]), string(m[2])
		}
		p.holder(&v)
	case kindSign:
		v.Kind, v.NeedPIN = "sign", !p.unlocked
		p.holder(&v)
		for _, c := range q.contents {
			v.Contents = append(v.Contents, show(c))
		}
		files, err := p.picksFor(q.contents)
		if err != nil {
			v.Problem = visible(err.Error())
		}
		again := secondReading(files)
		for _, f := range files {
			row := fileRow{Name: visible(f.name), Path: visible(f.path), Size: f.size, SHA256: f.sha256}
			if !again[f.path] {
				row.ReadAt = showTime(f.readAt)
			}
			v.Files = append(v.Files, row)
		}
	case kindFile:
		v.Kind = "file"
		return v, true
	case kindReport:
		v.Kind, v.NeedPIN, v.Report = "report", !p.unlocked, showReport(q)
		p.holder(&v)
	}
	return v, false
}

// reportView is a report request as the window shows it.
type reportView struct {
	Case        []part
	State       string
	Refusal     []part
	Release     int64
	Files       []reportRow
	NotExamined [][]part
	Saved       [][]part
}

type reportRow struct {
	Mark, By []part
	SHA256   string
}

// refusals are the words for why nothing was saved.
var refusals = map[string]string{
	reasonNoAuditor:   "The Auditor server cannot be reached. Nothing was saved. Try again later.",
	reasonNewKey:      "The Auditor server's signing key was replaced. This computer needs the new key. Nothing was saved. Ask for it to be set up.",
	reasonBadAnswer:   "The answer of the Auditor server cannot be trusted. Nothing was saved. Tell the Auditor.",
	reasonHeld:        "The case is on hold. Nothing was saved.",
	reasonNotYours:    "The Auditor does not give this case to your certificate: it is not a case of yours, or your certificate is not accepted. Nothing was saved.",
	reasonNotReleased: "The report of this case is not released. Nothing was saved.",
}

func showReport(q *request) *reportView {
	d := q.report
	v := &reportView{Case: visible(d.caseRef), State: q.state, Release: d.release}
	if d.reason == reasonMismatch {
		told := "The Auditor is being told."
		switch d.alert {
		case alertTold:
			told = "The Auditor has been alerted."
		case alertUntold:
			told = "The Auditor could not be told: tell the Auditor yourself."
		}
		v.Refusal = visible("The report of item " + d.wrong + " that reached this computer differs from the released one. " +
			"It is not saved, and nothing of this download is kept. " + told)
	} else {
		v.Refusal = visible(refusals[d.reason])
	}
	for _, f := range d.files {
		v.Files = append(v.Files, reportRow{visible(f.Mark), visible(f.By), f.SHA256})
	}
	for _, mark := range d.notExamined {
		v.NotExamined = append(v.NotExamined, visible(mark))
	}
	for _, path := range d.saved {
		v.Saved = append(v.Saved, visible(path))
	}
	return v
}

// holder names whose token is inserted. p.mu is held.
func (p *Program) holder(v *view) {
	chain, err := p.cfg.Token.Chain()
	if err != nil || len(chain) == 0 {
		v.Holder, v.Cert = visible("No DSC token can be read"), visible("Insert your token and reload this window")
		if err != nil {
			v.Cert = visible(err.Error())
		}
		return
	}
	c := chain[0]
	v.Holder = visible(c.Subject.CommonName)
	v.Cert = visible("Issued by " + c.Issuer.CommonName + " · valid to " + c.NotAfter.In(ist).Format("Jan 2006"))
}

// list fills the picker with the folder dir, or the officer's home folder.
func (v *view) list(dir string) {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			v.Problem = visible("type the folder to look in")
			return
		}
		dir = home
	}
	dir = filepath.Clean(dir)
	v.Folder = dir
	entries, err := listFolder(dir)
	if err != nil {
		v.Problem = visible("this folder cannot be listed: " + err.Error())
	}
	to := func(dir string) string { return "/?" + url.Values{"key": {v.Key}, "dir": {dir}}.Encode() }
	if up := filepath.Dir(dir); up != dir {
		v.Up = to(up)
	}
	for _, e := range entries {
		if e.Dir {
			v.Folders = append(v.Folders, link{Name: visible(e.Name), URL: to(e.Path)})
		} else {
			v.Entries = append(v.Entries, link{Name: visible(e.Name), Path: e.Path})
		}
	}
}

func serveStyle(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	if _, err := w.Write(styleCSS); err != nil {
		slog.Warn("signer: the style was not sent", "err", err)
	}
}
