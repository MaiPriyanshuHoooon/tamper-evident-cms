package main_test

// Finding M2 of the security audit of M9: the Auditor does not start when the add-only protection of its own
// database is not there.

import (
	"strings"
	"testing"
)

func TestServe_RefusesItsDatabaseWithoutTheAddOnlyProtection_FR_LED_03(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ change, table string }{
		"a right given": {`GRANT DELETE ON audit_log TO cms_auditor`, "audit_log"},
		"a trigger off": {`ALTER TABLE blocks DISABLE TRIGGER blocks_add_only`, "blocks"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newInstall(t)
			if _, err := s.admin.Exec(c.change); err != nil {
				t.Fatal(err)
			}
			listening, code, out := s.serve(t)
			if listening || code != 1 {
				t.Fatalf("listening %v, exit code %d, want refused with 1:\n%s", listening, code, out)
			}
			if text := out.String(); !strings.Contains(text, "add-only") || !strings.Contains(text, c.table) ||
				strings.Contains(text, dbPassword) {
				t.Errorf("the message must name %s and no password:\n%s", c.table, text)
			}
		})
	}
}
