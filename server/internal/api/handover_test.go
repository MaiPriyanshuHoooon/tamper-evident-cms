package api_test

// The printed receipts of F4.22 are made from GET /api/cases/timeline, so by the same rule of who may open a case:
// one hand-over for the acceptance and one for each return, with the values that count and the code of the block.

import (
	"encoding/hex"
	"net/http"
	"slices"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type handedPerson struct {
	Name, Rank, ID string
}

type handover struct {
	Kind         string       `json:"kind"`
	LedgerBlock  int64        `json:"ledger_block"`
	Code         string       `json:"code"`
	Time         string       `json:"time"`
	Receipt      bool         `json:"receipt"`
	HandedOverBy handedPerson `json:"handed_over_by"`
	ReceivedBy   handedPerson `json:"received_by"`
	SignedBy     string       `json:"signed_by"`
	Role         string       `json:"role"`
	CorrectedIn  []int64      `json:"corrected_in"`
	Items        []struct {
		Mark        string `json:"mark"`
		Description string `json:"description"`
		SealNo      string `json:"seal_no"`
		Condition   struct {
			Power  string `json:"power"`
			Damage string `json:"damage"`
		} `json:"condition"`
		Fingerprints []struct {
			Kind   string `json:"kind"`
			SHA256 string `json:"sha256"`
		} `json:"fingerprints"`
	} `json:"items"`
}

func (w *world) handovers(who, ref string) []handover {
	w.t.Helper()
	var out struct {
		Handovers []handover `json:"handovers"`
	}
	w.get(who, "/api/cases/timeline"+q(ref), "hand-overs of "+ref, &out)
	return out.Handovers
}

func codeOf(b ledger.Block) string { return hex.EncodeToString(b.Code[:]) }

func TestHandovers_OneForTheAcceptanceAndOneForTheReturn_F4_22(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	if got := w.handovers(uIO, caseA); len(got) != 0 {
		t.Fatalf("before acceptance: %+v", got)
	}
	accepted := w.accept(caseA, "urgent")
	got := w.handovers(uIO, caseA)
	if len(got) != 1 {
		t.Fatalf("after acceptance: %+v", got)
	}
	in := got[0]
	if in.Kind != "in" || in.LedgerBlock != accepted.N || in.Code != codeOf(accepted) || in.Time != w.now.Format("2006-01-02T15:04:05Z") ||
		in.HandedOverBy.Name != "SI Ravi Kumar" || in.ReceivedBy.Name != custodian || in.SignedBy == "" || in.Role != "lab_manager" {
		t.Errorf("acceptance %+v", in)
	}
	if len(in.Items) != 2 || in.Items[0].Mark != "M-1" || in.Items[0].SealNo != "S-1001" || in.Items[0].Condition.Power != "off" ||
		in.Items[0].Description != "Mobile phone, Acme X1-M-1, serial SN-M-1, IMEI 490154203237518" || len(in.Items[0].Fingerprints) != 0 {
		t.Errorf("items %+v", in.Items)
	}

	w.assign(caseA, uAN, uAN)
	w.examine(caseA, "M-1", uAN)
	w.examine(caseA, "M-2", uAN)
	w.apply(caseA, "review.approved", releaseList(), uTL)
	w.release(caseA)
	w.reseal(caseA, "M-1", "S-2001", uAN)
	w.reseal(caseA, "M-2", "S-2002", uAN)
	back := w.apply(caseA, "items.returned", map[string]any{"items": []any{"M-1"}, "handed_over_by": map[string]any{"name": custodian, "rank": "SI"},
		"returns": []any{map[string]any{"mark": "M-1", "seal_no": "S-2001"}}}, uIO)
	got = w.handovers(uIO, caseA)
	if len(got) != 2 {
		t.Fatalf("after return: %+v", got)
	}
	out := got[1]
	if out.Kind != "out" || out.LedgerBlock != back.N || out.Code != codeOf(back) || out.HandedOverBy != (handedPerson{Name: custodian, Rank: "SI"}) ||
		out.ReceivedBy.Name != "Inspector Sharma" || out.Role != "io" {
		t.Errorf("return %+v", out)
	}
	if len(out.Items) != 1 || out.Items[0].Mark != "M-1" || out.Items[0].SealNo != "S-2001" ||
		len(out.Items[0].Fingerprints) != 1 || out.Items[0].Fingerprints[0].Kind != "image" || out.Items[0].Fingerprints[0].SHA256 != shaABC {
		t.Errorf("returned items %+v", out.Items)
	}
	// What was handed in is still said as it was: the new seal is not the one of the hand-in.
	if got[0].Items[0].SealNo != "S-1001" || len(got[0].Items[0].Fingerprints) != 0 {
		t.Errorf("hand-in after the return %+v", got[0].Items[0])
	}
}

// A correction of the record is what counts on the paper, and the paper names the block that made it.
func TestHandovers_SayTheCorrectedValueAndTheBlockOfTheCorrection_F4_22(t *testing.T) {
	w := newWorld(t)
	reg := w.register(caseA, uIO, caseOpts{})
	accepted := w.accept(caseA, "urgent")
	corr := w.apply(caseA, "record.corrected", map[string]any{"block": reg.N, "reason": "Model misread", "lab_manager": uLM, "changes": []any{
		map[string]any{"mark": "M-1", "field": "model", "value": "X2"}}}, uIO, uLM)
	got := w.handovers(uLM, caseA)
	if len(got) != 1 || got[0].LedgerBlock != accepted.N || !slices.Equal(got[0].CorrectedIn, []int64{corr.N}) ||
		got[0].Items[0].Description != "Mobile phone, Acme X2, serial SN-M-1, IMEI 490154203237518" {
		t.Errorf("corrected %+v", got)
	}
}

// "Corrected afterwards" is only what was corrected after that hand-over. A correction made before the items were
// returned shows in the values of the return's receipt.
func TestHandovers_ACorrectionBeforeAReturnIsNotAfterwards_F4_22(t *testing.T) {
	w := newWorld(t)
	reg := w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	corr := w.apply(caseA, "record.corrected", map[string]any{"block": reg.N, "reason": "Model misread", "lab_manager": uLM, "changes": []any{
		map[string]any{"mark": "M-1", "field": "model", "value": "X2"}}}, uIO, uLM)
	w.assign(caseA, uAN, uAN)
	w.examine(caseA, "M-1", uAN)
	w.examine(caseA, "M-2", uAN)
	w.apply(caseA, "review.approved", releaseList(), uTL)
	w.release(caseA)
	w.reseal(caseA, "M-1", "S-2001", uAN)
	w.reseal(caseA, "M-2", "S-2002", uAN)
	w.apply(caseA, "items.returned", map[string]any{"items": []any{"M-1"}, "handed_over_by": map[string]any{"name": custodian, "rank": "SI"},
		"returns": []any{map[string]any{"mark": "M-1", "seal_no": "S-2001"}}}, uIO)
	got := w.handovers(uIO, caseA)
	if len(got) != 2 || !slices.Equal(got[0].CorrectedIn, []int64{corr.N}) {
		t.Fatalf("hand-overs %+v", got)
	}
	if out := got[1]; len(out.CorrectedIn) != 0 || out.Items[0].Description != "Mobile phone, Acme X2, serial SN-M-1, IMEI 490154203237518" {
		t.Errorf("the return: corrected in %v, %q", out.CorrectedIn, out.Items[0].Description)
	}
}

// Nobody who may not open the case gets anything a receipt could be made from.
func TestHandovers_AreRefusedToWhoMayNotOpenTheCase_F4_22(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	w.accept(caseA, "urgent")
	for _, who := range []string{uIO2, uAU, uSA} {
		if rec := w.call(who, http.MethodGet, "/api/cases/timeline"+q(caseA), nil); rec.Code < 400 {
			t.Errorf("%s: %d %s", who, rec.Code, rec.Body)
		}
	}
}
