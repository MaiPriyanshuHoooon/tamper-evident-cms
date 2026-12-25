package signer

// M2 audit S4: the program has words for every action that the servers can ask an officer to sign.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func TestActionNames_CoverEveryActionTheServersAskToSign_FR_SIG_04(t *testing.T) {
	// The actions of no case, and of an incident, a maintenance window and the clock, which are not in the table
	// of the workflow (SDS 10.3).
	want := []string{"user.proposed", "user.confirmed", "acting.proposed", "revocation.imported", "incident.restored",
		"hold.released", "maintenance.opened", "maintenance.closed", "clock.compared"}
	for _, a := range workflow.Actions() {
		kind, err := workflow.KindOf(a)
		if err != nil {
			t.Fatal(err)
		}
		if kind == workflow.DSC {
			want = append(want, a)
		}
	}
	for _, a := range want {
		if actionNames[a] == "" {
			t.Errorf("%s has no name, so the officer would not see what it is", a)
		}
	}
}
