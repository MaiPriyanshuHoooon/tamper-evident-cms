package users_test

import (
	"encoding/json"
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
	e := ledger.Envelope{
		N: int64(len(c.blocks) + 1), Content: s.Content, SavedAt: t0,
		Signatures: s.Signatures, Session: s.Session,
	}
	// A block whose content names a case carries case_seq (ledger rule), so
	// a case-carrying user block (B2) reaches Project as the ledger would hold it.
	var probe struct {
		Case string `json:"case"`
	}
	if err := json.Unmarshal(s.Content, &probe); err != nil {
		c.t.Fatal(err)
	}
	if probe.Case != "" {
		e.CaseSeq = 1
	}
	b, err := ledger.NewBlock(e)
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

// install is the same installation sequence as env.install: blocks 1-6 (installation ends at block 6, when all three roles are active).
func (c *chain) install() {
	c.t.Helper()
	p1 := c.propose(sa, selfRec(sa, "Super Admin"))
	p2 := c.propose(lm, selfRec(lm, "Lab Manager"))
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(lm, p3)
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
			func(c *chain) { c.propose(actor{"u-sa2", auth.SuperAdmin, 4}, analyst) }},
		{"proposer is not a known user once users exist", nil,
			func(c *chain) { c.propose(actor{"ghost", auth.SuperAdmin, 50}, analyst) }},
		{"installation actor is refused once a user is active", nil,
			func(c *chain) { c.propose(actor{"boot-sa", auth.SuperAdmin, 51}, analyst) }},
		{"proposer claims a role the record does not have", nil,
			func(c *chain) { c.propose(actor{"u-lm", auth.SuperAdmin, 2}, analyst) }},
		{"confirmer claims a role the record does not have",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) { c.confirm(actor{"u-au", auth.LabManager, 3}, c.lastID()) }},
		{"confirmer is not a known user once users exist",
			func(c *chain) { c.propose(sa, analyst) },
			func(c *chain) { c.confirm(actor{"ghost", auth.LabManager, 50}, c.lastID()) }},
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

func refused(t *testing.T, c *chain) {
	t.Helper()
	if _, err := c.project(); !errors.Is(err, users.ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
}

func unknown(id string, role auth.Role, cert byte) actor { return actor{id, role, cert} }

// ---------- B1: signatures bind the block to the registered certificate ----------

func TestProject_SignatureByMustBeActor_B1(t *testing.T) {
	c := &chain{t: t}
	c.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures[0].By = "u-au"
	c.add(s)
	refused(t, c)
}

func TestProject_ExactlyOneSignature_B1(t *testing.T) {
	c := &chain{t: t}
	c.install()
	s, _ := mk(t, "user.proposed", sa, analyst.data())
	s.Signatures = append(s.Signatures, s.Signatures[0])
	c.add(s)
	refused(t, c)
}

func TestProject_CertificateNotTheRegisteredOne_B1(t *testing.T) {
	c := &chain{t: t}
	c.install()
	// A genuine signature by officer certificate 50, filed under u-sa.
	s, _ := mk(t, "user.proposed", actor{"u-sa", auth.SuperAdmin, 50}, analyst.data())
	c.add(s)
	refused(t, c)
}

func TestProject_BadCertificateEncodingRefused_B1(t *testing.T) {
	for name, certs := range map[string][]string{"none": nil, "not base64": {"%%%"}} {
		t.Run(name, func(t *testing.T) {
			c := &chain{t: t}
			c.install()
			s, _ := mk(t, "user.proposed", sa, analyst.data())
			s.Signatures[0].Certs = certs
			c.add(s)
			refused(t, c)
		})
	}
}

// One person holding certificate 2 (the Lab Manager's) signs the Auditor's step too.
func TestProject_OnePersonTwoNamesAfterInstallation_B1(t *testing.T) {
	c := &chain{t: t}
	c.install()
	p := c.propose(sa, analyst)
	c.mustProject()
	s, _ := mk(t, "user.confirmed", actor{"u-lm", auth.LabManager, 2}, confirmData(p))
	c.add(s)
	c.mustProject() // the Lab Manager's own step is fine
	p2 := c.propose(sa, rec{"u-lm", "Renamed", auth.LabManager, 2, true})
	s, _ = mk(t, "user.confirmed", actor{"u-au", auth.Auditor, 2}, confirmData(p2)) // same person as u-lm
	c.add(s)
	refused(t, c)
}

// During installation one person with one certificate cannot register two accounts.
func TestProject_OneCertificateTwoAccountsInInstallation_B1(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.mustProject()
	c.propose(actor{"u-lm", auth.LabManager, 1}, rec{"u-lm", "Lab Manager", auth.LabManager, 1, true})
	refused(t, c)
}

func TestProject_CertificateOfAnotherUserRefusedAfterInstallation_B1(t *testing.T) {
	c := &chain{t: t}
	c.install()
	c.propose(sa, rec{"u-an", "Analyst One", auth.Analyst, 2, true}) // certificate 2 is u-lm's
	refused(t, c)
}

// ---------- B2: user blocks belong to no case ----------

func TestProject_UserBlockWithCaseRefused_B2(t *testing.T) {
	c := &chain{t: t}
	c.install()
	s, _ := mkContent(t, sa, ledger.Content{Action: "user.proposed", Actor: "u-sa", Case: "CASE-1",
		Data: analyst.data(), Role: "super_admin", Time: t0})
	c.add(s)
	refused(t, c)
}

// ---------- D-9 tightened, N4: installation ----------

func TestProject_InstallationActorMustBeNamed_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(unknown("ghost", auth.SuperAdmin, 50), rec{"u-au", "Auditor", auth.Auditor, 3, true})
	refused(t, c)
}

func TestProject_InstallationActorNamedWithOtherRole_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.mustProject()
	c.propose(actor{"u-sa", auth.LabManager, 1}, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	refused(t, c)
}

func TestProject_InstallationSelfProposalMustUseOwnCertificate_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(actor{"u-sa", auth.SuperAdmin, 9}, selfRec(sa, "Super Admin")) // names cert 1, signed with 9
	refused(t, c)
}

func TestProject_InstallationNonSelfProposalKeepsRoleRule_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(lm, selfRec(lm, "Lab Manager")) // self-proposal: no proposer role rule
	c.mustProject()
	c.propose(lm, rec{"u-au", "Auditor", auth.Auditor, 3, true}) // a Lab Manager may not propose an Auditor
	refused(t, c)
}

// S1a: during installation only super_admin and lab_manager may propose their own record.
func TestProject_InstallationSelfProposalOnlyForSuperAdminAndLabManager_S1a(t *testing.T) {
	for _, r := range []auth.Role{auth.Analyst, auth.Auditor, auth.TeamLead} {
		t.Run(string(r), func(t *testing.T) {
			c := &chain{t: t}
			x := actor{"u-x", r, 10}
			c.propose(x, selfRec(x, "X"))
			refused(t, c)
		})
	}
	t.Run("ghost analyst after a Super Admin was named", func(t *testing.T) {
		c := &chain{t: t}
		c.propose(sa, selfRec(sa, "Super Admin"))
		c.mustProject()
		an := actor{"ghost", auth.Analyst, 50}
		c.propose(an, selfRec(an, "Ghost"))
		refused(t, c)
	})
	for _, a := range []actor{sa, lm} {
		t.Run("allowed for "+string(a.Role), func(t *testing.T) {
			c := &chain{t: t}
			c.propose(a, selfRec(a, "Officer"))
			c.mustProject()
		})
	}
}

func TestProject_InstallationConfirmerMustBeNamed_D9(t *testing.T) {
	c := &chain{t: t}
	p := c.propose(sa, selfRec(sa, "Super Admin"))
	c.mustProject()
	_ = p
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(unknown("ghost", auth.LabManager, 50), p3)
	refused(t, c)
}

func TestProject_InstallationConfirmerCertificateMustMatch_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.propose(lm, selfRec(lm, "Lab Manager"))
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.mustProject()
	c.confirm(actor{"u-lm", auth.LabManager, 9}, p3)
	refused(t, c)
}

func TestProject_InstallationNameUsedOnce_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.mustProject()
	c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.mustProject()
	// the same name proposed again, as another role: one person could then be both
	c.propose(sa, rec{"u-sa", "Super Admin", auth.LabManager, 1, true})
	refused(t, c)
}

// installation until the Auditor is active (blocks 1-4): u-sa and u-lm are named only.
func installUntilAuditor(t *testing.T) *chain {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.propose(lm, selfRec(lm, "Lab Manager"))
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(lm, p3)
	c.mustProject()
	return c
}

// Installation lasts until a super_admin, a lab_manager and an auditor are all active.
func TestProject_InstallationLastsUntilThreeRolesActive_D9(t *testing.T) {
	t.Run("an active Auditor alone does not end it", func(t *testing.T) {
		c := installUntilAuditor(t)
		c.propose(sa, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true}) // u-sa is only named, and may still act
		x := actor{"u-x", auth.SuperAdmin, 7}
		c.propose(x, selfRec(x, "X")) // a new self-proposal is still allowed
		c.mustProject()
	})
	t.Run("Super Admin and Auditor active, Lab Manager only named", func(t *testing.T) {
		c := installUntilAuditor(t)
		c.confirm(au, c.proposals[0]) // u-sa active
		x := actor{"u-x", auth.SuperAdmin, 7}
		c.propose(x, selfRec(x, "X"))
		c.mustProject()
	})
	t.Run("all three active ends it", func(t *testing.T) {
		c := &chain{t: t}
		c.install()
		c.mustProject()
		x := actor{"u-x", auth.SuperAdmin, 7}
		c.propose(x, selfRec(x, "X"))
		refused(t, c)
	})
}

// An inactive confirmed record does not count: installation is not over.
func TestProject_InactiveAuditorDoesNotEndInstallation_D9(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.propose(lm, selfRec(lm, "Lab Manager"))
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, false})
	c.confirm(lm, p3)
	c.mustProject()
	c.propose(sa, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true}) // sa is still named, installation still on
	c.mustProject()
}

// S1b: an installation-era proposal whose proposer never became active cannot be confirmed afterwards.
func TestProject_InstallationProposalOfNeverActiveProposerRefused_S1b(t *testing.T) {
	c := &chain{t: t}
	sa2 := actor{"u-sa2", auth.SuperAdmin, 4}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.propose(lm, selfRec(lm, "Lab Manager"))
	c.propose(sa2, selfRec(sa2, "Second Super Admin"))                        // named, never confirmed
	p := c.propose(sa2, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true}) // installation proposal by a proposer who never becomes active
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(lm, p3)
	c.confirm(au, c.proposals[0])
	c.confirm(au, c.proposals[1]) // installation ends: u-sa, u-lm, u-au active
	c.mustProject()
	c.confirm(lm, p)
	refused(t, c)
}

// The bootstrap proposals made by the actors who do become active are still confirmable.
func TestProject_InstallationProposalOfActiveProposerConfirmedAfterwards_S1b(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.propose(lm, selfRec(lm, "Lab Manager"))
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	pAn := c.propose(sa, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true}) // made during installation
	c.confirm(lm, p3)
	c.confirm(au, c.proposals[0])
	c.confirm(au, c.proposals[1])
	c.confirm(lm, pAn) // after installation; u-sa is active and still a Super Admin
	if byID(t, c.mustProject(), "u-x2").Role != auth.Auditor {
		t.Fatal("change not applied")
	}
}

// ---------- S8: the proposer must still hold a valid proposer role at confirmation ----------

func TestProject_DemotedSuperAdminProposalRefused_S8(t *testing.T) {
	c := &chain{t: t}
	c.install()
	p := c.propose(sa, analyst)                                         // open proposal
	c.change(lm, au, rec{"u-sa", "Super Admin", auth.Analyst, 1, true}) // u-sa demoted, still active
	c.mustProject()
	c.confirm(lm, p)
	refused(t, c)
}

func TestProject_DemotedLabManagerProposalForSuperAdminRefused_S8(t *testing.T) {
	c := &chain{t: t}
	c.install()
	p := c.propose(lm, rec{"u-sa", "Renamed", auth.SuperAdmin, 1, true}) // open: a Lab Manager's proposal about a Super Admin
	c.change(sa, au, rec{"u-lm", "Lab Manager", auth.Analyst, 2, true})  // u-lm demoted, still active
	c.mustProject()
	c.confirm(au, p)
	refused(t, c)
}

// ---------- N4: a proposal is confirmed only while its proposer is active ----------

func TestProject_ProposerMustStillBeActiveToBeConfirmed_N4(t *testing.T) {
	c := &chain{t: t}
	c.install()
	p := c.propose(sa, analyst)
	c.change(lm, au, rec{"u-sa", "Super Admin", auth.SuperAdmin, 1, false}) // u-sa is switched off
	c.mustProject()
	c.confirm(lm, p)
	refused(t, c)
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

// ---------- R1: installation accepts only the three bootstrap roles, and ends only on active actors ----------

// outsiders are one person with two DSCs: X names himself Super Admin, Y names
// himself Lab Manager, so each can propose for or confirm the other's actions.
var (
	outX = actor{"u-x", auth.SuperAdmin, 7}
	outY = actor{"u-y", auth.LabManager, 8}
)

// R1 (a): during installation a proposal is accepted only for a super_admin, lab_manager or auditor record.
func TestProject_InstallationProposalOfOtherRoleRefused_R1a(t *testing.T) {
	for _, r := range []auth.Role{auth.Analyst, auth.TeamLead} {
		t.Run("named Super Admin proposes "+string(r), func(t *testing.T) {
			c := &chain{t: t}
			c.propose(sa, selfRec(sa, "Super Admin"))
			c.propose(lm, selfRec(lm, "Lab Manager"))
			c.mustProject()
			c.propose(sa, rec{"u-w", "W", r, 10, true})
			refused(t, c)
		})
	}
}

// R1 attack: outsiders X (Super Admin) and Y (Lab Manager) name themselves, then X proposes an analyst.
// Rule (a) refuses the analyst proposal itself.
func TestProject_InstallationOutsidersCannotProposeAnalyst_R1a(t *testing.T) {
	c := &chain{t: t}
	c.propose(sa, selfRec(sa, "Super Admin"))
	c.propose(lm, selfRec(lm, "Lab Manager"))
	c.propose(outX, selfRec(outX, "X"))
	c.propose(outY, selfRec(outY, "Y"))
	c.mustProject()
	c.propose(outX, rec{"u-w", "W", auth.Analyst, 10, true})
	refused(t, c)
}

// R1 (b): the block that ends installation is refused when an account confirmed
// during installation was proposed and confirmed by actors who never became active.
func TestProject_InstallationEndRefusedWhenOutsidersConfirmedAccount_R1b(t *testing.T) {
	c := &chain{t: t}
	p1 := c.propose(sa, selfRec(sa, "Super Admin"))
	p2 := c.propose(lm, selfRec(lm, "Lab Manager"))
	c.propose(outX, selfRec(outX, "X"))
	c.propose(outY, selfRec(outY, "Y"))
	px := c.propose(outX, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true})
	c.confirm(outY, px) // u-x2 active, by actors who are only named
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(lm, p3)
	c.confirm(au, p1)
	c.mustProject()   // installation is still open: u-lm is only named
	c.confirm(au, p2) // would end installation: u-x and u-y are not active
	refused(t, c)
}

// R1 (b), the other side: a confirmer who never became active is refused the same way.
func TestProject_InstallationEndRefusedWhenConfirmerNeverActive_R1b(t *testing.T) {
	c := &chain{t: t}
	p1 := c.propose(sa, selfRec(sa, "Super Admin"))
	p2 := c.propose(lm, selfRec(lm, "Lab Manager"))
	c.propose(outY, selfRec(outY, "Y"))
	px := c.propose(sa, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true})
	c.confirm(outY, px) // proposer u-sa becomes active; confirmer u-y never does
	p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
	c.confirm(lm, p3)
	c.confirm(au, p1)
	c.mustProject()
	c.confirm(au, p2)
	refused(t, c)
}

// R1 (b), positive: the plain D-9 sequence ends installation with all three active,
// also when the real officers confirmed an extra auditor during it.
func TestProject_InstallationEndsWhenAllActorsBecameActive_R1b(t *testing.T) {
	t.Run("plain sequence", func(t *testing.T) {
		c := &chain{t: t}
		c.install()
		us := c.mustProject()
		for _, id := range []string{"u-sa", "u-lm", "u-au"} {
			if !byID(t, us, id).Active {
				t.Fatalf("%s must be active", id)
			}
		}
	})
	t.Run("extra auditor confirmed by the real officers", func(t *testing.T) {
		c := &chain{t: t}
		p1 := c.propose(sa, selfRec(sa, "Super Admin"))
		p2 := c.propose(lm, selfRec(lm, "Lab Manager"))
		px := c.propose(sa, rec{"u-x2", "Extra Auditor", auth.Auditor, 11, true})
		c.confirm(lm, px)
		p3 := c.propose(sa, rec{"u-au", "Auditor", auth.Auditor, 3, true})
		c.confirm(lm, p3)
		c.confirm(au, p1)
		c.confirm(au, p2)
		us := c.mustProject()
		for _, id := range []string{"u-sa", "u-lm", "u-au", "u-x2"} {
			if !byID(t, us, id).Active {
				t.Fatalf("%s must be active", id)
			}
		}
	})
}
