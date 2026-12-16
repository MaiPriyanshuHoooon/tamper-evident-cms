package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

const (
	actionResealAssigned = "item.reseal_assigned"
	actionIOChanged      = "case.io_changed"
)

var (
	resealAssignedKeys = []string{"items", "analyst", "reasons"}
	ioChangeKeys       = []string{"new_io", "reason"}
)

// parseResealAssigned reads the data of item.reseal_assigned (FR-WF-18): exactly
// {"items": marks, "analyst": user id, "reasons": [{"mark", "reason"}, ...]} with one reason for each mark.
// It returns the marks and the analyst named for re-sealing.
func parseResealAssigned(data json.RawMessage) (marks []string, analyst string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return nil, "", fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", resealAssignedKeys, nil)
	if err != nil {
		return nil, "", err
	}
	if marks, err = parseMarks(m["items"]); err != nil {
		return nil, "", err
	}
	if analyst, err = cases.Text(m["analyst"], "analyst"); err != nil {
		return nil, "", err
	}
	return marks, analyst, checkReasonList(marks, m["reasons"])
}

// checkResealAssigned refuses the data of item.reseal_assigned unless it is well formed and names an active
// analyst, as who tells at the block.
func checkResealAssigned(ctx context.Context, data json.RawMessage, who roleLookup) error {
	_, analyst, err := parseResealAssigned(data)
	if err != nil {
		return err
	}
	return checkUserRole(ctx, who, analyst, auth.Analyst)
}

// parseIOChange reads the data of case.io_changed (FR-WF-18): exactly {"new_io": user id, "reason": text}.
func parseIOChange(data json.RawMessage) (reason, newIO string, err error) {
	defer func() { err = invalid(err) }()
	if !utf8.Valid(data) {
		return "", "", fmt.Errorf("%w: data is not valid UTF-8", ErrInvalid)
	}
	m, err := cases.ReadObject(data, "data", ioChangeKeys, nil)
	if err != nil {
		return "", "", err
	}
	if newIO, err = cases.Text(m["new_io"], "new_io"); err != nil {
		return "", "", err
	}
	reason, err = cases.Text(m["reason"], "reason")
	return reason, newIO, err
}

// checkIOChange refuses a case.io_changed block whose actor, the first signer, is not the Lab Manager (the IO of
// the rules table is the second signer's role), or whose data is not well formed or names someone who is not an
// active IO, as who tells at the block. The second signature is checked with the others, by checkSignatures.
func checkIOChange(ctx context.Context, c content, who roleLookup) error {
	if auth.Role(c.Role) != auth.LabManager {
		return fmt.Errorf("%w: %q for role %q, the Lab Manager signs first", ErrRole, c.Action, c.Role)
	}
	_, newIO, err := parseIOChange(c.Data)
	if err != nil {
		return err
	}
	return checkUserRole(ctx, who, newIO, auth.IO)
}

// checkUserRole refuses a user who is not active with the given role.
func checkUserRole(ctx context.Context, who roleLookup, id string, want auth.Role) error {
	role, active, err := who(ctx, id)
	if err != nil {
		return err
	}
	if !active || role != want {
		return fmt.Errorf("%w: %q is not an active %s", ErrInvalid, id, want)
	}
	return nil
}
