package api

// GET /api/cases/record: what an officer's next step on a case is taken on (F5.3). The case is checked first
// (workflow.Guard), and what each block says is read from the very blocks that were checked, with every
// correction of them (FR-LED-05). Who has which item now, and its seal, are the working rows that passed the check.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// signedBlock is an earlier block as it counts now. Mine says that the officer asking signed it, so may correct it.
type signedBlock struct {
	Block int64           `json:"block"`
	Mine  bool            `json:"mine"`
	Data  json.RawMessage `json:"data"`
	// MayCorrect is set on an acceptance that an acting officer signed, for a Lab Manager who may now correct it.
	MayCorrect bool `json:"may_correct,omitempty"`
}

type signedReport struct {
	SHA256      string `json:"sha256"`
	Log         string `json:"log"`
	Tool        string `json:"tool"`
	ToolVersion string `json:"tool_version"`
	By          string `json:"by"`
	// Changes is what an amended report says changed (FR-WF-16).
	Changes string `json:"changes,omitempty"`
}

// reportVersion is one released report of an item.
type reportVersion struct {
	Version    int    `json:"version"`
	SHA256     string `json:"sha256"`
	ReleasedAt string `json:"released_at"`
	Changes    string `json:"changes,omitempty"`
}

// reopening is why a released case is being amended, and which items.
type reopening struct {
	Reason string   `json:"reason"`
	Items  []string `json:"items"`
}

// returnReason is why a case or an item was sent back. Mark is empty for the rejection of a case.
type returnReason struct {
	Mark   string `json:"mark"`
	Reason string `json:"reason"`
}

func (l *lists) record(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ref, opened, ok := l.open(w, r, sess)
	if !ok {
		return
	}
	acted, err := l.cfg.actedIn(r.Context(), sess)
	if err != nil {
		refuse(w, err)
		return
	}
	guard := guardFor(l.cfg, &auth.RevocationLists{DB: l.cfg.DB}, sess, address(r))
	l.view(w, r, func(ctx context.Context, tx *sql.Tx) (any, error) {
		return recordOf(ctx, tx, l.cfg, sess, acted, ref, opened, guard)
	})
}

// recordCorrection is one correction of the case's record, with who signed it first and when it was saved.
type recordCorrection struct {
	*correctionRow
	By string `json:"by"`
	At string `json:"at"`
}

func recordOf(ctx context.Context, tx *sql.Tx, cfg Config, sess *auth.Session, acted auth.Role, ref string, opened workflow.Opened,
	guard workflow.Guard) (any, error) {
	all, names, active, err := people(ctx, tx)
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

	log := &cases.Log{}
	var registered, accepted int64
	reports := map[string]signedReport{}
	returned := []returnReason{}
	corrections := []recordCorrection{}
	var reopened *reopening
	held := map[string]bool{}        // the items that the officer asking was analyst of, so may not review (FR-WF-11)
	sealNotes := map[string]string{} // what the analyst noted on a broken seal, by item mark (FR-WF-05)
	for _, b := range opened.Blocks {
		read, err := cases.ReadBlock(b)
		if err != nil {
			return nil, err
		}
		if read.Content.Action == "record.corrected" { // read against the blocks before it
			row, err := correctionOf(blockContent{Data: read.Content.Data}, log)
			if err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			corrections = append(corrections, recordCorrection{row, names[read.Content.Actor], read.Envelope.SavedAt.UTC().Format(stamp)})
		}
		log.Add(read)
		// No change of analyst follows a release without a new reopening, so reopened tells what AnalystBy asks.
		analyst, marks, err := workflow.AnalystBy(read.Content, reopened != nil)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", b.N, err)
		}
		for _, mark := range marks {
			held[mark] = held[mark] || analyst == sess.UserID
		}
		var d struct {
			Items    []string `json:"items"`
			Receipts []struct {
				Mark string
				Seal struct{ Note string }
			} `json:"receipts"`
			Reason  string         `json:"reason"`
			Reasons []returnReason `json:"reasons"`
			Reports []struct {
				Mark        string                  `json:"mark"`
				Report      struct{ SHA256 string } `json:"report"`
				Log         struct{ SHA256 string } `json:"log"`
				Tool        string                  `json:"tool"`
				ToolVersion string                  `json:"tool_version"`
				Changes     string                  `json:"changes"`
			} `json:"reports"`
		}
		switch read.Content.Action {
		case actionRegistered, actionResubmitted:
			registered, returned = b.N, []returnReason{}
			continue
		case actionAccepted:
			accepted = b.N
			continue
		case actionReleased:
			reopened = nil
			continue
		case actionReopened:
			// The reasons of an earlier return are not of this round.
			reopened, returned = &reopening{}, []returnReason{}
			if err := json.Unmarshal(read.Content.Data, reopened); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			continue
		case "items.received":
			if err := json.Unmarshal(read.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, r := range d.Receipts {
				sealNotes[r.Mark] = r.Seal.Note
			}
			continue
		case actionRejected, actionReviewReturned, actionFinalReturned, actionReport:
			if err := json.Unmarshal(read.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
		}
		switch read.Content.Action {
		case actionRejected:
			returned = []returnReason{{Reason: d.Reason}}
		case actionReviewReturned, actionFinalReturned:
			returned = d.Reasons // the latest return counts
		case actionReport:
			for _, rep := range d.Reports {
				reports[rep.Mark] = signedReport{rep.Report.SHA256, rep.Log.SHA256, rep.Tool, rep.ToolVersion,
					names[read.Content.Actor], rep.Changes}
			}
		}
	}

	// current gives block n with every correction of it, and the data as read.
	current := func(n int64) (*signedBlock, error) {
		rec, ok, err := log.Current(n)
		if err != nil || !ok {
			return nil, fmt.Errorf("block %d of case %s cannot be read: %w", n, ref, err)
		}
		return &signedBlock{Block: n, Mine: rec.Actor == sess.UserID, Data: rec.Data}, nil
	}
	reg, err := current(registered)
	if err != nil {
		return nil, err
	}
	var data struct {
		Case struct {
			Offence        string `json:"offence"`
			PriorityReason string `json:"priority_reason"`
		} `json:"case"`
	}
	if err := json.Unmarshal(reg.Data, &data); err != nil {
		return nil, fmt.Errorf("block %d: %w", registered, err)
	}

	// Who has each item is read from the blocks, as it is when the step is judged.
	io, analysts, err := workflow.Officers(opened.Blocks)
	if err != nil {
		return nil, err
	}
	released, err := workflow.Versions(opened.Blocks)
	if err != nil {
		return nil, err
	}
	versions := map[string][]reportVersion{}
	for _, v := range released {
		versions[v.Mark] = append(versions[v.Mark],
			reportVersion{v.Number, hex.EncodeToString(v.SHA256[:]), v.At.UTC().Format(stamp), v.Changes})
	}
	items := []m{}
	for _, i := range c.items {
		row := m{"mark": i.mark, "type": i.kind, "description": i.description, "status": i.status,
			"seal_no": i.sealNow(), "analyst": names[analysts[i.mark]], "analyst_id": analysts[i.mark], "mine": analysts[i.mark] == sess.UserID}
		if rep, ok := reports[i.mark]; ok {
			row["report"] = rep
		}
		if list := versions[i.mark]; list != nil {
			row["versions"] = list
		}
		if i.status == string(workflow.ItemSealBroken) {
			row["seal_note"] = sealNotes[i.mark]
		}
		if held[i.mark] {
			row["held_by_you"] = true
		}
		if reopened != nil && slices.Contains(reopened.Items, i.mark) {
			row["reopened"] = true
		}
		items = append(items, row)
	}
	// Whom an action of several signers may name: another IO (a change of IO), or a Lab Manager (a correction of an
	// identity field).
	named := map[auth.Role]auth.Role{auth.LabManager: auth.IO, auth.IO: auth.LabManager}
	role := sess.Role
	if acted != "" {
		role = acted
	}
	officers := []m{}
	for _, p := range all {
		if want, ok := named[role]; ok && auth.Role(p.role) == want && active[p.id] && p.id != io {
			officers = append(officers, m{"user_id": p.id, "name": p.name})
		}
	}
	out := m{"officers": officers, "case_ref": c.ref, "title": c.title, "status": c.status, "on_hold": opened.Held,
		"priority_requested": c.requested, "priority_reason": data.Case.PriorityReason,
		"registration": reg, "items": items, "returned": returned, "corrections": corrections}
	if reopened != nil {
		out["reopened"] = reopened
	}
	optional(out, "priority_approved", c.approved)
	retention, err := workflow.RetentionOf(log)
	if err != nil {
		return nil, err
	}
	if retention != nil {
		out["retention"] = retention
	}
	// An erasure is ordered by the Lab Manager in person, never by an acting officer (FR-RET-02).
	if sess.Role == auth.LabManager && c.status == string(workflow.CaseClosed) {
		leads := []m{}
		for _, p := range all {
			if auth.Role(p.role) == auth.TeamLead && active[p.id] {
				leads = append(leads, m{"user_id": p.id, "name": p.name})
			}
		}
		out["team_leads"] = leads
	}
	if c.status == string(workflow.CaseErased) {
		if out["erasure"], err = erasureOfCase(ref, opened, guard); err != nil {
			return nil, err
		}
	}
	if accepted != 0 {
		acceptance, err := current(accepted)
		if err != nil {
			return nil, err
		}
		if sess.Role == auth.LabManager && !acceptance.Mine {
			if acceptance.MayCorrect, err = workflow.OfficeMayCorrect(ctx, tx, log, accepted, cfg.Now().UTC(), cfg.Roots,
				(&auth.RevocationLists{DB: cfg.DB}).In(tx)); err != nil {
				return nil, err
			}
		}
		out["acceptance"] = acceptance
	}
	return out, nil
}

// erasureOfCase is the erasure order of the case, with the number of its files that are still in the storage. The
// number is left out while they cannot be counted (workflow.ErrNotCounted).
func erasureOfCase(ref string, opened workflow.Opened, guard workflow.Guard) (any, error) {
	for _, b := range opened.Blocks {
		o, err := workflow.ReadErasure(b)
		if err != nil {
			return nil, err
		}
		if o == nil {
			continue
		}
		out := m{"block": b.N, "ground": o.Ground, "method": o.Method, "media_by": o.MediaBy, "reason": o.Reason}
		left, err := guard.FilesLeft(opened.Blocks)
		switch {
		case errors.Is(err, workflow.ErrNotCounted):
			slog.Error("api: the files of an erased case were not counted", "case", ref, "err", err)
		case err != nil:
			return nil, err
		default:
			out["files_remaining"] = left
		}
		optional(out, "order_no", o.OrderNo)
		return out, nil
	}
	return nil, fmt.Errorf("case %s is erased and has no erasure block", ref)
}
