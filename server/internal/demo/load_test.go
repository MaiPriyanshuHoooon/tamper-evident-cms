//go:build loadtest

// The load test of NFR-PERF-01: "Pages respond in under 2 s for 50 simultaneous users on Option 1 hardware,
// including the check on opening a case". It runs the built programs as "make demo" starts them, with officers and
// cases made through the public interface, and measures what the officers' pages ask of the server, over HTTPS.
// The time a browser takes to draw a page is not in it. It is run by "make load-test" and is no part of "make test".
//
// Environment (all optional): LOAD_CASES (1000), LOAD_COMMENTS per case (4), LOAD_USERS (50), LOAD_WARMUP (30s),
// LOAD_DURATION (2m), LOAD_THINK the mean pause of an officer between two pages (5s), LOAD_OUT (load-test.txt).

package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const limit = 2 * time.Second

func setting[T any](name string, standard T, parse func(string) (T, error)) T {
	v, ok := os.LookupEnv(name)
	if !ok || v == "" {
		return standard
	}
	out, err := parse(v)
	if err != nil {
		panic(name + ": " + err.Error())
	}
	return out
}

// member is one officer of the load test with his or her own session.
type member struct {
	*actor
	cases []string // those that the officer's search lists
}

// action signs one action on a case with the officer's key, as the web page does with the signing program.
func (m *member) action(ref, action string, data any) error {
	var made struct {
		ID      string
		Content []byte
	}
	if err := m.call("POST", "/api/actions/prepare", map[string]any{"action": action, "case_ref": ref, "data": data}, &made); err != nil {
		return err
	}
	entry := map[string]any{"id": made.ID}
	if action != "comment.added" { // a session action has no signature of its own
		sig, err := m.o.sign(made.Content)
		if err != nil {
			return err
		}
		entry = map[string]any{"id": made.ID, "chain": [][]byte{m.o.cert.Raw, m.st.in.dscRoot.cert.Raw}, "signature": sig}
	}
	return m.call("POST", "/api/actions/commit", map[string]any{"actions": []any{entry}}, nil)
}

type load struct {
	t                     *testing.T
	st                    *stack
	io, lm, tl, an        []*member
	year, cases, comments int
	letter, photo         map[string]map[string]any // by IO, and by others for their own files
	mu                    sync.Mutex
	times                 map[string][]time.Duration
	errs                  map[string]int
	first                 []string
	measuring             bool
}

func (l *load) ref(i int) string { return fmt.Sprintf("%d/%d", i+1, l.year) }

// makeCase takes case i as far as a working day would have: every case is registered, accepted and assigned,
// two of three are received, one of three is imaged and reported, one of six reviewed.
func (l *load) makeCase(i int) error {
	ref := l.ref(i)
	o, lm, tl, an := l.io[i%len(l.io)], l.lm[i%len(l.lm)], l.tl[i%len(l.tl)], l.an[i%len(l.an)]
	now := time.Now().UTC().Truncate(time.Second)
	day := func(n int) string {
		return now.In(time.FixedZone("IST", 5*3600+1800)).AddDate(0, 0, n).Format(time.DateOnly)
	}
	photo, letter := l.photo[o.o.id], l.letter[o.o.id]
	cond := map[string]any{"power": "off", "isolation": "shielded_bag", "battery": 40, "sim_present": true,
		"card_present": false, "photographs": []any{photo}}
	item := func(mark, kind string) map[string]any {
		return map[string]any{"mark": mark, "type": kind, "seal_no": fmt.Sprintf("LS-%d-%s", i, mark),
			"seized_at": now.Add(-48 * time.Hour).Format(time.RFC3339), "seized_place": "Made-up address",
			"seized_by": "Made-up constable", "make": "Demo", "model": "Model " + mark, "serial_no": fmt.Sprintf("LT-%d-%s", i, mark),
			"colour": "grey", "type_fields": map[string]any{}, "condition_seized": cond, "lock_held": false}
	}
	phone := item("A", "mobile")
	phone["imei"] = "490154203237518"
	steps := []func() error{
		func() error {
			return o.action(ref, "case.registered", map[string]any{
				"case": map[string]any{"registered_on": day(0), "unit": "Load test unit", "offence": "Made-up offence " + strconv.Itoa(i),
					"exam_required": "Extract the data", "fir": map[string]any{"no": fmt.Sprintf("%d/LT", i+1), "date": day(-3)},
					"police_station": fmt.Sprintf("Police station %d", i%12), "sections": []any{"Demo section"}, "court": "Demo court",
					"pending_before_2024_07_01": false, "due_date": day(5 + i%40), "due_reason": "Court date",
					"priority_requested": "urgent", "priority_reason": "Load test"},
				"documents": []any{map[string]any{"kind": "request_letter", "name": "request letter.pdf",
					"sha256": letter["sha256"], "alg": "SHA-256"}},
				"items": []any{phone, item("B", "storage_media")},
			})
		},
		func() error {
			arrived := map[string]any{"power": "off", "isolation": "shielded_bag", "battery": 40, "sim_present": true,
				"card_present": false, "photographs": []any{l.photo[lm.o.id]}}
			return lm.action(ref, "case.accepted", map[string]any{
				"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
				"handed_over_by": map[string]any{"name": "Made-up constable"}, "received_by": map[string]any{"name": "Made-up custodian"},
				"priority": "urgent", "items": []any{map[string]any{"mark": "A", "condition_arrived": arrived},
					map[string]any{"mark": "B", "condition_arrived": arrived}}})
		},
		func() error {
			return tl.action(ref, "items.assigned", map[string]any{"items": []any{"A", "B"}, "assignments": []any{
				map[string]any{"mark": "A", "analyst": an.o.id}, map[string]any{"mark": "B", "analyst": an.o.id}}})
		},
	}
	if i%3 != 0 {
		steps = append(steps, func() error {
			var receipts []any
			for _, mark := range []string{"A", "B"} {
				seal := fmt.Sprintf("LS-%d-%s", i, mark)
				receipts = append(receipts, map[string]any{"mark": mark,
					"seal": map[string]any{"intact": true, "seen": seal, "registered": seal}})
			}
			return an.action(ref, "items.received", map[string]any{"items": []any{"A", "B"},
				"handed_over_by": map[string]any{"name": "Made-up custodian"}, "receipts": receipts})
		})
	}
	if i%3 == 1 {
		var reports []any
		for _, mark := range []string{"A", "B"} {
			steps = append(steps, func() error {
				image, err := an.upload("image.pdf", []byte(fmt.Sprintf("%%PDF-1.4\nimage %d %s\n", i, mark)))
				if err != nil {
					return err
				}
				return an.action(ref, "item.imaged", map[string]any{"items": []any{mark}, "imaged": image, "verified": image})
			}, func() error {
				report, err := an.upload("report.pdf", []byte(fmt.Sprintf("%%PDF-1.4\nreport %d %s\n", i, mark)))
				if err != nil {
					return err
				}
				log, err := an.upload("log.pdf", []byte(fmt.Sprintf("%%PDF-1.4\nlog %d %s\n", i, mark)))
				if err != nil {
					return err
				}
				reports = append(reports, map[string]any{"mark": mark, "report": report})
				return an.action(ref, "report.signed", map[string]any{"items": []any{mark}, "reports": []any{map[string]any{
					"mark": mark, "report": report, "log": log, "tool": "Demo tool", "tool_version": "1.0"}}})
			})
		}
		if i%6 == 1 {
			steps = append(steps, func() error { return tl.action(ref, "review.approved", map[string]any{"items": reports}) })
		}
	}
	for n := range l.comments {
		steps = append(steps, func() error {
			return o.action(ref, "comment.added", map[string]any{"text": fmt.Sprintf("Load test comment %d on case %d", n, i)})
		})
	}
	for n, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("case %s, step %d: %w", ref, n+1, err)
		}
	}
	return nil
}

// page asks the server for what one page asks, all at once, as a browser does, and notes the time until the last
// answer is there.
func (l *load) page(m *member, name string, paths ...string) {
	var wg sync.WaitGroup
	errs := make([]error, len(paths))
	start := time.Now()
	for i, p := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, errs[i] = m.send("GET", p, "", nil)
		}()
	}
	wg.Wait()
	l.note(name, time.Since(start), errs...)
}

func (l *load) note(name string, took time.Duration, errs ...error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.measuring {
		return
	}
	for _, err := range errs {
		if err != nil {
			l.errs[name]++
			if len(l.first) < 8 {
				l.first = append(l.first, err.Error())
			}
			return
		}
	}
	l.times[name] = append(l.times[name], took)
}

// day is one officer's working day until end: a page, a pause, the next page.
func (l *load) day(m *member, think time.Duration, end time.Time) {
	for n := 0; time.Now().Before(end); n++ {
		if pause(l.st.ctx, time.Duration(float64(think)*(0.2+1.6*rand.Float64()))) != nil || !time.Now().Before(end) {
			return
		}
		ref := ""
		if len(m.cases) > 0 {
			ref = m.cases[rand.IntN(len(m.cases))]
		}
		query := url.QueryEscape(ref)
		switch pick := rand.IntN(100); {
		case pick < 25:
			paths := []string{"/api/me", "/api/dashboard", "/api/reminders", "/api/waiting", "/api/maintenance"}
			if m.o.role == auth.LabManager {
				paths = append(paths, "/api/alerts")
			}
			l.page(m, "dashboard", paths...)
		case pick < 55:
			l.page(m, "case (checked at opening)", "/api/cases/record?case="+query)
		case pick < 70:
			q := url.Values{"q": {fmt.Sprintf("%d", 1+rand.IntN(l.cases))}}
			if rand.IntN(3) == 0 {
				q = url.Values{"status": {"assigned"}}
			}
			l.page(m, "search", "/api/cases/search?"+q.Encode())
		case pick < 80:
			l.page(m, "reminders", "/api/reminders")
		case pick < 90:
			l.page(m, "custody history", "/api/cases/timeline?case="+query)
		default:
			start := time.Now()
			var err error
			name := "action: comment"
			switch {
			case m.o.role == auth.LabManager:
				name = "action: signed with DSC"
				err = m.action(ref, "case.retention_set", map[string]any{
					"keep_until": time.Now().AddDate(8, 0, rand.IntN(300)).Format(time.DateOnly), "reason": "Load test"})
			default:
				err = m.action(ref, "comment.added", map[string]any{"text": fmt.Sprintf("A working day, %d", n)})
			}
			l.note(name, time.Since(start), err)
		}
	}
}

func at(sorted []time.Duration, share float64) time.Duration {
	return sorted[min(len(sorted)-1, int(share*float64(len(sorted))))]
}

func ms(d time.Duration) string { return fmt.Sprintf("%d ms", d.Milliseconds()) }

func parallel(n, workers int, f func(int) error) error {
	var wg sync.WaitGroup
	var next int
	var mu sync.Mutex
	var first error
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				i := next
				next++
				stop := first != nil
				mu.Unlock()
				if stop || i >= n {
					return
				}
				if err := f(i); err != nil {
					mu.Lock()
					if first == nil {
						first = err
					}
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return first
}

func loadAverage() string {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return err.Error()
	}
	return strings.Join(strings.Fields(string(b))[:3], " ")
}

func busiest() string {
	b, err := exec.Command("ps", "-eo", "pcpu=,comm=", "--sort=-pcpu").Output()
	if err != nil {
		return err.Error()
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var out []string
	for _, l := range lines[:min(8, len(lines))] {
		out = append(out, strings.Join(strings.Fields(l), "% "))
	}
	return strings.Join(out, ", ")
}

func TestLoad_PagesUnder2Seconds_NFR_PERF_01(t *testing.T) {
	number := func(s string) (int, error) { return strconv.Atoi(s) }
	users := setting("LOAD_USERS", 50, number)
	warmup := setting("LOAD_WARMUP", 30*time.Second, time.ParseDuration)
	duration := setting("LOAD_DURATION", 2*time.Minute, time.ParseDuration)
	think := setting("LOAD_THINK", 5*time.Second, time.ParseDuration)
	l := &load{t: t, year: time.Now().Year(), cases: setting("LOAD_CASES", 1000, number),
		comments: setting("LOAD_COMMENTS", 4, number), letter: map[string]map[string]any{}, photo: map[string]map[string]any{},
		times: map[string][]time.Duration{}, errs: map[string]int{}}
	if users < 10 || l.cases < 1 {
		t.Fatal("at least 10 users and one case")
	}
	outPath := setting("LOAD_OUT", "load-test.txt", func(s string) (string, error) { return s, nil })
	fail := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	fail(os.MkdirAll(filepath.Dir(outPath), 0o755))
	var out bytes.Buffer
	say := func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		out.WriteString(line + "\n")
		t.Log(line)
		fail(os.WriteFile(outPath, out.Bytes(), 0o644))
	}
	before := loadAverage()
	l.st = startStack(t, nil, nil)
	commit, _ := exec.Command("git", "rev-parse", "--short=12", "HEAD").Output()
	say("Load test of NFR-PERF-01, %s, commit %s", time.Now().UTC().Format(time.RFC3339), strings.TrimSpace(string(commit)))

	// The officers: of 50, 20 IOs, 3 Lab Managers, 7 Team Leads and 20 analysts.
	var all []*officer
	add := func(id string, role auth.Role) *officer {
		o, err := newOfficer(l.st.in.dscRoot, id, "Officer "+id, role)
		fail(err)
		all = append(all, o)
		return o
	}
	admin := add("lt-admin", auth.SuperAdmin)
	manager := add("lt-lm1", auth.LabManager)
	auditor := add("lt-auditor", auth.Auditor)
	nLM, nTL := max(1, users*3/50), max(1, users*7/50)
	nIO := (users - nLM - nTL) / 2
	for _, r := range []struct {
		prefix string
		role   auth.Role
		n      int
	}{{"lt-lm", auth.LabManager, nLM - 1}, {"lt-io", auth.IO, nIO}, {"lt-tl", auth.TeamLead, nTL},
		{"lt-an", auth.Analyst, users - nLM - nTL - nIO}} {
		for i := range r.n {
			n := i + 1
			if r.role == auth.LabManager {
				n++
			}
			add(fmt.Sprintf("%s%d", r.prefix, n), r.role)
		}
	}
	start := time.Now()
	fail(l.st.install(all, admin, manager, auditor))
	say("Set-up: %d officers added by the two-person change and set up in %.0f s.", len(all), time.Since(start).Seconds())

	members := func() ([]*member, map[string]*member) {
		var list []*member
		byID := map[string]*member{}
		for _, o := range all {
			if o.role != auth.SuperAdmin && o.role != auth.Auditor {
				a, err := l.st.actor(o, mainURL)
				fail(err)
				list = append(list, &member{actor: a})
				byID[o.id] = list[len(list)-1]
			}
		}
		return list, byID
	}
	sorted := func(list []*member) {
		l.io, l.lm, l.tl, l.an = nil, nil, nil, nil
		for _, m := range list {
			switch m.o.role {
			case auth.IO:
				l.io = append(l.io, m)
			case auth.LabManager:
				l.lm = append(l.lm, m)
			case auth.TeamLead:
				l.tl = append(l.tl, m)
			case auth.Analyst:
				l.an = append(l.an, m)
			}
		}
	}
	// Sessions that make the data.
	makers, _ := members()
	if len(makers) != users {
		t.Fatalf("%d officers for %d users", len(makers), users)
	}
	fail(parallel(len(makers), 4, func(i int) error { return makers[i].signInDirect(makers[i].o) }))
	sorted(makers)
	for _, m := range append(slices.Clone(l.io), l.lm...) {
		var err error
		l.photo[m.o.id], err = m.upload("photograph.pdf", []byte("%PDF-1.4\nphotograph of "+m.o.id+"\n"))
		fail(err)
		l.letter[m.o.id], err = m.upload("request letter.pdf", []byte("%PDF-1.4\nrequest letter of "+m.o.id+"\n"))
		fail(err)
	}
	start = time.Now()
	fail(parallel(l.cases, 8, l.makeCase))
	say("Data: %d cases made through the server's interface, signed with keys in memory, in %.0f s. One request letter and one photograph for each officer are shared by the cases.", l.cases, time.Since(start).Seconds())

	// The Auditor has every block before the measurement starts.
	count := func(c *cluster, database, query string) (n int64) {
		db, err := c.open(database)
		fail(err)
		defer db.Close()
		fail(db.QueryRowContext(l.st.ctx, query).Scan(&n))
		return n
	}
	for end := time.Now().Add(10 * time.Minute); ; time.Sleep(2 * time.Second) {
		m := count(l.st.in.main, "cms", `SELECT coalesce(max(n),0) FROM ledger_blocks`)
		a := count(l.st.in.auditorDB, "cms_auditor", `SELECT coalesce(max(n),0) FROM public.blocks`)
		if a >= m {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the Auditor has %d of %d blocks", a, m)
		}
	}
	var evidence, files int64
	fail(filepath.WalkDir(filepath.Join(l.st.dir, "evidence"), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			evidence, files = evidence+info.Size(), files+1
		}
		return err
	}))
	say("Size: %d ledger blocks, %d cases, ledger table %d MB, database %d MB, %d stored files of %d KB together (small made-up files: large files are not part of this measurement).",
		count(l.st.in.main, "cms", `SELECT count(*) FROM ledger_blocks`), count(l.st.in.main, "cms", `SELECT count(*) FROM cases`),
		count(l.st.in.main, "cms", `SELECT pg_total_relation_size('ledger_blocks')`)>>20,
		count(l.st.in.main, "cms", `SELECT pg_database_size('cms')`)>>20, files, evidence>>10)

	// Sign-in, measured apart: the first ten one at a time, the rest all at once.
	officers, byID := members()
	for _, m := range makers {
		byID[m.o.id].step = m.step
	}
	var one, together []time.Duration
	for _, m := range officers[:min(10, len(officers))] {
		fail(m.signInDirect(m.o))
		one = append(one, m.signIn)
	}
	rest := officers[len(one):]
	// Each waits for a code that is not used yet before the common start.
	time.Sleep(time.Until(time.Unix((time.Now().Unix()/30+1)*30, 0)))
	fail(parallel(len(rest), len(rest)+1, func(i int) error { return rest[i].signInDirect(rest[i].o) }))
	for _, m := range rest {
		together = append(together, m.signIn)
	}
	slices.Sort(one)
	slices.Sort(together)
	say("Sign-in (password hashing, certificate and code), not part of the pages: one at a time (%d) median %s, worst %s; %d at once median %s, 95th %s, worst %s.",
		len(one), ms(at(one, 0.5)), ms(one[len(one)-1]), len(together), ms(at(together, 0.5)), ms(at(together, 0.95)), ms(together[len(together)-1]))

	sorted(officers)
	for _, m := range officers {
		for page := 1; page <= 4; page++ {
			var found struct {
				Cases []struct {
					CaseRef string `json:"case_ref"`
				}
			}
			fail(m.call("GET", "/api/cases/search?page="+strconv.Itoa(page), nil, &found))
			for _, c := range found.Cases {
				m.cases = append(m.cases, c.CaseRef)
			}
			if len(found.Cases) == 0 {
				break
			}
		}
		if len(m.cases) == 0 {
			t.Logf("%s sees no case", m.o.id)
		}
	}
	// What the browser fetches once: the application itself.
	start = time.Now()
	body := func(path string) []byte {
		b, _, err := officers[0].send("GET", path, "", nil)
		fail(err)
		return b
	}
	var fetched int
	index := body("/")
	for _, a := range regexp.MustCompile(`(?:src|href)="(/[^"]+)"`).FindAllSubmatch(index, -1) {
		fetched += len(body(string(a[1])))
	}
	say("The application itself, once per browser: %d KB in %s.", (fetched+len(index))>>10, ms(time.Since(start)))

	say("Machine: %d cores, load average before the run %s, at the start of the measurement %s; busiest processes then: %s.",
		runtime.NumCPU(), before, loadAverage(), busiest())
	say("Load: %d officers, each with a session of his or her own, over HTTPS; mean pause between two pages %s; warm-up %s, measured %s.",
		len(officers), think, warmup, duration)
	end := time.Now().Add(warmup + duration)
	var wg sync.WaitGroup
	for _, m := range officers {
		wg.Add(1)
		go func() { defer wg.Done(); l.day(m, think, end) }()
	}
	time.Sleep(warmup)
	l.mu.Lock()
	l.measuring = true
	l.mu.Unlock()
	time.Sleep(time.Until(end) - time.Second)
	say("Load average near the end of the measurement: %s; busiest processes: %s.", loadAverage(), busiest())
	wg.Wait()

	say("")
	say("%-28s %7s %8s %8s %8s %8s %7s  %s", "page", "count", "median", "95th", "99th", "worst", "errors", "result")
	var names []string
	for name := range l.times {
		names = append(names, name)
	}
	for name := range l.errs {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var pages []time.Duration
	passed := true
	for _, name := range names {
		v := l.times[name]
		slices.Sort(v)
		isPage := !strings.HasPrefix(name, "action")
		if len(v) == 0 {
			say("%-28s %7d %44s %7d  FAIL", name, 0, "", l.errs[name])
			passed = false
			continue
		}
		result := "PASS"
		if l.errs[name] > 0 || isPage && (at(v, 0.95) >= limit || at(v, 0.5) >= limit) {
			result, passed = "FAIL", false
		}
		if !isPage && result == "PASS" {
			result = "(not a page)"
		}
		if isPage {
			pages = append(pages, v...)
		}
		say("%-28s %7d %8s %8s %8s %8s %7d  %s", name, len(v), ms(at(v, 0.5)), ms(at(v, 0.95)), ms(at(v, 0.99)), ms(v[len(v)-1]), l.errs[name], result)
	}
	for _, p := range []string{"dashboard", "case (checked at opening)", "search", "reminders", "custody history"} {
		if len(l.times[p]) == 0 {
			say("FAIL: no %s page was measured", p)
			passed = false
		}
	}
	slices.Sort(pages)
	if len(pages) > 0 {
		say("%-28s %7d %8s %8s %8s %8s", "all pages together", len(pages), ms(at(pages, 0.5)), ms(at(pages, 0.95)), ms(at(pages, 0.99)), ms(pages[len(pages)-1]))
		passed = passed && at(pages, 0.5) < limit && at(pages, 0.95) < limit
	}
	for _, e := range l.first {
		say("error: %.300s", e)
	}
	if !passed {
		say("RESULT: FAILED")
		t.Fail()
		return
	}
	say("RESULT: PASSED (every page's median and 95th percentile under %s)", limit)
}
