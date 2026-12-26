package auditor

// The copy of the ledger from which records that a restored backup of the main server lacks are put back
// (NFR-AVL-01, G-04, G-05, ADR-043). This server only reads its own copy and signs what it gives out; it opens no
// connection to the main server.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/rowcheck"
)

// CopyOut writes the whole copy of the ledger into w, signed. It first checks its own copy (FR-AUD-11) and writes
// nothing when that fails.
func (a *Auditor) CopyOut(ctx context.Context, w io.Writer) (ledger.CopyStatement, error) {
	s := ledger.CopyStatement{Kind: ledger.CopyKind, Alg: ledger.Alg, Time: a.now().UTC().Format(time.RFC3339)}
	fail := func(err error) (ledger.CopyStatement, error) {
		return ledger.CopyStatement{}, fmt.Errorf("auditor: copy of the ledger: %w", err)
	}
	n, err := a.lastBlock(ctx)
	if err != nil {
		return fail(err)
	}
	if n == 0 {
		return fail(errors.New("this server holds no block"))
	}
	var lists int64
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*) FROM public.revocation_lists`).Scan(&lists); err != nil {
		return fail(err)
	}
	faults, signatures, err := a.checkCopy(ctx, n, lists)
	if err != nil {
		return fail(err)
	}
	// A later withdrawal of a DSC is no change of the copy (D-62).
	signatures = slices.DeleteFunc(signatures, func(d Difference) bool { return d.What == whatWithdrawn })
	if faults = append(faults, signatures...); len(faults) > 0 {
		rowcheck.Sort(faults)
		return fail(fmt.Errorf("the own copy of this server does not pass its check: block %d, %s %s. Nothing may be "+
			"put back from it; run a full check and treat it as an incident", faults[0].Block, faults[0].Field, faults[0].What))
	}

	if err := a.conn.QueryRowContext(ctx, `SELECT coalesce(max(main_no), 0) FROM public.audit_log`).Scan(&s.AuditNo); err != nil {
		return fail(err)
	}
	// The actions are those of package api when an officer's password or authenticator is stored.
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var v ledger.CopyAccount
		var at time.Time
		if err := rows.Scan(&v.No, &v.UserID, &at); err != nil {
			return err
		}
		v.Time = at.UTC().Format(time.RFC3339)
		s.Accounts = append(s.Accounts, v)
		return nil
	}, `SELECT main_no, user_id, time FROM public.audit_log
		WHERE main_no IS NOT NULL AND action IN ('account.setup', 'account.renew') AND result = 'ok' ORDER BY main_no, event_no`); err != nil {
		return fail(err)
	}

	out := json.NewEncoder(w)
	codes := make([][]byte, 0, n)
	named := map[string]bool{} // the lists that the blocks name
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var line ledger.CopyLine
		var caseRef sql.NullString
		var caseSeq sql.NullInt64
		var code, receipted, sig []byte
		var alg sql.NullString
		var at sql.NullTime
		var late sql.NullBool
		var i int64
		if err := rows.Scan(&i, &caseRef, &caseSeq, &code, &line.Block, &alg, &receipted, &at, &late, &sig); err != nil {
			return err
		}
		codes = append(codes, code)
		if alg.Valid {
			line.Receipt = &ledger.Receipt{N: i, Alg: alg.String, CaseRef: caseRef.String, CaseSeq: caseSeq.Int64,
				Time: at.Time.UTC(), Late: late.Bool, Sig: sig}
			copy(line.Receipt.Code[:], receipted)
		}
		if err := namedLists(line.Block, named); err != nil {
			return fmt.Errorf("block %d: %w", i, err)
		}
		return out.Encode(line)
	}, `SELECT b.n, b.case_ref, b.case_seq, b.code, b.envelope, r.alg, r.code, r.received_at, r.late, r.sig
		FROM public.blocks b LEFT JOIN public.receipts r ON r.n = b.n WHERE b.n BETWEEN 1 AND $1 ORDER BY b.n`, n); err != nil {
		return fail(err)
	}
	// Those of the named lists that this server holds. A list it does not hold comes from the main server's folder.
	if err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var sha, body []byte
		if err := rows.Scan(&sha, &body); err != nil {
			return err
		}
		if name := hex.EncodeToString(sha); named[name] {
			s.Lists = append(s.Lists, name)
			return out.Encode(ledger.CopyLine{List: body})
		}
		return nil
	}, `SELECT sha256, body FROM public.revocation_lists ORDER BY issued_on`); err != nil {
		return fail(err)
	}

	root := merkle.Root(codes)
	s.Blocks, s.Root = int64(len(codes)), hex.EncodeToString(root[:])
	signed, err := s.Bytes()
	if err != nil {
		return fail(err)
	}
	key, err := a.signer(ctx)
	if err != nil {
		return fail(err)
	}
	sig, err := key.sign(signed)
	if err != nil {
		return fail(fmt.Errorf("sign: %w", err))
	}
	if err := out.Encode(ledger.CopyLine{Statement: string(signed), Signature: sig}); err != nil {
		return fail(err)
	}
	return s, nil
}

// namedLists adds to named the lists of cancelled DSCs that the block names: those of its signatures, and the one
// that an import brought in.
func namedLists(envelope []byte, named map[string]bool) error {
	e, err := ledger.ParseEnvelope(envelope)
	if err != nil {
		return err
	}
	for _, s := range e.Signatures {
		for _, sha := range s.CRLs {
			named[sha] = true
		}
	}
	var c struct {
		Action string
		Data   json.RawMessage
	}
	if err := json.Unmarshal(e.Content, &c); err != nil {
		return err
	}
	if c.Action == "revocation.imported" {
		var list struct{ SHA256 string }
		if err := json.Unmarshal(c.Data, &list); err != nil {
			return err
		}
		named[list.SHA256] = true
	}
	return nil
}
