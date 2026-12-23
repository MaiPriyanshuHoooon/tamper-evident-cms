package api

// Case drafts (FR-CASE-01, D-35): what an IO has typed of a registration that is not signed yet. A draft is not
// evidence. A device lock secret goes in on its own, is encrypted at once and never comes back (FR-ITEM-05); when
// the case is registered it moves to item_secrets in the block's transaction and the draft is deleted.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
)

// draftsPerUser bounds the drafts of one IO.
const draftsPerUser = 200

type drafts struct{ cfg Config }

// draftForm is the form as the page sends it. Nothing in it is checked before the case is prepared.
type draftForm struct {
	CaseRef   string          `json:"case_ref"`
	Case      json.RawMessage `json:"case,omitempty"`
	Documents json.RawMessage `json:"documents,omitempty"`
	Items     json.RawMessage `json:"items,omitempty"`
}

func readDraft(w http.ResponseWriter, r *http.Request) (ref string, body []byte, ok bool) {
	var f draftForm
	if !readJSON(w, r, maxAction, &f) {
		return "", nil, false
	}
	// The database cannot hold a zero byte in text, and no reference has one.
	if !utf8NoNUL(f.CaseRef) {
		refuse(w, invalidData)
		return "", nil, false
	}
	body, err := json.Marshal(f)
	if err != nil {
		fail(w, "keep a draft", err)
		return "", nil, false
	}
	auditlog.About(r.Context(), "", caseNumbers(f.CaseRef)...)
	return f.CaseRef, body, true
}

func (d *drafts) create(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ref, body, ok := readDraft(w, r)
	if !ok {
		return
	}
	id, err := ledger.NewID()
	if err != nil {
		fail(w, "keep a draft", err)
		return
	}
	res, err := d.cfg.DB.ExecContext(r.Context(), `INSERT INTO drafts (id, io, case_ref, body, locks, updated_at)
		SELECT $1, $2, $3, $4, '{}', $5 WHERE (SELECT count(*) FROM drafts WHERE io = $2) < $6`,
		id, sess.UserID, ref, body, d.cfg.Now(), draftsPerUser)
	if err = changedOne(res, err, tooManyDrafts); err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

func (d *drafts) save(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	ref, body, ok := readDraft(w, r)
	if !ok {
		return
	}
	// A lock secret stays only while the draft lists an item of its mark that says a lock is held. An item that was
	// removed takes its secret with it, so a later item with the same mark never gets it (FR-ITEM-05).
	res, err := d.cfg.DB.ExecContext(r.Context(), `UPDATE drafts SET case_ref = $3, body = $4, updated_at = $5,
		locks = coalesce((SELECT jsonb_object_agg(key, value) FROM jsonb_each(locks) WHERE key = ANY($6::text[])), '{}')
		WHERE id = $1 AND io = $2`, r.PathValue("id"), sess.UserID, ref, body, d.cfg.Now(), lockedMarks(body))
	if err = changedOne(res, err, notFound); err != nil {
		refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// lockedMarks are the marks of the items of a draft body that say a lock is held. A body whose items cannot be
// read lists none.
func lockedMarks(body []byte) []string {
	var form struct {
		Items []struct {
			Mark     string `json:"mark"`
			LockHeld bool   `json:"lock_held"`
		} `json:"items"`
	}
	marks := []string{}
	if json.Unmarshal(body, &form) != nil {
		return marks
	}
	for _, it := range form.Items {
		if it.LockHeld && utf8NoNUL(it.Mark) {
			marks = append(marks, it.Mark)
		}
	}
	return marks
}

// list answers with the user's own drafts, the one saved last first.
func (d *drafts) list(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	out := []m{}
	err := readTx(r.Context(), d.cfg.DB, func(tx *sql.Tx) error {
		return rows(r.Context(), tx, func(r *sql.Rows) error {
			var id, ref string
			var saved time.Time
			if err := r.Scan(&id, &ref, &saved); err != nil {
				return err
			}
			out = append(out, m{"id": id, "case_ref": ref, "saved_at": saved.UTC().Format(stamp)})
			return nil
		}, `SELECT id, case_ref, updated_at FROM drafts WHERE io = $1 ORDER BY updated_at DESC, id`, sess.UserID)
	})
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, m{"drafts": out})
}

// read answers with one of the user's own drafts as it was saved, and the marks of the items whose lock secret is
// held. A secret, sealed or not, is never sent (FR-ITEM-05).
func (d *drafts) read(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id := r.PathValue("id")
	var body, locks []byte
	err := error(notFound)
	if utf8NoNUL(id) {
		err = d.cfg.DB.QueryRowContext(r.Context(), `SELECT body, locks FROM drafts WHERE id = $1 AND io = $2`,
			id, sess.UserID).Scan(&body, &locks)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = notFound
	}
	var out struct {
		ID string `json:"id"`
		draftForm
		Locked []string `json:"locked"`
	}
	var sealed map[string]json.RawMessage
	if err == nil {
		err = errors.Join(json.Unmarshal(body, &out.draftForm), json.Unmarshal(locks, &sealed))
	}
	if err != nil {
		refuse(w, err)
		return
	}
	out.ID, out.Locked = id, append([]string{}, slices.Sorted(maps.Keys(sealed))...)
	writeJSON(w, out)
}

// changedOne is nil when a statement changed a row, and otherwise what to answer.
func changedOne(res sql.Result, err error, none refusal) error {
	if err != nil {
		return fmt.Errorf("write a draft: %w", err)
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return none
	}
	return err
}

// sealedLock is one lock secret of a draft as it is stored.
type sealedLock struct {
	Kind       string `json:"kind"`
	KeyID      string `json:"key_id"`
	Nonce      []byte `json:"nonce"`
	Ciphertext []byte `json:"ciphertext"`
}

func (d *drafts) lock(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}
	if !readJSON(w, r, maxBody, &f) {
		return
	}
	if !slices.Contains([]string{"pin", "password", "pattern"}, f.Kind) || len(f.Value) == 0 || len(f.Value) > 256 {
		refuse(w, invalidData)
		return
	}
	id, mark := r.PathValue("id"), r.PathValue("mark")
	if err := d.seal(r.Context(), sess.UserID, id, mark, f.Kind, []byte(f.Value)); err != nil {
		refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// seal stores the secret, encrypted, for an item that the user's draft lists.
func (d *drafts) seal(ctx context.Context, userID, id, mark, kind string, secret []byte) error {
	defer clear(secret)
	var body []byte
	err := d.cfg.DB.QueryRowContext(ctx, `SELECT body FROM drafts WHERE id = $1 AND io = $2`, id, userID).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound
	}
	if err != nil {
		return fmt.Errorf("read a draft: %w", err)
	}
	var form struct {
		Items []struct {
			Mark string `json:"mark"`
		} `json:"items"`
	}
	// An error means the items are not a list of objects with a mark, so the mark is not in them.
	if json.Unmarshal(body, &form) != nil || mark == "" || !utf8NoNUL(mark) ||
		!slices.ContainsFunc(form.Items, func(i struct {
			Mark string `json:"mark"`
		}) bool {
			return i.Mark == mark
		}) {
		return notFound
	}
	if d.cfg.LockKey.ID == "" {
		return errors.New("no key for lock secrets is configured")
	}
	nonce, ct, err := secrets.SealDraft(d.cfg.LockKey, id, mark, secret)
	if err != nil {
		return err
	}
	stored, err := json.Marshal(sealedLock{kind, d.cfg.LockKey.ID, nonce, ct})
	if err != nil {
		return err
	}
	res, err := d.cfg.DB.ExecContext(ctx, `UPDATE drafts SET locks = jsonb_set(locks, ARRAY[$3], $4::jsonb), updated_at = $5
		WHERE id = $1 AND io = $2`, id, userID, mark, string(stored), d.cfg.Now())
	return changedOne(res, err, notFound)
}

// endDrafts runs in the transaction of a registration block of userID: it stores the lock secrets of that user's
// drafts of the case under this registration, the newest draft first, and deletes those drafts.
func (a *actions) endDrafts(userID string, c signedContent, now time.Time) ledger.CheckFunc {
	return func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		data, err := cases.ParseData(c.Data, now)
		if err != nil {
			return err
		}
		held := map[string]bool{}
		for _, it := range data.Items {
			held[it.Mark] = it.LockHeld
		}
		rows, err := tx.QueryContext(ctx, `DELETE FROM drafts WHERE io = $1 AND case_ref = $2
			RETURNING id, locks, updated_at`, userID, c.Case)
		if err != nil {
			return fmt.Errorf("end the drafts: %w", err)
		}
		defer rows.Close()
		type draft struct {
			id      string
			locks   map[string]sealedLock
			updated time.Time
		}
		var ended []draft
		for rows.Next() {
			var d draft
			var raw []byte
			if err := rows.Scan(&d.id, &raw, &d.updated); err != nil {
				return fmt.Errorf("end the drafts: %w", err)
			}
			if err := json.Unmarshal(raw, &d.locks); err != nil {
				return fmt.Errorf("end the drafts: %w", err)
			}
			ended = append(ended, d)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("end the drafts: %w", err)
		}
		slices.SortFunc(ended, func(x, y draft) int { return y.updated.Compare(x.updated) })
		for _, d := range ended {
			for mark, l := range d.locks {
				if !held[mark] {
					continue
				}
				secret, err := secrets.OpenDraft(a.cfg.LockKey, d.id, mark, l.Nonce, l.Ciphertext)
				if err != nil {
					return err
				}
				err = secrets.SealNew(ctx, tx, a.cfg.LockKey, c.Case, mark, next.N, secret)
				clear(secret)
				if err != nil {
					return err
				}
				delete(held, mark) // one secret for each item
			}
		}
		return nil
	}
}
