package users

import (
	"encoding/json"
	"strings"
)

// ServerName is the name under which the Auditor server signs a hold block. It is no user's ID, in any case of
// letters.
const ServerName = "auditor-server"

// reserved refuses a new proposal, at block n, of a user whose ID is ServerName. It is asked of new blocks only:
// a record that the ledger already holds stays readable.
func reserved(n int64, content []byte) error {
	var c struct {
		Action string
		Data   struct {
			UserID string `json:"user_id"`
		}
	}
	if err := json.Unmarshal(content, &c); err != nil || c.Action != actionProposed {
		return nil // the rules of Project judge the form
	}
	if strings.EqualFold(c.Data.UserID, ServerName) {
		return refuse(n, "%s is the name of the Auditor server and no user's ID", ServerName)
	}
	return nil
}
