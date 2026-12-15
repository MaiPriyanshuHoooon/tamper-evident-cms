package auth_test

import (
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestRoles_ExactlySixInOrder_FR_AUTH_02(t *testing.T) {
	want := []auth.Role{auth.IO, auth.LabManager, auth.TeamLead, auth.Analyst, auth.Auditor, auth.SuperAdmin}
	if got := auth.Roles(); !slices.Equal(got, want) {
		t.Errorf("Roles() = %v, want %v", got, want)
	}
	strs := map[auth.Role]string{
		auth.IO: "io", auth.LabManager: "lab_manager", auth.TeamLead: "team_lead",
		auth.Analyst: "analyst", auth.Auditor: "auditor", auth.SuperAdmin: "super_admin",
	}
	for r, s := range strs {
		if string(r) != s {
			t.Errorf("role %q has string %q, want %q", r, string(r), s)
		}
	}
}

func TestParseRole_AcceptsEachRole_FR_AUTH_02(t *testing.T) {
	for _, r := range auth.Roles() {
		got, err := auth.ParseRole(string(r))
		if err != nil {
			t.Errorf("ParseRole(%q): %v", r, err)
		}
		if got != r {
			t.Errorf("ParseRole(%q) = %q", r, got)
		}
	}
}

func TestParseRole_RefusesAnythingElse_FR_AUTH_02(t *testing.T) {
	for _, s := range []string{"", "IO", " analyst", "analyst ", "admin", "Analyst", "super-admin", "io\n", "root"} {
		if got, err := auth.ParseRole(s); err == nil {
			t.Errorf("ParseRole(%q) = %q, want an error", s, got)
		}
	}
}
