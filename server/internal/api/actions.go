package api

// Signed actions (SDS §3.3): the server makes the exact bytes to sign and keeps them for a short time (prepare);
// the page sends back the signature over them, and the block is saved (commit, reveal). The page never chooses
// the actor, the role, the time, the one-time ID or the sign-in number.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const (
	// maxAction is the largest prepare or commit request: the content of one block is at most 1 MiB (S11).
	maxAction = 1 << 20
	// preparedPerUser bounds the actions of one user that wait at once.
	preparedPerUser = 100

	actionRegistered  = "case.registered"
	actionResubmitted = "case.resubmitted"
	actionAssigned    = "items.assigned"
	actionReleased    = "report.released"
	actionReopened    = "case.reopened"
	actionRetention   = "case.retention_set"
	actionErasure     = "erasure.ordered"
	actionDownloaded  = "report.downloaded"
	actionRevealed    = "secret.revealed"
)

type actions struct {
	cfg   Config
	lists *auth.RevocationLists
}

// now is the server's clock in the whole seconds that a block holds.
func (a *actions) now() time.Time { return a.cfg.Now().UTC().Truncate(time.Second) }

// signedContent is what the handlers read of the content of a prepared action.
type signedContent struct {
	Action string          `json:"action"`
	Case   string          `json:"case"`
	Role   string          `json:"role"`
	For    string          `json:"for"` // whom an acting officer takes it for (FR-AUTH-06)
	Data   json.RawMessage `json:"data"`
}

// ---------- prepare ----------

type actionForm struct {
	Action  string          `json:"action"`
	CaseRef string          `json:"case_ref"`
	Data    json.RawMessage `json:"data"`
}

func (a *actions) prepare(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f actionForm
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	// For the audit log. Only a known action and a case number: the rest is text of the caller.
	name := ""
	if _, err := workflow.KindOf(f.Action); err == nil {
		name = f.Action
	}
	auditlog.About(r.Context(), name, caseNumbers(f.CaseRef)...)
	id, content, err := a.content(r.Context(), sess, f)
	var signers []heldSigner // only of an action with several
	var shown []namedSigner
	// A hold of the whole ledger refuses everyone; a hold of the case is told only to an officer of it.
	var holds workflow.HoldSet
	if err == nil {
		holds, err = guardFor(a.cfg, a.lists, sess, address(r)).Holds(r.Context(), f.CaseRef)
	}
	if err == nil {
		err = holds.Refuse()
	}
	if err == nil {
		err = readTx(r.Context(), a.cfg.DB, func(tx *sql.Tx) error {
			ids, err := a.mayPrepare(r.Context(), tx, sess, f, content)
			if err != nil || len(ids) < 2 {
				return err
			}
			all, names, _, err := people(r.Context(), tx)
			if err != nil {
				return err
			}
			for _, id := range ids {
				i := slices.IndexFunc(all, func(u person) bool { return u.id == id })
				if i < 0 {
					return fmt.Errorf("signer %q is not a user", id)
				}
				signers = append(signers, heldSigner{id, all[i].role})
			}
			shown = named(signers, 0, names)
			return nil
		})
	}
	if err == nil {
		err = holds.Refuse(f.CaseRef)
	}
	// Said now, so that nobody signs an action that names a file which is gone.
	if err == nil {
		err = guardFor(a.cfg, a.lists, sess, address(r)).NamesStored(content)
	}
	// And an erasure after the retention period that the Auditor's clock does not yet allow.
	if err == nil {
		err = guardFor(a.cfg, a.lists, sess, address(r)).PeriodPassed(r.Context(), content)
	}
	if err == nil {
		err = a.keep(r.Context(), sess.UserID, id, content, signers)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	out := map[string]any{"id": id, "content": content}
	if shown != nil {
		out["signers"] = shown
	}
	writeJSON(w, out)
}

// caseNumbers is ref as the audit log may hold it: nothing that is not a case number.
func caseNumbers(ref string) []string {
	if !cases.ValidRef(ref) {
		return nil
	}
	return []string{ref}
}

// content builds the bytes to sign: the action and data of the page, with the server's own actor, role, time
// and one-time ID.
func (a *actions) content(ctx context.Context, sess *auth.Session, f actionForm) (id string, content []byte, err error) {
	// The role is judged first: it needs nothing about the case, but for a comment of an acting officer.
	role, absent, err := a.cfg.takes(ctx, sess, f.Action, f.CaseRef, f.Data)
	if err != nil {
		return "", nil, err
	}
	data, err := contentData(f.Data)
	if err != nil {
		return "", nil, invalidData
	}
	if id, err = ledger.NewID(); err != nil {
		return "", nil, err
	}
	content, err = ledger.Content{Action: f.Action, Actor: sess.UserID, Role: string(role), For: absent, Case: f.CaseRef,
		Data: data, ID: id, Time: a.now()}.Bytes()
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", workflow.ErrInvalid, err)
	}
	if len(content) > maxAction {
		return "", nil, ledger.ErrTooLarge
	}
	return id, content, nil
}

// contentData reads the data of an action in the form ledger.Content takes: one object, with whole numbers only.
func contentData(raw json.RawMessage) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, errors.New("data must be an object")
	}
	var whole func(v any) (any, error)
	whole = func(v any) (any, error) {
		var err error
		switch v := v.(type) {
		case json.Number:
			return v.Int64()
		case []any:
			for i := range v {
				if v[i], err = whole(v[i]); err != nil {
					return nil, err
				}
			}
		case map[string]any:
			for k := range v {
				if v[k], err = whole(v[k]); err != nil {
					return nil, err
				}
			}
		}
		return v, nil
	}
	_, err := whole(m)
	return m, err
}

// mayPrepare refuses early what saving would refuse: first whose case it is, then the state of the case and the
// data. The checks before a release or a download (workflow.Guard) are made when it is saved. It returns who must
// sign, in order; none for a registration or a session action.
func (a *actions) mayPrepare(ctx context.Context, tx *sql.Tx, sess *auth.Session, f actionForm, content []byte) ([]string, error) {
	if f.Action == actionRegistered {
		return nil, a.mayRegister(ctx, tx, sess, f)
	}
	var c signedContent
	if err := json.Unmarshal(content, &c); err != nil {
		return nil, err
	}
	if c.For != "" { // an action for another is judged by the cases of the role acted in
		sess = inRole(sess, auth.Role(c.Role))
	}
	blocks, err := ownCase(ctx, tx, sess, f.CaseRef)
	if err != nil {
		return nil, err
	}
	signers, err := workflow.Check(ctx, tx, content, func(docs []cases.Document) error {
		return mayName(ctx, tx, sess.UserID, blocks, docs)
	})
	if err == nil {
		// Said now, so that the Lab Manager does not sign while the acting officer still acts.
		err = workflow.CheckOfficeCorrection(ctx, tx, content, a.now(), a.cfg.Roots, a.lists.In(tx))
	}
	return signers, err
}

// mayUseRef refuses a case reference of another form, or one that a case has.
func (a *actions) mayUseRef(ctx context.Context, tx *sql.Tx, ref string) error {
	if err := cases.CheckRef(ref, a.now()); err != nil {
		return err
	}
	blocks, err := ledger.CaseBlocks(ctx, tx, ref)
	if err != nil {
		return err
	}
	if len(blocks) > 0 {
		return caseExists
	}
	return nil
}

// checkForm tells the officer at each step of New case what the signature would refuse, by the same rules. It
// saves nothing. Without items only the case and its documents are judged. A case sent again keeps its reference,
// and its files are judged when it is prepared.
func (a *actions) checkForm(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		draftForm
		Again bool `json:"again"`
	}
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	auditlog.About(r.Context(), "", caseNumbers(f.CaseRef)...)
	err := readTx(r.Context(), a.cfg.DB, func(tx *sql.Tx) error {
		if f.Items != nil {
			data, err := json.Marshal(m{"case": f.Case, "documents": f.Documents, "items": f.Items})
			if err != nil {
				return err
			}
			if !f.Again {
				return a.mayRegister(r.Context(), tx, sess, actionForm{CaseRef: f.CaseRef, Data: data})
			}
			_, err = cases.ParseData(data, a.now())
			return err
		}
		if !f.Again {
			if err := a.mayUseRef(r.Context(), tx, f.CaseRef); err != nil {
				return err
			}
		}
		if _, err := cases.ParseDetails(f.Case, a.now()); err != nil {
			return err
		}
		_, err := cases.ParseDocuments(f.Documents)
		return err
	})
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, m{})
}

func (a *actions) mayRegister(ctx context.Context, tx *sql.Tx, sess *auth.Session, f actionForm) error {
	if err := a.mayUseRef(ctx, tx, f.CaseRef); err != nil {
		return err
	}
	d, err := cases.ParseData(f.Data, a.now())
	if err != nil {
		return err
	}
	if err := mayName(ctx, tx, sess.UserID, nil, d.Files()); err != nil {
		return err
	}
	return d.CheckStored(ctx, tx)
}

// keep stores the bytes of a prepared action. The user's expired ones are removed first.
func (a *actions) keep(ctx context.Context, userID, id string, content []byte, signers []heldSigner) error {
	var stored any // NULL for one signer
	if signers != nil {
		raw, err := json.Marshal(signers)
		if err != nil {
			return err
		}
		stored = raw
	}
	now := a.now()
	if _, err := a.cfg.DB.ExecContext(ctx, `DELETE FROM pending_actions WHERE user_id = $1 AND expires_at <= $2`, userID, now); err != nil {
		return fmt.Errorf("remove expired actions: %w", err)
	}
	res, err := a.cfg.DB.ExecContext(ctx, `INSERT INTO pending_actions (id, user_id, content, expires_at, signers)
		SELECT $1, $2, $3, $4, $6::jsonb WHERE (SELECT count(*) FROM pending_actions WHERE user_id = $2) < $5`,
		id, userID, content, now.Add(preparedLife), preparedPerUser, stored)
	if err != nil {
		return fmt.Errorf("keep the prepared action: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return tooManyWaiting
	}
	return nil
}

// used removes the prepared action of a block in the block's own transaction (SDS §3.3, step 6). The block is
// refused if the action has gone, so that one withdrawn a moment before is not saved. Under the ledger lock it
// looks once more at the signers of an action with several.
func used(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
	var raw []byte
	err := tx.QueryRowContext(ctx, `DELETE FROM pending_actions WHERE id = $1 RETURNING signers`, next.ActionID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return notPrepared
	}
	if err != nil {
		return fmt.Errorf("remove the prepared action: %w", err)
	}
	if raw == nil {
		return nil
	}
	var signers []heldSigner
	if err := json.Unmarshal(raw, &signers); err != nil {
		return fmt.Errorf("read the signers: %w", err)
	}
	return signersHold(ctx, tx, signers)
}

// ---------- commit ----------

type signature struct {
	Chain     [][]byte `json:"chain"`
	Signature []byte   `json:"signature"`
}

type signedForm struct {
	Actions []struct {
		ID string `json:"id"`
		signature
	} `json:"actions"`
	Draft *signedDraft `json:"draft"` // only with a registration
}

type savedBlock struct {
	Block int64  `json:"block"`
	Code  string `json:"code"`
}

func saved(b ledger.Block) savedBlock { return savedBlock{b.N, hex.EncodeToString(b.Code[:])} }

func (a *actions) commit(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f signedForm
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	if len(f.Actions) == 0 {
		refuse(w, badRequest)
		return
	}
	// Saving goes on if the page is left: the officer has signed. Only the checks before a release or a download,
	// which may read large files, stop then.
	ctx := context.WithoutCancel(r.Context())
	var list []ledger.Signed
	var first signedContent
	var about []string
	seen := map[string]bool{}
	for i, entry := range f.Actions {
		if seen[entry.ID] {
			refuse(w, invalidData)
			return
		}
		seen[entry.ID] = true
		var signed ledger.Signed
		c := signedContent{}
		p, err := a.waiting(ctx, sess.UserID, entry.ID)
		switch {
		case err != nil:
		case p.Action == actionUserProposed || p.Action == actionUserConfirmed || p.Action == actionActing:
			err = notPrepared // saved by the address for users
		case p.signers != nil && len(f.Actions) > 1:
			err = invalidData // an action of several signers is signed alone
		case p.signers != nil:
			c = p.signedContent
			signed, err = a.cosigned(ctx, sess, p, entry.signature)
			if err == nil && len(signed.Signatures) < len(p.signers) {
				if err = a.holdSignature(ctx, w, p, signed.Signatures[len(p.sigs)]); err == nil {
					return
				}
			}
		default:
			c = p.signedContent
			signed, err = a.signed(ctx, sess, p, entry.signature)
		}
		if c.Action != "" {
			about = append(about, caseNumbers(c.Case)...)
			auditlog.About(ctx, c.Action, about...)
		}
		if err == nil && c.Action == actionRevealed {
			err = useReveal
		}
		if err == nil && len(f.Actions) > 1 && c.Action != actionAssigned {
			err = invalidData // only assignments go together, one block for each case (D-19)
		}
		if err != nil {
			refuse(w, err)
			return
		}
		if i == 0 {
			first = c
		}
		list = append(list, signed)
	}
	if first.Action == actionReleased || first.Action == actionDownloaded {
		// Every file of the case is read again: allow the time of an upload.
		ctx = r.Context()
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(uploadTime)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			slog.Warn("api: the time limit of a release was not extended", "err", err)
		}
	}
	var otherDrafts int
	blocks, err := a.save(ctx, sess, address(r), first, list, f.Draft, &otherDrafts)
	if err != nil {
		refuse(w, err)
		return
	}
	out := make([]savedBlock, len(blocks))
	for i, b := range blocks {
		out[i] = saved(b)
	}
	answer := map[string]any{"blocks": out}
	if otherDrafts > 0 {
		answer["other_drafts"] = otherDrafts
	}
	writeJSON(w, answer)
}

// signed makes the block to save from a prepared action: again it is judged whose case it is and whether the
// action is offered; then the officer's signature, or for a session action the number of this sign-in, is added.
func (a *actions) signed(ctx context.Context, sess *auth.Session, p pendingAction, sig signature) (ledger.Signed, error) {
	c := p.signedContent
	as, err := a.cfg.of(ctx, sess, c)
	if err != nil {
		return ledger.Signed{}, err
	}
	if err := workflow.CheckRole(c.Action, as.Role); err != nil {
		return ledger.Signed{}, err
	}
	err = readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error {
		if c.Action != actionRegistered {
			_, err := ownCase(ctx, tx, as, c.Case)
			return err
		}
		blocks, err := ledger.CaseBlocks(ctx, tx, c.Case)
		if err == nil && len(blocks) > 0 {
			return caseExists
		}
		return err
	})
	if err != nil {
		return ledger.Signed{}, err
	}
	kind, err := workflow.KindOf(c.Action)
	if err != nil {
		return ledger.Signed{}, err
	}
	if kind == workflow.Session {
		return ledger.Signed{Content: p.content, Session: sess.SignInNo}, nil
	}
	s, err := a.dsc(ctx, sess.UserID, sig)
	return ledger.Signed{Content: p.content, Signatures: []ledger.Signature{s}}, err
}

// dsc is the signature as a block holds it: the certificates from the signer up to the root, the fingerprint of
// the newest stored revocation list of the signer's issuer, and the signature. It is checked when the block is
// saved.
func (a *actions) dsc(ctx context.Context, userID string, sig signature) (ledger.Signature, error) {
	s := ledger.Signature{By: userID, Certs: []string{}, CRLs: []string{}, Sig: base64.StdEncoding.EncodeToString(sig.Signature)}
	chain := parseChain(sig.Chain)
	if len(chain) == 0 || len(sig.Signature) == 0 {
		return s, badSignature
	}
	// A token may hold the officer's certificate alone, so its path is found by verifying it up to a root.
	certs, issuer, err := auth.SignatureCerts(chain, a.cfg.Roots, a.now())
	switch {
	case auth.NoPathToRoot(err):
		return s, noIssuer
	case err != nil:
		return s, badSignature
	}
	s.Certs = certs
	hash, _, err := a.lists.NewestAt(ctx, issuer, a.now())
	switch {
	case errors.Is(err, auth.ErrNoRevocationList): // the check of the signature says so
	case err != nil:
		return s, err
	default:
		s.CRLs = append(s.CRLs, hex.EncodeToString(hash[:]))
	}
	return s, nil
}

// save writes the block or blocks with the package that holds the rules of the action.
func (a *actions) save(ctx context.Context, sess *auth.Session, ip string, first signedContent, list []ledger.Signed,
	draft *signedDraft, otherDrafts *int) ([]ledger.Block, error) {
	now, userID, guard := a.now(), sess.UserID, guardFor(a.cfg, a.lists, sess, ip)
	// The other actions are asked about by the guard that saves them.
	if first.Action == actionAssigned || first.Action == actionRegistered || first.Action == actionResubmitted {
		refs := make([]string, len(list))
		for i, s := range list {
			c, err := cases.ReadContent(s.Content)
			if err != nil {
				return nil, err
			}
			refs[i] = c.Case
		}
		if err := guard.NotHeld(ctx, refs...); err != nil {
			return nil, err
		}
	}
	switch first.Action {
	case actionAssigned:
		return guard.ApplyAll(ctx, list, now, used)
	case actionRegistered:
		b, err := guard.Register(ctx, list[0], now, used, a.endDraft(userID, first, draft, otherDrafts, now))
		return []ledger.Block{b}, err
	case actionResubmitted:
		b, err := guard.Apply(ctx, list[0], now, used, a.endDraft(userID, first, draft, otherDrafts, now))
		return []ledger.Block{b}, err
	}
	b, err := guard.Apply(ctx, list[0], now, used)
	return []ledger.Block{b}, err
}

// ---------- reveal ----------

func (a *actions) reveal(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f signature
	if !readJSON(w, r, maxBody, &f) {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	p, err := a.waiting(ctx, sess.UserID, r.PathValue("id"))
	if err == nil && p.Action != actionRevealed {
		err = notPrepared
	}
	var s ledger.Signed
	if err == nil {
		auditlog.About(ctx, p.Action, caseNumbers(p.Case)...)
		s, err = a.signed(ctx, sess, p, f)
	}
	if err == nil && a.cfg.LockKey.ID == "" {
		err = errors.New("no key for lock secrets is configured")
	}
	if err == nil {
		err = guardFor(a.cfg, a.lists, sess, address(r)).NotHeld(ctx, p.signedContent.Case)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	secret, b, err := guardFor(a.cfg, a.lists, sess, address(r)).RevealSecret(ctx, s, a.now(), a.cfg.LockKey, used)
	defer clear(secret)
	if errors.Is(err, workflow.ErrNotRevealed) {
		// The block is saved and stays; the cause names key IDs only.
		slog.Error("api: a reveal was recorded but the secret could not be shown", "block", b.N, "err", err)
		writeJSON(w, saved(b))
		return
	}
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, struct {
		savedBlock
		Secret []byte `json:"secret"`
	}{saved(b), secret})
}
