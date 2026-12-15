package cases_test

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// FIPS 180-2 Appendix A.1: SHA-256("abc"). Independent of this code base.
const abcHex = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// FIPS 180-2 Appendix B.1: SHA-256("abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq").
const abcdbcHex = "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1"

// doc builds a document. A nil mark means "no mark": the key is omitted (D-14, see details_test.go).
func doc(kind, name, sha string, mark any) obj {
	d := obj{"kind": kind, "name": name, "sha256": sha, "alg": "SHA-256"}
	if mark != nil {
		d["mark"] = mark
	}
	return d
}

func validDocs() []any {
	return []any{
		doc("request_letter", "Request letter.pdf", abcHex, nil),
		doc("source_part_a", "Part A item 1.pdf", abcdbcHex, "M-1"),
	}
}

func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func refusesDocs(t *testing.T, raw string, key string) {
	t.Helper()
	_, err := cases.ParseDocuments(json.RawMessage(raw))
	if err == nil {
		t.Errorf("accepted, want refusal naming %q:\n%s", key, raw)
		return
	}
	if !errors.Is(err, cases.ErrInvalid) {
		t.Errorf("error does not wrap ErrInvalid: %v", err)
	}
	if !strings.Contains(err.Error(), key) {
		t.Errorf("error %q does not name %q", err, key)
	}
}

func refusesDocList(t *testing.T, docs []any, key string) {
	t.Helper()
	refusesDocs(t, string(rawJSON(t, docs)), key)
}

func TestParseDocuments_ValidListGivesTheValues_FR_CASE_02(t *testing.T) {
	got, err := cases.ParseDocuments(rawJSON(t, validDocs()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d documents, want 2", len(got))
	}
	want, _ := hex.DecodeString(abcHex)
	if got[0].Kind != "request_letter" || got[0].Name != "Request letter.pdf" || got[0].Alg != "SHA-256" || got[0].Mark != "" ||
		hex.EncodeToString(got[0].SHA256[:]) != hex.EncodeToString(want) {
		t.Errorf("first document = %+v", got[0])
	}
	if got[1].Kind != "source_part_a" || got[1].Mark != "M-1" || hex.EncodeToString(got[1].SHA256[:]) != abcdbcHex {
		t.Errorf("second document = %+v", got[1])
	}
}

func TestParseDocuments_EmptyListAllowed_FR_CASE_02(t *testing.T) {
	got, err := cases.ParseDocuments(json.RawMessage(`[]`))
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want an empty list", got, err)
	}
}

func TestParseDocuments_EveryKindAccepted_FR_CASE_02(t *testing.T) {
	hexes := []string{abcHex, abcdbcHex, strings.Repeat("0", 64), strings.Repeat("1", 64), strings.Repeat("2", 64)}
	docs := []any{
		doc("request_letter", "a", hexes[0], nil),
		doc("seizure_list", "b", hexes[1], nil),
		doc("seal_impression", "c", hexes[2], nil),
		doc("source_part_a", "d", hexes[3], "M-2"),
		doc("other", "e", hexes[4], nil),
	}
	if _, err := cases.ParseDocuments(rawJSON(t, docs)); err != nil {
		t.Fatal(err)
	}
	// "other" may also name an item mark.
	if _, err := cases.ParseDocuments(rawJSON(t, []any{doc("other", "e", hexes[4], "M-3")})); err != nil {
		t.Errorf("other with a mark: %v", err)
	}
}

func TestParseDocuments_NotAnArrayRefused_FR_CASE_02(t *testing.T) {
	for _, raw := range []string{`{}`, `null`, `"x"`, `5`, ``, `[`, `[] []`, `[]x`} {
		refusesDocs(t, raw, "documents")
	}
}

func TestParseDocuments_ElementNotAnObjectRefusedNamesIndex_FR_CASE_02(t *testing.T) {
	refusesDocs(t, `[5]`, "documents[0]")
	refusesDocs(t, `[null]`, "documents[0]")
	refusesDocList(t, []any{validDocs()[0], "x"}, "documents[1]")
}

func TestParseDocuments_UnknownKeyRefused_FR_CASE_02(t *testing.T) {
	d := doc("other", "x", abcHex, nil)
	d["size"] = 3
	refusesDocList(t, []any{d}, "size")
}

func TestParseDocuments_MissingKeyRefused_FR_CASE_02(t *testing.T) {
	for _, k := range []string{"kind", "name", "sha256", "alg"} {
		d := doc("other", "x", abcHex, nil)
		delete(d, k)
		refusesDocList(t, []any{d}, k)
	}
}

func TestParseDocuments_OmittedMarkAcceptedWhereOptional_FR_CASE_02(t *testing.T) {
	for _, k := range []string{"request_letter", "seizure_list", "seal_impression", "other"} {
		docs, err := cases.ParseDocuments(rawJSON(t, []any{doc(k, "x", abcHex, nil)}))
		if err != nil || len(docs) != 1 || docs[0].Mark != "" {
			t.Errorf("%s without a mark: %+v, %v", k, docs, err)
		}
	}
}

func TestParseDocuments_NullMarkRefused_D_14(t *testing.T) {
	for _, k := range []string{"request_letter", "seizure_list", "seal_impression", "other", "source_part_a"} {
		d := doc(k, "x", abcHex, nil)
		d["mark"] = nil
		refusesDocList(t, []any{d}, "mark")
	}
}

func TestParseDocuments_RepeatedKeyRefused_FR_CASE_02(t *testing.T) {
	raw := `[{"kind":"other","kind":"other","name":"x","sha256":"` + abcHex + `","alg":"SHA-256"}]`
	refusesDocs(t, raw, "kind")
}

func TestParseDocuments_FoldedKeyCaseRefused_FR_CASE_02(t *testing.T) {
	raw := `[{"Kind":"other","name":"x","sha256":"` + abcHex + `","alg":"SHA-256"}]`
	refusesDocs(t, raw, "Kind")
	raw = `[{"kind":"other","name":"x","SHA256":"` + abcHex + `","alg":"SHA-256"}]`
	refusesDocs(t, raw, "SHA256")
}

func TestParseDocuments_TrailingDataRefused_FR_CASE_02(t *testing.T) {
	good := string(rawJSON(t, validDocs()))
	refusesDocs(t, good+` {}`, "documents")
	refusesDocs(t, good+`x`, "documents")
}

func TestParseDocuments_NotUTF8Refused_FR_CASE_02(t *testing.T) {
	raw := `[{"kind":"other","name":"` + "\xff" + `","sha256":"` + abcHex + `","alg":"SHA-256"}]`
	refusesDocs(t, raw, "documents")
}

func TestParseDocuments_BadHexRefused_FR_CASE_02(t *testing.T) {
	bad := []string{
		"",
		strings.Repeat("a", 63),
		strings.Repeat("a", 65),
		strings.Repeat("g", 64),
		strings.ToUpper(abcHex),
		"0x" + abcHex[2:],
		" " + abcHex[1:],
	}
	for _, h := range bad {
		refusesDocList(t, []any{doc("other", "x", h, nil)}, "sha256")
	}
	refusesDocList(t, []any{doc("other", "x", "", nil), doc("other", "y", abcHex, nil)}, "documents[0]")
	d := doc("other", "x", abcHex, nil)
	d["sha256"] = 7
	refusesDocList(t, []any{d}, "sha256")
	d["sha256"] = nil
	refusesDocList(t, []any{d}, "sha256")
}

func TestParseDocuments_AlgMustBeSHA256_FR_CASE_02(t *testing.T) {
	for _, a := range []any{"SHA-1", "sha-256", "SHA256", "SHA-512", "", nil, 256} {
		d := doc("other", "x", abcHex, nil)
		d["alg"] = a
		refusesDocList(t, []any{d}, "alg")
	}
}

func TestParseDocuments_BadKindRefused_FR_CASE_02(t *testing.T) {
	for _, k := range []any{"", "Request_Letter", "letter", "request letter", "source_part_b", nil, 1} {
		d := doc("other", "x", abcHex, nil)
		d["kind"] = k
		refusesDocList(t, []any{d}, "kind")
	}
}

func TestParseDocuments_NameTextRules_FR_CASE_02(t *testing.T) {
	for _, n := range []any{"", "   ", strings.Repeat("a", 501), "tab\there", "nl\nx", nil, 5} {
		d := doc("other", "x", abcHex, nil)
		d["name"] = n
		refusesDocList(t, []any{d}, "name")
	}
	if _, err := cases.ParseDocuments(rawJSON(t, []any{doc("other", strings.Repeat("ज", 500), abcHex, nil)})); err != nil {
		t.Errorf("500 characters of Devanagari: %v", err)
	}
}

func TestParseDocuments_MarkRules_FR_CASE_02(t *testing.T) {
	// source_part_a belongs to an evidence item: its mark is required.
	refusesDocList(t, []any{doc("source_part_a", "p", abcHex, nil)}, "mark")
	// Case-level documents never carry a mark.
	for _, k := range []string{"request_letter", "seizure_list", "seal_impression"} {
		refusesDocList(t, []any{doc(k, "p", abcHex, "M-1")}, "mark")
	}
	// A mark is text with the text rules (null is refused: see TestParseDocuments_NullMarkRefused_D_14).
	for _, m := range []any{"", "   ", strings.Repeat("a", 501), "a\tb", 5, true} {
		refusesDocList(t, []any{doc("source_part_a", "p", abcHex, m)}, "mark")
		refusesDocList(t, []any{doc("other", "p", abcHex, m)}, "mark")
	}
}

func TestParseDocuments_SameFingerprintTwiceRefused_FR_CASE_02(t *testing.T) {
	docs := []any{doc("request_letter", "a", abcHex, nil), doc("other", "b", abcHex, nil)}
	refusesDocList(t, docs, abcHex)
	refusesDocList(t, docs, "documents[1]")
}

func TestParseDocuments_NamesMayRepeat_FR_CASE_02(t *testing.T) {
	docs := []any{doc("other", "scan.pdf", abcHex, nil), doc("other", "scan.pdf", abcdbcHex, nil)}
	if _, err := cases.ParseDocuments(rawJSON(t, docs)); err != nil {
		t.Errorf("same name, different content: %v", err)
	}
}

func TestParseDocuments_ErrorNamesTheIndex_FR_CASE_02(t *testing.T) {
	bad := doc("other", "x", "zz", nil)
	refusesDocList(t, []any{validDocs()[0], bad}, "documents[1]")
}

// storedDB returns a migrated database (as cms_app) holding the file "abc".
func storedDB(t *testing.T) *sql.DB {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	s := &storage.Store{Dir: t.TempDir(), DB: app}
	f, err := s.Put(context.Background(), strings.NewReader("abc"), "application/pdf", 1<<20, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(f.SHA256[:]); got != abcHex {
		t.Fatalf("stored fingerprint %s, want FIPS 180-2 %s", got, abcHex)
	}
	return app
}

// counting wraps a *sql.DB and counts queries.
type counting struct {
	*sql.DB
	n atomic.Int32
}

func (c *counting) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n.Add(1)
	return c.DB.QueryContext(ctx, q, args...)
}

func TestDocumentFingerprint_AbcMatchesFIPSVectorAndIsStored_FR_CASE_02(t *testing.T) {
	app := storedDB(t)
	docs, err := cases.ParseDocuments(rawJSON(t, []any{doc("seizure_list", "list.pdf", abcHex, nil)}))
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(docs[0].SHA256[:]); got != abcHex || docs[0].Alg != "SHA-256" {
		t.Errorf("document fingerprint = %s %s, want SHA-256 %s", docs[0].Alg, got, abcHex)
	}
	if err := cases.CheckStored(context.Background(), app, docs); err != nil {
		t.Errorf("stored document refused: %v", err)
	}
}

func TestCheckStored_UnknownFingerprintRefusedNamesIt_FR_CASE_02(t *testing.T) {
	app := storedDB(t)
	docs, err := cases.ParseDocuments(rawJSON(t, []any{doc("other", "x", abcHex, nil), doc("other", "y", abcdbcHex, nil)}))
	if err != nil {
		t.Fatal(err)
	}
	err = cases.CheckStored(context.Background(), app, docs)
	if err == nil || !errors.Is(err, cases.ErrInvalid) || !strings.Contains(err.Error(), abcdbcHex) {
		t.Errorf("err = %v, want ErrInvalid naming %s", err, abcdbcHex)
	}
}

func TestCheckStored_EmptyListAccepted_FR_CASE_02(t *testing.T) {
	app := storedDB(t)
	if err := cases.CheckStored(context.Background(), app, nil); err != nil {
		t.Error(err)
	}
}

func TestCheckStored_OneQueryForManyDocuments_FR_CASE_02(t *testing.T) {
	app := storedDB(t)
	var docs []cases.Document
	for i := 0; i < 20; i++ {
		docs = append(docs, cases.Document{Kind: "other", Name: "n", SHA256: [32]byte{byte(i + 1)}, Alg: "SHA-256"})
	}
	docs = append(docs, mustDoc(t, abcHex))
	c := &counting{DB: app}
	err := cases.CheckStored(context.Background(), c, docs)
	if err == nil {
		t.Fatal("unknown fingerprints accepted")
	}
	if n := c.n.Load(); n != 1 {
		t.Errorf("%d queries for %d documents, want 1 (no N+1)", n, len(docs))
	}
	c2 := &counting{DB: app}
	if err := cases.CheckStored(context.Background(), c2, []cases.Document{mustDoc(t, abcHex)}); err != nil || c2.n.Load() != 1 {
		t.Errorf("err = %v, queries = %d", err, c2.n.Load())
	}
}

func mustDoc(t *testing.T, h string) cases.Document {
	t.Helper()
	ds, err := cases.ParseDocuments(rawJSON(t, []any{doc("other", "n", h, nil)}))
	if err != nil {
		t.Fatal(err)
	}
	return ds[0]
}
