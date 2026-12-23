package audittest

// F10.1 (FR-AUTH-06): appointments of an acting officer and the actions taken under them.

import (
	"encoding/json"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// TL2 is a second Team Lead, added by the test with AddUser.
var TL2 = Actor{"u-tl2", "team_lead", 35}

// Appoint adds the two blocks that make acting act for forActor from from to until: the Super Admin proposes,
// confirmer confirms. It returns the proposal's one-time ID.
func (c *Chain) Appoint(confirmer, acting, forActor Actor, from, until time.Time) string {
	c.t.Helper()
	s := c.DSC(SA, "", "acting.proposed", map[string]any{"user_id": acting.ID, "for": forActor.ID,
		"role": string(forActor.Role), "from": from.UTC().Format(time.RFC3339), "until": until.UTC().Format(time.RFC3339)})
	c.Push(s)
	id := idOf(c.t, s.Content)
	c.Confirm(confirmer, id)
	return id
}

// Acting is an action signed by a's DSC in the role of forActor, with "for" in the signed content.
func (c *Chain) Acting(a, forActor Actor, caseRef, action string, data map[string]any) ledger.Signed {
	c.t.Helper()
	as := a
	as.Role = forActor.Role
	var m map[string]json.RawMessage
	if err := json.Unmarshal(c.Content(as, caseRef, action, data), &m); err != nil {
		c.t.Fatal(err)
	}
	m["for"], _ = json.Marshal(forActor.ID)
	b, err := json.Marshal(m)
	if err != nil {
		c.t.Fatal(err)
	}
	content, err := ledger.Canonical(b)
	if err != nil {
		c.t.Fatal(err)
	}
	return ledger.Signed{Content: content, Signatures: []ledger.Signature{c.PKI.Sign(a.Cert, a.ID, content)}}
}
