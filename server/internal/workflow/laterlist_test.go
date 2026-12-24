package workflow_test

// A list of cancelled DSCs that was issued before a block was saved, but loaded afterwards: the signature was
// accepted when it was made and nothing can be restored, so the main server locks nothing (REVIEW.md D-62). The
// Auditor finds it and alerts. What decides here is the list that the block itself names.

import (
	"crypto/rand"
	"crypto/x509"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// withdrawing stores, in the main database, a list issued 30 minutes before the saving of the blocks that
// withdraws the officers' certificates from two hours before it.
func (e env) withdrawing(officers ...actor) {
	e.t.Helper()
	var gone []x509.RevocationListEntry
	for _, a := range officers {
		gone = append(gone, x509.RevocationListEntry{SerialNumber: pki().officerCert(a.Cert).cert.SerialNumber,
			RevocationTime: now.Add(-2 * time.Hour)})
	}
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(2),
		ThisUpdate: now.Add(-30 * time.Minute), NextUpdate: now.Add(7 * 24 * time.Hour),
		RevokedCertificateEntries: gone}, pki().root, pki().rootKey)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := (&auth.RevocationLists{DB: e.super}).Store(e.ctx, der); err != nil {
		e.t.Fatal(err)
	}
}

func TestLaterList_DoesNotStopOpeningRebuildOrSignIn_FR_SIG_02(t *testing.T) {
	h := releasable(t)
	h.withdrawing(lm, an2, tl)

	if _, err := h.g.Open(h.ctx, recvA); err != nil {
		t.Errorf("open the case: %v", err)
	}
	if u, ok, err := users.Current(h.ctx, h.app, lm.ID, pki().pool, h.lists); err != nil || !ok || !u.Active {
		t.Errorf("the Lab Manager at sign-in: %+v %v %v", u, ok, err)
	}
	h.dropRows()
	if err := h.rebuild(); err != nil {
		t.Errorf("rebuild the case tables: %v", err)
	}
}

// A record made now with the old list named on purpose is still refused: the newest list held decides at saving.
func TestLaterList_AnOldListNamedOnPurposeIsRefusedAtSaving_FR_SIG_02(t *testing.T) {
	h := releasable(t)
	h.withdrawing(lm)
	h.noRelease(auth.ErrRevoked)
	if !errors.Is(h.noRelease(), auth.ErrSigner) {
		t.Error("the refusal does not name the signer")
	}
}

// An appointment saved before the list was loaded still lets the appointed person act.
func TestLaterList_DoesNotEndAnAppointment_FR_SIG_02(t *testing.T) {
	e := actingWorld(t)
	e.appoint(an2, tl)
	e.acceptedCase(recvA)
	e.withdrawing(sa, lm)
	e.acted(assignAs(t, an2, recvA, an.ID, during), during)
}
