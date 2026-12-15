package cases

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

// Document is one file attached to a case (FR-CASE-02). Mark names the
// evidence item it belongs to; it is empty for a case-level document.
type Document struct {
	Kind, Name string
	SHA256     [32]byte
	Alg        string
	Mark       string
}

var documentKeys = []string{"kind", "name", "sha256", "alg"}

// ParseDocuments reads the documents list. Each element is matched exactly like
// the details object: unknown, missing and repeated keys are refused. A refusal names the element, as documents[i].
func ParseDocuments(raw json.RawMessage) ([]Document, error) {
	if !utf8.Valid(raw) {
		return nil, invalid("documents", "not valid UTF-8")
	}
	elems, err := readList(raw, "documents")
	if err != nil {
		return nil, err
	}

	docs := make([]Document, 0, len(elems))
	seen := map[[32]byte]bool{}
	for i, el := range elems {
		name := fmt.Sprintf("documents[%d]", i)
		d, err := parseDocument(el, name)
		if err != nil {
			return nil, wrapKey(err, name)
		}
		if seen[d.SHA256] {
			return nil, invalid(name, "fingerprint %s appears twice", hex.EncodeToString(d.SHA256[:]))
		}
		seen[d.SHA256] = true
		docs = append(docs, d)
	}
	return docs, nil
}

// readList reads one JSON list into its elements. It refuses anything that is
// not a list and data after the list.
func readList(raw []byte, name string) ([]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, invalid(name, "must be a JSON list")
	}
	var elems []json.RawMessage
	for dec.More() {
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, invalid(name, "%v", err)
		}
		elems = append(elems, v)
	}
	if _, err := dec.Token(); err != nil {
		return nil, invalid(name, "%v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, invalid(name, "data after the list")
	}
	return elems, nil
}

func parseDocument(raw json.RawMessage, name string) (Document, error) {
	var d Document
	m, err := readObject(raw, name, documentKeys, []string{"mark"})
	if err != nil {
		return d, err
	}
	if d.Kind, err = jsonString(m["kind"], "kind"); err != nil {
		return d, err
	}
	switch d.Kind {
	case "request_letter", "seizure_list", "seal_impression", "source_part_a", "other":
	default:
		return d, invalid("kind", "must be request_letter, seizure_list, seal_impression, source_part_a or other")
	}
	if d.Name, err = text(m["name"], "name"); err != nil {
		return d, err
	}
	if err = fingerprint(m["sha256"], "sha256", &d.SHA256); err != nil {
		return d, err
	}
	if d.Alg, err = jsonString(m["alg"], "alg"); err != nil {
		return d, err
	}
	if d.Alg != "SHA-256" {
		return d, invalid("alg", "must be SHA-256")
	}
	hasMark := m["mark"] != nil
	if hasMark {
		if d.Mark, err = text(m["mark"], "mark"); err != nil {
			return d, err
		}
	}
	switch {
	case d.Kind == "source_part_a" && !hasMark:
		return d, invalid("mark", "is required for source_part_a")
	case hasMark && d.Kind != "source_part_a" && d.Kind != "other":
		return d, invalid("mark", "must be left out for %s", d.Kind)
	}
	return d, nil
}

// fingerprint reads 64 lower-case hexadecimal characters into dst.
func fingerprint(raw json.RawMessage, key string, dst *[32]byte) error {
	s, err := jsonString(raw, key)
	if err != nil {
		return err
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(dst) || hex.EncodeToString(b) != s {
		return invalid(key, "must be 64 lower-case hexadecimal characters")
	}
	copy(dst[:], b)
	return nil
}

// CheckStored refuses a document whose fingerprint is not a stored file. It
// asks the database once, however many documents there are.
func CheckStored(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, docs []Document) error {
	names := make([]string, len(docs))
	for i := range docs {
		names[i] = fmt.Sprintf("documents[%d]", i)
	}
	return checkStored(ctx, q, docs, names)
}

// checkStored is CheckStored with the name to report for each document.
func checkStored(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, docs []Document, names []string) error {
	if len(docs) == 0 {
		return nil
	}
	want := make([][]byte, len(docs))
	for i := range docs {
		want[i] = docs[i].SHA256[:]
	}
	rows, err := q.QueryContext(ctx, `SELECT sha256 FROM files WHERE sha256 = ANY($1::bytea[])`, want)
	if err != nil {
		return fmt.Errorf("cases: check stored files: %w", err)
	}
	defer rows.Close()
	have := map[[32]byte]bool{}
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return fmt.Errorf("cases: check stored files: %w", err)
		}
		have[[32]byte(b)] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("cases: check stored files: %w", err)
	}
	for i, d := range docs {
		if !have[d.SHA256] {
			return invalid(names[i], "fingerprint %s is not a stored file", hex.EncodeToString(d.SHA256[:]))
		}
	}
	return nil
}
