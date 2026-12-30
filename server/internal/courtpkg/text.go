package courtpkg

// The texts of a court package, in plain words with times in IST. The export writes them and the verifier writes
// them again from the signed blocks and statement and compares, so there is one renderer.
//
// limit: a change of any wording here makes packages exported before it fail the comparison in a newer verifier.
// The upgrade path is a format version in the statement and the old renderer kept.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// The names of the parts of a package.
const (
	StatementFile     = "statement.json"
	StatementSigFile  = "statement.sig"
	CheckpointFile    = "checkpoint.json"
	CheckpointSigFile = "checkpoint.sig"
	KeyFile           = "auditor.pem"
	ProofsFile        = "proofs.json"
	TimelineFile      = "timeline.txt"
	IncidentsFile     = "incidents.txt"
	FingerprintsFile  = "fingerprints.txt"
	ReadmeFile        = "README.txt"
)

// MaxPart is the largest part of a package that is not under files/.
const MaxPart = 64 << 20

// BlockName, ReceiptName, ReceiptSigName and UserName name the files of one block: by its number in the case,
// and for a user block by its number in the ledger.
func BlockName(caseSeq int64) string      { return fmt.Sprintf("blocks/%06d.json", caseSeq) }
func ReceiptName(caseSeq int64) string    { return fmt.Sprintf("receipts/%06d.json", caseSeq) }
func ReceiptSigName(caseSeq int64) string { return fmt.Sprintf("receipts/%06d.sig", caseSeq) }
func UserName(n int64) string             { return fmt.Sprintf("users/%06d.json", n) }

// Proofs is proofs.json.
type Proofs struct {
	Blocks []BlockProof `json:"blocks"`
	Users  []UserProof  `json:"users"`
}

// BlockProof is the two audit paths of one block of the case: in the case tree and in the ledger tree of the
// checkpoint. N is the block's number in the ledger.
type BlockProof struct {
	N           int64    `json:"n"`
	CaseProof   []string `json:"case_proof"`
	LedgerProof []string `json:"ledger_proof"`
}

// UserProof is the audit path of one user block in the ledger tree of the checkpoint.
type UserProof struct {
	N           int64    `json:"n"`
	LedgerProof []string `json:"ledger_proof"`
}

// Clean is s with every character that is not printable, line breaks and direction marks included, replaced by a
// space: text from a record must not change what the reader sees around it.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}

var ist = time.FixedZone("IST", 5*60*60+30*60)

func inIST(t time.Time) string { return t.In(ist).Format("2006-01-02 15:04:05") + " IST" }

// WhenIST is a UTC time written as in a statement, in IST.
func WhenIST(s string) string { return whenIST(s) }

// whenIST is inIST of a UTC time written as in a statement; "" stays "".
func whenIST(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return Clean(s)
	}
	return inIST(t)
}

var actionWords = map[string]string{
	"case.registered": "The case was registered", "case.resubmitted": "The corrected case was submitted again",
	"case.rejected": "The case was sent back", "case.accepted": "The laboratory accepted the case",
	"case.io_changed": "The Investigating Officer of the case was changed", "items.assigned": "Items were assigned",
	"item.reassigned": "Items were given to another analyst", "items.received": "Items were received",
	"item.imaged":   "An image of an item was made and its fingerprint, worked out on the analyst's computer, recorded",
	"item.mismatch": "A difference from the registration was recorded", "item.not_examined": "An item was not examined",
	"item.seal_accepted": "The Lab Manager allowed work on an item with a broken seal",
	"report.signed":      "A report was signed", "review.returned": "The technical review returned items",
	"review.approved": "The technical review approved the reports", "final.returned": "The final review returned items",
	"report.released": "The reports were released", "report.downloaded": "The reports were downloaded",
	"comment.added": "A comment was added", "record.corrected": "A record was corrected",
	"item.reseal_assigned": "Re-sealing was assigned", "items.resealed": "Items were sealed again",
	"item.kept": "An item was kept", "items.returned": "Items were returned",
	"secret.revealed": "The lock code of an item was read", "hold.placed": "The case was put on hold",
	"incident.restored": "The records were restored after an incident", "hold.released": "The hold was released",
	"hold.ended":         "The hold ended by itself after the records were put back. This is not a release by the two officers",
	"case.reopened":      "The released case was reopened for an amended report",
	"case.retention_set": "A retention period was set for the case",
	"erasure.ordered":    "The files of the case were ordered to be erased",
	"maintenance.opened": "A maintenance window was opened", "maintenance.closed": "A maintenance window was closed",
	"clock.compared": "The server clock was compared with Indian Standard Time",
}

var roleWords = map[string]string{"io": "Investigating Officer", "lab_manager": "Lab Manager",
	"team_lead": "Team Lead", "analyst": "Analyst", "auditor": "Auditor", "auditor_server": "Auditor server"}

func words(table map[string]string, key string) string {
	if w, ok := table[key]; ok {
		return w
	}
	return Clean(key)
}

// Timeline is timeline.txt. h names the officers who signed, as they were registered at each block; other
// officers are given by their user ID only.
func Timeline(caseRef string, blocks []ledger.Block, h users.History) ([]byte, error) {
	var out bytes.Buffer
	fmt.Fprintf(&out, "Custody timeline of case %s\nOne entry for each ledger block of the case. Times are the time of saving, in IST.\n", Clean(caseRef))
	broken := map[string]bool{} // the items whose seal was found broken
	prior := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("courtpkg: block %d: %w", raw.N, err)
		}
		c, e := b.Content, b.Envelope
		fmt.Fprintf(&out, "\n%d. %s  %s (%s), ledger block %d\n", b.CaseSeq, inIST(e.SavedAt), words(actionWords, c.Action),
			Clean(c.Action), e.N)
		role := words(roleWords, c.Role)
		if c.For != "" { // an acting officer (FR-AUTH-06)
			role += ", acting for " + Clean(c.For)
		}
		fmt.Fprintf(&out, "   By: %s, %s\n", Clean(c.Actor), role)
		items(&out, c.Data)
		amendment(&out, c.Action, c.Data)
		brokenSeal(&out, c.Action, c.Data, broken)
		if c.Action == "record.corrected" {
			lines, err := legalCorrections(c.Data, prior)
			if err != nil {
				return nil, fmt.Errorf("courtpkg: block %d: %w", raw.N, err)
			}
			for _, line := range lines {
				fmt.Fprintf(&out, "   Corrected: %s\n", line)
			}
		}
		prior.Add(b)
		if e.Session != 0 {
			fmt.Fprintf(&out, "   Not signed with a DSC: session action of sign-in record %d.\n", e.Session)
			continue
		}
		for _, s := range e.Signatures {
			name := ""
			// The Auditor server signs a hold: it is no user, whatever the history holds under its name.
			if u, ok := h.At(e.N, s.By); ok && !ServerSigned(c.Action) {
				name = ", " + Clean(u.Name)
			}
			fmt.Fprintf(&out, "   Signed by: %s%s\n", Clean(s.By), name)
		}
	}
	return out.Bytes(), nil
}

// legalCorrections says what a record.corrected block changed in the legal details of the case (D-76), given the
// blocks before it: one line for each, with the old value, the new one and the reason. A correction of anything
// else gives no line, so the text of a package made before is what it was.
func legalCorrections(data json.RawMessage, prior *cases.Log) (lines []string, err error) {
	corr, err := cases.ParseCorrection(data)
	if err != nil || !slices.ContainsFunc(corr.Changes, func(ch cases.Change) bool { _, ok := ch.Legal(); return ok }) {
		return nil, err
	}
	_, old, err := prior.Replaced(data)
	if err != nil {
		return nil, err
	}
	for i, ch := range corr.Changes {
		if name, ok := ch.Legal(); ok {
			lines = append(lines, fmt.Sprintf("%s: was %s, now %s. Reason: %s", name,
				Clean(cases.Shown(old[i])), Clean(cases.Shown(ch.Value)), Clean(corr.Reason)))
		}
	}
	return lines, nil
}

// items writes which items an action covers and whom it names. Data of another form says nothing here; the
// block itself is in the package.
func items(out *bytes.Buffer, data json.RawMessage) {
	var d struct {
		Items       []json.RawMessage `json:"items"`
		Assignments []struct{ Mark, Analyst string }
		Analyst     string `json:"analyst"`
		NewIO       string `json:"new_io"`
	}
	if json.Unmarshal(data, &d) != nil {
		return
	}
	var marks []string
	for _, raw := range d.Items {
		var mark string
		var item struct{ Mark string }
		if json.Unmarshal(raw, &mark) != nil && json.Unmarshal(raw, &item) == nil {
			mark = item.Mark
		}
		if mark != "" {
			marks = append(marks, Clean(mark))
		}
	}
	if len(marks) > 0 {
		fmt.Fprintf(out, "   Items: %s\n", strings.Join(marks, ", "))
	}
	for _, a := range d.Assignments {
		fmt.Fprintf(out, "   Item %s to %s\n", Clean(a.Mark), Clean(a.Analyst))
	}
	if d.Analyst != "" {
		fmt.Fprintf(out, "   Analyst: %s\n", Clean(d.Analyst))
	}
	if d.NewIO != "" {
		fmt.Fprintf(out, "   New Investigating Officer: %s\n", Clean(d.NewIO))
	}
}

// amendment writes why a case was reopened and what an amended report says changed (FR-WF-16), and what a
// retention period or an erasure order says (FR-RET-02). Nothing is written for other blocks, so the text of a
// package without them is what it always was.
func amendment(out *bytes.Buffer, action string, data json.RawMessage) {
	var d struct {
		Reason    string
		Reports   []struct{ Mark, Changes string }
		KeepUntil string `json:"keep_until"`
		Ground    string `json:"ground"`
		OrderNo   string `json:"order_no"`
		Method    string `json:"method"`
		MediaBy   string `json:"media_by"`
	}
	if json.Unmarshal(data, &d) != nil {
		return
	}
	if action == "case.retention_set" {
		fmt.Fprintf(out, "   The files are kept until: %s (IST)\n", Clean(d.KeepUntil))
	}
	if action == "erasure.ordered" {
		fmt.Fprintf(out, "   Ground: %s\n", erasureGround(d.Ground, d.OrderNo))
		fmt.Fprintf(out, "   Method ordered for the media: %s, by %s\n", Clean(d.Method), Clean(d.MediaBy))
	}
	if action == "case.reopened" || action == "case.retention_set" || action == "erasure.ordered" {
		fmt.Fprintf(out, "   Reason: %s\n", Clean(d.Reason))
	}
	if action == "report.signed" {
		for _, r := range d.Reports {
			if r.Changes != "" {
				fmt.Fprintf(out, "   What changed in the report of item %s: %s\n", Clean(r.Mark), Clean(r.Changes))
			}
		}
	}
}

// Incidents is incidents.txt, from the Auditor's signed statement.
func Incidents(s ledger.CaseStatement) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "Incidents and holds of case %s, as the Auditor stated them at %s\n", Clean(s.Case), whenIST(s.Time))
	if len(s.Incidents) == 0 {
		out.WriteString("\nThere is no incident and no hold on record for this case.\n")
	}
	for _, in := range s.Incidents {
		scope := "this case"
		if in.Case == "" {
			scope = "the whole ledger"
		}
		fmt.Fprintf(&out, "\nIncident %d: hold on %s\n", in.Alert, scope)
		fmt.Fprintf(&out, "   Began:            %s\n", whenIST(in.Since))
		released := whenIST(in.Released)
		if in.Ended != "" {
			fmt.Fprintf(&out, "   Ended by itself:  %s, after the lost records were put back and matched. This is not a release.\n",
				whenIST(in.Ended))
			if in.Released == "" {
				released = "not yet: the Auditor and the Lab Manager have not both signed"
			}
		}
		fmt.Fprintf(&out, "   Released:         %s\n", released)
		fmt.Fprintf(&out, "   Database account: %s\n   Session:          %s\n", Clean(in.Account), Clean(in.Session))
		fmt.Fprintf(&out, "   Cause:            %s\n   Restoration:      %s\n", Clean(in.Cause), Clean(in.Restoration))
		for _, d := range in.Differences {
			fmt.Fprintf(&out, "   Difference found: %s", Clean(strings.Join([]string{d.Table, d.What, d.Field}, " ")))
			if d.Block != 0 {
				fmt.Fprintf(&out, ", block %d", d.Block)
			}
			if d.Right != "" || d.Found != "" {
				fmt.Fprintf(&out, "; recorded %q, found %q", d.Right, d.Found)
			}
			out.WriteString("\n")
		}
	}
	return out.Bytes()
}

// Fingerprints is fingerprints.txt: every SHA-256 of a file that a block of the case names.
func Fingerprints(blocks []ledger.Block) ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("SHA-256 fingerprints named in the blocks of the case.\n" +
		"Each line: fingerprint, block number in the case, action, where in the block.\n" +
		"The image of an item (item.imaged, and item.mismatch of the kind image) was never received by this system:\n" +
		"its fingerprint was worked out on the analyst's computer.\n\n")
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("courtpkg: block %d: %w", raw.N, err)
		}
		var data any
		if err := json.Unmarshal(b.Content.Data, &data); err != nil {
			return nil, fmt.Errorf("courtpkg: block %d: %w", raw.N, err)
		}
		prints(&out, fmt.Sprintf("block %d  %s", b.CaseSeq, Clean(b.Content.Action)), "data", data)
	}
	return out.Bytes(), nil
}

// prints writes each text of 64 hex characters found in v.
func prints(out *bytes.Buffer, block, path string, v any) {
	switch v := v.(type) {
	case string:
		if raw, err := hex.DecodeString(v); err == nil && len(raw) == 32 {
			fmt.Fprintf(out, "%s  %s  %s\n", v, block, Clean(path))
		}
	case []any:
		for i, e := range v {
			prints(out, block, fmt.Sprintf("%s[%d]", path, i), e)
		}
	case map[string]any:
		// A file's name, where the block gives one, stands with its fingerprint.
		if name, ok := v["name"].(string); ok && v["sha256"] != nil {
			path += " (" + name + ")"
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			prints(out, block, path+"."+k, v[k])
		}
	}
}

// Readme is README.txt.
func Readme(caseRef string) []byte {
	return fmt.Appendf(nil, `Court package of case %s

This package is a copy of one case from a hash-chained, add-only ledger with an independent auditor.
Every change to it can be found by the check below.

The files
  statement.json, statement.sig    what the Auditor states about the case: the number of its blocks, the
                                   newest block, the root of the case tree and every incident. Signed by
                                   the Auditor.
  checkpoint.json, checkpoint.sig  the Auditor's signed root of the whole ledger. It covers every block here.
  auditor.pem                      the Auditor's public key. Do not trust it from here: compare it with the
                                   fingerprint on paper.
  blocks/                          the blocks of the case, numbered 1, 2, 3 in the case
  receipts/                        the Auditor's signed receipt of each block
  users/                           the blocks that registered the officers who signed
  proofs.json                      for each block, the hashes that lead to the case root and to the ledger root
  certificates/, crls/             the certificates of the signatures and the lists of cancelled certificates
  files/                           the released reports, each named by its SHA-256
  timeline.txt                     the custody timeline
  certificate.txt                  the certificate, pre-filled from the signed records. A draft, to be
                                   completed and signed
  incidents.txt                    the incidents and holds of the case
  fingerprints.txt                 the fingerprints of the files that the blocks name
  README.txt                       this file

How to check it
  Use the program cms-verify, on a computer of your own. It needs no network and no installation.

    cms-verify -auditor <fingerprint of the Auditor's key> -root <fingerprint of the root certificate> <this package>

  Take both fingerprints, and the fingerprint of the program itself, from the paper signed when the system
  was installed. Never take them from this package. Add -crl <file> for a newer list of cancelled
  certificates that you obtained yourself.

  The last line says RESULT: PASSED or RESULT: FAILED. Each FAIL line names the file and what is wrong.
`, Clean(caseRef))
}

// brokenSeal writes what was found on a broken seal and, of an item with one, why the Lab Manager decided as he
// or she did (FR-WF-05). broken gathers the items; nothing is written for a case without one.
func brokenSeal(out *bytes.Buffer, action string, data json.RawMessage, broken map[string]bool) {
	var d struct {
		Receipts []struct {
			Mark string
			Seal struct {
				Intact      *bool
				Note        string
				Photographs []struct{ SHA256 string }
			}
		}
		Reasons []struct{ Mark, Reason string }
	}
	if json.Unmarshal(data, &d) != nil {
		return
	}
	switch action {
	case "items.received":
		for _, r := range d.Receipts {
			if r.Seal.Intact == nil || *r.Seal.Intact {
				continue
			}
			broken[r.Mark] = true
			fmt.Fprintf(out, "   Seal of item %s found broken. Note: %s\n", Clean(r.Mark), Clean(r.Seal.Note))
			for _, p := range r.Seal.Photographs {
				fmt.Fprintf(out, "   Photograph, SHA-256: %s\n", Clean(p.SHA256))
			}
		}
	case "item.seal_accepted", "item.not_examined":
		for _, r := range d.Reasons {
			if broken[r.Mark] {
				fmt.Fprintf(out, "   Reason for item %s: %s\n", Clean(r.Mark), Clean(r.Reason))
			}
		}
	}
}
