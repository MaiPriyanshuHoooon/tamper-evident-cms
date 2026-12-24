package api

// Changes of users after installation (SDS 10.3, FR-ADM-04): a proposal and its confirmation are two blocks,
// each with one signature, by two officers. The rules are those of package users; the confirmation holds the
// name, role, certificate fingerprint and state of the account, so that the officer sees what he or she signs
// (D-46, D-49).

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	actionUserProposed  = "user.proposed"
	actionUserConfirmed = "user.confirmed"
	actionActing        = "acting.proposed"
	actionUserChange    = "user.change" // audit action
)

type userChangeForm struct {
	Action string `json:"action"`
	Record *struct {
		UserID string   `json:"user_id"`
		Name   string   `json:"name"`
		Role   string   `json:"role"`
		Chain  [][]byte `json:"chain"`
		Active *bool    `json:"active"`
	} `json:"record"`
	// Reset proposes a new password or authenticator for a user: the record itself stays as it is.
	Reset *struct {
		UserID string `json:"user_id"`
		What   string `json:"what"`
		Reason string `json:"reason"`
	} `json:"reset"`
	Proposal string `json:"proposal"`
	Acting   *struct {
		UserID string `json:"user_id"`
		For    string `json:"for"`
		From   string `json:"from"` // dates in IST; to is the last day
		To     string `json:"to"`
	} `json:"acting"`
	Ends string `json:"ends"`
}

// noCaseBlocks returns the blocks of no case, which hold the user changes.
//
// limit: every one is read. They are few beside the case blocks until audit batches grow.
func noCaseBlocks(ctx context.Context, tx *sql.Tx) (out []ledger.Block, err error) {
	err = rows(ctx, tx, func(r *sql.Rows) error {
		var b ledger.Block
		if err := r.Scan(&b.N, &b.Envelope); err != nil {
			return err
		}
		out = append(out, b)
		return nil
	}, `SELECT n, envelope FROM ledger_blocks WHERE case_ref IS NULL ORDER BY n`)
	return out, err
}

type userChangeRow struct {
	Proposal   string `json:"proposal"`
	UserID     string `json:"user_id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Cert       string `json:"cert_sha256"`
	Active     bool   `json:"active"`
	ProposedBy string `json:"proposed_by"`
	Reset      string `json:"reset,omitempty"` // a reset of sign-in: what, and why
	Reason     string `json:"reason,omitempty"`
	// Acting is set for an appointment: the fields above are then those of the acting officer.
	Acting *actingRow `json:"acting,omitempty"`
}

// changesToConfirm lists the proposals that wait and that the officer may confirm.
func changesToConfirm(ctx context.Context, tx *sql.Tx, sess *auth.Session, names map[string]string, now time.Time) ([]userChangeRow, error) {
	out := []userChangeRow{}
	blocks, err := noCaseBlocks(ctx, tx)
	if err != nil {
		return nil, err
	}
	pending, err := users.Pending(blocks)
	if err != nil {
		return nil, err
	}
	for _, p := range pending {
		if p.Confirmer != sess.Role || p.Proposer == sess.UserID || p.Acting != nil && !now.Before(p.Acting.Until) {
			continue
		}
		u := p.Record
		row := userChangeRow{Proposal: p.ID, UserID: u.UserID, Name: u.Name, Role: string(u.Role),
			Cert: hex.EncodeToString(u.CertSHA256[:]), Active: u.Active, ProposedBy: names[p.Proposer],
			Reset: u.Reset, Reason: u.Reason}
		if p.Acting != nil {
			acting := rowOfAppointment(*p.Acting, names)
			acting.Ends = p.Ends != ""
			row.Acting = &acting
		}
		out = append(out, row)
	}
	return out, nil
}

// changeData is the data to sign for the form.
func (a *actions) changeData(ctx context.Context, tx *sql.Tx, f userChangeForm) (map[string]any, error) {
	blocks, err := noCaseBlocks(ctx, tx)
	if err != nil {
		return nil, err
	}
	if (f.Acting != nil || f.Ends != "") && f.Action != actionActing {
		return nil, invalidData
	}
	if f.Reset != nil && (f.Action != actionUserProposed || f.Record != nil || f.Proposal != "") {
		return nil, invalidData
	}
	switch {
	case f.Reset != nil:
		all, err := users.Project(blocks)
		if err != nil {
			return nil, err
		}
		for _, u := range all {
			if u.UserID == f.Reset.UserID {
				return map[string]any{"user_id": u.UserID, "name": u.Name, "role": string(u.Role),
					"cert_sha256": hex.EncodeToString(u.CertSHA256[:]), "active": u.Active,
					"reset": f.Reset.What, "reason": f.Reset.Reason}, nil
			}
		}
		return nil, userRules
	case f.Action == actionActing && f.Record == nil && f.Proposal == "" && (f.Acting == nil) != (f.Ends == ""):
		if f.Ends != "" {
			return map[string]any{"ends": f.Ends}, nil
		}
		from, err := time.ParseInLocation(time.DateOnly, f.Acting.From, ist)
		last, lastErr := time.ParseInLocation(time.DateOnly, f.Acting.To, ist)
		if err != nil || lastErr != nil {
			return nil, invalidData
		}
		all, err := users.Project(blocks)
		if err != nil {
			return nil, err
		}
		a := users.Appointment{UserID: f.Acting.UserID, For: f.Acting.For, From: from, Until: last.AddDate(0, 0, 1)}
		for _, u := range all {
			if u.UserID == a.For {
				a.Role = u.Role // "" for a person who is not there, which the rules refuse
			}
		}
		return a.Data(), nil
	case f.Action == actionUserConfirmed && f.Record == nil && f.Proposal != "":
		pending, err := users.Pending(blocks)
		if err != nil {
			return nil, err
		}
		for _, p := range pending {
			if p.ID == f.Proposal && p.Acting != nil {
				data := p.Data()
				data["proposal"] = p.ID
				return data, nil
			}
			if p.ID == f.Proposal {
				return confirmation(p.ID, p.Record), nil
			}
		}
		return map[string]any{"proposal": f.Proposal}, nil // the rules say why it cannot be confirmed
	case f.Action == actionUserProposed && f.Record != nil && f.Record.Active != nil && f.Proposal == "":
		var cert [32]byte
		if len(f.Record.Chain) > 0 {
			chain := parseChain(f.Record.Chain)
			if len(chain) > 0 {
				cert = sha256.Sum256(chain[0].Raw)
			}
			// The server holds the roots only: a file with the officer's certificate alone usually leads nowhere.
			if auth.NoPathToRoot(auth.CheckCertificate(chain, a.cfg.Roots, cert, a.now())) {
				return nil, fileNoIssuer
			}
			_, err := (&auth.RevocationLists{DB: a.cfg.DB}).In(tx).CurrentList(ctx, chain, a.cfg.Roots, cert, a.now())
			if errors.Is(err, auth.ErrSignInRefused) {
				return nil, userRules
			}
			if err != nil {
				return nil, err
			}
		} else { // the registered certificate stays
			all, err := users.Project(blocks)
			if err != nil {
				return nil, err
			}
			found := false
			for _, u := range all {
				if u.UserID == f.Record.UserID {
					cert, found = u.CertSHA256, true
				}
			}
			if !found {
				return nil, userRules
			}
		}
		return map[string]any{"user_id": f.Record.UserID, "name": f.Record.Name, "role": f.Record.Role,
			"cert_sha256": hex.EncodeToString(cert[:]), "active": *f.Record.Active}, nil
	}
	return nil, invalidData
}

func (a *actions) prepareUserChange(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f userChangeForm
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	ctx := r.Context()
	if f.Action == actionUserProposed || f.Action == actionUserConfirmed || f.Action == actionActing {
		auditlog.About(ctx, f.Action)
	}
	id, err := ledger.NewID()
	var content []byte
	if err == nil {
		err = readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error {
			data, err := a.changeData(ctx, tx, f)
			if err != nil {
				return err
			}
			content, err = ledger.Content{Action: f.Action, Actor: sess.UserID, Role: string(sess.Role),
				Data: data, ID: id, Time: a.now()}.Bytes()
			if err != nil {
				return invalidData
			}
			return users.Check(ctx, tx, content)
		})
	}
	if err == nil {
		err = a.userChangeAllowed(ctx, sess, address(r), content)
	}
	if err == nil {
		err = a.keep(ctx, sess.UserID, id, content, nil)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, map[string]any{"id": id, "content": content})
}

func (a *actions) commitUserChange(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		ID string `json:"id"`
		signature
	}
	if !readJSON(w, r, maxAction, &f) {
		return
	}
	// Saving goes on if the page is left: the officer has signed.
	ctx := context.WithoutCancel(r.Context())
	block, err := a.saveUserChange(ctx, sess, f.ID, f.signature)
	if err != nil {
		reason := ""
		switch {
		case errors.Is(err, users.ErrRefused):
			reason = "rules"
		case errors.Is(err, auth.ErrSigner) || errors.Is(err, badSignature):
			reason = "signature"
		}
		if reason != "" {
			if qerr := auditlog.Queue(ctx, a.cfg.DB, auditlog.Event{Time: a.now(), UserID: sess.UserID, Role: string(sess.Role),
				IP: address(r), Action: actionUserChange, Target: f.ID, Result: "refused:" + reason}); qerr != nil {
				fail(w, "record a refused user change", qerr)
				return
			}
		}
		refuse(w, err)
		return
	}
	writeJSON(w, saved(block))
}

// userChangeAllowed refuses a change of users while the whole ledger is held, except a new certificate of the
// Lab Manager or the Auditor (SDS §3.6 check 7).
func (a *actions) userChangeAllowed(ctx context.Context, sess *auth.Session, ip string, content []byte) error {
	holds, err := guardFor(a.cfg, a.lists, sess, ip).Holds(ctx, "")
	if err != nil || !holds.Whole() {
		return err
	}
	var replaces bool
	if err := readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error {
		blocks, err := noCaseBlocks(ctx, tx)
		if err != nil {
			return err
		}
		replaces, err = users.ReplacesOversightCert(blocks, content)
		return err
	}); err != nil {
		return err
	}
	if replaces {
		return nil
	}
	return holds.Refuse()
}

// saveUserChange judges the signature first and then the rules, so that each refusal names its own cause.
func (a *actions) saveUserChange(ctx context.Context, sess *auth.Session, id string, sig signature) (ledger.Block, error) {
	var none ledger.Block
	p, err := a.waiting(ctx, sess.UserID, id)
	if err != nil {
		return none, err
	}
	if p.Action != actionUserProposed && p.Action != actionUserConfirmed && p.Action != actionActing {
		return none, notPrepared
	}
	auditlog.About(ctx, p.Action)
	s, err := a.dsc(ctx, sess.UserID, sig)
	if err != nil {
		return none, err
	}
	if err := a.verify(ctx, sess.UserID, p.content, s); err != nil {
		return none, err
	}
	if err := readTx(ctx, a.cfg.DB, func(tx *sql.Tx) error { return users.Check(ctx, tx, p.content) }); err != nil {
		return none, err
	}
	if err := a.userChangeAllowed(ctx, sess, "", p.content); err != nil {
		return none, err
	}
	return users.Save(ctx, a.cfg.DB, ledger.Signed{Content: p.content, Signatures: []ledger.Signature{s}},
		a.now(), a.cfg.Roots, a.lists, used)
}
