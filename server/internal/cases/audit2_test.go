package cases_test

// Second security audit of M4 (docs/08-reviews/M4-workflow.md T2, T3, T10, T12; D-43) at registration.

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// ---------- T2 ----------

func TestRegister_SignedTimeAheadOfSavingHasSixtySecondsOfRoom_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	before := e.state()
	_, err := e.register(regSignedAt(t, "311/2026", now.Add(61*time.Second)))
	if !errors.Is(err, cases.ErrRefused) || !errors.Is(err, ledger.ErrClockSkew) {
		t.Fatalf("signed 61 seconds ahead: err = %v, want ErrRefused and ErrClockSkew", err)
	}
	if e.state() != before {
		t.Fatal("a refused registration saved something")
	}
	if _, err := e.register(regSignedAt(t, "311/2026", now.Add(60*time.Second))); err != nil {
		t.Fatalf("signed exactly 60 seconds ahead: %v", err)
	}
}

// ---------- T3 ----------

// Every text of a record goes through cases.Text.
func TestText_NeedsAVisibleLetterOrDigitAndNoReorderingCharacters_FR_CASE_01(t *testing.T) {
	for name, s := range map[string]string{
		"zero width space":           "\u200b",
		"zero width non-joiner":      "\u200c",
		"zero width joiners":         "\u200c\u200d",
		"word joiner and BOM":        "\u2060\ufeff",
		"soft hyphen":                "\u00ad",
		"hangul filler":              "\u3164",
		"half width hangul filler":   "\uffa0",
		"blank braille":              "\u2800",
		"full stops":                 "...",
		"a dash":                     "-",
		"punctuation and spaces":     " ?! / ",
		"left to right mark":         "ab\u200ecd",
		"right to left mark":         "ab\u200fcd",
		"arabic letter mark":         "ab\u061ccd",
		"left to right embedding":    "ab\u202acd",
		"right to left embedding":    "ab\u202bcd",
		"pop directional formatting": "ab\u202ccd",
		"left to right override":     "ab\u202dcd",
		"right to left override":     "ab\u202ecd",
		"left to right isolate":      "ab\u2066cd",
		"right to left isolate":      "ab\u2067cd",
		"first strong isolate":       "ab\u2068cd",
		"pop directional isolate":    "ab\u2069cd",
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := cases.Text(raw, "reason"); !errors.Is(err, cases.ErrInvalid) {
				t.Errorf("%+q: err = %v, want ErrInvalid", s, err)
			}
		})
	}
}

func TestText_HindiWithJoinersAndShortTextsPass_FR_CASE_01(t *testing.T) {
	for _, s := range []string{
		"रक्\u200dत के नमूने", "उन\u200cके कागज़ात", "क्\u200cष", "७", "7", "A", "क", "Seal no. 7 - intact.",
	} {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := cases.Text(raw, "reason")
		if err != nil || got != s {
			t.Errorf("%+q: %+q, %v; want it unchanged", s, got, err)
		}
	}
}

func TestParseItems_IdentityNumbersTakeOnlyASCII_FR_ITEM_02(t *testing.T) {
	for _, field := range []string{"serial_no", "uin", "uid", "cloud_id"} {
		t.Run(field, func(t *testing.T) {
			for _, ok := range []string{"SN-1", "ab/20.0_1:Z #7 (x)"} {
				it := itemObj("M-1", "mobile")
				it[field] = ok
				if _, err := parseOne(t, it); err != nil {
					t.Errorf("%q refused: %v", ok, err)
				}
			}
			for name, bad := range map[string]string{
				"Cyrillic A":        "SN-\u0410",
				"full width digit":  "SN-\uff11",
				"en dash":           "SN\u20131",
				"no-break space":    "SN\u00a01",
				"zero width joiner": "SN\u200c1",
				"Hindi":             "क्रम 1",
			} {
				it := itemObj("M-1", "mobile")
				it[field] = bad
				if _, err := parseOne(t, it); !errors.Is(err, cases.ErrInvalid) {
					t.Errorf("%s: err = %v, want ErrInvalid", name, err)
				}
			}
		})
	}
	// Only the identity numbers: a make may be written in Hindi.
	it := itemObj("M-1", "mobile")
	it["make"], it["model"] = "सैमसंग", "गैलेक्सी"
	if _, err := parseOne(t, it); err != nil {
		t.Errorf("make and model in Hindi refused: %v", err)
	}
}

// ---------- T10: the case number ----------

// seedRegistration puts a really signed registration into the ledger past Register's checks.
func (e env) seedRegistration(ref string) {
	e.t.Helper()
	pass := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	if _, err := ledger.AppendChecked(e.ctx, e.app, regSigned(e.t, io1, ref, regData()), now, pass); err != nil {
		e.t.Fatal(err)
	}
}

// Plain range chosen for "a possible year": 2000 (the Information Technology Act) to the year of saving in IST.
func TestRegister_RefusesAnImpossibleCaseNumber_FR_CASE_01(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	for _, ref := range []string{"0318/2026", "00/2026", "000001/2026", "318/1999", "318/2027", "318/0000", "318/9999"} {
		e.refused(ref, regSigned(t, io1, ref, regData()))
	}
	for _, ref := range []string{"318/2026", "100000/2000"} {
		e.mustRegister(io1, ref, regData())
	}
}

func TestRebuild_RefusesAnImpossibleCaseNumber_FR_LED_04(t *testing.T) {
	for _, ref := range []string{"0318/2026", "318/1999", "318/2027"} {
		t.Run(ref[:len(ref)-5]+"-"+ref[len(ref)-4:], func(t *testing.T) {
			e := newEnv(t)
			e.storeFiles()
			e.seedRegistration(ref)
			if err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists); !errors.Is(err, cases.ErrRefused) {
				t.Fatalf("Rebuild: err = %v, want ErrRefused", err)
			}
			if got := e.state(); got[1]+got[2]+got[3] != 0 {
				t.Fatalf("a refused rebuild wrote rows: blocks, cases, case_files, items = %v", got)
			}
		})
	}
}

// The year is the year in India: at 00:30 IST on 1 January a case of the new year can be registered.
func TestRegister_TheYearOfACaseNumberIsTheISTYear_FR_CASE_01(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	at := time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC)
	// The list of newEnv has expired by then.
	p := pki()
	crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number: big.NewInt(2), ThisUpdate: at.Add(-time.Hour), NextUpdate: at.Add(24 * time.Hour),
	}, p.root, p.rootKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.lists.Store(e.ctx, crl); err != nil {
		t.Fatal(err)
	}
	data := regData()
	data["case"].(obj)["registered_on"] = "2027-01-01"
	data["case"].(obj)["due_date"] = "2027-01-20"
	c := regContent(io1, "1/2027", data)
	c.Time = at
	if _, err := cases.Register(e.ctx, e.app, signedBy(t, c, io1.Cert, io1.ID), at, p.pool, e.lists); err != nil {
		t.Fatalf("1/2027 at 00:30 IST on 1 January 2027: %v", err)
	}
}

// ---------- T12 ----------

func manyItems(n int) []any {
	l := make([]any, n)
	for i := range l {
		l[i] = regItem(fmt.Sprintf("M-%d", i+1), "mobile", abcHex)
	}
	return l
}

func TestParseItems_AtMost500Items_FR_CASE_03(t *testing.T) {
	got, err := cases.ParseItems(rawJSON(t, manyItems(500)), now)
	if err != nil || len(got) != 500 {
		t.Fatalf("500 items: %d, %v", len(got), err)
	}
	if _, err := cases.ParseItems(rawJSON(t, manyItems(501)), now); !errors.Is(err, cases.ErrInvalid) {
		t.Fatalf("501 items: err = %v, want ErrInvalid", err)
	}
}

func TestRegister_AtMost500Items_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	data := regData()
	data["documents"] = data["documents"].([]any)[:2] // no Part A: none of the items is a digital_files item
	data["items"] = manyItems(501)
	e.refused("501 items", regSigned(t, io1, "311/2026", data))
	data["items"] = manyItems(500)
	e.mustRegister(io1, "311/2026", data)
	if n := e.count("items"); n != 500 {
		t.Fatalf("%d items, want 500", n)
	}
}
