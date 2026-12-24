package api

// M10 review C9 (FR-AUTH-06): an action of an officer whose role can never act for another is judged by the own
// role, without reading the appointments from the database.

import (
	"context"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

func TestActing_NoAppointmentIsReadForARoleThatCannotActForAnother_FR_AUTH_06(t *testing.T) {
	for _, role := range []auth.Role{auth.IO, auth.LabManager, auth.SuperAdmin, auth.Auditor} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s: the database was asked: %v", role, p)
				}
			}()
			// Config has no database: any read of it fails the test.
			got, absent, _ := Config{}.takes(context.Background(), &auth.Session{UserID: "u", Role: role}, "case.accepted", "C-1", nil)
			if got != role || absent != "" {
				t.Errorf("%s: takes as %q for %q", role, got, absent)
			}
		}()
	}
}
