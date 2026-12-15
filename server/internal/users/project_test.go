package users_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// chain builds ledger blocks in order, without a database. Project does not
// check the hash links, so Prev stays zero.
type chain struct {
	t      *testing.T
	blocks []ledger.Block
	// proposals holds the one-time ID of every proposal made with propose, in order.
	proposals []string
}

func (c *chain) lastID() string { return c.blocks[len(c.blocks)-1].ActionID }

func (c *chain) lastProposalID() string { return c.proposals[len(c.proposals)-1] }

func (c *chain) add(s ledger.Signed) ledger.Block {
	c.t.Helper()
	b, err := ledger.NewBlock(ledger.Envelope{
		N: int64(len(c.blocks) + 1), Content: s.Content, SavedAt: t0,
		Signatures: s.Signatures, Session: s.Session,
	})
	if err != nil {
		c.t.Fatal(err)
	}
	c.blocks = append(c.blocks, b)
	return b
}

func (c *chain) raw(action string, a actor, data map[string]any) (ledger.Block, string) {
	c.t.Helper()
	s, id := mk(c.t, action, a, data)
	return c.add(s), id
}

func (c *chain) propose(a actor, r rec) string {
	c.t.Helper()
	_, id := c.raw("user.proposed", a, r.data())
	c.proposals = append(c.proposals, id)
	return id
}

func (c *chain) confirm(a actor, proposal string) int64 {
	c.t.Helper()
	b, _ := c.raw("user.confirmed", a, confirmData(proposal))
	return b.N
}

func (c *chain) change(p, cf actor, r rec) int64 { return c.confirm(cf, c.propose(p, r)) }

// install is the same installation sequence as env.install: blocks 1-6.
func (c *chain) install() {
	c.t.Helper()
	p1 := c.propose(bootLM, rec{"u-sa", "Super Admin", auth.SuperAdmin, 1, true})
	p2 := c.propose(bootSA, rec{"u-lm", "Lab Manager", auth.LabManager, 2, true})
	p3 := c.propose(bootSA, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(bootLM, p3)
	c.confirm(au, p1)
	c.confirm(au, p2)
}

func (c *chain) project() ([]users.User, error) { return users.Project(c.blocks) }

func (c *chain) mustProject() []users.User {
	c.t.Helper()
	u, err := c.project()
	if err != nil {
		c.t.Fatal(err)
	}
	return u
}

func ids(us []users.User) []string {
	var out []string
	for _, u := range us {
		out = append(out, u.UserID)
	}
	return out
}

func byID(t *testing.T, us []users.User, id string) users.User {
	t.Helper()
	for _, u := range us {
		if u.UserID == id {
			return u
		}
	}
	t.Fatalf("user %s not in projection %v", id, ids(us))
	return users.User{}
}

func TestProject_EmptyLedgerGivesNoUsers_FR_LED_04(t *testing.T) {
	us, err := users.Project(nil)
	if err != nil || len(us) != 0 {
		t.Fatalf("got %v, %v", us, err)
	}
}

func TestProject_InstallationBuildsThreeUsers_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	us := c.mustProject()
	if !reflect.DeepEqual(ids(us), []string{"u-au", "u-lm", "u-sa"}) {
		t.Fatalf("users %v, want sorted by UserID", ids(us))
	}
	want := users.User{UserID: "u-sa", Name: "Super Admin", Role: auth.SuperAdmin, CertSHA256: certOf(1), Active: true, LastBlock: 5}
	if got := byID(t, us, "u-sa"); got != want {
		t.Fatalf("u-sa = %+v, want %+v", got, want)
	}
	if byID(t, us, "u-au").LastBlock != 4 || byID(t, us, "u-lm").LastBlock != 6 {
		t.Fatal("LastBlock must be the number of the confirming block")
	}
}

func TestProject_ProposalAloneChangesNothing_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	before := c.mustProject()
	c.propose(sa, analyst)
	if after := c.mustProject(); !reflect.DeepEqual(before, after) {
		t.Fatalf("projection changed on a proposal alone: %v", after)
	}
}

func TestProject_IgnoresOtherBlocks_FR_LED_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	before := c.mustProject()
	s, _ := mk(t, "evidence.add", sa, map[string]any{})
	c.add(s)
	if after := c.mustProject(); !reflect.DeepEqual(before, after) {
		t.Fatal("a non-user block changed the projection")
	}
}

func TestProject_IsPure_FR_LED_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	c.change(sa, lm, analyst)
	if a, b := c.mustProject(), c.mustProject(); !reflect.DeepEqual(a, b) {
		t.Fatal("same blocks gave different users")
	}
}

func TestProject_ChangesApplyInOrder_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	c.change(sa, lm, analyst)
	c.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 10, true}) // role change
	c.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 99, true}) // certificate change
	last := c.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 99, false})
	u := byID(t, c.mustProject(), "u-an")
	want := users.User{UserID: "u-an", Name: "Analyst One", Role: auth.TeamLead, CertSHA256: certOf(99), Active: false, LastBlock: last}
	if u != want {
		t.Fatalf("u-an = %+v, want %+v (inactive users stay in the projection)", u, want)
	}
}

func TestProject_LabManagerAccountConfirmedByAuditor_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	c.change(sa, au, rec{"u-lm", "Lab Manager Renamed", auth.LabManager, 2, true})
	if byID(t, c.mustProject(), "u-lm").Name != "Lab Manager Renamed" {
		t.Fatal("change not applied")
	}
}

func TestProject_PromotionToLabManagerConfirmedByAuditor_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	c.change(sa, lm, analyst)
	c.change(sa, au, rec{"u-an", "Analyst One", auth.LabManager, 10, true})
	if byID(t, c.mustProject(), "u-an").Role != auth.LabManager {
		t.Fatal("change not applied")
	}
}

func TestProject_SuperAdminRecordProposedByLabManager_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install()
	c.change(lm, au, rec{"u-sa", "Super Admin Renamed", auth.SuperAdmin, 1, true})
	if byID(t, c.mustProject(), "u-sa").Name != "Super Admin Renamed" {
		t.Fatal("change not applied")
	}
}

// FR-ADM-04: every case below is accepted up to the last step, and the last step is refused.
func TestProject_Refusals_FR_ADM_04(t *testing.T) {
	cases := []struct {
		name  string
		setup func(c *chain)
		bad   func(c *chain)
	}{
		{"proposer is a lab manager, target is an ordinary user", nil,
			func(c *chain) { c.propose(lm, analyst) }},
		{"proposer is an auditor", nil,
			func(c *chain) { c.propose(au, analyst) }},
		{"super admin proposes a change to a super admin record", nil,
			func(c *chain) { c.propose(sa, rec{"u-sa", "Renamed", auth.SuperAdmin, 1, true}) }},
		{"super admin proposes making someone super admin",
			func(c *chain) { c.change(sa, lm, analyst) },
			func(c *chain) { c.propose(sa, rec{"u-an", "Analyst One", auth.SuperAdmin, 10, true}) }},
		{"super admin proposes demoting a super admin", nil,
			func(c *chain) { c.propose(sa, rec{"u-sa", "Super Admin", auth.Analyst, 1, true}) }},
		{"lab manager proposes a change to a lab manager account (target is not super admin)", nil,
			func(c *chain) { c.propose(lm, rec{"u-lm", "Lab Manager", auth.LabManager, 2, false}) }},
		{"confirmer is an auditor for an ordinary user",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) { c.confirm(au, c.lastID()) }},
		{"confirmer is the super admin",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) { c.confirm(sa, c.lastID()) }},
		{"lab manager confirms a change to the lab manager account",
			func(c *chain) { c.propose(sa, rec{"u-lm", "Renamed", auth.LabManager, 2, true}) },
			func(c *chain) { c.confirm(lm, c.lastID()) }},
		{"lab manager confirms a promotion to lab manager",
			func(c *chain) {
				c.change(sa, lm, analyst)
				c.propose(sa, rec{"u-an", "Analyst One", auth.LabManager, 10, true})
			},
			func(c *chain) { c.confirm(lm, c.lastID()) }},
		{"lab manager confirms a change to a super admin record",
			func(c *chain) { c.propose(lm, rec{"u-sa", "Renamed", auth.SuperAdmin, 1, true}) },
			func(c *chain) { c.confirm(lm, c.lastID()) }},
		{"confirmation names no proposal", nil,
			func(c *chain) { c.confirm(lm, "00000000000000000000000000000000") }},
		{"confirmation names a block that is not a proposal",
			func(c *chain) { c.change(sa, lm, analyst) },
			func(c *chain) { c.confirm(lm, c.lastID()) }},
		{"proposal confirmed twice",
			func(c *chain) { c.confirm(lm, c.propose(sa, analyst)) },
			func(c *chain) { c.confirm(lm, c.lastProposalID()) }},
		{"stale proposal: the user changed after it was made",
			func(c *chain) {
				c.change(sa, lm, analyst)
				c.propose(sa, rec{"u-an", "Analyst One", auth.Analyst, 10, false}) // proposals[4], left open
				c.change(sa, lm, rec{"u-an", "Analyst One", auth.TeamLead, 10, true})
			},
			func(c *chain) { c.confirm(lm, c.proposals[4]) }},
		{"stale proposal: two proposals to add the same user",
			func(c *chain) {
				c.propose(sa, analyst)
				c.propose(sa, rec{"u-an", "Other Name", auth.Analyst, 11, true})
				c.confirm(lm, c.lastID())
			},
			func(c *chain) { c.confirm(lm, c.proposals[3]) }},
		{"inactive user proposes",
			func(c *chain) {
				c.change(lm, au, rec{"u-sa2", "Second", auth.SuperAdmin, 4, true})
				c.change(lm, au, rec{"u-sa2", "Second", auth.SuperAdmin, 4, false})
			},
			func(c *chain) { c.propose(actor{"u-sa2", auth.SuperAdmin}, analyst) }},
		{"proposer is not a known user once users exist", nil,
			func(c *chain) { c.propose(actor{"ghost", auth.SuperAdmin}, analyst) }},
		{"installation actor is refused once a user is active", nil,
			func(c *chain) { c.propose(bootSA, analyst) }},
		{"proposer claims a role the record does not have", nil,
			func(c *chain) { c.propose(actor{"u-lm", auth.SuperAdmin}, analyst) }},
		{"confirmer claims a role the record does not have",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) { c.confirm(actor{"u-au", auth.LabManager}, c.lastID()) }},
		{"confirmer is not a known user once users exist",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) { c.confirm(actor{"ghost", auth.LabManager}, c.lastID()) }},
		{"session proposal", nil, func(c *chain) {
			s, _ := mk(c.t, "user.proposed", sa, analyst.data())
			s.Signatures, s.Session = nil, 3
			c.add(s)
		}},
		{"session confirmation",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) {
				s, _ := mk(c.t, "user.confirmed", lm, confirmData(c.lastID()))
				s.Signatures, s.Session = nil, 3
				c.add(s)
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &chain{t: t}
			c.install()
			if tc.setup != nil {
				tc.setup(c)
			}
			c.mustProject() // everything before the last step is accepted
			tc.bad(c)
			if _, err := c.project(); !errors.Is(err, users.ErrRefused) {
				t.Fatalf("want ErrRefused, got %v", err)
			}
		})
	}
}

// Installation: actors are not checked against the table while no user is active (D-9).
func TestProject_SameActorRefusedDuringInstallation_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	p := c.propose(actor{"boot-x", auth.SuperAdmin}, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.mustProject()
	c.confirm(actor{"boot-x", auth.LabManager}, p) // right role, same person
	if _, err := c.project(); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
}

func TestProject_InstallationActorsNotInTable_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.install() // boot-sa, boot-lm are in no table; this must be accepted
	if len(c.mustProject()) != 3 {
		t.Fatal("installation failed")
	}
}

func TestProject_InstallationStillChecksRoles_FR_ADM_04(t *testing.T) {
	c := &chain{t: t}
	c.propose(actor{"boot-an", auth.Analyst}, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	if _, err := c.project(); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
}

// FR-ADM-04 / SDS 10.3: the data of both actions is exact.
func TestProject_InvalidProposalData_FR_ADM_04(t *testing.T) {
	good := analyst.data
	with := func(f func(d map[string]any)) map[string]any {
		d := good()
		f(d)
		return d
	}
	cases := map[string]map[string]any{
		"missing user_id":     with(func(d map[string]any) { delete(d, "user_id") }),
		"missing name":        with(func(d map[string]any) { delete(d, "name") }),
		"missing role":        with(func(d map[string]any) { delete(d, "role") }),
		"missing cert_sha256": with(func(d map[string]any) { delete(d, "cert_sha256") }),
		"missing active":      with(func(d map[string]any) { delete(d, "active") }),
		"extra key":           with(func(d map[string]any) { d["note"] = "x" }),
		"unknown role":        with(func(d map[string]any) { d["role"] = "root" }),
		"role in capitals":    with(func(d map[string]any) { d["role"] = "Analyst" }),
		"cert in capitals": with(func(d map[string]any) {
			d["cert_sha256"] = "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789"
		}),
		"cert too short":         with(func(d map[string]any) { d["cert_sha256"] = "abcd" }),
		"cert not hex":           with(func(d map[string]any) { d["cert_sha256"] = "zz" + hexOf(certOf(10))[2:] }),
		"cert too long":          with(func(d map[string]any) { d["cert_sha256"] = hexOf(certOf(10)) + "00" }),
		"empty name":             with(func(d map[string]any) { d["name"] = "" }),
		"empty user_id":          with(func(d map[string]any) { d["user_id"] = "" }),
		"active is text":         with(func(d map[string]any) { d["active"] = "true" }),
		"name is a number":       with(func(d map[string]any) { d["name"] = int64(5) }),
		"no data at all":         {},
		"data of a confirmation": confirmData("00000000000000000000000000000000"),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			c := &chain{t: t}
			c.install()
			c.mustProject()
			c.raw("user.proposed", sa, data)
			if _, err := c.project(); !errors.Is(err, users.ErrRefused) {
				t.Fatalf("want ErrRefused, got %v", err)
			}
		})
	}
}

func TestProject_InvalidConfirmationData_FR_ADM_04(t *testing.T) {
	cases := map[string]func(proposal string) map[string]any{
		"missing proposal":                func(string) map[string]any { return map[string]any{} },
		"extra key":                       func(p string) map[string]any { return map[string]any{"proposal": p, "x": "y"} },
		"proposal not text":               func(string) map[string]any { return map[string]any{"proposal": int64(3)} },
		"proposal empty":                  func(string) map[string]any { return map[string]any{"proposal": ""} },
		"proposal data in a confirmation": func(string) map[string]any { return analyst.data() },
	}
	for name, mkData := range cases {
		t.Run(name, func(t *testing.T) {
			c := &chain{t: t}
			c.install()
			p := c.propose(sa, analyst)
			c.mustProject()
			c.raw("user.confirmed", lm, mkData(p))
			if _, err := c.project(); !errors.Is(err, users.ErrRefused) {
				t.Fatalf("want ErrRefused, got %v", err)
			}
		})
	}
}
