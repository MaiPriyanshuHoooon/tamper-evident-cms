package api_test

// GET /api/cases/search (F5.15): search and filter of the cases an officer may see, in pages. The rule of who
// may see a case is that of opening one (FR-AUTH-03).

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

type found struct {
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Cases    []struct {
		CaseRef string `json:"case_ref"`
		Title   string `json:"title"`
		FIR     string `json:"fir_no"`
		Station string `json:"police_station"`
		Officer string `json:"officer"`
		Status  string `json:"status"`
		OnHold  bool   `json:"on_hold"`
		Overdue bool   `json:"overdue"`
	} `json:"cases"`
}

func (f found) refs() []string {
	out := []string{}
	for _, c := range f.Cases {
		out = append(out, c.CaseRef)
	}
	slices.Sort(out)
	return out
}

func (w *world) search(who string, query url.Values) (found, string) {
	w.t.Helper()
	rec := w.call(who, "GET", "/api/cases/search?"+query.Encode(), nil)
	var f found
	w.json(rec, &f, "search of "+who)
	return f, rec.Body.String()
}

// finds fails unless who finds exactly the cases want with the query.
func (w *world) finds(who string, query url.Values, want ...string) {
	w.t.Helper()
	f, _ := w.search(who, query)
	slices.Sort(want)
	if !slices.Equal(f.refs(), want) || f.Total != len(want) {
		w.t.Errorf("%s searching %q: %v (total %d), want %v", who, query.Encode(), f.refs(), f.Total, want)
	}
}

func word(q string) url.Values { return url.Values{"q": {q}} }

// registerAs registers a case after change has altered its registration.
func (w *world) registerAs(ref, io string, o caseOpts, change func(c, m1 map[string]any)) {
	w.t.Helper()
	data := w.registration(o)
	change(data["case"].(map[string]any), data["items"].([]any)[0].(map[string]any))
	if _, err := cases.Register(w.ctx, w.app, w.signed(ref, "case.registered", data, io), w.now, w.roots, w.lists); err != nil {
		w.t.Fatalf("register %s: %v", ref, err)
	}
}

func TestSearch_FindsAnywhereInEachField_F5_15(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{lock: true})
	const other = "902/2026"
	w.registerAs(other, uIO2, caseOpts{}, func(c, m1 map[string]any) {
		c["fir"] = map[string]any{"no": "FIR-777/2026", "date": w.istDate(-3)}
		c["police_station"] = "Harbour Road"
		m1["mark"], m1["make"], m1["model"] = "Zed-9", "Samsung", "Galaxy S21"
		m1["serial_no"], m1["imei"] = "RF8N12345", "356938035643809"
	})
	// Anywhere in the text, in any letters.
	for _, q := range []string{"02/20", "r-777/2", "BOUR RO", "ed-9", "msung", "Samsung Galaxy", "laxy", "8n123", "3803564", "iyer", uIO2,
		"road harbour", "zed galaxy 777"} {
		w.finds(uLM, word(q), other)
	}
	w.finds(uLM, word("23/2026"), caseA)
	// Several words must all be found.
	w.finds(uLM, word("harbour acme-none"))
	w.finds(uLM, word("central galaxy"))
	w.finds(uLM, word("  harbour  "), other)
	// The lock PIN, comments and the offence are not searched.
	w.sessionBlock(caseA, "comment.added", uLM, comment("zebracrossing"))
	for _, q := range []string{devicePIN, "zebracrossing", offenceA, "no such thing"} {
		w.finds(uLM, word(q))
	}
	// Row contents, and no secret.
	f, body := w.search(uLM, word("harbour"))
	if len(f.Cases) != 1 {
		t.Fatalf("%+v", f)
	}
	if c := f.Cases[0]; c.Title == "" || c.FIR != "FIR-777/2026" || c.Station != "Harbour Road" || c.Officer != "Inspector Iyer" ||
		c.Status != "submitted" || c.OnHold || c.Overdue {
		t.Errorf("row %+v", c)
	}
	noSecretIn(t, "search", body, devicePIN)
}

func TestSearch_PercentAndUnderscoreArePlainCharacters_F5_15(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.registerAs(caseB, uIO, caseOpts{}, func(c, m1 map[string]any) { m1["serial_no"] = `A_%\B` })
	// Only the case whose serial number holds the character has it: none of them means "anything".
	for _, q := range []string{"%", "_", `\`} {
		w.finds(uLM, word(q), caseB)
	}
	for _, q := range []string{"%%", "' OR 1=1 --", "S_-M-1"} {
		w.finds(uLM, word(q))
	}
	w.finds(uLM, word(`A_%\`), caseB)
}

// The texts of the query are those of the indexes, to the letter: otherwise every search reads every case.
func TestSearch_UsesItsIndexes_F5_15(t *testing.T) {
	w := newWorld(t)
	tx, err := w.app.BeginTx(w.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil { // the tables of the test are too small to need one
		t.Fatal(err)
	}
	r, err := tx.Query(`EXPLAIN SELECT case_ref FROM cases WHERE `+api.SearchFor("$1"), "%galaxy%")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	plan := ""
	for r.Next() {
		var line string
		if err := r.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan += line + "\n"
	}
	for _, index := range []string{"cases_search", "items_search"} {
		if !strings.Contains(plan, index) {
			t.Errorf("%s is not used:\n%s", index, plan)
		}
	}
}

func TestSearch_AnalystAndOfficerNames_F5_15(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	w.register(caseB, uIO, caseOpts{})
	w.finds(uLM, word("das"), caseA)
	w.finds(uLM, word("sharma"), caseA, caseB)
}

// Whatever is searched, an officer gets a case only if he or she can open it.
func TestSearch_OnlyTheCasesTheOfficerMayOpen_FR_AUTH_03(t *testing.T) {
	w := dashboardWorld(t)
	all := []string{refNew, refBack, refAccepted, caseA, caseB, caseD}
	check := func(when string) {
		for _, who := range []string{uIO, uIO2, uLM, uTL, uAN, uAN2} {
			want := []string{}
			for _, ref := range all {
				if w.call(who, "GET", "/api/cases/timeline"+q(ref), nil).Code != 404 {
					want = append(want, ref)
				}
			}
			slices.Sort(want)
			f, _ := w.search(who, url.Values{})
			if !slices.Equal(f.refs(), want) || f.Total != len(want) {
				t.Errorf("%s: %s is given %v (total %d), may open %v", when, who, f.refs(), f.Total, want)
			}
		}
	}
	check("as built")
	w.apply(refAccepted, "case.io_changed", map[string]any{"new_io": uIO2, "reason": "Transfer"}, uLM, uIO2)
	check("after a change of IO")

	// A search for another's case answers exactly as a search for nothing, so no number tells of it.
	for who, q := range map[string]string{uIO: caseB, uAN: refNew, uIO2: "forg"} {
		_, hidden := w.search(who, word(q))
		_, none := w.search(who, word("zzz-nothing"))
		if hidden != none {
			t.Errorf("%s searching %q: %s, but for nothing: %s", who, q, hidden, none)
		}
	}
	// Filters do not widen it either.
	w.finds(uIO2, url.Values{"status": {"resealed"}})
	w.finds(uIO2, url.Values{"hold": {"1"}})
}

func TestSearch_FiltersByStatusHoldAndOverdue_F5_15(t *testing.T) {
	w := dashboardWorld(t)
	w.finds(uLM, url.Values{"status": {"submitted"}}, refNew, caseB)
	w.finds(uLM, url.Values{"status": {"rejected"}}, refBack)
	w.finds(uLM, url.Values{"hold": {"1"}}, caseA)
	w.finds(uLM, url.Values{"overdue": {"1"}})
	f, _ := w.search(uLM, url.Values{"hold": {"1"}})
	if len(f.Cases) != 1 || !f.Cases[0].OnHold {
		t.Errorf("%+v", f.Cases)
	}
	// 20 days later the legal due date of every case has passed. A released case is not overdue.
	w.advance(21 * 24 * time.Hour)
	w.logins = map[string]*login{} // the old sessions have run out
	w.finds(uLM, url.Values{"overdue": {"1"}}, refNew, refBack, refAccepted, caseA, caseB)
	w.finds(uIO, url.Values{"overdue": {"1"}, "status": {"rejected"}}, refBack)
	f, _ = w.search(uIO, word(caseD))
	if len(f.Cases) != 1 || f.Cases[0].Overdue {
		t.Errorf("released case: %+v", f.Cases)
	}
}

func TestSearch_ComesInPagesWithTheCountOverAll_F5_15(t *testing.T) {
	w := newWorld(t)
	n := w.counted()
	add := func(from, to int) {
		for i := from; i < to; i++ {
			w.register(fmt.Sprintf("%d/2026", 600+i), uIO, caseOpts{})
		}
	}
	add(0, 2)
	w.as(uLM)
	before := n.Load()
	w.search(uLM, word("acme"))
	few := n.Load() - before
	add(2, 60)
	before = n.Load()
	first, _ := w.search(uLM, word("acme"))
	if many := n.Load() - before; many > few {
		t.Errorf("%d statements for 2 cases, %d for 60", few, many)
	}
	second, _ := w.search(uLM, url.Values{"q": {"acme"}, "page": {"2"}})
	third, _ := w.search(uLM, url.Values{"q": {"acme"}, "page": {"3"}})
	if first.Total != 60 || first.Page != 1 || first.PageSize != 50 || len(first.Cases) != 50 ||
		second.Total != 60 || second.Page != 2 || len(second.Cases) != 10 || third.Total != 60 || len(third.Cases) != 0 {
		t.Errorf("pages: %d/%d, %d/%d, %d/%d", len(first.Cases), first.Total, len(second.Cases), second.Total, len(third.Cases), third.Total)
	}
	seen := append(first.refs(), second.refs()...)
	slices.Sort(seen)
	if len(slices.Compact(seen)) != 60 {
		t.Errorf("a case is on two pages")
	}
}

func TestSearch_RefusesWhatItCannotRead_F5_15(t *testing.T) {
	w := newWorld(t)
	for _, query := range []string{"q=" + strings.Repeat("x", 101), "q=%00", "q=%ff", "status=nonsense", "status=registered",
		"page=0", "page=-1", "page=x", "page=1000000001", "hold=yes", "overdue=true"} {
		w.wantError(w.call(uLM, "GET", "/api/cases/search?"+query, nil), 400, "bad_request", query)
	}
	if rec := w.call(uLM, "GET", "/api/cases/search?q="+strings.Repeat("%C3%A9", 100), nil); rec.Code != 200 {
		t.Errorf("100 characters: %d %s", rec.Code, rec.Body)
	}
	for _, who := range []string{uSA, uAU} {
		if rec := w.call(who, "GET", "/api/cases/search", nil); rec.Code != 403 {
			t.Errorf("%s: %d", who, rec.Code)
		}
	}
}

// The search text is not put into the audit log: the request is named by its path alone.
func TestSearch_TheWordsAreNotLogged_F5_15(t *testing.T) {
	w := newWorld(t)
	w.finds(uLM, word("secretword"))
	count := func(text string) (n int) {
		if err := w.super.QueryRowContext(context.Background(),
			`SELECT count(*) FROM audit_queue WHERE strpos(convert_from(event, 'UTF8'), $1) > 0`, text).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count("/api/cases/search") != 1 || count("secretword") != 0 {
		t.Errorf("entries: %d of the search, %d with its words", count("/api/cases/search"), count("secretword"))
	}
}

func TestSearch_AnActingTeamLeadFindsWhatHeOrSheMayOpen_FR_AUTH_06(t *testing.T) {
	w := newWorld(t)
	w.secondLead()
	w.register(caseA, uIO, caseOpts{})
	w.finds(uAN, url.Values{})
	w.appoint(uAN, uTL)
	from, _ := w.actingTimes(w.now)
	w.now = from.Add(time.Hour)
	w.logins = map[string]*login{}
	if w.officers[uAN].role != auth.Analyst {
		t.Fatal("u-an is an analyst")
	}
	w.finds(uAN, url.Values{}, caseA)
}
