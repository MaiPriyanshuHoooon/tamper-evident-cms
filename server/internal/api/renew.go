package api

// An officer sets one factor alone: a new password with the DSC and the authenticator, or a new authenticator
// with the DSC and the password (FR-AUTH-01, D-75, ADR-042). Nobody is signed in. On the main server it is a
// ledger block signed by the officer; on the Auditor server, which writes no block, its own secrets are changed.
// With both factors lost, the reset by two persons is the only way.

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	// Another action than account.setup: the Auditor's alert about a second set-up does not fire for it.
	actionRenew   = "account.renew"
	actionRenewed = "account.renewed" // of the block

	factorPassword      = "password"
	factorAuthenticator = "authenticator"
)

// ownLedger reports whether these pages record a renewal as a block: the main server's do.
func (s *setup) ownLedger() bool { return s.cfg.Accounts == nil }

func (s *setup) renewChallenge(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	giveChallenge(w, r, s.cfg, s.renewChallenges)
}

// refuseRenewal records the reason and answers. All refusals get the same answer.
func (s *setup) refuseRenewal(ctx context.Context, w http.ResponseWriter, r *http.Request, userID, role, reason string) {
	err := s.accounts.Record(ctx, auditlog.Event{Time: s.cfg.Now(), UserID: userID, Role: role, IP: address(r),
		Action: actionRenew, Result: "refused:" + reason})
	if err != nil {
		fail(w, "record a refused renewal", err)
		return
	}
	http.Error(w, "set-up refused", http.StatusUnauthorized)
}

// mayRenew returns the stored account of userID, or why it may not be renewed with this certificate: the ledger
// must hold the user as active with it, and the account must be one that could sign in. So a reset by two persons
// that is under way refuses, and so does a stored account of before a renewal.
func (s *setup) mayRenew(ctx context.Context, userID string, cert [32]byte) (stored auth.StoredAccount, reason string, err error) {
	u, found, err := s.accounts.Current(ctx, userID)
	if err != nil {
		return stored, "", err
	}
	if !found || !u.Active || u.CertSHA256 != cert {
		return stored, "ledger", nil
	}
	stored, found, err = s.accounts.Account(ctx, userID)
	if err != nil {
		return stored, "", err
	}
	if !found {
		return stored, "not-set-up", nil
	}
	resets, err := s.accounts.Resets(ctx, userID)
	if err != nil {
		return stored, "", err
	}
	if stored.Set != resets.Stamps() {
		return stored, "reset", nil
	}
	return stored, "", nil
}

// heldAll answers if no officer's block of no case may be saved now, as for a change of users: the renewal is such
// a block. The Auditor server writes none. It is asked only of an officer whose factors have passed.
func (s *setup) heldAll(ctx context.Context, w http.ResponseWriter, r *http.Request, userID, role string) bool {
	if !s.ownLedger() {
		return false
	}
	holds, err := guardFor(s.cfg, s.lists, &auth.Session{UserID: userID, Role: auth.Role(role)}, address(r)).Holds(ctx, "")
	if err == nil && holds.Whole() {
		err = holds.Refuse()
	}
	if err != nil {
		refuse(w, err)
	}
	return err != nil
}

type renewForm struct {
	ID        string   `json:"id"`
	UserID    string   `json:"user_id"`
	Factor    string   `json:"factor"`
	Password  string   `json:"password"` // the new one, or for a new authenticator the present one
	OTP       string   `json:"otp"`      // of the present authenticator, for a new password
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

// renew checks the DSC and the other factor that is kept. On the main server it stores nothing: it answers with
// what the officer signs, and for a new authenticator with its key, shown once.
func (s *setup) renew(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f renewForm
	if !ownPage(w, r, s.cfg.Origin) || !readForm(w, r, &f) {
		return
	}
	if f.Factor != factorPassword && f.Factor != factorAuthenticator {
		http.Error(w, "say what is to be set: password or authenticator", http.StatusBadRequest)
		return
	}
	// The officer's own typing: told before the challenge is used up, and it says nothing about any account.
	if f.Factor == factorPassword {
		if err := auth.CheckNewPassword(f.Password); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
	}
	ctx := context.WithoutCancel(r.Context())
	now := s.cfg.Now()
	expected, _ := s.renewChallenges.take(f.ID, now)
	attempt := auth.Attempt{Chain: parseChain(f.Chain), Challenge: expected, ChallengeSig: f.Signature}

	role, cert, known, err := s.registered(ctx, f.UserID)
	if err != nil {
		fail(w, "renewal", err)
		return
	}
	userID, reason := unknownUser, "user"
	if known {
		userID = f.UserID
		err = auth.CheckToken(ctx, s.accounts.Lists(), attempt, cert, expected, s.cfg.Roots, now)
		if reason = auth.Reason(err); err != nil && reason == "" {
			fail(w, "renewal", err)
			return
		}
	}
	// Counted as a set-up is.
	caller := auth.Caller{Known: known, HasToken: known && reason == ""}
	holder := ""
	if caller.HasToken {
		holder = f.UserID
	}
	if !s.admit(ctx, w, r, holder, userID, role, limitsFor(caller, f.UserID, address(r))...) {
		return
	}
	var stored auth.StoredAccount
	if caller.HasToken {
		if stored, reason, err = s.mayRenew(ctx, f.UserID, cert); err != nil {
			fail(w, "renewal", err)
			return
		}
	}
	p := pendingSetup{userID: f.UserID, role: role, cert: cert, chain: attempt.Chain, factor: f.Factor, before: stored,
		passwordHash: stored.PasswordHash, expires: now.Add(setupLife)}
	if reason == "" {
		if p.secret, err = s.cfg.Secrets.Open(f.UserID, stored); err != nil {
			fail(w, "renewal", err)
			return
		}
		if f.Factor == factorAuthenticator {
			if auth.CheckPassword(stored.PasswordHash, f.Password) != nil {
				reason = "password"
			}
		} else if p.step, err = auth.CheckTOTP(p.secret, f.OTP, now, stored.LastTOTPStep); err != nil {
			reason = "code"
		}
	}
	if reason != "" {
		s.refuseRenewal(ctx, w, r, userID, role, reason)
		return
	}
	if f.Factor == factorPassword {
		if auth.CheckPassword(stored.PasswordHash, f.Password) == nil {
			http.Error(w, "the new password must differ from the old one", http.StatusUnprocessableEntity)
			return
		}
		if p.passwordHash, err = auth.HashPassword(f.Password); err != nil {
			fail(w, "renewal", err)
			return
		}
	}
	if s.heldAll(ctx, w, r, f.UserID, role) {
		return
	}

	answer := map[string]any{}
	if f.Factor == factorAuthenticator {
		p.secret = make([]byte, totpBytes)
		rand.Read(p.secret) // never returns an error; it ends the program if it cannot read
		text := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(p.secret)
		answer["secret"], answer["otpauth"] = text, otpauthURL(f.UserID, text)
	}
	if s.ownLedger() {
		id, err := ledger.NewID()
		if err != nil {
			fail(w, "renewal", err)
			return
		}
		p.content, err = ledger.Content{Action: actionRenewed, Actor: f.UserID, Role: role, ID: id, Time: s.clock(),
			Data: map[string]any{"factor": f.Factor}}.Bytes()
		if err != nil {
			fail(w, "renewal", err)
			return
		}
		answer["content"] = p.content
	} else if f.Factor == factorPassword {
		// Nothing more is to be typed or signed.
		s.storeRenewal(ctx, w, r, p, nil)
		return
	}
	renewID := hex.EncodeToString(random32())
	s.renewals.put(renewID, &p)
	answer["renew_id"] = renewID
	writeJSON(w, answer)
}

// otpauthURL is the address an authenticator takes a key from. The parameters are those of auth.CheckTOTP
// (RFC 6238).
func otpauthURL(userID, secret string) string {
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/CMS:" + userID, RawQuery: url.Values{
		"secret": {secret}, "issuer": {"CMS"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}.Encode()}
	return u.String()
}

type renewConfirmForm struct {
	RenewID   string `json:"renew_id"`
	OTP       string `json:"otp"`       // of the new key
	Signature []byte `json:"signature"` // of the token over the content
}

// confirmRenewal stores the new factor, once a code shows that the officer has the new key.
func (s *setup) confirmRenewal(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f renewConfirmForm
	if !ownPage(w, r, s.cfg.Origin) || !readForm(w, r, &f) {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	now := s.cfg.Now()
	p, ok := s.renewals.try(f.RenewID, now)
	if !ok {
		// Nothing is checked: the entry comes under the limit of such attempts.
		if s.admit(ctx, w, r, "", unknownUser, "", limit{key(byAddress, address(r)), addressFailures}) {
			if admitRefusal(ctx, s.refusals, "", r) {
				s.refuseRenewal(ctx, w, r, unknownUser, "", "expired")
			} else {
				http.Error(w, "set-up refused", http.StatusUnauthorized)
			}
		}
		return
	}
	if p.factor == factorAuthenticator {
		var err error
		if p.step, err = auth.CheckTOTP(p.secret, f.OTP, now, 0); err != nil {
			s.refuseRenewal(ctx, w, r, p.userID, p.role, "code")
			return
		}
	}
	// The user, the certificate or the account may have changed since the first request.
	list, err := auth.CurrentList(ctx, s.accounts.Lists(), p.chain, s.cfg.Roots, p.cert, now)
	reason := auth.Reason(err)
	if err != nil && reason == "" {
		fail(w, "renewal", err)
		return
	}
	var stored auth.StoredAccount
	if reason == "" {
		if stored, reason, err = s.mayRenew(ctx, p.userID, p.cert); err != nil {
			fail(w, "renewal", err)
			return
		}
	}
	switch {
	case reason != "":
	case stored.Set != p.before.Set || !bytes.Equal(stored.SealedSecret, p.before.SealedSecret) || stored.PasswordHash != p.before.PasswordHash:
		reason = "changed"
	case p.factor == factorPassword && stored.LastTOTPStep >= p.step:
		reason = "code" // it signed in meanwhile
	}
	if reason != "" {
		s.renewals.remove(f.RenewID)
		s.refuseRenewal(ctx, w, r, p.userID, p.role, reason)
		return
	}
	if s.heldAll(ctx, w, r, p.userID, p.role) {
		return
	}
	p.before = stored
	var signature *ledger.Signature
	if s.ownLedger() {
		certs, _, err := auth.SignatureCerts(p.chain, s.cfg.Roots, now)
		if err != nil {
			fail(w, "find the path of a renewal signature", err) // CurrentList has just verified it
			return
		}
		signature = &ledger.Signature{By: p.userID, Certs: certs, CRLs: []string{hex.EncodeToString(list[:])},
			Sig: base64.StdEncoding.EncodeToString(f.Signature)}
	}
	if s.storeRenewal(ctx, w, r, p, signature) {
		s.renewals.remove(f.RenewID)
	}
}

// storeRenewal stores what p renews and answers. signature is that of the officer over p.content, on the main
// server. It reports whether p is used up.
func (s *setup) storeRenewal(ctx context.Context, w http.ResponseWriter, r *http.Request, p pendingSetup, signature *ledger.Signature) bool {
	e := auditlog.Event{Time: s.cfg.Now(), UserID: p.userID, Role: p.role, IP: address(r), Action: actionRenew,
		Target: p.factor, Result: "ok"}
	// The codes of the step used and of those before it sign in no more, and a sign-in under way, which stores its
	// step only if the last one is still the one it read, does not end with a session.
	step := max(p.step, p.before.LastTOTPStep+1)
	var err error
	if signature == nil {
		err = s.cfg.Secrets.CreateCredentials(ctx, s.accounts, auth.Credentials{PasswordHash: p.passwordHash, Step: step,
			Set: p.before.Set, Replaces: &p.before.Set}, p.secret, e)
	} else {
		renewal := auth.Renewal{Factor: p.factor, PasswordHash: p.passwordHash, Secret: p.secret, Step: step, Before: p.before}
		_, err = users.SaveRenewal(ctx, s.cfg.DB, ledger.Signed{Content: p.content, Signatures: []ledger.Signature{*signature}},
			s.clock(), s.cfg.Roots, s.lists, func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
				return s.cfg.Secrets.RenewIn(ctx, tx, next.N, renewal, e)
			})
		if err == nil {
			auditlog.Written(ctx)
		}
	}
	switch {
	case err == nil:
		s.failures.clear(p.userID)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, auth.ErrChanged), errors.Is(err, auth.ErrAlreadySet):
		s.refuseRenewal(ctx, w, r, p.userID, p.role, "changed")
	case errors.Is(err, auth.ErrListStore):
		fail(w, "renewal", err)
		return false
	case errors.Is(err, users.ErrRefused), errors.Is(err, auth.ErrSigner):
		s.refuseRenewal(ctx, w, r, p.userID, p.role, "signature")
		return false // the key stays, for the officer's own signature
	default:
		fail(w, "renewal", err)
		return false
	}
	return true
}
