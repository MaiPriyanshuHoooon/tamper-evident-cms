package token_test

// M2 review C7: another token in place of the one in use is told as a removal, also when the program did not look
// while none was in.

import "testing"

func TestToken_ExchangedBetweenTwoLooksIsSeenAsRemoved_FR_AUTH_05(t *testing.T) {
	h := emptyHSM(t)
	tk := open(t)
	h.insert(t)
	unlock(t, tk)
	if ok, err := tk.Present(); err != nil || !ok {
		t.Fatalf("Present = %v, %v", ok, err)
	}
	h.remove()
	next := h.insert(t)
	wantChain(t, tk, next) // any look at the token in between
	if ok, err := tk.Present(); err != nil || ok {
		t.Fatalf("Present after the exchange = %v, %v; want false, nil", ok, err)
	}
	unlock(t, tk) // the next officer's sign-in begins with this token
	if ok, err := tk.Present(); err != nil || !ok {
		t.Fatalf("Present after the next sign-in = %v, %v", ok, err)
	}
}
