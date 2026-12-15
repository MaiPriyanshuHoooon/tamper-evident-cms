// Package auth holds the rules about who a user is allowed to be.
// FR-AUTH-02: a user has exactly one of six roles.
package auth

import "fmt"

// Role is one of the six roles. Its string form is what is stored in the
// ledger and in the users table.
type Role string

const (
	IO         Role = "io"
	LabManager Role = "lab_manager"
	TeamLead   Role = "team_lead"
	Analyst    Role = "analyst"
	Auditor    Role = "auditor"
	SuperAdmin Role = "super_admin"
)

// Roles returns the six roles in a fixed order.
func Roles() []Role {
	return []Role{IO, LabManager, TeamLead, Analyst, Auditor, SuperAdmin}
}

// ParseRole accepts exactly the six role strings and nothing else.
func ParseRole(s string) (Role, error) {
	for _, r := range Roles() {
		if string(r) == s {
			return r, nil
		}
	}
	return "", fmt.Errorf("auth: %q is not a role", s)
}
