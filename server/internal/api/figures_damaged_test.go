package api_test

// M10 review C6 (FR-DASH-04): one damaged record stops the figures, and the answer says why.

import (
	"net/http"
	"testing"
)

func TestFigures_ADamagedRecordIsSaidInPlainWords_FR_DASH_04(t *testing.T) {
	w := twoMonths(t)
	w.asSuper("ledger_blocks", `UPDATE ledger_blocks SET envelope = convert_to(replace(convert_from(envelope, 'UTF8'),
		'"action":"case.accepted"', '"action":"case.acceptee"'), 'UTF8') WHERE case_ref = $1 AND case_seq = 2`, caseA)
	w.signInToday(uLM)
	rec := w.call(uLM, "GET", "/api/figures?month=2026-12", nil)
	w.wantError(rec, http.StatusConflict, "record_damaged", "figures over a damaged record")
}
