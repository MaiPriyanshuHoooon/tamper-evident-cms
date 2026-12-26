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

// D-77: the record tells the officer asking which items he or she received as analyst, so the review page can say why.
func TestRecord_SaysWhichItemsTheOfficerHeld_FR_WF_11(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	w.assign(caseA, uAN, uAN2)
	w.receive(caseA, "M-1", uAN)
	for who, want := range map[string][]bool{uAN: {true, false}, uTL: {false, false}} {
		var out struct {
			Items []struct {
				Held bool `json:"held_by_you"`
			} `json:"items"`
		}
		w.json(w.call(who, "GET", "/api/cases/record"+q(caseA), nil), &out, "record")
		var held []bool
		for _, i := range out.Items {
			held = append(held, i.Held)
		}
		if !slices.Equal(held, want) {
			t.Errorf("held_by_you for %s = %v, want %v", who, held, want)
		}
	}
}

// In a reopened case a new analyst signs no receipt: whoever a change of analyst named has held the item.
func TestRecord_SaysWhoHeldAReopenedItem_FR_WF_11_FR_WF_16(t *testing.T) {
	w := newWorld(t)
	w.addAnalyst()
	w.toFinalReview(caseA, uIO)
	w.release(caseA)
	w.reopen(caseA)
	for _, p := range [][2]string{{uAN, uAN3}, {uAN3, uAN2}} {
		w.apply(caseA, "item.reassigned", map[string]any{"items": []any{"M-1"}, "analyst": p[1]}, uTL, p[0], p[1])
	}
	w.appoint(uAN3, uTL) // the one replaced reads the record as acting Team Lead
	w.during()
	var out struct {
		Items []struct {
			Held bool `json:"held_by_you"`
		} `json:"items"`
	}
	w.json(w.call(uAN3, "GET", "/api/cases/record"+q(caseA), nil), &out, "record")
	if len(out.Items) != 2 || !out.Items[0].Held || out.Items[1].Held {
		t.Errorf("held_by_you for the analyst in the middle: %+v", out.Items)
	}
}
