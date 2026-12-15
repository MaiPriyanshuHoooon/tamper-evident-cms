package secrets_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

// PIN-like value used throughout; it must never show up in stored bytes or output.
const pin = "482916"

var ctx = context.Background()

// env is a migrated database with one case, one block and two items (M-1, M-2)
// assigned to analyst u-an-1. Items are written as superuser; Seal and Reveal
// run as cms_app, like the server.
type env struct {
	super, app *sql.DB
	url        string
}

func newEnv(t *testing.T) env {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(ctx, super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`,
		`INSERT INTO cases (case_ref, registered_on, unit, io, offence, exam_required, fir_no, fir_date, gd_no, gd_date,
			order_no, order_date, police_station, sections, court, pending_before_2024_07_01, due_date, due_reason,
			priority_requested, priority_reason, priority_approved, status, last_block)
			VALUES ('C-2026-0001', '2026-12-10', 'Cyber Crime Unit', 'u-io-1', 'Cheating', 'Extract chats', '123/2026',
			'2026-12-01', NULL, NULL, NULL, NULL, 'Central PS', ARRAY['BNS 318'], 'CJM Court', false, '2026-12-30',
			'Hearing', 'urgent', 'In custody', NULL, 'registered', 1)`,
	} {
		if _, err := super.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	e := env{super: super, app: app, url: u}
	e.item(t, "M-1", "'u-an-1'")
	e.item(t, "M-2", "'u-an-1'")
	e.item(t, "M-3", "NULL") // unassigned
	return e
}

func (e env) item(t *testing.T, mark, analyst string) {
	t.Helper()
	_, err := e.super.Exec(`INSERT INTO items (case_ref, mark, type, make, model, colour, serial_no, imei, uin, uid, mac,
		cloud_id, type_fields, seal_no, seized_on, seized_place, seized_by, condition_seized, condition_arrived,
		condition_resealed, lock_held, status, analyst, new_seal_no, kept_reason, last_block)
		VALUES ('C-2026-0001', $1, 'mobile', 'Acme', 'X1', NULL, 'SN', NULL, NULL, NULL, NULL, NULL, '{}'::jsonb,
		'S-1', now(), 'Home', 'SI Kumar', '{"power":"off"}'::jsonb, NULL, NULL, true, 'seized', `+analyst+`, NULL, NULL, 1)`, mark)
	if err != nil {
		t.Fatal(err)
	}
}

func writeKey(t *testing.T, b []byte, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secrets.key")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func newKey(t *testing.T) secrets.Key {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	k, err := secrets.LoadKey(writeKey(t, b, 0o400))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// FR-ITEM-05: round trip for the assigned analyst only.
func TestSecrets_AssignedAnalystRevealsWhatWasSealed_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	got, err := secrets.Reveal(ctx, e.app, k, "C-2026-0001", "M-1", "u-an-1", auth.Analyst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != pin {
		t.Errorf("revealed %q, want the sealed value", got)
	}
}

func TestSecrets_EveryoneElseIsNotAllowed_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		actor string
		role  auth.Role
	}{
		{"other analyst", "u-an-2", auth.Analyst},
		{"assigned user id but not analyst role: team_lead", "u-an-1", auth.TeamLead},
		{"lab_manager", "u-lm-1", auth.LabManager},
		{"io", "u-io-1", auth.IO},
		{"auditor", "u-au-1", auth.Auditor},
		{"super_admin", "u-sa-1", auth.SuperAdmin},
		{"assigned user id with io role", "u-an-1", auth.IO},
		{"assigned user id with auditor role", "u-an-1", auth.Auditor},
		{"assigned user id with super_admin role", "u-an-1", auth.SuperAdmin},
	}
	for _, c := range cases {
		got, err := secrets.Reveal(ctx, e.app, k, "C-2026-0001", "M-1", c.actor, c.role)
		if !errors.Is(err, secrets.ErrNotAllowed) {
			t.Errorf("%s: err = %v, want ErrNotAllowed", c.name, err)
		}
		if len(got) != 0 {
			t.Errorf("%s: got %d bytes, want none", c.name, len(got))
		}
	}
}

func TestSecrets_UnassignedItemIsNotAllowedWithoutDecrypting_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-3", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	// Even with the wrong key the answer is ErrNotAllowed: no decryption is attempted.
	for _, key := range []secrets.Key{k, newKey(t)} {
		if _, err := secrets.Reveal(ctx, e.app, key, "C-2026-0001", "M-3", "u-an-1", auth.Analyst); !errors.Is(err, secrets.ErrNotAllowed) {
			t.Errorf("err = %v, want ErrNotAllowed", err)
		}
	}
	// A row that does not exist at all is also refused the same way for a stranger.
	if _, err := secrets.Reveal(ctx, e.app, k, "C-2026-0001", "M-9", "u-an-1", auth.Analyst); err == nil {
		t.Error("unknown item: want an error")
	}
}

func TestSecrets_NotAllowedChecksBeforeDecrypting_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	// Wrong key + wrong person: the refusal is ErrNotAllowed, not a decrypt error.
	if _, err := secrets.Reveal(ctx, e.app, newKey(t), "C-2026-0001", "M-1", "u-an-2", auth.Analyst); !errors.Is(err, secrets.ErrNotAllowed) {
		t.Errorf("err = %v, want ErrNotAllowed", err)
	}
}

func TestSecrets_StoredCiphertextHasNoPlaintext_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	var keyID string
	var nonce, ct []byte
	if err := e.super.QueryRow(`SELECT key_id, nonce, ciphertext FROM item_secrets WHERE case_ref='C-2026-0001' AND mark='M-1'`).Scan(&keyID, &nonce, &ct); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte(pin)) || bytes.Contains(nonce, []byte(pin)) {
		t.Error("plaintext found in stored bytes")
	}
	if len(nonce) != 12 {
		t.Errorf("nonce is %d bytes, want 12", len(nonce))
	}
	if len(ct) != len(pin)+16 { // AES-GCM adds a 16-byte tag
		t.Errorf("ciphertext is %d bytes, want %d", len(ct), len(pin)+16)
	}
	if keyID != k.ID {
		t.Errorf("key_id = %q, want %q", keyID, k.ID)
	}
	// Nothing in the whole row text carries the PIN either.
	var dump string
	if err := e.super.QueryRow(`SELECT t::text FROM item_secrets t`).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(dump, pin) {
		t.Error("PIN found in the row text")
	}
	// The items row (the working copy) holds only whether a lock is held.
	var items string
	if err := e.super.QueryRow(`SELECT t::text FROM items t WHERE mark='M-1'`).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(items, pin) {
		t.Error("PIN found in the items row")
	}
}

func TestSecrets_SamePINInTwoItemsGivesDifferentNonceAndCiphertext_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	for _, m := range []string{"M-1", "M-2"} {
		if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", m, []byte(pin)); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := e.super.Query(`SELECT nonce, ciphertext FROM item_secrets ORDER BY mark`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var n, c [][]byte
	for rows.Next() {
		var a, b []byte
		if err := rows.Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		n, c = append(n, a), append(c, b)
	}
	if len(n) != 2 {
		t.Fatalf("%d rows, want 2", len(n))
	}
	if bytes.Equal(n[0], n[1]) {
		t.Error("two seals share a nonce")
	}
	if bytes.Equal(c[0], c[1]) {
		t.Error("two seals of the same PIN give the same ciphertext")
	}
}

func TestSecrets_SealRefusals_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	for name, s := range map[string][]byte{
		"empty": {}, "nil": nil, "257 bytes": bytes.Repeat([]byte("x"), 257),
	} {
		if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", s); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", bytes.Repeat([]byte("x"), 256)); err != nil {
		t.Errorf("256 bytes: %v", err)
	}
	// One secret per item: a second Seal is refused and the first stays.
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err == nil {
		t.Error("second Seal for the same item: want an error")
	}
	var n int
	if err := e.super.QueryRow(`SELECT count(*) FROM item_secrets WHERE mark='M-1'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d, %v; want 1", n, err)
	}
	// An item that does not exist cannot hold a secret (FK).
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-404", []byte(pin)); err == nil {
		t.Error("Seal for an unknown item: want an error")
	}
}

func TestSecrets_CiphertextMovedToAnotherItemFailsToDecrypt_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	for _, m := range []string{"M-1", "M-2"} {
		if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", m, []byte(pin)); err != nil {
			t.Fatal(err)
		}
	}
	// Swap M-1's nonce and ciphertext into M-2's row, as superuser (an attacker with the database).
	e.tamper(t, `UPDATE item_secrets d SET nonce = s.nonce, ciphertext = s.ciphertext
		FROM item_secrets s WHERE d.mark = 'M-2' AND s.mark = 'M-1'`)
	got, err := secrets.Reveal(ctx, e.app, k, "C-2026-0001", "M-2", "u-an-1", auth.Analyst)
	if err == nil {
		t.Fatal("moved ciphertext decrypted")
	}
	if errors.Is(err, secrets.ErrNotAllowed) {
		t.Errorf("err = %v; want a decrypt failure, not ErrNotAllowed", err)
	}
	if len(got) != 0 || strings.Contains(err.Error(), pin) {
		t.Error("failure leaked data")
	}
}

func TestSecrets_WrongKeyFails_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	other := newKey(t)
	if other.ID == k.ID {
		t.Fatal("two random keys share an ID")
	}
	got, err := secrets.Reveal(ctx, e.app, other, "C-2026-0001", "M-1", "u-an-1", auth.Analyst)
	if err == nil || errors.Is(err, secrets.ErrNotAllowed) || len(got) != 0 {
		t.Errorf("wrong key: got %q, err %v; want a decrypt failure", got, err)
	}
}

func TestSecrets_TamperedCiphertextFails_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	e.tamper(t, `UPDATE item_secrets SET ciphertext = set_byte(ciphertext, 0, get_byte(ciphertext, 0) # 1)`)
	if _, err := secrets.Reveal(ctx, e.app, k, "C-2026-0001", "M-1", "u-an-1", auth.Analyst); err == nil {
		t.Error("changed ciphertext decrypted")
	}
}

func TestSecrets_NoSecretIsNotRevealable_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if _, err := secrets.Reveal(ctx, e.app, k, "C-2026-0001", "M-1", "u-an-1", auth.Analyst); err == nil {
		t.Error("no secret sealed: want an error")
	}
}

func TestKey_LoadKeyRules_FR_ITEM_05(t *testing.T) {
	raw := bytes.Repeat([]byte{7}, 32)
	for _, mode := range []os.FileMode{0o400, 0o600} {
		k, err := secrets.LoadKey(writeKey(t, raw, mode))
		if err != nil {
			t.Fatalf("mode %o: %v", mode, err)
		}
		// ID is the hex of the first 8 bytes of SHA-256 of the key. Vector computed
		// independently with: printf '\x07%.0s' $(seq 32) | sha256sum | cut -c1-16
		if k.ID != "4bb06f8e4e3a7715" {
			t.Errorf("ID = %q, want 4bb06f8e4e3a7715", k.ID)
		}
	}
	for _, mode := range []os.FileMode{0o644, 0o640, 0o604, 0o660, 0o606, 0o666, 0o700, 0o450} {
		if _, err := secrets.LoadKey(writeKey(t, raw, mode)); err == nil {
			t.Errorf("mode %o: want an error", mode)
		}
	}
	for _, n := range []int{0, 16, 31, 33, 64} {
		if _, err := secrets.LoadKey(writeKey(t, bytes.Repeat([]byte{7}, n), 0o400)); err == nil {
			t.Errorf("size %d: want an error", n)
		}
	}
	dir := t.TempDir()
	if _, err := secrets.LoadKey(filepath.Join(dir, "missing.key")); err == nil {
		t.Error("missing file: want an error")
	}
	real := writeKey(t, raw, 0o400)
	link := filepath.Join(dir, "link.key")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.LoadKey(link); err == nil {
		t.Error("symlink: want an error")
	}
}

func TestKey_SameBytesGiveSameID_DifferentBytesDiffer_FR_ITEM_05(t *testing.T) {
	a, _ := secrets.LoadKey(writeKey(t, bytes.Repeat([]byte{1}, 32), 0o400))
	b, _ := secrets.LoadKey(writeKey(t, bytes.Repeat([]byte{1}, 32), 0o400))
	c, _ := secrets.LoadKey(writeKey(t, bytes.Repeat([]byte{2}, 32), 0o400))
	if a.ID == "" || a.ID != b.ID || a.ID == c.ID {
		t.Errorf("IDs: %q %q %q", a.ID, b.ID, c.ID)
	}
}

func TestKey_PrintingNeverLeaksTheKey_FR_ITEM_05(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(0xA0 + i%16)
	}
	k, err := secrets.LoadKey(writeKey(t, raw, 0o400))
	if err != nil {
		t.Fatal(err)
	}
	out := fmt.Sprintf("%v %+v %#v %s %x %q", k, k, k, k, k, k)
	out += fmt.Sprint(k, &k) + fmt.Sprintf("%v %+v %#v", &k, &k, &k)
	forms := []string{
		hex.EncodeToString(raw), strings.ToUpper(hex.EncodeToString(raw)),
		base64.StdEncoding.EncodeToString(raw), base64.URLEncoding.EncodeToString(raw),
		base64.RawStdEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(raw),
		string(raw),
	}
	for _, f := range forms {
		if strings.Contains(out, f) {
			t.Errorf("printed form leaks the key: %q", f)
		}
	}
	// A partial leak: any 8 consecutive key bytes, in hex.
	h := hex.EncodeToString(raw)
	for i := 0; i+16 <= len(h); i += 2 {
		if strings.Contains(strings.ToLower(out), h[i:i+16]) {
			t.Errorf("printed form leaks key bytes at %d", i/2)
		}
	}
}

func TestSecrets_Display_HeldHidden_FR_ITEM_05(t *testing.T) {
	if secrets.Hidden != "Held, hidden" {
		t.Errorf("Hidden = %q", secrets.Hidden)
	}
	if got := secrets.Display(true); got != "Held, hidden" {
		t.Errorf("Display(true) = %q", got)
	}
	if got := secrets.Display(false); got != "" {
		t.Errorf("Display(false) = %q, want empty", got)
	}
}

// DB rights (SDS 2.1, 2.3: the Auditor keeps its own copy; backups hold ciphertext only).
func TestSecretsTable_Rights_FR_ITEM_05(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	denied := func(who, q string) {
		t.Helper()
		c := dbtest.As(t, e.url, who)
		_, err := c.Exec(q)
		if err == nil || !strings.Contains(err.Error(), "42501") {
			t.Errorf("%s: %q: err = %v, want 42501", who, q, err)
		}
	}
	denied("cms_auditor_ro", `SELECT count(*) FROM item_secrets`)
	denied("cms_backup", `INSERT INTO item_secrets (case_ref, mark, key_id, nonce, ciphertext) VALUES ('C-2026-0001','M-2','k',decode('000000000000000000000000','hex'),'\x00')`)
	denied("cms_app", `UPDATE item_secrets SET key_id = 'x'`)
	denied("cms_app", `DELETE FROM item_secrets`)
	denied("cms_app", `TRUNCATE item_secrets`)
	var n int
	if err := dbtest.As(t, e.url, "cms_backup").QueryRow(`SELECT count(*) FROM item_secrets`).Scan(&n); err != nil || n != 1 {
		t.Errorf("cms_backup read: %d, %v", n, err)
	}
	if err := e.app.QueryRow(`SELECT count(*) FROM item_secrets`).Scan(&n); err != nil || n != 1 {
		t.Errorf("cms_app read: %d, %v", n, err)
	}
}

func TestSecretsTable_Constraints_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	bad := func(name, nonce, ct, ref, mark string) {
		_, err := e.app.Exec(`INSERT INTO item_secrets (case_ref, mark, key_id, nonce, ciphertext) VALUES ($1,$2,'k',decode($3,'hex'),decode($4,'hex'))`,
			ref, mark, nonce, ct)
		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	// Control: a well-formed row is accepted, so the refusals below are the constraints.
	if _, err := e.app.Exec(`INSERT INTO item_secrets (case_ref, mark, key_id, nonce, ciphertext) VALUES ('C-2026-0001','M-2','k',decode('000000000000000000000000','hex'),'\x00')`); err != nil {
		t.Fatal(err)
	}
	bad("11-byte nonce", strings.Repeat("00", 11), "00", "C-2026-0001", "M-1")
	bad("13-byte nonce", strings.Repeat("00", 13), "00", "C-2026-0001", "M-1")
	bad("duplicate (case, mark)", strings.Repeat("00", 12), "00", "C-2026-0001", "M-2")
	bad("unknown item", strings.Repeat("00", 12), "00", "C-2026-0001", "M-404")
}

// "PIN in no block": a lock PIN in a block's item JSON is refused by
// cases.ParseItems; see TestParseItems_PINLikeKeysRefused_FR_ITEM_05 in
// internal/cases/items_test.go. The signed secret.revealed block is written by
// the caller through the M4 action pipeline and is not tested here.

// tamper simulates an attacker with the database: as superuser it pauses the add-only
// trigger of item_secrets (N5), runs q, and puts the trigger back.
func (e env) tamper(t *testing.T, q string) {
	t.Helper()
	for _, stmt := range []string{`ALTER TABLE item_secrets DISABLE TRIGGER USER`, q, `ALTER TABLE item_secrets ENABLE TRIGGER USER`} {
		if _, err := e.super.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

// N5 (M3 review): item_secrets is add-only by trigger as well as by grants, like files and
// case_files: even the superuser is refused, with the refuse_change message.
func TestSecretsTable_AddOnlyByTrigger_N5(t *testing.T) {
	e, k := newEnv(t), newKey(t)
	if err := secrets.Seal(ctx, e.app, k, "C-2026-0001", "M-1", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE item_secrets SET key_id = 'x'`,
		`DELETE FROM item_secrets`,
		`TRUNCATE item_secrets`,
	} {
		_, err := e.super.Exec(q)
		if err == nil {
			t.Errorf("superuser: %q succeeded", q)
			continue
		}
		if !strings.Contains(err.Error(), "table item_secrets is add-only") {
			t.Errorf("superuser: %q: err = %v, want the refuse_change message", q, err)
		}
	}
	var n int
	if err := e.super.QueryRow(`SELECT count(*) FROM item_secrets`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d, %v; want 1", n, err)
	}
}
