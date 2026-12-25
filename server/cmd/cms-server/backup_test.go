package main_test

// The encrypted backup of the main database (FR-ADM-03, SDS §2.7). This task is F7.4: one backup made on demand
// under the service account, and its opening. The nightly timer, the weekly off-site copy, the Auditor server's
// own backup and the restore drill are F9.2 (NFR-AVL-01) and are not tested here.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	cms-server backup -config <file>
//	    <file> is JSON, owner only: {"database": URL of cms_backup, "public_key": PEM file, "dir": folder}.
//	    Runs pg_dump (found on PATH) as cms_backup, custom format, without the table sessions, and writes one
//	    new file <dir>/cms-<YYYYMMDDTHHMMSSZ>.dump.enc (UTC, mode 0600). The plain dump never reaches a disk.
//	    The database password is not on a command line. Exit code 0 only when the file is complete.
//	cms-server backup-open -key <private PEM> -in <backup> -out <dump>
//	    Writes the dump for pg_restore, mode 0600. Needs no database and no configuration. It writes <dump>
//	    only when the whole backup was accepted, and never over a file that exists.
//
// The keys are made with openssl, as the installation guide makes keys:
//
//	openssl genpkey -algorithm X25519 -out backup.key          (kept off the server)
//	openssl pkey -in backup.key -pubout -out backup.pub        (on the server)
//
// THE FILE FORMAT (to be recorded in an ADR)
//
// HPKE, RFC 9180, base mode, one sender context for the whole file:
// KEM DHKEM(X25519, HKDF-SHA256) 0x0020, KDF HKDF-SHA256 0x0001, AEAD AES-256-GCM 0x0002.
// Go: crypto/hpke. A restore needs no program of ours: any RFC 9180 library opens it (openHPKE below does it
// with X25519, HMAC-SHA-256 and AES-GCM alone).
//
//	magic    "CMSBACKUP1\n"                                 11 bytes
//	nameLen  length of name, unsigned big endian             2 bytes
//	name     the file's own name, cms-...Z.dump.enc          nameLen bytes
//	enc      HPKE encapsulated key                           32 bytes
//	records  each: length of the ciphertext (4 bytes, big endian), then the ciphertext
//
// HPKE info = magic || nameLen || name. The AAD of a record is one byte: 0x01 for the last record, else 0x00.
// The n-th record is the context's n-th message. Every record but the last holds exactly 65536 bytes of the
// dump; the last holds 0 to 65536. Nothing follows the last record.
//
// So a changed byte, a lost, moved or added record, a cut at any place, a record of another backup and a file
// renamed to another backup's name are all refused. What the format cannot show: who made the file (anyone who
// holds the public key can make one). A restored database must therefore match the Auditor's copy (the last test).

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	bin "encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	backupMagic = "CMSBACKUP1\n"
	chunk       = 64 << 10
)

var backupName = regexp.MustCompile(`^cms-\d{8}T\d{6}Z\.dump\.enc$`)

// ---- HPKE by hand (RFC 9180 §4.1, §5.1), independent of the program's code

func labeledExtract(t testing.TB, suite, salt []byte, label string, ikm []byte) []byte {
	t.Helper()
	in := slices.Concat([]byte("HPKE-v1"), suite, []byte(label), ikm)
	out, err := hkdf.Extract(sha256.New, in, salt)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func labeledExpand(t testing.TB, suite, prk []byte, label string, info []byte, n int) []byte {
	t.Helper()
	in := slices.Concat(bin.BigEndian.AppendUint16(nil, uint16(n)), []byte("HPKE-v1"), suite, []byte(label), info)
	out, err := hkdf.Expand(sha256.New, prk, string(in), n)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type hpkeContext struct {
	aead  cipher.AEAD
	nonce []byte
	seq   uint64
}

func (c *hpkeContext) next() []byte {
	n := slices.Clone(c.nonce)
	var s [8]byte
	bin.BigEndian.PutUint64(s[:], c.seq)
	for i := range s {
		n[len(n)-8+i] ^= s[i]
	}
	c.seq++
	return n
}

// keySchedule is the base-mode schedule for DHKEM(X25519) and HKDF-SHA256. aeadID 1 is AES-128-GCM, 2 AES-256-GCM.
func keySchedule(t testing.TB, dh, enc, pkR, info []byte, aeadID uint16) *hpkeContext {
	t.Helper()
	kem := []byte{'K', 'E', 'M', 0, 0x20}
	eae := labeledExtract(t, kem, nil, "eae_prk", dh)
	shared := labeledExpand(t, kem, eae, "shared_secret", slices.Concat(enc, pkR), 32)

	suite := []byte{'H', 'P', 'K', 'E', 0, 0x20, 0, 1, 0, byte(aeadID)}
	ksc := slices.Concat([]byte{0}, labeledExtract(t, suite, nil, "psk_id_hash", nil), labeledExtract(t, suite, nil, "info_hash", info))
	secret := labeledExtract(t, suite, shared, "secret", nil)
	size := map[uint16]int{1: 16, 2: 32}[aeadID]
	block, err := aes.NewCipher(labeledExpand(t, suite, secret, "key", ksc, size))
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	return &hpkeContext{aead: aead, nonce: labeledExpand(t, suite, secret, "base_nonce", ksc, 12)}
}

// The vector of RFC 9180 appendix A.1.1 (DHKEM(X25519), HKDF-SHA256, AES-128-GCM, base mode, sequence 0): it
// shows that the reader of these tests is HPKE and not an echo of the program.
func TestBackupFormat_ReaderMatchesRFC9180A1_FR_ADM_03(t *testing.T) {
	h := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sk, err := ecdh.X25519().NewPrivateKey(h("4612c550263fc8ad58375df3f557aac531d26850903e55a9f23f21d8534e8ac8"))
	if err != nil {
		t.Fatal(err)
	}
	enc := h("37fda3567bdbd628e88668c3c8d7e97d1d1253b6d4ea6d44c150f741f1bf4431")
	pk, err := ecdh.X25519().NewPublicKey(enc)
	if err != nil {
		t.Fatal(err)
	}
	dh, err := sk.ECDH(pk)
	if err != nil {
		t.Fatal(err)
	}
	c := keySchedule(t, dh, enc, sk.PublicKey().Bytes(), h("4f6465206f6e2061204772656369616e2055726e"), 1)
	pt, err := c.aead.Open(nil, c.next(), h("f938558b5d72f1a23810b4be2ab4f84331acc02fc97babc53a52ae8218a355a96d8770ac83d07bea87e13c512a"), h("436f756e742d30"))
	if err != nil || !bytes.Equal(pt, h("4265617574792069732074727574682c20747275746820626561757479")) {
		t.Fatalf("RFC 9180 A.1.1: %x, %v", pt, err)
	}
}

type parts struct {
	name    string
	enc     []byte
	records [][]byte // ciphertexts
}

func split(t testing.TB, b []byte) parts {
	t.Helper()
	r := bytes.NewReader(b)
	take := func(n int) []byte {
		out := make([]byte, n)
		if _, err := io.ReadFull(r, out); err != nil {
			t.Fatalf("the backup is shorter than its format says: %v", err)
		}
		return out
	}
	if got := string(take(len(backupMagic))); got != backupMagic {
		t.Fatalf("the backup begins with %q, want %q", got, backupMagic)
	}
	var p parts
	p.name = string(take(int(bin.BigEndian.Uint16(take(2)))))
	p.enc = take(32)
	for r.Len() > 0 {
		n := int(bin.BigEndian.Uint32(take(4)))
		if n < 16 || n > chunk+16 {
			t.Fatalf("a record of %d bytes", n)
		}
		p.records = append(p.records, take(n))
	}
	return p
}

func header(name string) []byte {
	return slices.Concat([]byte(backupMagic), bin.BigEndian.AppendUint16(nil, uint16(len(name))), []byte(name))
}

func (p parts) join() []byte {
	out := slices.Concat(header(p.name), p.enc)
	for _, r := range p.records {
		out = append(bin.BigEndian.AppendUint32(out, uint32(len(r))), r...)
	}
	return out
}

// openByHand reads a backup with the private key alone.
func openByHand(t testing.TB, key *ecdh.PrivateKey, b []byte) []byte {
	t.Helper()
	p := split(t, b)
	pk, err := ecdh.X25519().NewPublicKey(p.enc)
	if err != nil {
		t.Fatal(err)
	}
	dh, err := key.ECDH(pk)
	if err != nil {
		t.Fatal(err)
	}
	c := keySchedule(t, dh, p.enc, key.PublicKey().Bytes(), header(p.name), 2)
	var out []byte
	for i, r := range p.records {
		last := byte(0)
		if i == len(p.records)-1 {
			last = 1
		}
		pt, err := c.aead.Open(nil, c.next(), r, []byte{last})
		if err != nil {
			t.Fatalf("record %d of %d does not open: %v", i+1, len(p.records), err)
		}
		if last == 0 && len(pt) != chunk {
			t.Fatalf("record %d holds %d bytes, want %d", i+1, len(pt), chunk)
		}
		out = append(out, pt...)
	}
	return out
}

// sealByHand writes a backup of plain from the format alone.
func sealByHand(t testing.TB, to *ecdh.PublicKey, name string, plain []byte) []byte {
	t.Helper()
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dh, err := eph.ECDH(to)
	if err != nil {
		t.Fatal(err)
	}
	p := parts{name: name, enc: eph.PublicKey().Bytes()}
	c := keySchedule(t, dh, p.enc, to.Bytes(), header(name), 2)
	for {
		n, last := min(len(plain), chunk), byte(0)
		if n == len(plain) {
			last = 1
		}
		p.records = append(p.records, c.aead.Seal(nil, c.next(), plain[:n], []byte{last}))
		plain = plain[n:]
		if last == 1 {
			return p.join()
		}
	}
}

// ---- running

type backupSite struct {
	*site
	dir, config, key, pub string
}

func openssl(t testing.TB, args ...string) {
	t.Helper()
	if out, err := exec.Command("openssl", args...).CombinedOutput(); err != nil {
		t.Fatalf("openssl %v: %v\n%s", args, err, out)
	}
}

func backupKeys(t testing.TB) (key, pub string) {
	t.Helper()
	d := t.TempDir()
	key, pub = filepath.Join(d, "backup.key"), filepath.Join(d, "backup.pub")
	openssl(t, "genpkey", "-algorithm", "X25519", "-out", key)
	openssl(t, "pkey", "-in", key, "-pubout", "-out", pub)
	return key, pub
}

func privateKey(t testing.TB, path string) *ecdh.PrivateKey {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		t.Fatal("no PEM in the key file")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return k.(*ecdh.PrivateKey)
}

func writeJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (b *backupSite) configure(t *testing.T, change map[string]any) {
	t.Helper()
	c := map[string]any{"database": appURL(t, b.dbURL, "cms_backup"), "public_key": b.pub, "dir": b.dir}
	for k, v := range change {
		c[k] = v
	}
	writeJSON(t, b.config, c)
}

// configureBackup gives a site with a database its backup folder, keys and configuration.
func configureBackup(t *testing.T, s *site) *backupSite {
	t.Helper()
	b := &backupSite{site: s, dir: t.TempDir(), config: filepath.Join(t.TempDir(), "backup.json")}
	b.key, b.pub = backupKeys(t)
	b.configure(t, nil)
	return b
}

// newBackupSite is a database with blocks and enough rows that the dump takes several records.
func newBackupSite(t *testing.T) *backupSite {
	t.Helper()
	s := newSite(t)
	for range 3 {
		s.appendBlock(t)
	}
	if _, err := s.super.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
		SELECT h, 'SHA-256', 1, 'application/pdf', encode(h, 'hex'), now()
		FROM (SELECT sha256(convert_to('file ' || g, 'UTF8')) AS h FROM generate_series(1, 6000) g) x`); err != nil {
		t.Fatal(err)
	}
	return configureBackup(t, s)
}

// runEnv runs a command with extra environment and, when shell is not empty, after that shell command.
func runEnv(t *testing.T, env []string, shell string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	if shell != "" {
		cmd = exec.CommandContext(ctx, "bash", append([]string{"-c", shell + `; exec "$0" "$@"`, binary}, args...)...)
	}
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("cms-server %v did not end:\n%s", args, out)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

func names(t testing.TB, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// take makes one backup that must succeed and returns its path.
func (b *backupSite) take(t *testing.T) string {
	t.Helper()
	before := names(t, b.dir)
	if code, out := run(t, "backup", "-config", b.config); code != 0 {
		t.Fatalf("backup: exit code %d:\n%s", code, out)
	}
	var added []string
	for _, n := range names(t, b.dir) {
		if !slices.Contains(before, n) {
			added = append(added, n)
		}
	}
	if len(added) != 1 || !backupName.MatchString(added[0]) {
		t.Fatalf("new files %v, want one cms-<UTC time>.dump.enc", added)
	}
	return filepath.Join(b.dir, added[0])
}

func read(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// refuseOpen puts content under name and expects backup-open to refuse it and to leave nothing.
func refuseOpen(t *testing.T, key, name string, content []byte, what string) {
	t.Helper()
	in := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(in, content, 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	code, out := run(t, "backup-open", "-key", key, "-in", in, "-out", filepath.Join(outDir, "dump"))
	if code == 0 || strings.Contains(out, "usage:") {
		t.Errorf("%s: exit code %d, want a refusal of the backup:\n%s", what, code, out)
	}
	if left := names(t, outDir); len(left) != 0 {
		t.Errorf("%s: left %v behind", what, left)
	}
}

// ---- making and opening

func TestBackup_IsEncryptedForTheOffServerKeyAndOpens_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	path := b.take(t)

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("mode %v: only the service account may read a backup", fi.Mode())
	}
	raw := read(t, path)
	for _, plain := range []string{"PGDMP", "ledger_blocks", "CREATE TABLE"} {
		if bytes.Contains(raw, []byte(plain)) {
			t.Errorf("the backup holds %q in the clear", plain)
		}
	}
	p := split(t, raw)
	if p.name != filepath.Base(path) || len(p.records) < 3 {
		t.Fatalf("name %q and %d records, want the file's name and at least 3", p.name, len(p.records))
	}
	byHand := openByHand(t, privateKey(t, b.key), raw)
	if !bytes.HasPrefix(byHand, []byte("PGDMP")) {
		t.Fatal("what is inside is not a custom-format dump of pg_dump")
	}

	dump := filepath.Join(t.TempDir(), "cms.dump")
	ok(t, "backup-open", "-key", b.key, "-in", path, "-out", dump)
	if !bytes.Equal(read(t, dump), byHand) {
		t.Error("backup-open and the format's description give different dumps")
	}
	if fi, err := os.Stat(dump); err != nil || fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("the opened dump: %v %v, want owner only", fi.Mode(), err)
	}
	list, err := exec.Command("pg_restore", "-l", dump).CombinedOutput()
	if err != nil {
		t.Fatalf("pg_restore -l: %v\n%s", err, list)
	}
	for _, table := range []string{"ledger_blocks", "files", "users", "audit_queue", "item_secrets"} {
		if !strings.Contains(string(list), "TABLE DATA public "+table+" ") {
			t.Errorf("the dump holds no data of %s", table)
		}
	}
	if strings.Contains(string(list), " public sessions ") {
		t.Error("the dump holds the open sign-ins (installation guide §13)")
	}

	// A second backup never replaces the first.
	time.Sleep(1100 * time.Millisecond)
	second := b.take(t)
	if second == path || !bytes.Equal(read(t, path), raw) {
		t.Error("the second backup replaced the first")
	}
}

// Backups made today must open with later releases: a file written from the format alone is opened.
func TestBackupOpen_ReadsTheDescribedFormat_FR_ADM_03(t *testing.T) {
	key, _ := backupKeys(t)
	for what, plain := range map[string][]byte{
		"nothing":            {},
		"one record":         []byte("abc"),
		"exactly one record": bytes.Repeat([]byte{7}, chunk),
		"records and a rest": bytes.Repeat([]byte("0123456789"), 3*chunk/10+5),
	} {
		const name = "cms-20261223T020000Z.dump.enc"
		in := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(in, sealByHand(t, privateKey(t, key).PublicKey(), name, plain), 0o600); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "dump")
		if code, msg := run(t, "backup-open", "-key", key, "-in", in, "-out", out); code != 0 {
			t.Errorf("%s: exit code %d:\n%s", what, code, msg)
			continue
		}
		if !bytes.Equal(read(t, out), plain) {
			t.Errorf("%s: the opened bytes differ", what)
		}
	}
}

func TestBackupOpen_RefusesEveryChangeCutAndSwap_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	path := b.take(t)
	name, raw := filepath.Base(path), read(t, path)
	time.Sleep(1100 * time.Millisecond)
	other := b.take(t)
	p, o := split(t, raw), split(t, read(t, other))
	if len(p.records) < 3 {
		t.Fatalf("%d records, the test needs 3", len(p.records))
	}
	refuse := func(what string, content []byte) {
		t.Helper()
		refuseOpen(t, b.key, name, content, what)
	}
	flip := func(at int) []byte {
		c := slices.Clone(raw)
		c[at] ^= 1
		return c
	}
	head := len(header(name)) + 32
	for what, at := range map[string]int{
		"the magic": 0, "the name's length": 12, "the name": 20, "the encapsulated key": head - 1,
		"a record's length": head + 3, "the first byte of data": head + 4, "the middle": len(raw) / 2, "the last tag": len(raw) - 1,
	} {
		refuse("a changed byte in "+what, flip(at))
	}
	for what, n := range map[string]int{
		"nothing left": 0, "the header only": head, "inside a length": head + 2, "inside a record": len(raw) / 2,
		"one byte short":             len(raw) - 1,
		"cut after a whole record":   head + 4 + len(p.records[0]),
		"the last record taken away": len(raw) - 4 - len(p.records[len(p.records)-1]),
	} {
		refuse("cut: "+what, raw[:n])
	}
	refuse("a byte added", append(slices.Clone(raw), 0))
	last := p.records[len(p.records)-1]
	refuse("the last record twice", append(bin.BigEndian.AppendUint32(slices.Clone(raw), uint32(len(last))), last...))

	moved := p
	moved.records = slices.Clone(p.records)
	moved.records[0], moved.records[1] = moved.records[1], moved.records[0]
	refuse("two records changed places", moved.join())
	dropped := p
	dropped.records = slices.Delete(slices.Clone(p.records), 1, 2)
	refuse("a record taken out", dropped.join())
	mixed := p
	mixed.records = slices.Clone(p.records)
	mixed.records[1] = o.records[1]
	refuse("a record of another backup", mixed.join())
	huge := slices.Clone(raw)
	bin.BigEndian.PutUint32(huge[head:], 1<<31)
	refuse("a record said to be 2 GiB long", huge)

	// A whole backup put in the place of another, and a header renamed to fit the place.
	refuse("another backup under this name", read(t, other))
	renamed := split(t, read(t, other))
	renamed.name = name
	refuse("another backup renamed inside and out", renamed.join())

	wrong, _ := backupKeys(t)
	refuseOpen(t, wrong, name, raw, "another private key")
	refuseOpen(t, b.pub, name, raw, "the public key")

	// A file that exists is not written over, even by a good backup.
	out := filepath.Join(t.TempDir(), "dump")
	if err := os.WriteFile(out, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, msg := run(t, "backup-open", "-key", b.key, "-in", path, "-out", out); code == 0 || string(read(t, out)) != "kept" {
		t.Errorf("-out existed: exit code %d, the file is %q\n%s", code, read(t, out), msg)
	}
	// The untouched backup still opens.
	ok(t, "backup-open", "-key", b.key, "-in", path, "-out", filepath.Join(t.TempDir(), "dump"))
}

// ---- who may make one

func TestBackup_OnlyTheServiceAccountAndOnlyAPublicKey_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	refused := func(what string, change map[string]any) {
		t.Helper()
		b.configure(t, change)
		code, out := run(t, "backup", "-config", b.config)
		if code == 0 || strings.Contains(out, "usage:") {
			t.Errorf("%s: exit code %d, want a refusal:\n%s", what, code, out)
		}
		if strings.Contains(out, dbPassword) {
			t.Errorf("%s: the password is in the message", what)
		}
		if left := names(t, b.dir); len(left) != 0 {
			t.Errorf("%s: left %v", what, left)
		}
	}
	for _, account := range []string{"cms_app", "cms_auditor_ro", "cms_emergency", "postgres"} {
		refused("signed in as "+account, map[string]any{"database": appURL(t, b.dbURL, account)})
	}
	refused("the private key on the server", map[string]any{"public_key": b.key})
	rsaKey := filepath.Join(t.TempDir(), "rsa.key")
	openssl(t, "genpkey", "-algorithm", "RSA", "-pkeyopt", "rsa_keygen_bits:2048", "-out", rsaKey)
	openssl(t, "pkey", "-in", rsaKey, "-pubout", "-out", rsaKey+".pub")
	refused("an RSA key", map[string]any{"public_key": rsaKey + ".pub"})
	refused("no public key", map[string]any{"public_key": ""})
	gone := filepath.Join(t.TempDir(), "not-mounted")
	refused("the backup store is not there", map[string]any{"dir": gone})
	if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
		t.Error("the folder of an absent backup store was made on the local disk")
	}
	b.configure(t, nil)
	if err := os.Chmod(b.config, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := run(t, "backup", "-config", b.config); code == 0 {
		t.Error("a configuration file that others can read was used (it holds a password)")
	}
}

// ---- the plain dump and the password

// fakeDump puts a script named pg_dump first on PATH. $REAL is the real program.
func fakeDump(t testing.TB, script string) (env []string) {
	t.Helper()
	real, err := exec.LookPath("pg_dump")
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "pg_dump"), []byte("#!/bin/sh\nREAL='"+real+"'\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{"PATH=" + d + string(os.PathListSeparator) + os.Getenv("PATH")}
}

func TestBackup_NoPlainDumpOnDiskAndNoPasswordOnACommandLine_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	tmp, note := t.TempDir(), t.TempDir()
	// While the dump is under way (all of it written, pg_dump not yet ended) the disk is searched.
	env := fakeDump(t, `echo "$@" >> '`+note+`/args'
"$REAL" "$@"; s=$?
sleep 1
grep -rls PGDMP '`+b.dir+`' '`+tmp+`' >> '`+note+`/plain'
ls -A '`+b.dir+`' >> '`+note+`/during'
exit $s`)
	code, out := runEnv(t, append(env, "TMPDIR="+tmp), "", "backup", "-config", b.config)
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	args := string(read(t, filepath.Join(note, "args")))
	if strings.Contains(args, dbPassword) {
		t.Errorf("the password is on pg_dump's command line: %s", args)
	}
	for _, f := range strings.Fields(args) {
		if f == "-f" || strings.HasPrefix(f, "--file") {
			t.Errorf("pg_dump writes a file itself: %s", args)
		}
	}
	if found := string(read(t, filepath.Join(note, "plain"))); found != "" {
		t.Errorf("a plain dump was on the disk: %s", found)
	}
	for _, n := range strings.Fields(string(read(t, filepath.Join(note, "during")))) {
		if backupName.MatchString(n) {
			t.Errorf("%s had its final name while the dump was under way", n)
		}
	}
	if left := names(t, tmp); len(left) != 0 {
		t.Errorf("left in the temporary folder: %v", left)
	}
}

// ---- failures

func TestBackup_AFailureLeavesNoFileThatLooksCompleteAndIsTold_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	failed := func(what string, env []string, shell string) {
		t.Helper()
		code, out := runEnv(t, env, shell, "backup", "-config", b.config)
		if code == 0 || strings.Contains(out, "usage:") || !strings.Contains(strings.ToLower(out), "backup") {
			t.Errorf("%s: exit code %d, want a message that the backup failed:\n%s", what, code, out)
		}
		if left := names(t, b.dir); len(left) != 0 {
			t.Errorf("%s: left %v", what, left)
		}
	}
	failed("pg_dump stops half way", fakeDump(t, `"$REAL" "$@" | head -c 100000
echo "pg_dump: error: connection to the server was lost" >&2
exit 1`), "")
	failed("pg_dump is ended by the system", fakeDump(t, `"$REAL" "$@" | head -c 100000
kill -9 $$`), "")
	failed("pg_dump cannot be started", []string{"PATH=" + t.TempDir()}, "")
	// A file-size limit stands for a full disk: a write fails in the same way. bash counts in KiB.
	failed("the disk is full", nil, `ulimit -f 64`)
	if _, err := b.super.Exec(`REVOKE SELECT ON files FROM cms_backup`); err != nil {
		t.Fatal(err)
	}
	failed("a table cannot be read", nil, "")
}

func TestBackup_AKilledRunLeavesNothingThatOpens_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	mark := filepath.Join(t.TempDir(), "half")
	env := fakeDump(t, `"$REAL" "$@" | head -c 200000
touch '`+mark+`'
sleep 60`)
	cmd := exec.Command(binary, "backup", "-config", b.config)
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	kill := func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); <-ended } // our own process group
	t.Cleanup(kill)
	eventually(t, 30*time.Second, "half a dump", func() bool {
		select {
		case <-ended:
			t.Fatal("backup ended before pg_dump did")
		default:
		}
		_, err := os.Stat(mark)
		return err == nil
	})
	time.Sleep(300 * time.Millisecond)
	kill()
	for _, n := range names(t, b.dir) {
		if backupName.MatchString(n) {
			t.Errorf("%s has the name of a complete backup", n)
		}
		refuseOpen(t, b.key, n, read(t, filepath.Join(b.dir, n)), "the rest of a killed run")
	}
}

// peakKiB runs a command that must succeed and returns the most memory it held. It is read from /proc while the
// program runs: the figure of wait4 would count the memory of the test program too.
func peakKiB(t *testing.T, args ...string) (peak int64) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	var out output
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	status := fmt.Sprintf("/proc/%d/status", cmd.Process.Pid)
	for {
		select {
		case err := <-ended:
			if err != nil {
				t.Fatalf("cms-server %s: %v\n%s", args[0], err, out.String())
			}
			if peak == 0 {
				t.Fatal("the memory of the program could not be read (these tests need Linux)")
			}
			return peak
		case <-time.After(2 * time.Millisecond):
		}
		b, err := os.ReadFile(status)
		if err != nil {
			continue // it has just ended
		}
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) > 1 && f[0] == "VmHWM:" {
				if kib, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					peak = max(peak, kib)
				}
			}
		}
	}
}

// Not parallel. The dump is streamed: the program's memory does not grow with the database.
func TestBackup_AndOpenStreamALargeDatabase_FR_ADM_03(t *testing.T) {
	b := newBackupSite(t)
	// 160 MiB that do not compress away.
	for _, q := range []string{
		`CREATE TABLE bulk AS SELECT (SELECT string_agg(sha256(convert_to(g || '-' || i, 'UTF8')), ''::bytea)
			FROM generate_series(1, 32768) i) AS v FROM generate_series(1, 160) g`,
		`GRANT SELECT ON bulk TO cms_backup`,
	} {
		if _, err := b.super.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	peak := func(args ...string) {
		t.Helper()
		if kib := peakKiB(t, args...); kib > 100<<10 {
			t.Errorf("%s used %d MiB of memory", args[0], kib>>10)
		}
	}
	peak("backup", "-config", b.config)
	made := names(t, b.dir)
	if len(made) != 1 {
		t.Fatalf("files %v", made)
	}
	path := filepath.Join(b.dir, made[0])
	if fi, err := os.Stat(path); err != nil || fi.Size() < 100<<20 {
		t.Fatalf("the backup is %v (%v): the test data did not stay large", fi.Size(), err)
	}
	peak("backup-open", "-key", b.key, "-in", path, "-out", filepath.Join(t.TempDir(), "dump"))
}

// ---- restore, and the Auditor's check

// ledgerSite is a main database with the cases, users and blocks of a test chain, and an Auditor that holds the
// same blocks.
func ledgerSite(t *testing.T) (*site, *auditor.Auditor) {
	t.Helper()
	ctx := context.Background()
	s := newSite(t)
	pki := audittest.NewPKI(t)
	c := audittest.NewChainWith(t, pki)
	c.Case("12/2026", audittest.Released)
	c.Case("9/2026", audittest.Registered)

	audittest.StoreList(t, s.super, pki.CRL)
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA,
		audittest.RepSHA1, audittest.LogSHA1, audittest.RepSHA2, audittest.LogSHA2} {
		if _, err := s.super.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
			VALUES (decode($1, 'hex'), 'SHA-256', 1, 'application/pdf', $1, $2)`, sha, audittest.Time); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := s.super.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, block := range c.Blocks {
		var ref, seq any
		if block.CaseRef != "" {
			ref, seq = block.CaseRef, block.CaseSeq
		}
		if _, err := tx.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, block.N, ref, seq, block.ActionID, block.Alg, block.Code[:], block.Envelope); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	lists := &auth.RevocationLists{DB: s.super}
	if err := workflow.Rebuild(ctx, s.super, pki.Pool, lists); err != nil {
		t.Fatal(err)
	}
	if err := users.Rebuild(ctx, s.super, pki.Pool, lists); err != nil {
		t.Fatal(err)
	}

	url, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, pki.CRL)
	clock := &audittest.Clock{T: audittest.Time}
	aud := auditor.New(dbtest.As(t, url, "cms_auditor"), audittest.Key(t), clock.Now, pki.Pool)
	for _, block := range c.Blocks {
		e, err := ledger.ParseEnvelope(block.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		clock.T = e.SavedAt
		if _, err := aud.Receive(ctx, block.Envelope, clock.T); err != nil {
			t.Fatal(err)
		}
	}
	return s, aud
}

// contents is the digest of every table and numbering of schema public, the open sign-ins apart.
func contents(t *testing.T, conn *sql.DB) map[string]string {
	t.Helper()
	list := func(query string) []string {
		rows, err := conn.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	got := map[string]string{}
	for _, table := range list(`SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'sessions'`) {
		got["table "+table] = list(`SELECT count(*) || ' ' || md5(coalesce(string_agg(r::text, E'\n' ORDER BY r::text), '')) FROM public.` + table + ` r`)[0]
	}
	for _, seq := range list(`SELECT sequencename || ' ' || coalesce(last_value::text, '-') FROM pg_sequences WHERE schemaname = 'public'`) {
		got["numbering "+seq] = ""
	}
	return got
}

func TestBackup_RestoresTheSameTablesAndTheAuditorsCheckMatches_FR_ADM_03(t *testing.T) {
	ctx := context.Background()
	s, aud := ledgerSite(t)
	b := configureBackup(t, s)
	want := contents(t, s.super)
	for _, table := range []string{"ledger_blocks", "cases", "items", "users"} {
		if strings.HasPrefix(want["table "+table], "0 ") || want["table "+table] == "" {
			t.Fatalf("fixture: %s is empty", table)
		}
	}
	path := b.take(t)
	dump := filepath.Join(t.TempDir(), "cms.dump")
	ok(t, "backup-open", "-key", b.key, "-in", path, "-out", dump)

	url, restored := emptyDatabase(t)
	if out, err := exec.Command("pg_restore", "--exit-on-error", "-d", url, dump).CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, out)
	}
	got := contents(t, restored)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: restored %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d tables and numberings restored, want %d", len(got), len(want))
	}
	if err := ledger.CheckStored(ctx, restored); err != nil {
		t.Errorf("the restored ledger: %v", err)
	}
	if err := db.Current(ctx, restored, db.Migrations); err != nil {
		t.Errorf("the restored migrations: %v", err)
	}
	res, err := aud.Check(ctx, dbtest.As(t, url, "cms_auditor_ro"))
	if err != nil {
		t.Fatalf("the Auditor's full check of the restored database: %v", err)
	}
	if len(res.Differences) != 0 || res.Waiting != 0 {
		t.Errorf("the Auditor's check of the restored database: %+v, want a match", res)
	}
}

// F9.7 (D-79): after a backup that was made, the job removes old backups and says which. A failed backup removes
// nothing, and a removal that does not happen does not make the backup a failed one.
func TestBackup_RemovesOldBackupsOnlyAfterAGoodBackup_F9_7(t *testing.T) {
	b := newBackupSite(t)
	day := time.Now().UTC().AddDate(-3, 0, 0)
	var old []string // oldest first
	for i := range 95 {
		n := "cms-" + day.AddDate(0, 0, i).Format("20060102T150405Z") + ".dump.enc"
		old = append(old, n)
		if err := os.WriteFile(filepath.Join(b.dir, n), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := fakeDump(t, "exit 1")
	if code, out := runEnv(t, env, "", "backup", "-config", b.config); code == 0 {
		t.Fatalf("the backup succeeded without a dump:\n%s", out)
	}
	if got := names(t, b.dir); len(got) != len(old) {
		t.Fatalf("a failed backup removed files: %d are left", len(got))
	}
	code, out := run(t, "backup", "-config", b.config)
	if code != 0 {
		t.Fatalf("backup: %d:\n%s", code, out)
	}
	got := names(t, b.dir)
	if len(got) != 90 {
		t.Errorf("%d files are left, want the 90 newest", len(got))
	}
	for i, n := range old {
		removed := i < 6 // 95 old ones and the new one, 90 stay
		if slices.Contains(got, n) == removed {
			t.Errorf("file %d, %s: removed wrongly, or not removed", i, n)
		}
		if strings.Contains(out, "removed old backup: "+n) != removed {
			t.Errorf("file %d, %s: the output:\n%s", i, n, out)
		}
	}
	// A name from the future: nothing is removed, it is said, and the backup still counts.
	future := "cms-" + time.Now().UTC().AddDate(1, 0, 0).Format("20060102T150405Z") + ".dump.enc"
	for _, n := range []string{future, old[0]} {
		if err := os.WriteFile(filepath.Join(b.dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state := t.TempDir()
	code, out = runEnv(t, []string{"STATE_DIRECTORY=" + state}, "sleep 1", "backup", "-config", b.config)
	if code != 0 || !jobRecord(t, state, "backup") {
		t.Fatalf("backup: %d:\n%s", code, out)
	}
	if !strings.Contains(out, "old backups were not removed") || !strings.Contains(out, future) {
		t.Errorf("the output:\n%s", out)
	}
	if !slices.Contains(names(t, b.dir), old[0]) {
		t.Error("a file was removed although a name is in the future")
	}
}
