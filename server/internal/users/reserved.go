package users

import (
	"encoding/json"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// ServerName is the name under which the Auditor server signs a hold block. It is no user's ID, in any case of
// letters.
const ServerName = "auditor-server"

// reserved refuses a new proposal, at block n, of a user whose ID is ServerName, or whose ID or name breaks the
// rule for the texts of a record (ledger.CheckText): the database could not store it, or the officer who signs
// would not see what it holds. It is asked of new blocks only: a record that the ledger already holds stays
// readable. The other texts of the user blocks are fixed words and numbers, or must name a user or block that
// already exists.
func reserved(n int64, content []byte) error {
	var c struct {
		Action string
		Data   struct {
			UserID string `json:"user_id"`
			Name   string
			Reason string
		}
	}
	if err := json.Unmarshal(content, &c); err != nil || c.Action != actionProposed {
		return nil // the rules of Project judge the form
	}
	if strings.EqualFold(c.Data.UserID, ServerName) {
		return refuse(n, "%s is the name of the Auditor server and no user's ID", ServerName)
	}
	// A missing text is refused by the rules of Project, which say what the data must hold.
	for _, t := range []struct{ name, text string }{{"user_id", c.Data.UserID}, {"name", c.Data.Name}, {"reason", c.Data.Reason}} {
		if err := ledger.CheckText(t.text); t.text != "" && err != nil {
			return refuse(n, "%s %v", t.name, err)
		}
	}
	return nil
}
