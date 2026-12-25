package api

// GET /api/cases/timeline (FR-DASH-02, FR-AUD-05, FR-LED-05, SDS §10.3): every block of one case in order. The
// case is checked first (workflow.Guard); what is shown is read from the very blocks that were checked.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// actionWords names each action for the screen, with its step in the life of a case (SDS §10.3).
var actionWords = map[string]struct{ step, words string }{
	actionRegistered:       {"1–2", "Case registered and submitted"},
	actionResubmitted:      {"1–2", "Case corrected and submitted again"},
	actionRejected:         {"3", "Case returned to the officer"},
	actionAccepted:         {"3–4", "Case accepted and items deposited"},
	actionAssigned:         {"5", "Items assigned"},
	"item.reassigned":      {"5", "Items assigned to another analyst"},
	"items.received":       {"6", "Items received by the analyst"},
	"item.imaged":          {"6", "Item imaged and fingerprint checked"},
	"item.mismatch":        {"6", "A difference was found"},
	actionNotExamined:      {"6", "Item recorded as not examined"},
	"item.seal_accepted":   {"6", "Work allowed on an item with a broken seal"},
	actionReport:           {"7", "Examination report signed"},
	"review.approved":      {"8", "Technical review approved"},
	actionReviewReturned:   {"8", "Returned by the technical review"},
	actionReleased:         {"9", "Report released"},
	actionFinalReturned:    {"9", "Returned by the final review"},
	actionDownloaded:       {"10", "Report downloaded"},
	"item.reseal_assigned": {"11", "Analyst named for re-sealing"},
	actionResealed:         {"11", "Items re-sealed"},
	"item.kept":            {"11", "Item kept by the laboratory"},
	"items.returned":       {"12", "Items returned to the officer"},
	"case.io_changed":      {"–", "Investigating Officer changed"},
	actionRevealed:         {"–", "Lock secret shown"},
	actionReopened:         {"–", "Case reopened for an amended report"},
	actionRetention:        {"–", "Retention period set"},
	actionErasure:          {"–", "Erasure of the files ordered"},
	"comment.added":        {"–", "Comment"},
	"record.corrected":     {"–", "Record corrected"},
	"hold.placed":          {"–", "Case put on hold"},
	"incident.restored":    {"–", "Records restored"},
	"hold.released":        {"–", "Hold lifted"},
}

type changeRow struct {
	Field string `json:"field"`
	Mark  string `json:"mark,omitempty"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type correctionRow struct {
	Corrects int64       `json:"corrects"`
	Reason   string      `json:"reason"`
	Changes  []changeRow `json:"changes"`
}

type stepRow struct {
	CaseSeq     int64          `json:"case_seq"`
	Time        string         `json:"time"`
	Step        string         `json:"step"`
	Action      string         `json:"action"`
	Officer     string         `json:"officer"`
	Role        string         `json:"role"`
	ActingFor   string         `json:"acting_for,omitempty"` // whom an acting officer took the step for
	Signature   string         `json:"signature"`
	LedgerBlock int64          `json:"ledger_block"`
	Receipt     bool           `json:"receipt"`
	Correction  *correctionRow `json:"correction,omitempty"`
	Reason      string         `json:"reason,omitempty"`  // of a reopening, a retention period or an erasure
	Changes     []changedRow   `json:"changes,omitempty"` // of an amended report
}

type changedRow struct {
	Mark    string `json:"mark"`
	Changes string `json:"changes"`
}

func (l *lists) timeline(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ref, opened, ok := l.open(w, r, sess)
	if !ok {
		return
	}
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) { return story(ctx, tx, ref, opened) })
}

// open opens the case named in the request for the officer of sess: whose it is first, so that a case is checked,
// and a refusal recorded, only for an officer of it; then the check of the case (FR-AUD-05). ok is false when the
// request has been answered.
func (l *lists) open(w http.ResponseWriter, r *http.Request, sess *auth.Session) (ref string, opened workflow.Opened, ok bool) {
	ctx := r.Context()
	ref = r.URL.Query().Get("case")
	err := error(notFound)
	if utf8NoNUL(ref) {
		// An acting officer reads the cases of the role acted in.
		var as *auth.Session
		var acted auth.Role
		if acted, err = l.cfg.actedIn(ctx, sess); err == nil {
			if acted != "" {
				auditlog.About(ctx, "acting as "+string(acted)) // FR-LOG-01: the role acted in
			}
			as, err = l.cfg.reader(ctx, sess)
		}
		if err == nil {
			err = readTx(ctx, l.cfg.DB, func(tx *sql.Tx) error {
				_, err := ownCase(ctx, tx, as, ref)
				return err
			})
		}
	}
	if err == nil {
		opened, err = guardFor(l.cfg, &auth.RevocationLists{DB: l.cfg.DB}, sess, address(r)).Open(ctx, ref)
	}
	if err != nil {
		refuse(w, err)
		return ref, opened, false
	}
	return ref, opened, true
}

// guardFor is the guard of one request: a refusal is recorded for this officer.
func guardFor(cfg Config, lists *auth.RevocationLists, sess *auth.Session, ip string) workflow.Guard {
	return workflow.Guard{DB: cfg.DB, Auditor: cfg.Auditor, Files: cfg.Files, Roots: cfg.Roots, Lists: lists, Now: cfg.Now,
		Who: auditlog.Event{UserID: sess.UserID, Role: string(sess.Role), IP: ip}}
}

// story builds the answer from the checked blocks.
func story(ctx context.Context, tx *sql.Tx, ref string, opened workflow.Opened) (any, error) {
	_, names, _, err := people(ctx, tx)
	if err != nil {
		return nil, err
	}
	list, err := readCases(ctx, tx, `case_ref = $1`, ref)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("case %s has blocks and no row", ref)
	}
	c := list[0]

	files := []m{}
	seen := map[string]bool{}
	addFile := func(name, sha string) {
		if !seen[sha] {
			seen[sha] = true
			files = append(files, m{"name": name, "sha256": sha})
		}
	}
	err = rows(ctx, tx, func(r *sql.Rows) error {
		var name string
		var sha []byte
		if err := r.Scan(&name, &sha); err != nil {
			return err
		}
		addFile(name, hex.EncodeToString(sha))
		return nil
	}, `SELECT name, sha256 FROM case_files WHERE case_ref = $1 ORDER BY name, sha256`, ref)
	if err != nil {
		return nil, err
	}

	steps := []stepRow{}
	done := map[string]bool{}   // the steps that have a block
	amended := false            // the case was reopened for an amended report
	broken := map[string]bool{} // the items whose seal was found broken
	log := &cases.Log{}         // the blocks before the one being told
	for _, b := range opened.Blocks {
		content, e, err := readContent(b)
		if err != nil {
			return nil, err
		}
		what, ok := actionWords[content.Action]
		if !ok {
			what.step, what.words = "–", "Action"
		}
		done[what.step] = true
		row := stepRow{CaseSeq: b.CaseSeq, Time: e.SavedAt.UTC().Format(stamp), Step: what.step, Action: what.words,
			Officer: names[content.Actor], Role: content.Role, Signature: "dsc", LedgerBlock: b.N,
			Receipt: !slices.Contains(opened.Awaiting, b.N)}
		if row.Officer == "" {
			row.Officer = content.Actor // the Auditor server signs a hold
		}
		if e.Session != 0 {
			row.Signature = "session"
		}
		if content.For != "" {
			row.ActingFor = names[content.For]
		}
		switch content.Action {
		case "record.corrected":
			if row.Correction, err = correctionOf(content, log); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
		case actionReopened:
			var d struct {
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			row.Reason = d.Reason
			amended = true
			// The report and what follows it are done again.
			for _, s := range []string{"7", "8", "9", "10"} {
				delete(done, s)
			}
		case "items.received":
			var d struct {
				Receipts []struct {
					Mark string
					Seal struct {
						Intact      *bool
						Note        string
						Photographs []struct{ SHA256 string }
					}
				}
			}
			if err := json.Unmarshal(content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			var found []string
			for _, r := range d.Receipts {
				if r.Seal.Intact != nil && !*r.Seal.Intact {
					broken[r.Mark] = true
					found = append(found, "Seal of item "+r.Mark+" found broken: "+r.Seal.Note)
					for _, p := range r.Seal.Photographs {
						addFile("Photograph of the broken seal, "+r.Mark, p.SHA256)
					}
				}
			}
			row.Reason = strings.Join(found, "; ")
		case "item.seal_accepted", actionNotExamined:
			var d struct {
				Reasons []struct{ Mark, Reason string }
			}
			if err := json.Unmarshal(content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			var why []string
			for _, r := range d.Reasons {
				if broken[r.Mark] {
					why = append(why, "Item "+r.Mark+": "+r.Reason)
				}
			}
			row.Reason = strings.Join(why, "; ")
		case actionReleased:
			delete(done, "10") // a download made before, or while the case was reopened, was of an earlier release
		case actionRetention, actionErasure:
			var d struct{ Reason string }
			if err := json.Unmarshal(content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			row.Reason = d.Reason
		case actionReport:
			var d struct {
				Reports []struct {
					Mark    string                  `json:"mark"`
					Report  struct{ SHA256 string } `json:"report"`
					Log     struct{ SHA256 string } `json:"log"`
					Changes string                  `json:"changes"`
				} `json:"reports"`
			}
			if err := json.Unmarshal(content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, rep := range d.Reports {
				if rep.Changes != "" {
					row.Changes = append(row.Changes, changedRow{rep.Mark, rep.Changes})
				}
				addFile("Examination report, "+rep.Mark, rep.Report.SHA256)
				addFile("Tool log, "+rep.Mark, rep.Log.SHA256)
			}
		}
		steps = append(steps, row)
		read, err := cases.ReadBlock(b)
		if err != nil {
			return nil, err
		}
		log.Add(read)
	}

	receipts := "match"
	if len(opened.Awaiting) > 0 {
		receipts = "pending"
	}
	auditorCopy := "pending" // the Auditor could not be reached
	if opened.AuditorReached {
		auditorCopy = "match"
	}
	state, err := workflow.StateOf(opened.Blocks)
	if err != nil {
		return nil, err
	}
	return m{"case_ref": c.ref, "title": c.title, "on_hold": opened.Held,
		"case_blocks": m{"count": len(opened.Blocks), "missing": 0},
		"checks":      m{"chain": "match", "tables": "match", "auditor_copy": auditorCopy, "receipts": receipts},
		"steps":       steps, "remaining": remaining(c, done, amended, state), "files": files}, nil
}

// correctionOf is what a record.corrected block changed, given the blocks before it: the values before it, as the earlier
// corrections had left them, and the new ones.
func correctionOf(content blockContent, prior *cases.Log) (*correctionRow, error) {
	corr, err := cases.ParseCorrection(content.Data)
	if err != nil {
		return nil, err
	}
	before, ok, err := prior.Current(corr.Block)
	if err != nil || !ok {
		return nil, fmt.Errorf("the corrected block %d cannot be read: %w", corr.Block, err)
	}
	old, err := corr.Old(before.Action, before.Data)
	if err != nil {
		return nil, err
	}
	var d struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(content.Data, &d); err != nil {
		return nil, err
	}
	out := &correctionRow{Corrects: corr.Block, Reason: d.Reason}
	text := func(v any) string {
		switch v := v.(type) {
		case nil:
			return ""
		case bool:
			if v {
				return "Yes"
			}
			return "No"
		}
		return fmt.Sprint(v)
	}
	for n, ch := range corr.Changes {
		out.Changes = append(out.Changes, changeRow{Field: ch.Field, Mark: ch.Mark, Old: text(old[n]), New: text(ch.Value)})
	}
	return out, nil
}

var stepsAhead = []struct {
	step   int
	action string
}{
	{1, "Correct the case and submit it again"},
	{3, "Acceptance by the Lab Manager"},
	{5, "Assignment to an analyst"},
	{6, "Receipt and imaging of the items"},
	{7, "Examination report"},
	{8, "Technical review"},
	{9, "Final review and release"},
	{10, "Download of the report"},
	{11, "Re-sealing of the items"},
	{12, "Return of the items to the officer"},
}

// remaining are the steps still ahead of a case, from its state. A reopened item takes back the state it had at
// the new release, so it is not re-sealed or returned a second time. The download stays ahead until the latest
// release was downloaded, also of a re-sealed case and of one closed with an amended report.
func remaining(c *listedCase, done map[string]bool, amended bool, state workflow.State) []m {
	next := 0
	switch workflow.CaseState(c.status) {
	case workflow.CaseRejected:
		next = 1
	case workflow.CaseSubmitted:
		next = 3
	case workflow.CaseAccepted:
		next = 5
	case workflow.CaseAssigned:
		next = 6
	case workflow.CaseInExamination:
		next = 7
		if slices.ContainsFunc(c.items, func(i listedItem) bool {
			return i.status != string(workflow.ItemVerified) && i.status != string(workflow.ItemReported) &&
				i.status != string(workflow.ItemNotExamined)
		}) {
			next = 6
		}
	case workflow.CaseTechReview:
		next = 8
	case workflow.CaseFinalReview:
		next = 9
	case workflow.CaseReleased:
		next = 10
	case workflow.CaseResealed:
		next = 12
	case workflow.CaseClosed:
		// A case of uploaded files only closes at the release, before its download (D-76).
		filesOnly := !slices.ContainsFunc(c.items, func(i listedItem) bool { return i.kind != "digital_files" })
		if !amended && !filesOnly {
			return []m{}
		}
		next = 13 // after every step: only the download can be left
	default:
		return []m{}
	}
	reseal, giveBack := true, true
	if len(state.Reopened) > 0 {
		reseal, giveBack = false, false
		for mark, s := range state.Items {
			if was, ok := state.Reopened[mark]; ok {
				s = was
			}
			reseal = reseal || s == workflow.ItemReported || s == workflow.ItemNotExamined
			giveBack = giveBack || reseal || s == workflow.ItemResealed
		}
	}
	out := []m{}
	for _, s := range stepsAhead {
		if s.step == 11 && !reseal || s.step == 12 && !giveBack {
			continue
		}
		downloaded := done["10"] && len(state.Reopened) == 0
		if (s.step < next && s.step != 10) || (s.step == 1 && next != 1) || (s.step == 10 && downloaded) {
			continue
		}
		state := "awaiting"
		if s.step == next && done[fmt.Sprint(s.step)] {
			state = "progress"
		}
		out = append(out, m{"step": s.step, "action": s.action, "state": state})
	}
	return out
}
