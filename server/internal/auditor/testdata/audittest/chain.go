package audittest

// Chain builds a ledger in memory, block after block, as the main server would:
// real users, real signatures, and actions the workflow allows.

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Actor is one officer: the user id, the role and the number of the certificate.
type Actor struct {
	ID   string
	Role auth.Role
	Cert byte
}

// The officers. SA, LM, AU and IO are in the preamble of every chain; the
// others are added with AddUser.
var (
	SA  = Actor{"u-sa", auth.SuperAdmin, 1}
	LM  = Actor{"u-lm", auth.LabManager, 2}
	AU  = Actor{"u-au", auth.Auditor, 3}
	IO  = Actor{"u-io", auth.IO, 30}
	TL  = Actor{"u-tl", auth.TeamLead, 31}
	AN  = Actor{"u-an", auth.Analyst, 32}
	AN2 = Actor{"u-an2", auth.Analyst, 33}
	IO2 = Actor{"u-io2", auth.IO, 34}
)

// Preamble is the number of blocks every chain starts with: the six of the
// installation (Super Admin, Lab Manager, Auditor) and two that add the IO.
const Preamble = 8

// Digests of fixed test files, computed outside Go. PhotoABC and PhotoABCDBC are
// the FIPS 180-2 appendix B.1 and B.2 vectors, FileSHA is B.3 (one million 'a').
// The report digests are `printf '%s' "<text>" | sha256sum`, as in
// workflow/report_test.go. The Auditor never holds any of these files.
const (
	PhotoABC    = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	PhotoABCDBC = "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1"
	FileSHA     = "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0"
	RepSHA1     = "3c692c542f1e1296218c5dca6e4da2352622135df555d89f8a44d1fa6805eb98"
	LogSHA1     = "1757b35c3068c442e8b6081fffb08c5ad575d10a720e59fc77898b34c8bd0683"
	RepSHA2     = "76559c0e1fc977c3e8314a0882ff894fb03c534803fbdc1eb9aee3acb68ddb1f"
	LogSHA2     = "6e6709d0a5afa9b4a2a7a7e9274f8c139d33ef5013d1db1ad6c6ae31ce58ff02"
)

// Chain is the ledger being built.
type Chain struct {
	t      testing.TB
	PKI    *PKI
	Blocks []ledger.Block
	// At is the time of the next block: the signed time of new content and saved_at.
	At    time.Time
	seq   map[string]int64
	fresh int  // users made by Add("")
	staff bool // TL, AN and AN2 are added
}

// NewChain starts a chain with its own PKI and the Preamble blocks.
func NewChain(t testing.TB) *Chain { return NewChainWith(t, NewPKI(t)) }

// NewChainWith is NewChain with a PKI prepared by the test.
func NewChainWith(t testing.TB, p *PKI) *Chain {
	t.Helper()
	c := EmptyChain(t, p)
	// SDS §12: the first blocks register the Super Admin, the Lab Manager and the Auditor.
	p1 := c.Propose(SA, SA, "Super Admin", true)
	p2 := c.Propose(LM, LM, "Lab Manager", true)
	p3 := c.Propose(SA, AU, "Auditor", true)
	c.Confirm(LM, p3)
	c.Confirm(AU, p1)
	c.Confirm(AU, p2)
	c.AddUser(IO)
	return c
}

// EmptyChain has no block.
func EmptyChain(t testing.TB, p *PKI) *Chain {
	return &Chain{t: t, PKI: p, At: Time, seq: map[string]int64{}}
}

// Content is the canonical content of one action, signed time At.
func (c *Chain) Content(a Actor, caseRef, action string, data map[string]any) []byte {
	c.t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		c.t.Fatal(err)
	}
	raw, err := ledger.Content{
		Action: action, Actor: a.ID, Case: caseRef, Data: data, ID: id, Role: string(a.Role), Time: c.At,
	}.Bytes()
	if err != nil {
		c.t.Fatal(err)
	}
	return raw
}

// DSC is an action signed by its actor, then by each further signer.
func (c *Chain) DSC(a Actor, caseRef, action string, data map[string]any, more ...Actor) ledger.Signed {
	c.t.Helper()
	content := c.Content(a, caseRef, action, data)
	s := ledger.Signed{Content: content}
	for _, by := range append([]Actor{a}, more...) {
		s.Signatures = append(s.Signatures, c.PKI.Sign(by.Cert, by.ID, content))
	}
	return s
}

// Session is a session block: a sign-in record number instead of a signature.
func (c *Chain) Session(a Actor, caseRef, action string, data map[string]any) ledger.Signed {
	c.t.Helper()
	return ledger.Signed{Content: c.Content(a, caseRef, action, data), Session: 7}
}

// Next is the envelope that s would have as the next block, saved at At.
func (c *Chain) Next(s ledger.Signed) ledger.Envelope {
	c.t.Helper()
	caseRef, _, err := ledger.ReadContent(s.Content)
	if err != nil {
		c.t.Fatal(err)
	}
	e := ledger.Envelope{
		N: int64(len(c.Blocks)) + 1, Content: s.Content, SavedAt: c.At,
		Signatures: s.Signatures, Session: s.Session,
	}
	if len(c.Blocks) > 0 {
		e.Prev = c.Blocks[len(c.Blocks)-1].Code
	}
	if caseRef != "" {
		e.CaseSeq = c.seq[caseRef] + 1
	}
	return e
}

// Block turns an envelope into a block without adding it to the chain.
func (c *Chain) Block(e ledger.Envelope) ledger.Block {
	c.t.Helper()
	b, err := ledger.NewBlock(e)
	if err != nil {
		c.t.Fatal(err)
	}
	return b
}

// Make is the next block holding s; it is not added to the chain.
func (c *Chain) Make(s ledger.Signed) ledger.Block {
	c.t.Helper()
	return c.Block(c.Next(s))
}

// Push adds s as the next block and returns it.
func (c *Chain) Push(s ledger.Signed) ledger.Block {
	c.t.Helper()
	b := c.Make(s)
	c.Blocks = append(c.Blocks, b)
	if b.CaseRef != "" {
		c.seq[b.CaseRef]++
	}
	return b
}

func idOf(t testing.TB, content []byte) string {
	t.Helper()
	var v struct{ ID string }
	if err := json.Unmarshal(content, &v); err != nil {
		t.Fatal(err)
	}
	return v.ID
}

// UserData is the data of user.proposed for the officer.
func (c *Chain) UserData(a Actor, name string, active bool) map[string]any {
	c.t.Helper()
	return map[string]any{"user_id": a.ID, "name": name, "role": string(a.Role), "cert_sha256": c.PKI.certHex(a.Cert), "active": active}
}

// Propose adds a user.proposed block and returns the proposal's one-time ID.
func (c *Chain) Propose(by, about Actor, name string, active bool) string {
	c.t.Helper()
	s := c.DSC(by, "", "user.proposed", c.UserData(about, name, active))
	c.Push(s)
	return idOf(c.t, s.Content)
}

// Confirmation is a signed user.confirmed of the proposal, not added to the chain.
func (c *Chain) Confirmation(by Actor, proposal string) ledger.Signed {
	c.t.Helper()
	return c.DSC(by, "", "user.confirmed", map[string]any{"proposal": proposal})
}

// Confirm adds a user.confirmed block.
func (c *Chain) Confirm(by Actor, proposal string) ledger.Block {
	c.t.Helper()
	return c.Push(c.Confirmation(by, proposal))
}

// AddUser adds the two blocks that make a new officer: the Super Admin proposes,
// the Lab Manager confirms.
func (c *Chain) AddUser(a Actor) {
	c.t.Helper()
	c.Confirm(LM, c.Propose(SA, a, a.ID, true))
}

// nextSigned is the action Add and Envelope use: for no case, the proposal of
// one more analyst; for a new case its registration, then comments by the IO.
func (c *Chain) nextSigned(caseRef, note string) ledger.Signed {
	c.t.Helper()
	switch {
	case caseRef == "":
		c.fresh++
		a := Actor{fmt.Sprintf("u-new%d", c.fresh), auth.Analyst, byte(100 + c.fresh)}
		return c.DSC(SA, "", "user.proposed", c.UserData(a, note, true))
	case c.seq[caseRef] == 0:
		return c.DSC(IO, caseRef, "case.registered", RegData())
	}
	return c.Session(IO, caseRef, "comment.added", map[string]any{"text": note})
}

// Envelope returns the envelope that Add would give the chain next, with note as
// the comment or name in it (a registration has no note).
func (c *Chain) Envelope(caseRef, note string) ledger.Envelope {
	c.t.Helper()
	return c.Next(c.nextSigned(caseRef, note))
}

// Add appends the next block for the case ("" for none) and returns it.
func (c *Chain) Add(caseRef string) ledger.Block {
	c.t.Helper()
	return c.Push(c.nextSigned(caseRef, "n"))
}

func hash(h string) map[string]any { return map[string]any{"alg": "SHA-256", "sha256": h} }

// Condition is the condition of an item with one photograph.
func Condition(photo string) map[string]any {
	return map[string]any{"power": "off", "isolation": "shielded_bag", "battery": int64(40),
		"sim_present": true, "card_present": false, "photographs": []any{hash(photo)}}
}

// RegData is a registration with two items: M-1 a mobile and M-2 an uploaded file.
func RegData() map[string]any {
	item := func(mark, typ string) map[string]any {
		return map[string]any{
			"mark": mark, "type": typ, "seal_no": "S-1001",
			"seized_at": "2026-12-10T09:30:00+05:30", "seized_place": "Residence", "seized_by": "SI R. Kumar",
			"make": "Acme", "model": "X1", "serial_no": "SN-1",
			"type_fields": map[string]any{}, "condition_seized": Condition(PhotoABC), "lock_held": false,
		}
	}
	mobile := item("M-1", "mobile")
	mobile["imei"] = "490154203237518"
	doc := func(kind, name, sha string) map[string]any {
		return map[string]any{"kind": kind, "name": name, "sha256": sha, "alg": "SHA-256"}
	}
	evidence := doc("other", "Evidence files.bin", FileSHA)
	evidence["mark"] = "M-2"
	return map[string]any{
		"case": map[string]any{
			"registered_on": "2026-12-10", "unit": "Cyber Crime Unit", "offence": "Cheating by personation",
			"exam_required": "Extract chats and call records", "fir": map[string]any{"no": "123/2026", "date": "2026-12-01"},
			"police_station": "Central PS", "sections": []any{"BNS 318"}, "court": "CJM Court, Lucknow",
			"pending_before_2024_07_01": false, "due_date": "2026-12-30", "due_reason": "Court hearing",
			"priority_requested": "urgent", "priority_reason": "Suspect is in custody",
		},
		"documents": []any{doc("request_letter", "Request letter.pdf", PhotoABC), doc("seizure_list", "Seizure list.pdf", PhotoABCDBC), evidence},
		"items":     []any{mobile, item("M-2", "digital_files")},
	}
}

// AcceptData is the data of case.accepted for the case of RegData.
func AcceptData() map[string]any {
	person := map[string]any{"name": "SI Ravi Kumar"}
	return map[string]any{
		"items": []any{
			map[string]any{"mark": "M-1", "condition_arrived": Condition(PhotoABC)},
			map[string]any{"mark": "M-2", "condition_arrived": Condition(PhotoABCDBC)},
		},
		"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
		"handed_over_by": person, "received_by": map[string]any{"name": "Dr. Meera Nair"}, "priority": "urgent",
	}
}

// ReleaseData names the latest report of each item: the data of review.approved,
// report.released and report.downloaded.
func ReleaseData() map[string]any {
	return map[string]any{"items": []any{
		map[string]any{"mark": "M-1", "report": hash(RepSHA1)},
		map[string]any{"mark": "M-2", "report": hash(RepSHA2)},
	}}
}

// The stages of a case, in order, for Case.
const (
	Registered = iota
	Accepted
	Assigned
	Reported    // both items reported: technical review
	FinalReview // approved by the Team Lead
	Released
)

// Case takes a new case (RegData) to the stage given, adding TL, AN and AN2
// first when the stage needs them.
func (c *Chain) Case(ref string, stage int) {
	c.t.Helper()
	if stage >= Assigned {
		c.addStaff()
	}
	c.Push(c.DSC(IO, ref, "case.registered", RegData()))
	if stage >= Accepted {
		c.Push(c.DSC(LM, ref, "case.accepted", AcceptData()))
	}
	if stage >= Assigned {
		c.Push(c.DSC(TL, ref, "items.assigned", map[string]any{"items": []any{"M-1", "M-2"}, "assignments": []any{
			map[string]any{"mark": "M-1", "analyst": AN.ID}, map[string]any{"mark": "M-2", "analyst": AN2.ID}}}))
	}
	if stage >= Reported {
		c.work(ref)
	}
	if stage >= FinalReview {
		c.Push(c.DSC(TL, ref, "review.approved", ReleaseData()))
	}
	if stage >= Released {
		c.Push(c.DSC(LM, ref, "report.released", ReleaseData()))
	}
}

// addStaff adds TL, AN and AN2 once.
func (c *Chain) addStaff() {
	c.t.Helper()
	if !c.staff {
		c.staff = true
		c.AddUser(TL)
		c.AddUser(AN)
		c.AddUser(AN2)
	}
}

// work receives, images and reports both items.
func (c *Chain) work(ref string) {
	c.t.Helper()
	seal := map[string]any{"intact": true, "seen": "S-1001", "registered": "S-1001"}
	by := map[string]any{"name": "SI Ravi Kumar"}
	c.Push(c.DSC(AN, ref, "items.received", map[string]any{"items": []any{"M-1"}, "handed_over_by": by,
		"receipts": []any{map[string]any{"mark": "M-1", "seal": seal}}}))
	c.Push(c.DSC(AN, ref, "item.imaged", map[string]any{"items": []any{"M-1"}, "imaged": hash(PhotoABC), "verified": hash(PhotoABC)}))
	c.Push(c.DSC(AN2, ref, "items.received", map[string]any{"items": []any{"M-2"}, "upload": true, "handed_over_by": by,
		"receipts": []any{map[string]any{"mark": "M-2", "seal": seal,
			"fingerprint": map[string]any{"computed": hash(FileSHA), "registered": hash(FileSHA)}}}}))
	for _, r := range []struct {
		a              Actor
		mark, rep, log string
	}{{AN, "M-1", RepSHA1, LogSHA1}, {AN2, "M-2", RepSHA2, LogSHA2}} {
		c.Push(c.DSC(r.a, ref, "report.signed", map[string]any{"items": []any{r.mark}, "reports": []any{map[string]any{
			"mark": r.mark, "report": hash(r.rep), "log": hash(r.log), "tool": "Autopsy", "tool_version": "4.21.0"}}}))
	}
}
