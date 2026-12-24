package api_test

import (
	"slices"
	"testing"
)

// S4 of the security audit of M5: the record names the analyst of an item by user ID too.
func TestRecord_NamesTheAnalystOfAnItemByUserID_FR_WF_04(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	var out struct {
		Items []struct {
			AnalystID string `json:"analyst_id"`
		} `json:"items"`
	}
	w.json(w.call(uTL, "GET", "/api/cases/record"+q(caseA), nil), &out, "record")
	var ids []string
	for _, i := range out.Items {
		ids = append(ids, i.AnalystID)
	}
	if !slices.Equal(ids, []string{uAN, uAN2}) {
		t.Errorf("analyst IDs %v", ids)
	}
}
