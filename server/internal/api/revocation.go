package api

// A new list of cancelled certificates is brought in from removable media by two persons (FR-SIG-03, ADR-033):
// the Super Admin brings it and signs, a Lab Manager signs the same bytes. The second signature saves one block
// of no case and stores the list in the same transaction. Neither server fetches a list from anywhere.

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	actionImported = "revocation.imported"
	// maxListForm is the largest request that brings a list: it and its authority's certificates in base64.
	maxListForm = auth.MaxList/3*4 + 1<<20
)

// Those who see the lists, and are warned of an old one. None of this is case data.
var listReaders = []auth.Role{auth.SuperAdmin, auth.LabManager, auth.Auditor}

func (a *actions) listRoutes() []Route {
	return []Route{
		{Method: "GET", Path: "/api/revocation-lists", Quiet: true, Roles: listReaders, Handle: a.revocationLists},
		{Method: "POST", Path: "/api/revocation-lists/prepare", Roles: []auth.Role{auth.SuperAdmin}, Handle: a.prepareList},
		{Method: "POST", Path: "/api/revocation-lists/commit", Roles: []auth.Role{auth.SuperAdmin, auth.LabManager},
			Handle: a.commitList},
	}
}

type shownList struct {
	Issuer     string `json:"issuer"`
	Number     string `json:"number"`
	ThisUpdate string `json:"this_update"`
	NextUpdate string `json:"next_update"`
	SHA256     string `json:"sha256"`
}

type waitingList struct {
	ID        string `json:"id"`
	Content   []byte `json:"content"`
	StartedBy string `json:"started_by"`
	ExpiresAt string `json:"expires_at"`
}

// listData is what both officers sign about the list. A list need not have a number.
func listData(list []byte, crl *x509.RevocationList) map[string]any {
	sum := sha256.Sum256(list)
	data := map[string]any{"alg": ledger.Alg, "sha256": hex.EncodeToString(sum[:]), "issuer": crl.Issuer.String(),
		"this_update": crl.ThisUpdate.UTC().Format(stamp), "next_update": crl.NextUpdate.UTC().Format(stamp)}
	if crl.Number != nil {
		data["number"] = crl.Number.String()
	}
	return data
}

// revocationLists gives the newest list of each issuer, and the imports that wait for the second signature.
func (a *actions) revocationLists(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	ctx := r.Context()
	held, err := a.lists.Latest(ctx)
	if err != nil {
		fail(w, "read the revocation lists", err)
		return
	}
	shown, waiting := []shownList{}, []waitingList{}
	for _, l := range held {
		number := ""
		if l.CRL.Number != nil {
			number = l.CRL.Number.String()
		}
		shown = append(shown, shownList{l.CRL.Issuer.String() + auth.KindWords(l.CRL), number, l.CRL.ThisUpdate.UTC().Format(stamp),
			l.CRL.NextUpdate.UTC().Format(stamp), hex.EncodeToString(l.SHA256[:])})
	}
	err = readTx(ctx, a.cfg.DB, func(tx *sql.Tx) (err error) {
		waiting, err = waitingImports(ctx, tx, a.now())
		return err
	})
	if err != nil {
		fail(w, "read the waiting imports", err)
		return
	}
	writeJSON(w, map[string]any{"lists": shown, "waiting": waiting})
}

// waitingImports are the imports that the Super Admin has signed and a Lab Manager has not.
func waitingImports(ctx context.Context, tx *sql.Tx, now time.Time) ([]waitingList, error) {
	waiting := []waitingList{}
	err := rows(ctx, tx, func(r *sql.Rows) error {
		var item waitingList
		var expires time.Time
		if err := r.Scan(&item.ID, &item.Content, &item.StartedBy, &expires); err != nil {
			return err
		}
		item.ExpiresAt = expires.UTC().Format(stamp)
		waiting = append(waiting, item)
		return nil
	}, `SELECT p.id, p.content, u.name, p.expires_at FROM pending_actions p
		JOIN pending_lists l ON l.action_id = p.id
		JOIN users u ON u.user_id = p.user_id
		JOIN pending_signatures s ON s.action_id = p.id AND s.position = 0
		WHERE p.expires_at > $1 ORDER BY p.expires_at, p.id`, now)
	return waiting, err
}

// prepareList judges the list and keeps it with the bytes that both officers sign.
func (a *actions) prepareList(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		List   []byte `json:"list"`
		Issuer []byte `json:"issuer"`
	}
	if !readJSON(w, r, maxListForm, &f) {
		return
	}
	ctx := r.Context()
	auditlog.About(ctx, actionImported)
	id, content, err := a.importContent(ctx, sess, address(r), f.List, f.Issuer)
	if err == nil {
		err = a.keepList(ctx, sess.UserID, id, content, f.List, f.Issuer)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, map[string]any{"id": id, "content": content})
}

func (a *actions) importContent(ctx context.Context, sess *auth.Session, ip string, list, issuer []byte) (string, []byte, error) {
	crl, err := auth.JudgeList(ctx, a.lists, list, issuer, a.cfg.Roots, a.now())
	if err != nil {
		return "", nil, err
	}
	if err := a.noWholeHold(ctx, sess, ip); err != nil {
		return "", nil, err
	}
	id, err := ledger.NewID()
	if err != nil {
		return "", nil, err
	}
	content, err := ledger.Content{Action: actionImported, Actor: sess.UserID, Role: string(sess.Role),
		Data: listData(list, crl), ID: id, Time: a.now()}.Bytes()
	if err != nil {
		return "", nil, invalidData
	}
	return id, content, readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error { return users.Check(ctx, tx, content) })
}

// noWholeHold refuses the import while the whole ledger is held: the Auditor gives it no receipt then.
func (a *actions) noWholeHold(ctx context.Context, sess *auth.Session, ip string) error {
	holds, err := guardFor(a.cfg, a.lists, sess, ip).Holds(ctx, "")
	if err == nil && holds.Whole() {
		err = holds.Refuse()
	}
	return err
}

// keepList stores a prepared import. The officer's earlier ones that nobody has signed are dropped first, so
// that large lists do not pile up.
func (a *actions) keepList(ctx context.Context, userID, id string, content, list, issuer []byte) error {
	if _, err := a.cfg.DB.ExecContext(ctx, `DELETE FROM pending_actions p WHERE p.user_id = $1
		AND EXISTS (SELECT 1 FROM pending_lists l WHERE l.action_id = p.id)
		AND NOT EXISTS (SELECT 1 FROM pending_signatures s WHERE s.action_id = p.id)`, userID); err != nil {
		return fmt.Errorf("remove unsigned imports: %w", err)
	}
	if err := a.keep(ctx, userID, id, content, nil); err != nil {
		return err
	}
	if _, err := a.cfg.DB.ExecContext(ctx, `INSERT INTO pending_lists (action_id, list, issuer) VALUES ($1, $2, $3)`,
		id, list, issuer); err != nil {
		return fmt.Errorf("keep the list: %w", err)
	}
	return nil
}

// commitList takes the Super Admin's signature, which is kept, and then a Lab Manager's, which saves.
func (a *actions) commitList(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		ID string `json:"id"`
		signature
	}
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	// Saving goes on if the page is left: the officer has signed.
	ctx := context.WithoutCancel(r.Context())
	auditlog.About(ctx, actionImported)
	block, err := a.signList(ctx, sess, address(r), f.ID, f.signature)
	switch {
	case err != nil:
		refuse(w, err)
	case block == nil:
		writeJSON(w, map[string]any{"waiting": true})
	default:
		writeJSON(w, saved(*block))
	}
}

// signList returns no block when the signature is the first of the two.
func (a *actions) signList(ctx context.Context, sess *auth.Session, ip, id string, sig signature) (*ledger.Block, error) {
	var owner string
	var content, list, issuer []byte
	err := a.cfg.DB.QueryRowContext(ctx, `SELECT p.user_id, p.content, l.list, l.issuer FROM pending_actions p
		JOIN pending_lists l ON l.action_id = p.id WHERE p.id = $1 AND p.expires_at > $2`, id, a.now()).
		Scan(&owner, &content, &list, &issuer)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notPrepared
	}
	if err != nil {
		return nil, fmt.Errorf("read the prepared import: %w", err)
	}
	sigs, err := a.collected(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the signatures: %w", err)
	}
	first := len(sigs) == 0
	if !first && sess.Role == auth.SuperAdmin {
		return nil, needsManager
	}
	if first && (sess.UserID != owner || sess.Role != auth.SuperAdmin) || !first && sess.Role != auth.LabManager {
		return nil, notPrepared
	}
	// A newer list may have come in since this one was prepared.
	crl, err := auth.JudgeList(ctx, a.lists, list, issuer, a.cfg.Roots, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.noWholeHold(ctx, sess, ip); err != nil {
		return nil, err
	}
	s, err := a.dsc(ctx, sess.UserID, sig)
	if err != nil {
		return nil, err
	}
	var cert [32]byte
	err = readTx(ctx, a.cfg.DB, func(tx *sql.Tx) (err error) {
		_, cert, err = users.ActiveCert(ctx, tx, sess.UserID)
		return err
	})
	if errors.Is(err, users.ErrNotActive) {
		return nil, badSignature
	}
	if err != nil {
		return nil, err
	}
	if err := auth.CheckImportSignature(ctx, a.lists, crl, s, content, a.cfg.Roots, cert, a.now()); err != nil {
		return nil, err
	}
	if first {
		return nil, a.keepSignature(ctx, id, 0, s)
	}
	b, err := users.SaveImport(ctx, a.cfg.DB, ledger.Signed{Content: content, Signatures: append(slices.Clip(sigs), s)},
		a.now(), a.cfg.Roots, a.lists, list, issuer, used)
	if err != nil {
		return nil, err
	}
	return &b, nil
}
