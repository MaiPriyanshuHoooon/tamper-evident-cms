package api

// The first users of an empty system (D-9) and each officer's first password and authenticator (M5 F5.6).
// Nobody has a session yet, so every route here is public: the officer is proved by the DSC.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	// An installation has six steps at one computer, so few are ever open.
	preparedLife       = 10 * time.Minute
	preparedPerAddress = 20
	preparedAtOnce     = 50

	setupLife = 10 * time.Minute
	// resetLife is how long after the confirmation of a reset the officer can set the new password or
	// authenticator. The first set-up has no such limit.
	resetLife  = 24 * time.Hour
	setupCodes = 5 // codes that may be tried on one authenticator secret
	totpBytes  = 20
)

// audit actions
const (
	actionInstallation = "installation"
	actionSetup        = "account.setup"
)

// unknownUser is recorded in place of an ID that names nobody, because people sometimes type a password there.
const unknownUser = "unknown"

type setup struct {
	cfg        Config
	accounts   Accounts
	lists      *auth.RevocationLists
	prepared   *held[preparedStep] // installation steps waiting for a signature
	challenges *challenges         // its own: a challenge of the sign-in is not one of set-up
	failures   *limiter
	refusals   *auditlog.Limit // of the entries of attempts refused before anything was checked
	pending    pendingSetups
	// Of the renewal of one factor (renew.go): a challenge of set-up is not one of renewal, nor its key a set-up's.
	renewChallenges *challenges
	renewals        pendingSetups

	mu    sync.Mutex
	ended bool // installation was seen to have ended; it never opens again
}

// SetupRoutes returns the endpoints of installation and account set-up. What is waiting and the counts of
// attempts belong to the routes of one call, so the server calls it once.
func SetupRoutes(cfg Config) []Route {
	s := newSetup(cfg)
	return append([]Route{
		{Method: "GET", Path: "/api/setup/installation", Public: true, Quiet: true, Handle: s.installation},
		{Method: "POST", Path: "/api/setup/installation/prepare", Public: true, Handle: s.prepare},
		{Method: "POST", Path: "/api/setup/installation/commit", Public: true, Handle: s.commit},
	}, accountSetupRoutes(s)...)
}

func newSetup(cfg Config) *setup {
	if cfg.Auditor == nil {
		cfg.Auditor = feed.OfflineOn(cfg.DB, feed.Offline(cfg.AuditorKey)) // as Routes does
	}
	return &setup{cfg: cfg, accounts: cfg.accounts(), lists: &auth.RevocationLists{DB: cfg.DB},
		prepared:   newHeld[preparedStep](preparedLife, preparedPerAddress, preparedAtOnce),
		challenges: newChallenges(forSetUp), failures: newLimiter(), refusals: limited(cfg.Now, cfg.accounts()),
		pending:         pendingSetups{byID: map[string]*pendingSetup{}, byUser: map[string]string{}},
		renewChallenges: newChallenges(forSetUp),
		renewals:        pendingSetups{byID: map[string]*pendingSetup{}, byUser: map[string]string{}}}
}

func accountSetupRoutes(s *setup) []Route {
	return []Route{
		{Method: "POST", Path: "/api/setup/challenge", Public: true, Quiet: true, Handle: s.challenge},
		{Method: "POST", Path: "/api/setup/account", Public: true, Handle: s.begin},
		{Method: "POST", Path: "/api/setup/account/confirm", Public: true, Handle: s.confirm},
		{Method: "POST", Path: "/api/setup/renew/challenge", Public: true, Quiet: true, Handle: s.renewChallenge},
		{Method: "POST", Path: "/api/setup/renew", Public: true, Handle: s.renew},
		{Method: "POST", Path: "/api/setup/renew/confirm", Public: true, Handle: s.confirmRenewal},
	}
}

// ---- installation

// clock is the time of a signed content and of its block, which the ledger takes in whole seconds only.
func (s *setup) clock() time.Time { return s.cfg.Now().Truncate(time.Second) }

// state reads installation from the ledger. Once it has ended the ledger is not read again for it.
func (s *setup) state(ctx context.Context) (users.Installation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return users.Installation{}, nil
	}
	st, err := users.FirstUsers(ctx, s.cfg.DB, s.cfg.Roots, s.lists)
	if err == nil {
		s.ended = !st.Open
	}
	return st, err
}

type setupRecord struct {
	ID       string `json:"id,omitempty"`
	Proposer string `json:"proposer,omitempty"`
	UserID   string `json:"user_id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Cert     string `json:"cert_sha256"`
}

func record(u users.User) setupRecord {
	return setupRecord{UserID: u.UserID, Name: u.Name, Role: string(u.Role), Cert: hex.EncodeToString(u.CertSHA256[:])}
}

func (s *setup) installation(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	if !ownPage(w, r, s.cfg.Origin) {
		return
	}
	st, err := s.state(r.Context())
	if err != nil {
		fail(w, "read the state of installation", err)
		return
	}
	if !st.Open {
		writeJSON(w, map[string]any{"open": false})
		return
	}
	confirmed, waiting := []setupRecord{}, []setupRecord{}
	for _, u := range st.Users {
		confirmed = append(confirmed, record(u))
	}
	for _, p := range st.Proposals {
		rec := record(p.Record)
		rec.ID, rec.Proposer = p.ID, p.Proposer
		waiting = append(waiting, rec)
	}
	writeJSON(w, map[string]any{"open": true, "users": confirmed, "proposals": waiting})
}

// stillOpen answers 409 when installation has ended.
func (s *setup) stillOpen(ctx context.Context, w http.ResponseWriter) (users.Installation, bool) {
	st, err := s.state(ctx)
	if err != nil {
		fail(w, "read the state of installation", err)
		return st, false
	}
	if !st.Open {
		http.Error(w, "installation has ended", http.StatusConflict)
	}
	return st, st.Open
}

// confirmation is the data of a user.confirmed block: the proposal and what it proposes.
func confirmation(proposal string, u users.User) map[string]any {
	data := map[string]any{"proposal": proposal, "user_id": u.UserID, "name": u.Name, "role": string(u.Role),
		"cert_sha256": hex.EncodeToString(u.CertSHA256[:]), "active": u.Active}
	if u.Reset != "" {
		data["reset"], data["reason"] = u.Reset, u.Reason
	}
	return data
}

// preparedStep is one installation step as it will be signed.
type preparedStep struct {
	content []byte
	actor   string
	subject [][]byte // the certificate chain of the proposed record; none for a confirmation
}

type prepareForm struct {
	Action string `json:"action"`
	Actor  string `json:"actor"`
	Role   string `json:"role"`
	Record *struct {
		UserID string   `json:"user_id"`
		Name   string   `json:"name"`
		Role   string   `json:"role"`
		Chain  [][]byte `json:"chain"`
	} `json:"record"`
	Proposal string `json:"proposal"`
}

// inForce returns the chain, the fingerprint of its certificate and the newest revocation list, and refuses
// a certificate that may not be used now.
func (s *setup) inForce(ctx context.Context, der [][]byte) (chain []*x509.Certificate, fingerprint, list [32]byte, err error) {
	chain = parseChain(der)
	if len(chain) > 0 {
		fingerprint = sha256.Sum256(chain[0].Raw)
	}
	list, err = auth.CurrentList(ctx, s.cfg.DB, chain, s.cfg.Roots, fingerprint, s.cfg.Now())
	return chain, fingerprint, list, err
}

const badCertificate = "the certificate is not accepted: it must be an officer's signing certificate of an installed root, within its dates and not cancelled. If an authority under the root issued it, the token must also hold the certificate of the authority that issued it"

// prepare makes the content one officer signs. The rules for users are applied when the signature arrives.
func (s *setup) prepare(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f prepareForm
	if !ownPage(w, r, s.cfg.Origin) || !readForm(w, r, &f) {
		return
	}
	st, open := s.stillOpen(r.Context(), w)
	if !open {
		return
	}
	now := s.clock()
	step := preparedStep{actor: f.Actor}
	var data map[string]any
	switch {
	case f.Action == "user.proposed" && f.Record != nil && f.Proposal == "":
		_, fingerprint, _, err := s.inForce(r.Context(), f.Record.Chain)
		if errors.Is(err, auth.ErrSignInRefused) {
			http.Error(w, badCertificate, http.StatusUnprocessableEntity)
			return
		}
		if err != nil {
			fail(w, "check a proposed certificate", err)
			return
		}
		step.subject = f.Record.Chain
		data = map[string]any{"user_id": f.Record.UserID, "name": f.Record.Name, "role": f.Record.Role,
			"cert_sha256": hex.EncodeToString(fingerprint[:]), "active": true}
	case f.Action == "user.confirmed" && f.Record == nil && f.Proposal != "":
		// What is confirmed is shown to the officer who signs it (D-46).
		data = map[string]any{"proposal": f.Proposal}
		for _, p := range st.Proposals {
			if p.ID == f.Proposal {
				data = confirmation(p.ID, p.Record)
			}
		}
	default:
		http.Error(w, "give user.proposed with a record, or user.confirmed with a proposal", http.StatusBadRequest)
		return
	}
	id, err := ledger.NewID()
	if err != nil {
		fail(w, "prepare", err)
		return
	}
	step.content, err = ledger.Content{Action: f.Action, Actor: f.Actor, Role: f.Role, ID: id, Time: now, Data: data}.Bytes()
	if err != nil {
		http.Error(w, "the officer and the role are needed", http.StatusBadRequest)
		return
	}
	if !s.prepared.put(id, step, address(r), now) {
		tooMany(w, 0)
		return
	}
	writeJSON(w, map[string]any{"id": id, "content": step.content})
}

type commitForm struct {
	ID        string   `json:"id"`
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

// commit saves a prepared step with its signature. Any attempt uses the step up.
func (s *setup) commit(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f commitForm
	if !ownPage(w, r, s.cfg.Origin) || !readForm(w, r, &f) {
		return
	}
	ctx := context.WithoutCancel(r.Context()) // a refusal is recorded even if the caller hangs up
	if _, open := s.stillOpen(ctx, w); !open {
		return
	}
	now := s.clock()
	refused := func(reason, message string, status int) {
		e := auditlog.Event{Time: now, UserID: unknownUser, IP: address(r), Action: actionInstallation, Result: "refused:" + reason}
		if len(f.Chain) > 0 {
			sum := sha256.Sum256(f.Chain[0])
			e.Target = hex.EncodeToString(sum[:]) // whose token: nobody is a user yet
		}
		if admitRefusal(ctx, s.refusals, "", r) {
			if err := auditlog.Queue(ctx, s.cfg.DB, e); err != nil {
				fail(w, "record a refused installation step", err)
				return
			}
		}
		http.Error(w, message, status)
	}
	certificate := func(err error) {
		if errors.Is(err, auth.ErrSignInRefused) {
			refused("certificate", badCertificate, http.StatusUnprocessableEntity)
			return
		}
		fail(w, "check a certificate", err)
	}

	step, ok := s.prepared.take(f.ID, now)
	if !ok {
		refused("expired", "this step has expired or was already sent; prepare it again", http.StatusBadRequest)
		return
	}
	chain, _, list, err := s.inForce(ctx, f.Chain)
	if err != nil {
		certificate(err)
		return
	}
	if step.subject != nil {
		if _, _, _, err := s.inForce(ctx, step.subject); err != nil {
			certificate(err)
			return
		}
	}
	certs, _, err := auth.SignatureCerts(chain, s.cfg.Roots, now)
	if err != nil {
		fail(w, "find the path of an installation signature", err) // inForce has just verified it
		return
	}
	signature := ledger.Signature{By: step.actor, Certs: certs, CRLs: []string{hex.EncodeToString(list[:])},
		Sig: base64.StdEncoding.EncodeToString(f.Signature)}
	block, err := users.SaveFirst(ctx, s.cfg.DB,
		ledger.Signed{Content: step.content, Signatures: []ledger.Signature{signature}}, now, s.cfg.Roots, s.lists)
	switch {
	case err == nil:
		writeJSON(w, map[string]any{"block": block.N})
	case errors.Is(err, auth.ErrListStore):
		fail(w, "save an installation step", err)
	case errors.Is(err, users.ErrInstallationEnded):
		refused("ended", "installation has ended", http.StatusConflict)
	case errors.Is(err, users.ErrRefused):
		// The reason names IDs and roles only; the officers need it to put the step right.
		_, reason, _ := strings.Cut(err.Error(), users.ErrRefused.Error()+": ")
		refused("rules", "refused: "+reason, http.StatusUnprocessableEntity)
	default:
		fail(w, "save an installation step", err)
	}
}

// ---- password and authenticator

// pendingSetup is a password and an authenticator secret that wait for a first correct code. Nothing of it is
// stored before that.
type pendingSetup struct {
	userID       string
	role         string
	cert         [32]byte
	chain        []*x509.Certificate
	passwordHash string
	secret       []byte
	shownFor     accountState // what the secret was shown for
	// Of a renewal: the factor, the stored account as it was judged, the code step used, and on the main server the
	// content that the officer signs.
	factor  string
	before  auth.StoredAccount
	step    int64
	content []byte
	expires time.Time
	tries   int
}

// pendingSetups holds one set-up for a user: only the newest secret counts. Only the holder of a registered
// DSC can make one, so there are never more than there are users.
type pendingSetups struct {
	mu     sync.Mutex
	byID   map[string]*pendingSetup
	byUser map[string]string // user ID -> set-up ID
}

func (p *pendingSetups) put(id string, n *pendingSetup) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.byID, p.byUser[n.userID])
	p.byID[id], p.byUser[n.userID] = n, id
}

// try counts one code against the set-up, before it is checked, so that codes sent at once cannot pass the
// bound. It is false if the set-up is unknown, replaced, used, expired or has had all its codes.
func (p *pendingSetups) try(id string, now time.Time) (pendingSetup, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, ok := p.byID[id]
	if !ok || now.After(n.expires) || n.tries >= setupCodes {
		return pendingSetup{}, false
	}
	n.tries++
	return *n, true
}

func (p *pendingSetups) remove(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n, ok := p.byID[id]; ok {
		delete(p.byID, id)
		delete(p.byUser, n.userID)
	}
}

func (s *setup) challenge(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	giveChallenge(w, r, s.cfg, s.challenges)
}

// note queues the audit event of a set-up attempt that was not stored. If it cannot, it answers and returns false.
func (s *setup) note(ctx context.Context, w http.ResponseWriter, r *http.Request, userID, role, reason string) bool {
	err := s.accounts.Record(ctx, auditlog.Event{Time: s.cfg.Now(), UserID: userID, Role: role,
		IP: address(r), Action: actionSetup, Result: "refused:" + reason})
	if err != nil {
		fail(w, "record a refused set-up", err)
	}
	return err == nil
}

// refuse records the reason and answers. All refusals get the same answer.
func (s *setup) refuse(ctx context.Context, w http.ResponseWriter, r *http.Request, userID, role, reason string) {
	if s.note(ctx, w, r, userID, role, reason) {
		http.Error(w, "set-up refused", http.StatusUnauthorized)
	}
}

// admit counts one attempt. If a limit is reached it records that and answers 429. holder is the officer whose
// DSC the caller showed, or empty.
func (s *setup) admit(ctx context.Context, w http.ResponseWriter, r *http.Request, holder, userID, role string, limits ...limit) bool {
	wait := s.failures.admit(s.cfg.Now(), limits...)
	if wait > 0 && (!admitRefusal(ctx, s.refusals, holder, r) || s.note(ctx, w, r, userID, role, "limit")) {
		tooMany(w, wait)
	}
	return wait == 0
}

// registered reads the certificate of userID from the working copy. It is the cheap first test: judge asks the
// ledger.
func (s *setup) registered(ctx context.Context, userID string) (role string, cert [32]byte, found bool, err error) {
	// PostgreSQL text cannot hold a NUL, so no account has such an ID.
	if strings.ContainsRune(userID, 0) {
		return "", cert, false, nil
	}
	u, found, err := s.accounts.Registered(ctx, userID)
	return string(u.Role), u.CertSHA256, found, err
}

// accountState is what a set-up has to store: under which resets, in place of which row, and what of it is asked.
type accountState struct {
	set      auth.Stamps
	replaces *auth.Stamps // nil when the account has no password yet
	stored   auth.StoredAccount
}

// keeps reports which of the two the officer keeps: after a reset of one, the other is asked for as proof.
func (a accountState) keeps() (password, authenticator bool) {
	if a.replaces == nil {
		return false, false
	}
	return a.replaces.Password == a.set.Password, a.replaces.Authenticator == a.set.Authenticator
}

func (a accountState) same(b accountState) bool {
	return a.set == b.set && (a.replaces == nil) == (b.replaces == nil) && (a.replaces == nil || *a.replaces == *b.replaces)
}

// judge reports why userID may not set up an account with this certificate, or "" if it may: the ledger must
// hold the user as active with this certificate, and either no password is set, or one of the two was reset less
// than resetLife ago.
func (s *setup) judge(ctx context.Context, userID string, cert [32]byte) (state accountState, reason string, err error) {
	u, found, err := s.accounts.Current(ctx, userID)
	if err != nil {
		return state, "", err
	}
	if !found || !u.Active || u.CertSHA256 != cert {
		return state, "ledger", nil
	}
	stored, set, err := s.accounts.Account(ctx, userID)
	if err != nil {
		return state, "", err
	}
	resets, err := s.accounts.Resets(ctx, userID)
	if err != nil {
		return state, "", err
	}
	state.set = resets.Stamps()
	if !set {
		return state, "", nil
	}
	state.stored, state.replaces = stored, &stored.Set
	var newest time.Time
	password, authenticator := state.keeps()
	if !password {
		newest = resets.Password.At
	}
	if !authenticator && resets.Authenticator.At.After(newest) {
		newest = resets.Authenticator.At
	}
	switch {
	case password && authenticator:
		return state, "already-set", nil
	case s.cfg.Now().Sub(newest) > resetLife:
		return state, "reset-expired", nil
	}
	return state, "", nil
}

// stored is the audit entry of a set-up that stored something; the target says when it followed a reset.
func (s *setup) stored(r *http.Request, userID, role string, state accountState) auditlog.Event {
	e := auditlog.Event{Time: s.cfg.Now(), UserID: userID, Role: role, IP: address(r), Action: actionSetup, Result: "ok"}
	if state.replaces != nil {
		e.Target = "reset"
	}
	return e
}

type accountForm struct {
	ID        string   `json:"id"`
	UserID    string   `json:"user_id"`
	Password  string   `json:"password"`
	OTP       string   `json:"otp"` // of the present authenticator, after a reset of the password alone
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

// begin checks the DSC and the password and shows a new authenticator secret, once. It stores nothing, except
// after a reset of the password alone: there the present authenticator proves the officer and no secret is shown.
func (s *setup) begin(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f accountForm
	if !ownPage(w, r, s.cfg.Origin) || !readForm(w, r, &f) {
		return
	}
	// The officer's own typing: told before the challenge is used up, and it says nothing about any account.
	if err := auth.CheckNewPassword(f.Password); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	ctx := context.WithoutCancel(r.Context())
	now := s.cfg.Now()
	expected, _ := s.challenges.take(f.ID, now)
	attempt := auth.Attempt{Chain: parseChain(f.Chain), Challenge: expected, ChallengeSig: f.Signature}

	role, cert, known, err := s.registered(ctx, f.UserID)
	if err != nil {
		fail(w, "account set-up", err)
		return
	}
	userID, reason := unknownUser, "user"
	if known {
		userID = f.UserID
		err = auth.CheckToken(ctx, s.accounts.Lists(), attempt, cert, expected, s.cfg.Roots, now)
		if reason = auth.Reason(err); err != nil && reason == "" {
			fail(w, "account set-up", err)
			return
		}
	}
	// Counted as at sign-in. A set-up also counts for the token holder until a code confirms it, so that
	// the reading of the ledger and the password hash below stay few.
	caller := auth.Caller{Known: known, HasToken: known && reason == ""}
	holder := ""
	if caller.HasToken {
		holder = f.UserID
	}
	if !s.admit(ctx, w, r, holder, userID, role, limitsFor(caller, f.UserID, address(r))...) {
		return
	}
	var state accountState
	if caller.HasToken {
		if state, reason, err = s.judge(ctx, f.UserID, cert); err != nil {
			fail(w, "account set-up", err)
			return
		}
	}
	keepPassword, keepAuthenticator := state.keeps()
	if reason == "" && keepPassword && auth.CheckPassword(state.stored.PasswordHash, f.Password) != nil {
		reason = "password"
	}
	var step int64
	var secret []byte
	if reason == "" && keepAuthenticator {
		if secret, err = s.cfg.Secrets.Open(f.UserID, state.stored); err != nil {
			fail(w, "account set-up", err)
			return
		}
		if step, err = auth.CheckTOTP(secret, f.OTP, now, state.stored.LastTOTPStep); err != nil {
			reason = "code"
		}
	}
	if reason != "" {
		s.refuse(ctx, w, r, userID, role, reason)
		return
	}

	hash := state.stored.PasswordHash
	if !keepPassword {
		if hash, err = auth.HashPassword(f.Password); err != nil {
			fail(w, "account set-up", err)
			return
		}
	}
	if keepAuthenticator {
		err = s.cfg.Secrets.CreateCredentials(ctx, s.accounts, auth.Credentials{PasswordHash: hash, Step: step,
			Set: state.set, Replaces: state.replaces}, secret, s.stored(r, f.UserID, role, state))
		switch {
		case errors.Is(err, auth.ErrAlreadySet):
			s.refuse(ctx, w, r, f.UserID, role, "already-set")
		case err != nil:
			fail(w, "account set-up", err)
		default:
			s.failures.clear(f.UserID)
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	secret = make([]byte, totpBytes)
	rand.Read(secret) // never returns an error; it ends the program if it cannot read
	setupID := hex.EncodeToString(random32())
	s.pending.put(setupID, &pendingSetup{userID: f.UserID, role: role, cert: cert, chain: attempt.Chain,
		passwordHash: hash, secret: secret, shownFor: state, expires: now.Add(setupLife)})

	text := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	writeJSON(w, map[string]any{"setup_id": setupID, "secret": text, "otpauth": otpauthURL(f.UserID, text)})
}

type confirmForm struct {
	SetupID string `json:"setup_id"`
	OTP     string `json:"otp"`
}

// confirm stores the password and the authenticator once a correct code shows that the officer has the secret.
func (s *setup) confirm(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var f confirmForm
	if !ownPage(w, r, s.cfg.Origin) || !readForm(w, r, &f) {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	now := s.cfg.Now()
	p, ok := s.pending.try(f.SetupID, now)
	if !ok {
		// No code is checked: the entry comes under the limit of such attempts.
		if s.admit(ctx, w, r, "", unknownUser, "", limit{key(byAddress, address(r)), addressFailures}) {
			if admitRefusal(ctx, s.refusals, "", r) {
				s.refuse(ctx, w, r, unknownUser, "", "expired")
			} else {
				http.Error(w, "set-up refused", http.StatusUnauthorized)
			}
		}
		return
	}
	step, err := auth.CheckTOTP(p.secret, f.OTP, now, 0)
	if err != nil {
		s.refuse(ctx, w, r, p.userID, p.role, "code")
		return
	}
	// The user or the certificate may have changed since the secret was shown.
	_, err = auth.CurrentList(ctx, s.accounts.Lists(), p.chain, s.cfg.Roots, p.cert, now)
	reason := auth.Reason(err)
	if err != nil && reason == "" {
		fail(w, "account set-up", err)
		return
	}
	var state accountState
	if reason == "" {
		if state, reason, err = s.judge(ctx, p.userID, p.cert); err != nil {
			fail(w, "account set-up", err)
			return
		}
	}
	// A reset confirmed after the key was shown: the officer starts again.
	if reason == "" && !state.same(p.shownFor) {
		reason = "reset"
	}
	if reason == "" {
		err = s.cfg.Secrets.CreateCredentials(ctx, s.accounts, auth.Credentials{PasswordHash: p.passwordHash, Step: step,
			Set: state.set, Replaces: state.replaces}, p.secret, s.stored(r, p.userID, p.role, state))
		if errors.Is(err, auth.ErrAlreadySet) {
			reason = "already-set"
		} else if err != nil {
			fail(w, "account set-up", err)
			return
		}
	}
	s.pending.remove(f.SetupID)
	if reason != "" {
		s.refuse(ctx, w, r, p.userID, p.role, reason)
		return
	}
	s.failures.clear(p.userID)
	w.WriteHeader(http.StatusNoContent)
}
