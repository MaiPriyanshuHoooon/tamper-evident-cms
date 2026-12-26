package api

// The hand-overs of one case that a receipt is printed for (F4.22): the items accepted by the Lab Manager and the
// items returned to the officer. Made from the checked blocks of the timeline, so who may open the case may print.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

type handoverPrint struct {
	Kind   string `json:"kind"` // "file" registered with an uploaded file, "image" of a device
	SHA256 string `json:"sha256"`
}

type handoverItem struct {
	Mark         string          `json:"mark"`
	Description  string          `json:"description"`
	SealNo       string          `json:"seal_no"`
	Condition    any             `json:"condition"`
	Fingerprints []handoverPrint `json:"fingerprints"`
}

type handoverRow struct {
	Kind         string         `json:"kind"` // "in" or "out"
	LedgerBlock  int64          `json:"ledger_block"`
	Code         string         `json:"code"`
	Time         string         `json:"time"`
	Receipt      bool           `json:"receipt"` // the Auditor's
	HandedOverBy personRow      `json:"handed_over_by"`
	ReceivedBy   personRow      `json:"received_by"`
	SignedBy     string         `json:"signed_by"`
	Role         string         `json:"role"`
	ActingFor    string         `json:"acting_for,omitempty"`
	CorrectedIn  []int64        `json:"corrected_in,omitempty"`
	Items        []handoverItem `json:"items"`
}

type personRow struct {
	Name string `json:"name"`
	Rank string `json:"rank,omitempty"`
	ID   string `json:"id,omitempty"`
}

// handovers reads the hand-overs from all the blocks of one case. Each says what the record held at that block:
// the seal and fingerprints of then, with every correction of the values made since.
func handovers(all []cases.Block, names map[string]string, awaiting []int64) ([]handoverRow, error) {
	log := &cases.Log{}
	corrected := map[int64][]int64{} // block -> the blocks that correct it
	for _, b := range all {
		log.Add(b)
		if b.Content.Action == "record.corrected" {
			c, err := cases.ParseCorrection(b.Content.Data)
			if err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			corrected[c.Block] = append(corrected[c.Block], b.N)
		}
	}

	out := []handoverRow{}
	var registration int64
	resealed := map[string]handoverItem{} // by mark: the new seal and the condition of the latest re-sealing
	imaged := map[string]string{}         // by mark: the fingerprint of the device image

	// registered is the items and uploaded files of the registration that counts.
	registered := func() (map[string]cases.Item, map[string][]handoverPrint, error) {
		rec, ok, err := log.Current(registration)
		if err != nil || !ok {
			return nil, nil, fmt.Errorf("the registration in block %d cannot be read: %w", registration, err)
		}
		d, err := cases.ParseData(rec.Data, rec.SavedAt)
		if err != nil {
			return nil, nil, fmt.Errorf("block %d: %w", registration, err)
		}
		items, prints := map[string]cases.Item{}, map[string][]handoverPrint{}
		for _, it := range d.Items {
			items[it.Mark] = it
		}
		for _, doc := range d.Documents {
			if items[doc.Mark].Type == "digital_files" && doc.Kind == "other" {
				prints[doc.Mark] = append(prints[doc.Mark], handoverPrint{"file", hex.EncodeToString(doc.SHA256[:])})
			}
		}
		return items, prints, nil
	}

	for _, b := range all {
		c := b.Content
		row := handoverRow{LedgerBlock: b.N, Code: hex.EncodeToString(b.Code[:]), Time: b.Envelope.SavedAt.UTC().Format(stamp),
			Receipt: !slices.Contains(awaiting, b.N), SignedBy: names[c.Actor], Role: c.Role, ActingFor: names[c.For]}
		switch c.Action {
		case actionRegistered, actionResubmitted:
			registration = b.N
		case "item.imaged":
			var d struct {
				Items  []string
				Imaged struct{ SHA256 string }
			}
			if err := json.Unmarshal(c.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, mark := range d.Items {
				imaged[mark] = d.Imaged.SHA256
			}
		case actionResealed:
			var d struct {
				Reseals []struct {
					Mark      string          `json:"mark"`
					Seal      string          `json:"new_seal_no"`
					Condition json.RawMessage `json:"condition_resealed"`
				} `json:"reseals"`
			}
			if err := json.Unmarshal(c.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, r := range d.Reseals {
				cond, err := cases.ParseCondition(r.Condition)
				if err != nil {
					return nil, fmt.Errorf("block %d: %w", b.N, err)
				}
				resealed[r.Mark] = handoverItem{SealNo: r.Seal, Condition: cases.ConditionJSON(cond)}
			}
		case actionAccepted:
			rec, ok, err := log.Current(b.N)
			if err != nil || !ok {
				return nil, fmt.Errorf("block %d cannot be read: %w", b.N, err)
			}
			a, err := workflow.ParseAcceptance(rec.Data)
			if err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			items, prints, err := registered()
			if err != nil {
				return nil, err
			}
			row.Kind = "in"
			row.HandedOverBy, row.ReceivedBy = personRow(a.HandedOverBy), personRow(a.ReceivedBy)
			row.CorrectedIn = append(slices.Clone(corrected[registration]), corrected[b.N]...)
			slices.Sort(row.CorrectedIn)
			for _, arrived := range a.Items {
				it := items[arrived.Mark]
				row.Items = append(row.Items, handoverItem{Mark: it.Mark, Description: describe(it), SealNo: it.SealNo,
					Condition: cases.ConditionJSON(arrived.Condition), Fingerprints: prints[it.Mark]})
			}
			out = append(out, row)
		case "items.returned":
			var d struct {
				HandedOverBy personRow `json:"handed_over_by"`
				Returns      []struct {
					Mark string `json:"mark"`
					Seal string `json:"seal_no"`
				} `json:"returns"`
			}
			if err := json.Unmarshal(c.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			items, prints, err := registered()
			if err != nil {
				return nil, err
			}
			row.Kind = "out"
			row.HandedOverBy, row.ReceivedBy = d.HandedOverBy, personRow{Name: names[c.Actor]}
			row.CorrectedIn = slices.Clone(corrected[registration])
			for _, r := range d.Returns {
				it := items[r.Mark]
				one := handoverItem{Mark: r.Mark, Description: describe(it), SealNo: r.Seal,
					Condition: resealed[r.Mark].Condition, Fingerprints: prints[r.Mark]}
				if sha := imaged[r.Mark]; sha != "" {
					one.Fingerprints = append(one.Fingerprints, handoverPrint{"image", sha})
				}
				row.Items = append(row.Items, one)
			}
			out = append(out, row)
		}
	}
	for j, row := range out {
		// "Corrected afterwards": what was corrected before the hand-over is only shown in the values.
		out[j].CorrectedIn = slices.DeleteFunc(row.CorrectedIn, func(n int64) bool { return n < row.LedgerBlock })
		for i := range row.Items {
			if row.Items[i].Fingerprints == nil {
				row.Items[i].Fingerprints = []handoverPrint{}
			}
		}
	}
	return out, nil
}

// describe is the item in words: its type, make and model, and the numbers that tell it from another of its kind.
func describe(it cases.Item) string {
	parts := []string{itemTypes[it.Type], strings.TrimSpace(it.Make + " " + it.Model)}
	for _, f := range []struct{ name, value string }{{"serial", it.SerialNo}, {"IMEI", it.IMEI}, {"UIN", it.UIN}, {"UID", it.UID},
		{"MAC", it.MAC}, {"account", it.CloudID}} {
		if f.value != "" {
			parts = append(parts, f.name+" "+f.value)
		}
	}
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), ", ")
}
