package courttest

// The court package as files, for reading it and for changing it as a forger would.
//
// THE PACKAGE FORMAT UNDER TEST (a ZIP file; the same files unzipped in a folder are also a package):
//
//	statement.json    what the Auditor states about the case at the moment of the export, canonical JSON
//	                  (RFC 8785): {"alg","case","code","count","root","time","incidents":[...],"users":[n...]}.
//	                  code is the newest block's, root the case tree's, users the user blocks of the package. Each incident (a hold of this case or of the whole
//	                  ledger): at least "alert_no" (number), "account", "session", "cause", "restoration".
//	statement.sig     the Auditor's ECDSA P-256 signature (ASN.1) over SHA-256 of the bytes of statement.json
//	checkpoint.json   a signed checkpoint of the Auditor, exactly the bytes it signed: {"alg","root","size",
//	                  "time"}; checkpoint.sig its signature. It covers every block of the package.
//	auditor.pem       the Auditor's public key (PKIX, "PUBLIC KEY"). Trusted only if the SHA-256 of its DER is
//	                  the one given from paper.
//	blocks/000001.json    the envelope bytes of the case's block, named by its case number (case_seq)
//	receipts/000001.json  ledger.Receipt.Bytes() of that block; 000001.sig its signature
//	users/000007.json     the envelope of each user block (named by n) that registers an officer who signed
//	proofs.json       {"blocks":[{"n","case_proof":[hex],"ledger_proof":[hex]}],"users":[{"n","ledger_proof"}]}
//	certificates/<sha256 of DER>.cer   every certificate the signatures carry
//	crls/<sha256 of DER>.crl           every revocation list the signatures name
//	files/<sha256>    the released report of each item
//	timeline.txt      the custody timeline in plain words, times in IST
//	incidents.txt     every incident and hold of the case in plain words
//	fingerprints.txt  the SHA-256 of every file a block of the case names
//	README.txt        what each file is and how to check it
//
// Every file is needed, and no other file is allowed. No part but those under files/ is larger than 64 MiB.

import (
	"archive/zip"
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Files is a package by path.
type Files map[string][]byte

// Unzip reads an exported package. A path twice, or one that leaves the folder, fails the test.
func Unzip(t testing.TB, raw []byte) Files {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("the package is not a ZIP file: %v", err)
	}
	out := Files{}
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if _, twice := out[f.Name]; twice || !filepath.IsLocal(f.Name) {
			t.Fatalf("bad entry %q", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if out[f.Name], err = io.ReadAll(rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
	}
	return out
}

// Clone is a copy whose entries can be changed.
func (f Files) Clone() Files {
	out := Files{}
	for k, v := range f {
		out[k] = bytes.Clone(v)
	}
	return out
}

// Names are the paths that start with prefix, sorted.
func (f Files) Names(prefix string) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(f)) {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out
}

// Folder writes the package unzipped into a new folder.
func (f Files) Folder(t testing.TB) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "package")
	for name, body := range f {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Zip writes the package into a new ZIP file; more adds entries of any name.
func (f Files) Zip(t testing.TB, more ...func(*zip.Writer)) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "package.zip")
	out, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	w := zip.NewWriter(out)
	for _, name := range f.Names("") {
		e, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Write(f[name]); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range more {
		m(w)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

// Sign is the Auditor's form of signature over a message.
func Sign(t testing.TB, key *ecdsa.PrivateKey, msg []byte) []byte {
	t.Helper()
	d := sha256.Sum256(msg)
	sig, err := ecdsa.SignASN1(rand.Reader, key, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// PublicPEM and Fingerprint are the key as the package carries it and as the paper names it.
func PublicPEM(t testing.TB, key *ecdsa.PrivateKey) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER(t, key)})
}

func Fingerprint(t testing.TB, key *ecdsa.PrivateKey) string {
	h := sha256.Sum256(publicDER(t, key))
	return hex.EncodeToString(h[:])
}

func publicDER(t testing.TB, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// Canon is v as canonical JSON.
func Canon(t testing.TB, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ledger.Canonical(raw)
	if err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return out
}

// Object reads one JSON file of the package, numbers kept exact.
func (f Files) Object(t testing.TB, name string) map[string]any {
	t.Helper()
	var v map[string]any
	d := json.NewDecoder(bytes.NewReader(f[name]))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

// Restate changes the statement and signs it again with the key, as only the holder of the Auditor's key can.
func (f Files) Restate(t testing.TB, key *ecdsa.PrivateKey, change func(map[string]any)) {
	t.Helper()
	v := f.Object(t, "statement.json")
	change(v)
	f["statement.json"] = Canon(t, v)
	f["statement.sig"] = Sign(t, key, f["statement.json"])
}

// Reseal makes every hash, receipt, proof and signature of the Auditor agree with the block files as they are
// now, using the Auditor's key. ledgerCodes are the codes of the whole ledger, block 1 first; those of the
// package's blocks are replaced. It is written from the format above, not from the exporter.
func (f Files) Reseal(t testing.TB, key *ecdsa.PrivateKey, ledgerCodes [][32]byte) {
	t.Helper()
	cp := f.Object(t, "checkpoint.json")
	size, err := cp["size"].(json.Number).Int64()
	if err != nil || size < 1 || size > int64(len(ledgerCodes)) {
		t.Fatalf("checkpoint size %v, the ledger has %d", cp["size"], len(ledgerCodes))
	}
	codes := slices.Clone(ledgerCodes[:size])
	var caseCodes [][32]byte
	var ns []int64
	for _, name := range f.Names("blocks/") {
		e, err := ledger.ParseEnvelope(f[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		code := ledger.Code(f[name])
		codes[e.N-1] = code
		caseCodes, ns = append(caseCodes, code), append(ns, e.N)

		rname := "receipts/" + strings.TrimPrefix(name, "blocks/")
		r := f.Object(t, rname)
		at, err := time.Parse(time.RFC3339, r["time"].(string))
		if err != nil {
			t.Fatal(err)
		}
		b, err := ledger.Receipt{N: e.N, Code: code, Alg: ledger.Alg, CaseRef: r["case"].(string),
			CaseSeq: e.CaseSeq, Time: at, Late: r["late"].(bool)}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		f[rname] = b
		f[strings.TrimSuffix(rname, ".json")+".sig"] = Sign(t, key, b)
	}
	root := Root(codes)
	cp["root"] = hex.EncodeToString(root[:])
	f["checkpoint.json"] = Canon(t, cp)
	f["checkpoint.sig"] = Sign(t, key, f["checkpoint.json"])

	path := func(p [][32]byte) []any {
		out := []any{}
		for _, h := range p {
			out = append(out, hex.EncodeToString(h[:]))
		}
		return out
	}
	proofs := f.Object(t, "proofs.json")
	for i, raw := range proofs["blocks"].([]any) {
		p := raw.(map[string]any)
		j := slices.IndexFunc(ns, func(n int64) bool { return fmt.Sprint(n) == p["n"].(json.Number).String() })
		if j < 0 {
			t.Fatalf("proof %d names no block of the package", i)
		}
		p["case_proof"], p["ledger_proof"] = path(Path(caseCodes, j)), path(Path(codes, int(ns[j]-1)))
	}
	for _, raw := range proofs["users"].([]any) {
		p := raw.(map[string]any)
		n, err := p["n"].(json.Number).Int64()
		if err != nil {
			t.Fatal(err)
		}
		p["ledger_proof"] = path(Path(codes, int(n-1)))
	}
	f["proofs.json"] = Canon(t, proofs)

	croot := Root(caseCodes)
	f.Restate(t, key, func(s map[string]any) {
		s["count"] = len(caseCodes)
		s["code"] = hex.EncodeToString(caseCodes[len(caseCodes)-1][:])
		s["root"] = hex.EncodeToString(croot[:])
	})
}
