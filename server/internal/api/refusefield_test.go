package api_test

// A refused registration says which field of which item is wrong, in the words of the page (FR-CASE-01,
// FR-ITEM-01; M5 C7). No internal name and no value goes with it.

import (
	"net/http"
	"strings"
	"testing"
)

func TestPrepare_ARefusedRegistrationNamesTheFieldAndTheItem_FR_CASE_01(t *testing.T) {
	w := newWorld(t)
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), nil), &stored{}, "upload")
	item := func(d map[string]any, i int) map[string]any { return d["items"].([]any)[i].(map[string]any) }
	details := func(d map[string]any) map[string]any { return d["case"].(map[string]any) }
	for name, c := range map[string]struct {
		ref   string
		spoil func(d map[string]any)
		words []string
	}{
		"an IMEI with a wrong check digit": {caseA, func(d map[string]any) { item(d, 0)["imei"] = "490154203237519" }, []string{`"IMEI"`, "item M-1", "15 digits"}},
		"a seal number with a space":       {caseA, func(d map[string]any) { item(d, 1)["seal_no"] = "S 1002" }, []string{`"Seal number"`, "item M-2", "no spaces"}},
		"a serial number in other letters": {caseA, func(d map[string]any) { item(d, 1)["serial_no"] = "SN-é" }, []string{`"Serial number"`, "item M-2"}},
		"a battery level":                  {caseA, func(d map[string]any) { item(d, 0)["condition_seized"].(map[string]any)["battery"] = 101 }, []string{`"Battery level (%)"`, "item M-1"}},
		"a mark used twice":                {caseA, func(d map[string]any) { item(d, 1)["mark"] = "m-1" }, []string{`"Mark"`, "item m-1"}},
		"a case detail":                    {caseA, func(d map[string]any) { delete(details(d), "court") }, []string{`"Forwarding court"`}},
		"a date of the FIR":                {caseA, func(d map[string]any) { details(d)["fir"].(map[string]any)["date"] = "1/2/2026" }, []string{`"FIR date"`}},
		"the case reference":               {"0311/2026", func(map[string]any) {}, []string{`"Case reference"`, "no leading zero"}},
		"a case reference of an old year":  {"311/1999", func(map[string]any) {}, []string{`"Case reference"`, "2000"}},
	} {
		data := w.registration(caseOpts{})
		c.spoil(data)
		rec := w.tryPrepare(uIO, "case.registered", c.ref, data)
		w.wantError(rec, http.StatusUnprocessableEntity, "invalid", name)
		body := rec.Body.String()
		for _, want := range c.words {
			if !strings.Contains(body, want) {
				t.Errorf("%s: %q does not say %s", name, body, want)
			}
		}
		for _, inner := range []string{"items[", "seal_no", "serial_no", "invalid details", "S 1002", "490154203237519", "é"} {
			if strings.Contains(body, inner) {
				t.Errorf("%s: %q holds %q", name, body, inner)
			}
		}
	}
	if w.pending() != 0 {
		t.Error("a refused registration waits for a signature")
	}
}
