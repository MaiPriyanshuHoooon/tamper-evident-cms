package api

// Actions with two or three signers (SDS §3.3, FR-WF-09). The first officer prepares and signs; each of the
// others, in the order of the block, signs the same bytes in his or her own session; the last signature saves the
// block. Until then nothing is in the ledger. Being asked to sign gives no access to the case.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const actionSignatureRefused = "signature.refused" // audit action

// heldSigner is one signer as stored with the prepared action: the role is the one he or she had then.
type heldSigner struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

// namedSigner is one signer as the pages show him or her.
type namedSigner struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Signed bool   `json:"signed"`
}

func named(signers []heldSigner, signed int, names map[string]string) []namedSigner {
	out := make([]namedSigner, len(signers))
	for i, s := range signers {
		out[i] = namedSigner{UserID: s.UserID, Name: names[s.UserID], Role: s.Role, Signed: i < signed}
	}
	return out
}

// pendingAction is a prepared action that has not expired.
type pendingAction struct {
	id      string
	content []byte
	signedContent
	signers []heldSigner // none for an action of one signer
	sigs    []ledger.Signature
	expires time.Time
}

// waiting returns a prepared action that has not expired and waits for this user: his or her own, or one of
// several signers when it is his or her turn. Every other ID is refused like an unknown one.
func (a *actions) waiting(ctx context.Context, userID, id string) (pendingAction, error) {
	p := pendingAction{id: id}
	var owner string
	var signers []byte
	err := a.cfg.DB.QueryRowContext(ctx, `SELECT user_id, content, signers, expires_at FROM pending_actions
		WHERE id = $1 AND expires_at > $2`, id, a.now()).Scan(&owner, &p.content, &signers, &p.expires)
	if errors.Is(err, sql.ErrNoRows) {
		return p, notPrepared
	}
	if err == nil && signers != nil {
		err = json.Unmarshal(signers, &p.signers)
	}
	if err == nil {
		err = json.Unmarshal(p.content, &p.signedContent)
	}
	if err == nil && p.signers != nil {
		p.sigs, err = a.collected(ctx, id)
	}
	if err != nil {
		return p, fmt.Errorf("read the prepared action: %w", err)
	}
	due := owner
	if len(p.sigs) < len(p.signers) {
		due = p.signers[len(p.sigs)].UserID
	}
	if due != userID {
		return p, notPrepared
	}
	return p, nil
}

// collected returns the signatures given so far, in order.
func (a *actions) collected(ctx context.Context, id string) ([]ledger.Signature, error) {
	rows, err := a.cfg.DB.QueryContext(ctx, `SELECT signature FROM pending_signatures WHERE action_id = $1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ledger.Signature
	for rows.Next() {
		var raw []byte
		var s ledger.Signature
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// signersHold refuses the action unless every signer, those who have signed too, is still an active user with
// the role held when it was prepared.
func signersHold(ctx context.Context, tx *sql.Tx, signers []heldSigner) error {
	for _, s := range signers {
		role, _, err := users.ActiveCert(ctx, tx, s.UserID)
		if errors.Is(err, users.ErrNotActive) || (err == nil && string(role) != s.Role) {
			return signerChanged
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// verify checks a signature over content against the registered certificate of userID, as saving does. It is
// for a signature that is kept before its block is saved.
func (a *actions) verify(ctx context.Context, userID string, content []byte, s ledger.Signature) error {
	var cert [32]byte
	err := readTx(ctx, a.cfg.DB, func(tx *sql.Tx) (err error) {
		_, cert, err = users.ActiveCert(ctx, tx, userID)
		return err
	})
	if errors.Is(err, users.ErrNotActive) {
		return badSignature
	}
	if err != nil {
		return err
	}
	return auth.CheckSignature(ctx, a.lists, s, content, a.cfg.Roots, cert, a.now())
}

// cosigned adds the signature of the officer whose turn it is to those given before. The case and every signer
// are judged again first. The first officer must still have a part in the case; the others are named by the
// action and need none.
func (a *actions) cosigned(ctx context.Context, sess *auth.Session, p pendingAction, sig signature) (ledger.Signed, error) {
	var out ledger.Signed
	if err := guardFor(a.cfg, a.lists, sess, "").NotHeld(ctx, p.Case); err != nil {
		return out, err
	}
	as := sess
	var err error
	if len(p.sigs) == 0 { // only the first signer may act for another
		if as, err = a.cfg.of(ctx, sess, p.signedContent); err != nil {
			return out, err
		}
	}
	err = readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error {
		var blocks []ledger.Block
		var err error
		if len(p.sigs) == 0 {
			if err := workflow.CheckRole(p.Action, as.Role); err != nil {
				return err
			}
			blocks, err = ownCase(ctx, tx, as, p.Case)
		} else {
			blocks, err = ledger.CaseBlocks(ctx, tx, p.Case)
		}
		if err != nil {
			return err
		}
		ids, err := workflow.Check(ctx, tx, p.content, func(docs []cases.Document) error {
			return mayName(ctx, tx, p.signers[0].UserID, blocks, docs)
		})
		if err != nil {
			return err
		}
		if !slices.EqualFunc(p.signers, ids, func(s heldSigner, id string) bool { return s.UserID == id }) {
			return signerChanged
		}
		return signersHold(ctx, tx, p.signers)
	})
	if err != nil {
		return out, err
	}
	s, err := a.dsc(ctx, sess.UserID, sig)
	if err != nil {
		return out, err
	}
	if err := a.verify(ctx, sess.UserID, p.content, s); err != nil {
		return out, err
	}
	return ledger.Signed{Content: p.content, Signatures: append(slices.Clip(p.sigs), s)}, nil
}

// keepSignature stores the signature of the signer at position of a prepared action.
func (a *actions) keepSignature(ctx context.Context, id string, position int, s ledger.Signature) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	res, err := a.cfg.DB.ExecContext(ctx, `INSERT INTO pending_signatures (action_id, position, signature, signed_at)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, id, position, raw, a.now())
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" { // withdrawn a moment ago
		return notPrepared
	}
	if err != nil {
		return fmt.Errorf("keep the signature: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notPrepared // sent twice at once
	}
	return nil
}

// holdSignature keeps a signature that is not the last and answers who signs next. The block waits.
func (a *actions) holdSignature(ctx context.Context, w http.ResponseWriter, p pendingAction, s ledger.Signature) error {
	if err := a.keepSignature(ctx, p.id, len(p.sigs), s); err != nil {
		return err
	}
	var names map[string]string
	if err := readTx(ctx, a.cfg.DB, func(tx *sql.Tx) (err error) {
		_, names, _, err = people(ctx, tx)
		return err
	}); err != nil {
		return err
	}
	writeJSON(w, map[string]any{"blocks": []savedBlock{}, "waiting": map[string]any{
		"id": p.id, "expires_at": p.expires.UTC().Format(stamp), "signers": named(p.signers, len(p.sigs)+1, names)}})
	return nil
}

// ---------- the waiting list ----------

type waitingAction struct {
	ID        string        `json:"id"`
	Action    string        `json:"action"`
	CaseRef   string        `json:"case_ref"`
	Content   []byte        `json:"content"`
	StartedBy string        `json:"started_by"`
	ExpiresAt string        `json:"expires_at"`
	Signers   []namedSigner `json:"signers"`
}

// waitingList is what waits for the officer: actions he or she is due to sign, actions he or she started that
// others still have to sign, and the user changes his or her role may confirm. An action is listed once its
// first signature is given.
func (a *actions) waitingList(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ctx := r.Context()
	toSign, mine, changes := []waitingAction{}, []waitingAction{}, []userChangeRow{}
	// A Lab Manager also signs second the release of a hold and a new list of cancelled certificates.
	imports, releases, unknown := []waitingList{}, []waitingRelease{}, false
	if sess.Role == auth.LabManager {
		releases, unknown = a.releasesToSign(ctx)
	}
	err := readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error {
		_, names, _, err := people(ctx, tx)
		if err != nil {
			return err
		}
		err = rows(ctx, tx, func(r *sql.Rows) error {
			var item waitingAction
			var signers []byte
			var expires time.Time
			var signed int
			if err := r.Scan(&item.ID, &item.Content, &signers, &expires, &signed); err != nil {
				return err
			}
			var held []heldSigner
			var c signedContent
			if err := errors.Join(json.Unmarshal(signers, &held), json.Unmarshal(item.Content, &c)); err != nil {
				return err
			}
			if signed == 0 || signed >= len(held) {
				return nil
			}
			item.Action, item.CaseRef, item.StartedBy = c.Action, c.Case, names[held[0].UserID]
			item.ExpiresAt, item.Signers = expires.UTC().Format(stamp), named(held, signed, names)
			switch sess.UserID {
			case held[signed].UserID:
				toSign = append(toSign, item)
			case held[0].UserID:
				mine = append(mine, item)
			}
			return nil
		}, `SELECT p.id, p.content, p.signers, p.expires_at,
				(SELECT count(*) FROM pending_signatures s WHERE s.action_id = p.id)
			FROM pending_actions p
			WHERE p.signers @> jsonb_build_array(jsonb_build_object('user_id', $1::text)) AND p.expires_at > $2
			ORDER BY p.expires_at, p.id`, sess.UserID, a.now())
		if err != nil {
			return err
		}
		changes, err = changesToConfirm(ctx, tx, sess, names, a.now())
		if err == nil && sess.Role == auth.LabManager {
			imports, err = waitingImports(ctx, tx, a.now())
		}
		return err
	})
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, map[string]any{"to_sign": toSign, "mine": mine, "user_changes": changes,
		"lists": imports, "releases": releases, "releases_unknown": unknown})
}

type waitingRelease struct {
	Alert   int64  `json:"alert"`
	CaseRef string `json:"case_ref"` // "" is the whole ledger
}

// releasesToSign are the releases that the Auditor has signed, one for each alert. unknown is true when the Auditor
// server cannot be asked.
func (a *actions) releasesToSign(ctx context.Context) (out []waitingRelease, unknown bool) {
	out = []waitingRelease{}
	incidents, err := a.cfg.Auditor.Incidents(ctx)
	if err != nil {
		slog.Warn("api: the holds could not be asked", "err", err)
		return out, true
	}
	for _, i := range incidents {
		if len(i.Content) > 0 && !slices.ContainsFunc(out, func(r waitingRelease) bool { return r.Alert == i.Alert }) {
			out = append(out, waitingRelease{i.Alert, i.CaseRef})
		}
	}
	return out, false
}

// ---------- refuse and withdraw ----------

// refuseSigning drops an action of several signers: the officer whose turn it is refuses, or the first one
// withdraws. Nothing of it reaches the ledger; the audit log records who.
func (a *actions) refuseSigning(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ctx, id := context.WithoutCancel(r.Context()), r.PathValue("id")
	err := func() error {
		tx, err := a.cfg.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback() // no-op after Commit
		res, err := tx.ExecContext(ctx, `DELETE FROM pending_actions p WHERE p.id = $1 AND p.expires_at > $2
			AND p.signers IS NOT NULL
			AND $3 IN (p.signers -> 0 ->> 'user_id',
				p.signers -> (SELECT count(*)::int FROM pending_signatures s WHERE s.action_id = p.id) ->> 'user_id')`,
			id, a.now(), sess.UserID)
		if err != nil {
			return fmt.Errorf("drop the prepared action: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return notPrepared
		}
		if err := auditlog.Queue(ctx, tx, auditlog.Event{Time: a.now(), UserID: sess.UserID, Role: string(sess.Role),
			IP: address(r), Action: actionSignatureRefused, Target: id, Result: "ok"}); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		auditlog.Written(ctx)
		return nil
	}()
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, map[string]any{})
}
