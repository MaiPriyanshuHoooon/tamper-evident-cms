package ledger

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
)

const timeLayout = "2006-01-02T15:04:05Z"

// Content is what the officer signs for one action (SDS 3.1).
type Content struct {
	Action string
	Actor  string
	Case   string // empty for user and certificate blocks
	Data   map[string]any
	For    string // the user acted for by an acting officer (FR-AUTH-06); empty in one's own role
	ID     string // the one-time ID, see NewID
	Role   string
	Time   time.Time
}

// NewID returns a one-time ID: 16 random bytes as 32 lowercase hex characters.
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("ledger: new id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// Bytes returns the canonical JSON of the content. Make it once and store it:
// signatures are checked over the stored bytes, never over a rebuild.
func (c Content) Bytes() ([]byte, error) {
	for name, v := range map[string]string{"action": c.Action, "actor": c.Actor, "role": c.Role} {
		if v == "" {
			return nil, fmt.Errorf("ledger: content %s is empty", name)
		}
	}
	if !isID(c.ID) {
		return nil, errors.New("ledger: content id must be 32 lowercase hex characters")
	}
	t, err := formatTime(c.Time)
	if err != nil {
		return nil, fmt.Errorf("ledger: content time: %w", err)
	}
	for name, v := range map[string]string{"action": c.Action, "actor": c.Actor, "role": c.Role, "case": c.Case, "for": c.For} {
		if !utf8.ValidString(v) {
			return nil, fmt.Errorf("ledger: content %s is not valid UTF-8", name)
		}
	}
	data := c.Data
	if data == nil {
		data = map[string]any{}
	}
	if err := checkData(data); err != nil {
		return nil, fmt.Errorf("ledger: content data: %w", err)
	}
	m := map[string]any{
		"action": c.Action, "actor": c.Actor, "data": data,
		"id": c.ID, "role": c.Role, "time": t,
	}
	if c.Case != "" {
		m["case"] = c.Case
	}
	if c.For != "" {
		m["for"] = c.For
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("ledger: content: %w", err)
	}
	return Canonical(raw)
}

// checkData allows only what the canonical form allows: text, whole numbers
// (int64), booleans, lists and objects. A float64 is refused even when whole.
func checkData(v any) error {
	switch v := v.(type) {
	case string:
		if !utf8.ValidString(v) {
			return errors.New("text is not valid UTF-8")
		}
		return nil
	case bool:
		return nil
	case int64:
		if v > maxSafeInt || v < -maxSafeInt {
			return fmt.Errorf("number %d is outside +-(2^53-1)", v)
		}
		return nil
	case []any:
		for _, e := range v {
			if err := checkData(e); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		for k, e := range v {
			if !utf8.ValidString(k) {
				return errors.New("key is not valid UTF-8")
			}
			if err := checkData(e); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("type %T is not allowed", v)
	}
}

func isID(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// formatTime returns t in UTC as whole seconds with a Z. A zero or sub-second time is refused.
func formatTime(t time.Time) (string, error) {
	if t.IsZero() {
		return "", errors.New("time is not set")
	}
	if t.Nanosecond() != 0 {
		return "", errors.New("time has a fraction of a second")
	}
	return t.UTC().Format(timeLayout), nil
}

// Signature is one DSC signature over the content bytes (SDS 3.2).
type Signature struct {
	By    string   `json:"by"`
	Certs []string `json:"certs"` // base64 certificate chain: signer, issuer, root
	CRLs  []string `json:"crls"`  // SHA-256 of each revocation list used
	Sig   string   `json:"sig"`
}

// Envelope is one ledger block (SDS 3.2). Its code is SHA-256 of Bytes().
// A DSC block has Signatures; a session block has Session (the sign-in record
// number) instead. Exactly one of the two must be set.
type Envelope struct {
	N          int64
	CaseSeq    int64 // 0 for blocks that belong to no case
	Content    json.RawMessage
	Prev       [32]byte
	SavedAt    time.Time
	Session    int64
	Signatures []Signature
}

// Bytes returns the canonical envelope. Content is copied in exactly as given;
// it must already be canonical.
func (e Envelope) Bytes() ([]byte, error) {
	if e.N < 1 {
		return nil, errors.New("ledger: envelope n must be 1 or more")
	}
	if e.CaseSeq < 0 {
		return nil, errors.New("ledger: envelope case_seq is negative")
	}
	hasSigs, hasSession := len(e.Signatures) > 0, e.Session != 0
	if hasSigs == hasSession || e.Session < 0 {
		return nil, errors.New("ledger: envelope needs signatures or a session number (not both)")
	}
	savedAt, err := formatTime(e.SavedAt)
	if err != nil {
		return nil, fmt.Errorf("ledger: envelope saved_at: %w", err)
	}
	if _, _, err := e.checkContent(); err != nil {
		return nil, err
	}

	out := []byte(`{"alg":"SHA-256"`)
	if e.CaseSeq > 0 {
		out = append(out, `,"case_seq":`...)
		out = strconv.AppendInt(out, e.CaseSeq, 10)
	}
	out = append(out, `,"content":`...)
	out = append(out, e.Content...)
	if hasSigs {
		out = append(out, `,"kind":"dsc"`...)
	} else {
		out = append(out, `,"kind":"session"`...)
	}
	out = append(out, `,"n":`...)
	out = strconv.AppendInt(out, e.N, 10)
	out = append(out, `,"prev":"`...)
	out = hex.AppendEncode(out, e.Prev[:])
	out = append(out, `","saved_at":"`...)
	out = append(out, savedAt...)
	out = append(out, '"')
	if hasSession {
		out = append(out, `,"session":{"no":`...)
		out = strconv.AppendInt(out, e.Session, 10)
		out = append(out, '}')
	} else if out, err = appendSignatures(out, e.Signatures); err != nil {
		return nil, err
	}
	return append(out, '}'), nil
}

// checkContent requires canonical content that meets the schema, with "case"
// present exactly when case_seq is set. It returns the case and one-time ID.
func (e Envelope) checkContent() (caseRef, id string, err error) {
	if caseRef, id, err = ReadContent(e.Content); err != nil {
		return "", "", err
	}
	if (caseRef != "") != (e.CaseSeq > 0) {
		return "", "", errors.New("ledger: envelope case_seq is set exactly when the content names a case")
	}
	return caseRef, id, nil
}

// ReadContent accepts only signed content that is in canonical form and meets
// the schema of SDS 3.1. It returns the case ("" for none) and one-time ID. The
// signing program uses it, so that it signs only what a block can hold.
func ReadContent(content []byte) (caseRef, id string, err error) {
	canon, err := Canonical(content)
	if err != nil {
		return "", "", fmt.Errorf("ledger: envelope content: %w", err)
	}
	if !bytes.Equal(canon, content) {
		return "", "", errors.New("ledger: envelope content is not in canonical form")
	}
	return readContent(content)
}

// checkContentSchema enforces the content schema of SDS 3.1 on canonical
// content bytes and reports whether the content names a case.
// contentKeys are the only keys signed content may have (SDS §3.1); true marks
// the required ones.
var contentKeys = map[string]bool{"action": true, "actor": true, "case": false, "data": true, "for": false, "id": true, "role": true, "time": true}

// readContent checks signed content against the SDS §3.1 schema and returns
// its case reference ("" for none) and one-time ID. It is the one place the
// content is read: keys are matched exactly, because Go's struct decoding folds
// case ("Case" and "caſe" both fill "case"), and a reader of the exact bytes
// would then see another case than the ledger files the block under.
func readContent(content []byte) (caseRef, id string, err error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(content, &m); err != nil {
		return "", "", fmt.Errorf("ledger: envelope content: %w", err)
	}
	for k := range m {
		if _, ok := contentKeys[k]; !ok {
			return "", "", fmt.Errorf("ledger: envelope content: unknown key %q", k)
		}
	}
	for k, required := range contentKeys {
		if _, ok := m[k]; required && !ok {
			return "", "", fmt.Errorf("ledger: envelope content: %s is missing", k)
		}
	}
	text := func(name string) (string, error) {
		raw := m[name]
		var s string
		if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &s) != nil || s == "" {
			return "", fmt.Errorf("ledger: envelope content: %s must be non-empty text", name)
		}
		return s, nil
	}
	for _, name := range []string{"action", "actor", "role"} {
		if _, err := text(name); err != nil {
			return "", "", err
		}
	}
	if _, ok := m["case"]; ok {
		if caseRef, err = text("case"); err != nil {
			return "", "", err
		}
	}
	if _, ok := m["for"]; ok {
		if _, err := text("for"); err != nil {
			return "", "", err
		}
	}
	if id, err = text("id"); err != nil {
		return "", "", err
	}
	if !isID(id) {
		return "", "", errors.New("ledger: envelope content: id must be 32 lowercase hex characters")
	}
	t, err := text("time")
	if err != nil {
		return "", "", err
	}
	if parsed, err := time.Parse(timeLayout, t); err != nil || parsed.Format(timeLayout) != t {
		return "", "", errors.New("ledger: envelope content: time must be UTC whole seconds with Z")
	}
	if d := m["data"]; len(d) == 0 || d[0] != '{' {
		return "", "", errors.New("ledger: envelope content: data must be an object")
	}
	return caseRef, id, nil
}

func appendSignatures(out []byte, sigs []Signature) ([]byte, error) {
	out = append(out, `,"signatures":[`...)
	for i, s := range sigs {
		if i > 0 {
			out = append(out, ',')
		}
		var err error
		out = append(out, `{"by":`...)
		if out, err = appendString(out, s.By); err != nil {
			return nil, err
		}
		out = append(out, `,"certs":`...)
		if out, err = appendStrings(out, s.Certs); err != nil {
			return nil, err
		}
		out = append(out, `,"crls":`...)
		if out, err = appendStrings(out, s.CRLs); err != nil {
			return nil, err
		}
		out = append(out, `,"sig":`...)
		if out, err = appendString(out, s.Sig); err != nil {
			return nil, err
		}
		out = append(out, '}')
	}
	return append(out, ']'), nil
}

func appendStrings(out []byte, list []string) ([]byte, error) {
	out = append(out, '[')
	for i, s := range list {
		if i > 0 {
			out = append(out, ',')
		}
		var err error
		if out, err = appendString(out, s); err != nil {
			return nil, err
		}
	}
	return append(out, ']'), nil
}

// wireEnvelope is the envelope as it reads from JSON.
type wireEnvelope struct {
	Alg     string          `json:"alg"`
	CaseSeq int64           `json:"case_seq"`
	Content json.RawMessage `json:"content"`
	Kind    string          `json:"kind"`
	N       int64           `json:"n"`
	Prev    string          `json:"prev"`
	SavedAt string          `json:"saved_at"`
	Session *struct {
		No int64 `json:"no"`
	} `json:"session"`
	Signatures []Signature `json:"signatures"`
}

// ParseEnvelope reads stored envelope bytes. It refuses unknown keys and any
// input that is not exactly the canonical form of a valid envelope.
func ParseEnvelope(b []byte) (Envelope, error) {
	canon, err := Canonical(b)
	if err != nil {
		return Envelope{}, fmt.Errorf("ledger: parse envelope: %w", err)
	}
	if !bytes.Equal(canon, b) {
		return Envelope{}, errors.New("ledger: parse envelope: not in canonical form")
	}
	var w wireEnvelope
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return Envelope{}, fmt.Errorf("ledger: parse envelope: %w", err)
	}
	prev, err := hex.DecodeString(w.Prev)
	if err != nil || len(prev) != 32 {
		return Envelope{}, errors.New("ledger: parse envelope: prev must be 64 hex characters")
	}
	savedAt, err := time.Parse(timeLayout, w.SavedAt)
	if err != nil {
		return Envelope{}, fmt.Errorf("ledger: parse envelope: saved_at: %w", err)
	}
	e := Envelope{N: w.N, CaseSeq: w.CaseSeq, Content: w.Content, SavedAt: savedAt, Signatures: w.Signatures}
	copy(e.Prev[:], prev)
	if w.Session != nil {
		e.Session = w.Session.No
	}
	// Building the bytes again checks every rule in one place: alg, kind, and
	// the case rules. Anything that does not come out identical is refused.
	again, err := e.Bytes()
	if err != nil {
		return Envelope{}, fmt.Errorf("ledger: parse envelope: %w", err)
	}
	if !bytes.Equal(again, b) {
		return Envelope{}, errors.New("ledger: parse envelope: fields do not match the canonical envelope")
	}
	return e, nil
}
