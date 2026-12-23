package ledger_test

// F10.1 (FR-AUTH-06): signed content may say whom the officer acts for, in the key "for"; and the blocks that
// appoint an acting officer are written only by the package that checks them.

import (
	"context"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestReadContent_MaySayWhomTheOfficerActsFor_FR_AUTH_06(t *testing.T) {
	const head = `{"action":"x","actor":"a","case":"1/2026","data":{},`
	good := head + `"for":"u-lm",` + okID + `,"role":"lab_manager",` + okTime + `}`
	caseRef, _, err := ledger.ReadContent([]byte(good))
	if err != nil || caseRef != "1/2026" {
		t.Fatalf("ReadContent with \"for\": case %q, %v", caseRef, err)
	}
	for name, bad := range map[string]string{
		"empty":  head + `"for":"",` + okID + `,"role":"r",` + okTime + `}`,
		"number": head + `"for":5,` + okID + `,"role":"r",` + okTime + `}`,
		"null":   head + `"for":null,` + okID + `,"role":"r",` + okTime + `}`,
		"folded": head + `"For":"u-lm",` + okID + `,"role":"r",` + okTime + `}`,
	} {
		if _, _, err := ledger.ReadContent([]byte(bad)); err == nil {
			t.Errorf("%s \"for\" accepted", name)
		}
	}
}

func TestAppend_RefusesActingAppointments_FR_AUTH_06(t *testing.T) {
	conn := scratchDB(t)
	if _, err := ledger.Append(context.Background(), conn, userSigned(t, "acting.proposed"), fixedTime); err == nil {
		t.Error("ledger.Append wrote an appointment that nothing checked")
	}
	if n := countRows(t, conn); n != 0 {
		t.Errorf("%d blocks saved, want 0", n)
	}
}
