package main_test

// Finding M2 of the security audit of M9: cms-server does not start when the add-only protection is not there.

import "testing"

func TestStart_RefusesADatabaseWithoutTheAddOnlyProtection_FR_LED_03(t *testing.T) {
	for name, c := range map[string]struct{ change, table string }{
		"a right given": {`GRANT UPDATE, DELETE ON ledger_blocks TO cms_app`, "ledger_blocks"},
		"a trigger off": {`ALTER TABLE files DISABLE TRIGGER files_add_only`, "files"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			if _, err := s.super.Exec(c.change); err != nil {
				t.Fatal(err)
			}
			refusesToStart(t, s, "add-only", c.table)
		})
	}
}
