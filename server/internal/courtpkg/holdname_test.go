package courtpkg_test

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// The export knows every user and the verifier only the signers. So the Auditor server, which signs a hold, is
// given no name, even where a user has its ID: the two texts must not differ.
func TestTimeline_NoUserNameForTheHoldOfTheAuditorServer_FR_CRT_01(t *testing.T) {
	c := audittest.NewChain(t)
	server := audittest.Actor{ID: "auditor-server", Role: "auditor_server", Cert: 40}
	before := len(c.Blocks)
	c.AddUser(audittest.Actor{ID: server.ID, Role: "analyst", Cert: 41})
	h, _, err := users.PartialHistory(c.Blocks[before:])
	if err != nil {
		t.Fatal(err)
	}
	hold := c.Push(c.DSC(server, "318/2026", courtpkg.HoldPlaced, map[string]any{}))
	out, err := courtpkg.Timeline("318/2026", []ledger.Block{hold}, h)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "Signed by: auditor-server\n") {
		t.Errorf("the hold is signed under a user's name:\n%s", out)
	}
}
