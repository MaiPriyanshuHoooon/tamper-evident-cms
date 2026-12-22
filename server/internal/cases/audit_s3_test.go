package cases_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// M3 security audit, finding S3 (docs/08-reviews/M3-intake.md; CLAUDE.md section 6: the algorithm name is
// stored next to every hash). Each condition photograph is an object, like a document:
//
//	{"alg":"SHA-256","sha256":"<64 lowercase hex>"}
//
// ParseCondition, ParseItems, Register, Project and Rebuild refuse a bare string, a missing alg, any alg
// other than "SHA-256", extra keys and a missing sha256. The stored items.condition_seized keeps the same
// object form. Condition.Photographs stays [][32]byte (the parsed fingerprints).

// ph is the photograph object of a fingerprint (the format of this finding).
func ph(sha string) obj { return obj{"alg": "SHA-256", "sha256": sha} }

// badPhotographs are the forms that must be refused. Names say what is wrong.
var badPhotographs = []struct {
	name string
	p    any
}{
	{"bare string", abcHex},
	{"no alg", obj{"sha256": abcHex}},
	{"alg SHA-1", obj{"alg": "SHA-1", "sha256": abcHex}},
	{"alg lower case", obj{"alg": "sha-256", "sha256": abcHex}},
	{"alg without hyphen", obj{"alg": "SHA256", "sha256": abcHex}},
	{"alg SHA-512", obj{"alg": "SHA-512", "sha256": abcHex}},
	{"alg empty", obj{"alg": "", "sha256": abcHex}},
	{"alg not text", obj{"alg": int64(256), "sha256": abcHex}},
	{"alg null", obj{"alg": nil, "sha256": abcHex}},
	{"no sha256", obj{"alg": "SHA-256"}},
	{"extra key", obj{"alg": "SHA-256", "sha256": abcHex, "name": "front.jpg"}},
	{"hash key named by the algorithm only", obj{"alg": "SHA-256", "hash": abcHex}},
	{"empty object", obj{}},
}

func TestParseCondition_AcceptsPhotographObjects_S3(t *testing.T) {
	c := cond()
	c["photographs"] = []any{ph(abcHex), ph(abcdbcHex)}
	got, err := cases.ParseCondition(rawJSON(t, c))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Photographs) != 2 || hex.EncodeToString(got.Photographs[0][:]) != abcHex || hex.EncodeToString(got.Photographs[1][:]) != abcdbcHex {
		t.Errorf("photographs = %x", got.Photographs)
	}
}

func TestParseCondition_RefusesPhotographWithoutSHA256Alg_S3(t *testing.T) {
	for _, b := range badPhotographs {
		t.Run(b.name, func(t *testing.T) {
			if _, err := cases.ParseCondition(rawJSON(t, cond())); err != nil {
				t.Fatalf("control: the object form must be accepted: %v", err)
			}
			c := cond()
			c["photographs"] = []any{b.p}
			refusesCond(t, c, "photographs")
			c["photographs"] = []any{ph(abcdbcHex), b.p} // one bad photograph among good ones
			refusesCond(t, c, "photographs")
		})
	}
}

func TestParseItems_RefusesPhotographWithoutSHA256Alg_S3(t *testing.T) {
	for _, b := range badPhotographs {
		t.Run(b.name, func(t *testing.T) {
			if _, err := parseOne(t, itemObj("M-1", "mobile")); err != nil {
				t.Fatalf("control: the object form must be accepted: %v", err)
			}
			c := cond()
			c["photographs"] = []any{b.p}
			refusesItem(t, itemWith("condition_seized", c), "photographs")
		})
	}
}

// photoData is regData with the first item's one photograph replaced by p.
func photoData(p any) map[string]any {
	d := regData()
	first := d["items"].([]any)[0].(obj)
	first["condition_seized"].(obj)["photographs"] = []any{p}
	return d
}

// refusedByLedger reports whether the ledger itself refuses to build signed content
// holding photograph p: a null cannot be in canonical content (D-14), so such a
// registration can never be signed, and the refusal happens before Register or Project.
func refusedByLedger(t *testing.T, p any) bool {
	t.Helper()
	_, err := regContent(io1, "2/2026", photoData(p)).Bytes()
	return err != nil
}

func TestRegister_RefusesPhotographWithoutSHA256Alg_S3(t *testing.T) {
	for _, b := range badPhotographs {
		t.Run(b.name, func(t *testing.T) {
			e := newEnv(t)
			e.storeFiles()
			e.mustRegister(io1, "1/2026", regData()) // control: the object form is accepted
			if refusedByLedger(t, b.p) {
				return
			}
			e.refused(b.name, regSigned(t, io1, "2/2026", photoData(b.p)))
		})
	}
}

func TestRegister_StoresAndSignsPhotographsWithAlg_S3(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	b := e.mustRegister(io1, "311/2026", regData())
	want := []any{map[string]any{"alg": "SHA-256", "sha256": abcHex}}

	var stored []byte
	if err := e.app.QueryRow(`SELECT condition_seized FROM items WHERE case_ref = '311/2026' AND mark = 'M-1'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	var cs struct {
		Photographs []any `json:"photographs"`
	}
	if err := json.Unmarshal(stored, &cs); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cs.Photographs, want) {
		t.Errorf("items.condition_seized photographs = %v, want %v", cs.Photographs, want)
	}

	env, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	var content struct {
		Data struct {
			Items []struct {
				Condition struct {
					Photographs []any `json:"photographs"`
				} `json:"condition_seized"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(env.Content, &content); err != nil {
		t.Fatal(err)
	}
	if got := content.Data.Items[0].Condition.Photographs; !reflect.DeepEqual(got, want) {
		t.Errorf("signed block photographs = %v, want %v", got, want)
	}
}

func TestProjectAndRebuild_RefusePhotographWithoutSHA256Alg_S3(t *testing.T) {
	for _, b := range badPhotographs {
		t.Run(b.name, func(t *testing.T) {
			e := newEnv(t)
			e.storeFiles()
			e.mustRegister(io1, "1/2026", regData()) // control: the object form is accepted and projected
			if _, err := cases.Project(readBlocks(t, e.app)); err != nil {
				t.Fatalf("control: Project of a sound registration: %v", err)
			}
			if refusedByLedger(t, b.p) {
				return
			}
			// A really signed registration with the bad photograph, put in the ledger past Register's checks
			// (as a tampered database would hold it).
			if _, err := ledger.AppendChecked(e.ctx, e.app, regSigned(t, io1, "2/2026", photoData(b.p)), now, accept); err != nil {
				t.Fatal(err)
			}
			if _, err := cases.Project(readBlocks(t, e.app)); err == nil {
				t.Error("Project accepted the photograph")
			}
			dropRows(t, e.super)
			err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists)
			if !errors.Is(err, cases.ErrRefused) {
				t.Errorf("Rebuild err = %v, want ErrRefused", err)
			}
			if n := e.count("cases") + e.count("items") + e.count("case_files"); n != 0 {
				t.Errorf("%d rows written by a refused rebuild", n)
			}
		})
	}
}
