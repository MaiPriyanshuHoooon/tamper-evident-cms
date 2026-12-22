package workflow_test

// RULES UNDER TEST (F4.16; FR-ITEM-05, FR-WF-09; SDS 9, 10.3).
//
//	func RevealSecret(ctx context.Context, conn *sql.DB, s ledger.Signed, savedAt time.Time,
//		roots *x509.CertPool, lists *auth.RevocationLists, key secrets.Key) (secret []byte, block ledger.Block, err error)
//	var ErrNotRevealed error
//
//	secrets.Seal(ctx, db, key, caseRef, mark, registration int64, secret)
//
// A secret belongs to one version of the registration: registration is the number of the case.registered or
// case.resubmitted block, the latest of the case. RevealSecret shows only the secret of the latest one; an old
// secret is never shown. Apply and ApplyAll refuse secret.revealed: only RevealSecret writes it.
//
// s is a secret.revealed block with data {"items": [mark]}, one item, signed by the analyst of the item. RevealSecret
// first saves the block, with the checks of every workflow action, and only then decrypts. A refused block gives no
// secret and a zero block. An item with no stored secret, or whose latest registration says lock_held false, is refused
// with ErrInvalid before a block is saved. If the block is saved and the secret cannot be decrypted, the error wraps
// ErrNotRevealed, the saved block is returned with no secret, and the block stays. The secret is in no block, row,
// error or log line.

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const newLockPIN = "qz!7351#new?"

// lockPIN has characters that are in neither hexadecimal nor base64 text, so it cannot appear in a block by chance.
const lockPIN = "lk!4829#pin?"

func secretsKey(t *testing.T) secrets.Key {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "secrets.key")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	k, err := secrets.LoadKey(p)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// locked is a registration whose item M-1 holds a lock secret; M-2 does not.
func locked() map[string]any {
	return version(func(d map[string]any) { itemOf(d, 0)["lock_held"] = true })
}

// seal stores secret for the item under the registration block reg.
func (e env) seal(k secrets.Key, ref, mark string, reg int64, secret string) {
	e.t.Helper()
	if err := secrets.Seal(e.ctx, e.app, k, ref, mark, reg, []byte(secret)); err != nil {
		e.t.Fatalf("Seal: %v", err)
	}
}

// registerLocked registers case ref with a lock secret on M-1 and returns the number of the registration block.
func (e env) registerLocked(k secrets.Key, ref string) int64 {
	e.t.Helper()
	b, err := cases.Register(e.ctx, e.app, dsc(e.t, io, ref, "case.registered", locked()), now, pki().pool, e.lists)
	if err != nil {
		e.t.Fatalf("register %s: %v", ref, err)
	}
	e.seal(k, ref, "M-1", b.N, lockPIN)
	return b.N
}

// examine accepts case ref, assigns M-1 and M-2 to an and receives both.
func (e env) examine(ref string) {
	e.t.Helper()
	e.accept(ref, "urgent")
	e.mustApply(dsc(e.t, tl, ref, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.mustApply(dsc(e.t, an, ref, "items.received", recvData(false, devEntry("M-1"), devEntry("M-2"))))
}

func revealBlock(t testing.TB, a actor, ref, mark string) ledger.Signed {
	t.Helper()
	return dsc(t, a, ref, "secret.revealed", itemsData(mark))
}

func (e env) reveal(k secrets.Key, s ledger.Signed) ([]byte, ledger.Block, error) {
	return workflow.RevealSecret(e.ctx, e.app, s, now, pki().pool, e.lists, k)
}

// noSecretIn fails if v holds the secret, as text or as hexadecimal.
func noSecretIn(t *testing.T, what, v string) {
	t.Helper()
	for _, pin := range []string{lockPIN, newLockPIN} {
		if strings.Contains(v, pin) || strings.Contains(v, hex.EncodeToString([]byte(pin))) {
			t.Errorf("%s holds the lock secret", what)
		}
	}
}

// notRevealed expects a refusal with want (any error when nil, but not ErrNotBuilt): no secret, no block.
func (e env) notRevealed(k secrets.Key, s ledger.Signed, want error) {
	e.t.Helper()
	n, rows := e.countBlocks(), e.dump()
	got, b, err := e.reveal(k, s)
	switch {
	case err == nil:
		e.t.Fatal("RevealSecret accepted a refused reveal")
	case want != nil && !errors.Is(err, want):
		e.t.Fatalf("err = %v, want %v", err, want)
	case errors.Is(err, workflow.ErrNotBuilt) || errors.Is(err, workflow.ErrNotRevealed):
		e.t.Fatalf("err = %v, want a refusal before the block is saved", err)
	}
	if got != nil || b.N != 0 {
		e.t.Fatalf("a refused reveal returned secret %d bytes and block %d", len(got), b.N)
	}
	if e.countBlocks() != n || !reflect.DeepEqual(e.dump(), rows) {
		e.t.Fatal("a refused reveal saved a block or changed rows")
	}
	noSecretIn(e.t, "the error", err.Error())
}

// flipSecrets changes one byte of every stored ciphertext, as an attacker with the database could.
func (e env) flipSecrets() {
	e.t.Helper()
	for _, q := range []string{
		`ALTER TABLE item_secrets DISABLE TRIGGER USER`,
		`UPDATE item_secrets SET ciphertext = set_byte(ciphertext, 0, (get_byte(ciphertext, 0) + 1) % 256)`,
		`ALTER TABLE item_secrets ENABLE TRIGGER USER`,
	} {
		if _, err := e.super.Exec(q); err != nil {
			e.t.Fatalf("%s: %v", q, err)
		}
	}
}

// rebuildsAsLiveWithSecrets is rebuildsAsLive for a database with stored secrets: item_secrets refers to the items rows,
// so the database owner pauses that link while the working rows are dropped.
func (e env) rebuildsAsLiveWithSecrets() {
	e.t.Helper()
	live := e.dump()
	if _, err := e.super.Exec(`ALTER TABLE items DISABLE TRIGGER ALL`); err != nil {
		e.t.Fatal(err)
	}
	e.dropRows()
	if _, err := e.super.Exec(`ALTER TABLE items ENABLE TRIGGER ALL`); err != nil {
		e.t.Fatal(err)
	}
	if err := e.rebuild(); err != nil {
		e.t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		e.t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// ---------- the happy path ----------

func TestRevealSecret_TheItemsAnalystGetsTheSecretAfterTheBlockIsSaved_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.examine(recvA)
	s := revealBlock(t, an, recvA, "M-1")
	n := e.countBlocks()
	got, b, err := e.reveal(k, s)
	if err != nil || string(got) != lockPIN {
		t.Fatalf("RevealSecret = %d bytes, %v", len(got), err)
	}
	blocks := e.caseBlocks(recvA)
	if e.countBlocks() != n+1 || blocks[len(blocks)-1].N != b.N || b.N == 0 {
		t.Fatalf("want exactly one new block, returned as %d", b.N)
	}
	env, _ := ledger.ParseEnvelope(b.Envelope)
	if !bytes.Equal(env.Content, s.Content) || len(env.Signatures) != 1 || env.Signatures[0].By != an.ID || env.Session != 0 {
		t.Fatalf("block = %+v, want the content signed by the analyst", env)
	}
	if data := signedData(t, b); !reflect.DeepEqual(data, asJSON(t, itemsData("M-1"))) {
		t.Errorf("block data = %v, want the item only", data)
	}
	for _, bl := range blocks {
		noSecretIn(t, "a block", string(bl.Envelope))
	}
	for _, rows := range e.dump() {
		noSecretIn(t, "a working row", strings.Join(rows, "\n"))
	}
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemReceived, workflow.ItemReceived)

	// Each reveal is a new block, also once the item is verified.
	e.mustApply(imageM1(t, an, recvA))
	n = e.countBlocks()
	got, b2, err := e.reveal(k, revealBlock(t, an, recvA, "M-1"))
	if err != nil || string(got) != lockPIN || b2.N <= b.N || e.countBlocks() != n+1 {
		t.Fatalf("second reveal = %d bytes, block %d, %v", len(got), b2.N, err)
	}
	e.rebuildsAsLiveWithSecrets()
}

func TestRevealSecret_ASavedBlockCannotBeUsedAgain_FR_LED_06(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.examine(recvA)
	s := revealBlock(t, an, recvA, "M-1")
	if _, _, err := e.reveal(k, s); err != nil {
		t.Fatal(err)
	}
	e.notRevealed(k, s, ledger.ErrIDUsed)
}

// ---------- no block, no secret ----------

func TestRevealSecret_ARefusedBlockGivesNoSecret_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.accept(recvA, "urgent")
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrOutOfOrder) // not received yet
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"), devEntry("M-2"))))
	// A ciphertext that does not decrypt: a refusal stays a refusal, because nothing is decrypted before the block.
	e.flipSecrets()

	e.notRevealed(k, revealBlock(t, an2, recvA, "M-1"), workflow.ErrNotAssigned)
	for _, a := range []actor{io, lm, tl, sa, au} {
		e.notRevealed(k, revealBlock(t, a, recvA, "M-1"), workflow.ErrRole)
	}
	e.notRevealed(k, revealBlock(t, an, recvA, "M-2"), workflow.ErrInvalid) // holds no lock secret
	e.notRevealed(k, revealBlock(t, an, recvA, "M-9"), workflow.ErrUnknownItem)
	e.notRevealed(k, dsc(t, an, recvA, "secret.revealed", itemsData("M-1", "M-2")), workflow.ErrInvalid)
	e.notRevealed(k, dsc(t, an, recvA, "secret.revealed", map[string]any{"items": []any{"M-1"}, "pin": lockPIN}), workflow.ErrInvalid)
	e.notRevealed(k, sess(t, an, recvA, "secret.revealed", itemsData("M-1")), workflow.ErrWrongKind)
	e.notRevealed(k, jointly(t, recvA, "secret.revealed", itemsData("M-1"), an, tl), workflow.ErrWrongKind)
	wrong := revealBlock(t, an, recvA, "M-1")
	wrong.Signatures = []ledger.Signature{sign(t, an2.Cert, an.ID, wrong.Content)}
	e.notRevealed(k, wrong, cases.ErrRefused)
	e.notRevealed(k, dscAt(t, an, recvA, "secret.revealed", itemsData("M-1"), now.Add(-time.Hour)), workflow.ErrStale)
	// Another action is not a way to the secret.
	e.notRevealed(k, dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)), nil)

	e.place(recvA)
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrHeld)
}

func TestRevealSecret_AnItemWhoseSecretWasNeverStoredIsRefusedBeforeABlock_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	if _, err := cases.Register(e.ctx, e.app, dsc(t, io, recvA, "case.registered", locked()), now, pki().pool, e.lists); err != nil {
		t.Fatal(err)
	}
	e.examine(recvA)
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrInvalid)
}

// ---------- the block is saved, decryption fails ----------

func TestRevealSecret_WhenDecryptionFailsTheErrorSaysSoAndTheBlockStays_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.examine(recvA)
	e.flipSecrets()
	n := e.countBlocks()

	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	got, b, err := e.reveal(k, revealBlock(t, an, recvA, "M-1"))
	log.SetOutput(prev)

	if !errors.Is(err, workflow.ErrNotRevealed) || got != nil {
		t.Fatalf("RevealSecret = %d bytes, %v, want ErrNotRevealed and no secret", len(got), err)
	}
	if e.countBlocks() != n+1 || b.N == 0 {
		t.Fatalf("the block must stay and be returned: %d blocks, returned %d", e.countBlocks()-n, b.N)
	}
	noSecretIn(t, "the error", err.Error())
	noSecretIn(t, "the log", logged.String())
	noSecretIn(t, "the block", string(b.Envelope))
	e.rebuildsAsLiveWithSecrets()
}

// ---------- with a change of analyst and a resubmission ----------

func TestRevealSecret_FollowsAChangeOfAnalyst_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.examine(recvA)
	e.mustApply(reassign(t, recvA, reassignData(an2.ID, "M-1"), tl, an, an2))
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), nil)
	e.notRevealed(k, revealBlock(t, an2, recvA, "M-1"), workflow.ErrOutOfOrder) // not received by the new analyst
	e.mustApply(recvM1(t, an2, recvA))
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrNotAssigned)
	if got, _, err := e.reveal(k, revealBlock(t, an2, recvA, "M-1")); err != nil || string(got) != lockPIN {
		t.Fatalf("RevealSecret by the new analyst = %d bytes, %v", len(got), err)
	}
}

func TestRevealSecret_TheLatestRegistrationSaysWhetherASecretIsHeld_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.reject(recvA)
	e.mustApply(resubmit(t, io, recvA, regReal("urgent"))) // no item holds a lock now
	e.examine(recvA)
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrInvalid)
	e.rebuildsAsLiveWithSecrets()
}

// item_secrets is add-only and refers to the items row: removing an item that has a stored secret must still work.
func TestApply_ResubmissionRemovesAnItemThatHasAStoredSecret_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.reject(recvA)
	b := e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { d["items"] = d["items"].([]any)[1:] })))
	if got := e.items(recvA)["M-1"]; got.status != "removed" || got.lastBlock != b.N {
		t.Fatalf("M-1 = %+v, want removed at block %d", got, b.N)
	}
	e.wantStates(recvA, workflow.CaseSubmitted, map[string]workflow.ItemState{"M-2": workflow.ItemRegistered})
	e.rebuildsAsLiveWithSecrets()
}

// resubmitted rejects case ref and resubmits d; it returns the number of the resubmission block.
func (e env) resubmitted(ref string, d map[string]any) int64 {
	e.t.Helper()
	e.reject(ref)
	return e.mustApply(resubmit(e.t, io, ref, d)).N
}

// wantSecret reveals the item of an and expects the secret.
func (e env) wantSecret(k secrets.Key, ref, mark, secret string) {
	e.t.Helper()
	got, _, err := e.reveal(k, revealBlock(e.t, an, ref, mark))
	if err != nil || string(got) != secret {
		e.t.Fatalf("RevealSecret %s = %q, %v, want %q", mark, got, err, secret)
	}
}

func TestRevealSecret_AfterAResubmissionWithNoNewSecretTheOldOneIsNeverShown_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.resubmitted(recvA, locked()) // the same item, still locked; the IO has not typed the PIN again
	e.examine(recvA)
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrInvalid)
}

func TestRevealSecret_ACorrectedSecretIsShownAndTheOldOneNever_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	n := e.resubmitted(recvA, locked())
	e.seal(k, recvA, "M-1", n, newLockPIN)
	e.examine(recvA)
	e.wantSecret(k, recvA, "M-1", newLockPIN)
	e.rebuildsAsLiveWithSecrets()
}

func TestRevealSecret_AMarkReusedForAnotherDeviceNeverShowsTheOldSecret_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.resubmitted(recvA, version(func(d map[string]any) { d["items"] = d["items"].([]any)[1:] })) // M-1 removed
	other := func() map[string]any {
		return version(func(d map[string]any) {
			it := itemOf(d, 0)
			it["make"], it["model"], it["serial_no"], it["lock_held"] = "Other", "Z9", "SN-9", true
		})
	}
	e.resubmitted(recvA, other())
	e.examine(recvA)
	e.notRevealed(k, revealBlock(t, an, recvA, "M-1"), workflow.ErrInvalid)

	// With its own secret typed, the new device shows that one.
	e.registerLocked(k, recvB)
	e.resubmitted(recvB, version(func(d map[string]any) { d["items"] = d["items"].([]any)[1:] }))
	n := e.resubmitted(recvB, other())
	e.seal(k, recvB, "M-1", n, newLockPIN)
	e.examine(recvB)
	e.wantSecret(k, recvB, "M-1", newLockPIN)
}

func TestRevealSecret_ANewlyLockedItemOfAResubmissionIsRevealed_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	n := e.resubmitted(recvA, version(func(d map[string]any) {
		itemOf(d, 0)["lock_held"], itemOf(d, 1)["lock_held"] = true, true
	}))
	e.seal(k, recvA, "M-1", n, lockPIN)
	e.seal(k, recvA, "M-2", n, newLockPIN)
	e.examine(recvA)
	e.wantSecret(k, recvA, "M-1", lockPIN)
	e.wantSecret(k, recvA, "M-2", newLockPIN)
}

func TestSeal_IsRefusedForAnEarlierRegistrationAndForOtherBlocks_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	first := e.registerLocked(k, recvA)
	otherCase := e.registerLocked(k, recvB)
	rejected := e.mustApply(dsc(t, lm, recvA, "case.rejected", rejectData())).N
	second := e.mustApply(resubmit(t, io, recvA, version(func(d map[string]any) { itemOf(d, 1)["lock_held"] = true }))).N
	for name, reg := range map[string]int64{"the earlier registration": first, "a rejection": rejected,
		"the registration of another case": otherCase, "no block": 9999} {
		if err := secrets.Seal(e.ctx, e.app, k, recvA, "M-2", reg, []byte(lockPIN)); err == nil {
			t.Errorf("Seal for %s: want an error", name)
		}
	}
	e.seal(k, recvA, "M-2", second, lockPIN)
}

func TestSeal_IsRefusedForAnItemThatTheLatestRegistrationDoesNotHoldALockFor_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	first := e.registerLocked(k, recvA) // M-1 is locked, M-2 is not
	if err := secrets.Seal(e.ctx, e.app, k, recvA, "M-2", first, []byte(lockPIN)); err == nil {
		t.Error("Seal for an item with lock_held false: want an error")
	}
	second := e.resubmitted(recvA, version(func(d map[string]any) {
		itemOf(d, 1)["lock_held"] = true
		d["items"] = d["items"].([]any)[1:] // M-1 is left out
	}))
	if err := secrets.Seal(e.ctx, e.app, k, recvA, "M-1", second, []byte(lockPIN)); err == nil {
		t.Error("Seal for an item the new version leaves out: want an error")
	}
	e.seal(k, recvA, "M-2", second, lockPIN) // positive control
}

func TestRevealSecret_ASecretMovedFromAnEarlierRegistrationIsNotDecrypted_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	first := e.registerLocked(k, recvA)
	second := e.resubmitted(recvA, locked())
	e.seal(k, recvA, "M-1", second, newLockPIN)
	e.examine(recvA)
	for _, q := range []string{
		`ALTER TABLE item_secrets DISABLE TRIGGER USER`,
		fmt.Sprintf(`UPDATE item_secrets d SET nonce = s.nonce, ciphertext = s.ciphertext
			FROM item_secrets s WHERE d.registration = %d AND s.registration = %d`, second, first),
		`ALTER TABLE item_secrets ENABLE TRIGGER USER`,
	} {
		if _, err := e.super.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	got, _, err := e.reveal(k, revealBlock(t, an, recvA, "M-1"))
	if !errors.Is(err, workflow.ErrNotRevealed) || got != nil {
		t.Fatalf("RevealSecret = %q, %v, want ErrNotRevealed and nothing", got, err)
	}
}

// Only RevealSecret writes a reveal: no block may record one that showed nothing.
func TestApply_SecretRevealedIsRefusedByApplyAndApplyAll_FR_ITEM_05(t *testing.T) {
	e := newEnv(t)
	k := secretsKey(t)
	e.registerLocked(k, recvA)
	e.examine(recvA)
	e.refusedRows(revealBlock(t, an, recvA, "M-1"), workflow.ErrUnknownAction)
	n := e.countBlocks()
	_, err := e.applyAll(revealBlock(t, an, recvA, "M-1"))
	if !errors.Is(err, workflow.ErrUnknownAction) && !errors.Is(err, workflow.ErrInvalid) {
		t.Fatalf("ApplyAll: err = %v, want a refusal of the action", err)
	}
	if e.countBlocks() != n {
		t.Fatal("ApplyAll saved a reveal")
	}
	e.wantSecret(k, recvA, "M-1", lockPIN)
}

// ---------- rebuild refuses what RevealSecret refuses ----------

func TestRebuild_RefusesARevealThatWouldBeRefused_FR_LED_04(t *testing.T) {
	for _, c := range []struct {
		name string
		by   actor
		mark string
		want error
	}{
		{"by another analyst", an2, "M-1", workflow.ErrNotAssigned},
		{"by the team lead", tl, "M-1", workflow.ErrRole},
		{"of an item that holds no lock", an, "M-2", workflow.ErrInvalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			k := secretsKey(t)
			e.registerLocked(k, recvA)
			e.examine(recvA)
			e.rebuildsAsLiveWithSecrets() // the control
			e.seedAssigned(revealBlock(t, c.by, recvA, c.mark))
			if _, err := e.super.Exec(`ALTER TABLE items DISABLE TRIGGER ALL`); err != nil {
				t.Fatal(err)
			}
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}
