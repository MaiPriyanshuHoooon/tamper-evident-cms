// Package feed is the main server's side of the Auditor link: it sends every saved
// block to the Auditor server and keeps the signed receipt (SDS §3.3 step 7), asks
// for the signed count of a case (SDS §5.1) and raises the alert for a block that
// waits too long (FR-AUD-06). It holds only the Auditor's public key.
package feed

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/pin"
)

const (
	timeout    = 30 * time.Second // one block and its receipt
	askTimeout = 5 * time.Second  // a question about a case: an officer waits for it
	maxAnswer  = 64 << 10         // a receipt is a few hundred bytes
	maxHolds   = 4 << 20          // the hold blocks of every open incident
)

// ErrNoAnswer is in the error of a question that the Auditor did not answer: it
// could not be reached, or it said that it cannot answer now (a 5xx status, as
// while it starts again). Any other error means that an answer came and is not
// the Auditor's signed answer to this question.
var ErrNoAnswer = errors.New("feed: the Auditor did not answer")

// ErrRefused is in the error when the Auditor answered that it will not store a
// block (409). That is not a fault of the line: it needs a person.
var ErrRefused = errors.New("feed: the Auditor refuses the block")

// refusal is a refused block. next is the number that the Auditor waits for, 0 when the block is not ahead of its
// copy. Only the Auditor can say it (TLS with its pinned certificate), and a wrong number can only make this
// server send blocks again, which changes nothing on an Auditor that has them.
type refusal struct {
	next   int64
	answer []byte
}

func (r *refusal) Error() string { return fmt.Sprintf("%v: %.300q", ErrRefused, r.answer) }
func (r *refusal) Unwrap() error { return ErrRefused }

// ErrHeld is in the error when the Auditor keeps a block without a receipt because
// its case, or the whole ledger, is on hold (423). The blocks behind it are sent.
var ErrHeld = errors.New("feed: the Auditor gives no receipt for now: a hold, or a change of its key that waits to be signed")

// ClientTLS is the main server's TLS set-up towards the Auditor: TLS 1.3, its
// own certificate, and no server but the Auditor's certificate, named by its SHA-256.
func ClientTLS(cert tls.Certificate, auditorFingerprint [32]byte) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		// This switches off the authority and host name checks only. In their place
		// VerifyConnection accepts one certificate, on every connection including
		// resumed ones. No session cache is set, so none is resumed.
		InsecureSkipVerify: true,
		VerifyConnection:   pin.Verify(auditorFingerprint),
	}
}

// Sender sends blocks to one Auditor.
type Sender struct {
	conn       *sql.DB
	base       *url.URL
	client     *http.Client
	auditorKey *ecdsa.PublicKey
	now        func() time.Time
	// have is the newest block that the Auditor is known to hold, and with it every block before it: it takes
	// blocks only in order. It is lowered when the Auditor says that it has lost blocks.
	have atomic.Int64
	// judged is the block up to which AlertWaiting needs no second look.
	judged atomic.Int64
	clock  atomic.Pointer[clockCheck] // the last answered CheckClock
}

// New returns a Sender. url is the Auditor's https address, tlsCfg comes from
// ClientTLS, auditorKey is the Auditor's public key and now is this server's
// clock, which is sent with each block (SDS §3.6).
func New(conn *sql.DB, address string, tlsCfg *tls.Config, auditorKey *ecdsa.PublicKey, now func() time.Time) (*Sender, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("feed: Auditor address: %w", err)
	}
	if u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("feed: the Auditor address must be https://host:port")
	}
	if tlsCfg == nil || auditorKey == nil {
		return nil, errors.New("feed: the TLS set-up and the Auditor's public key are required")
	}
	return &Sender{
		conn:       conn,
		base:       u,
		auditorKey: auditorKey,
		now:        now,
		client: &http.Client{
			Timeout: timeout,
			// No Proxy: a proxy named in the environment must not see the blocks.
			Transport: &http.Transport{TLSClientConfig: tlsCfg},
			// A block goes to the installed address and nowhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Send sends every block that has no receipt, in order of n, and returns how
// many receipts it stored. It stops at the first failure; the next call starts
// there again. Two Senders may run at once: the Auditor gives each the same
// receipt and one of them stores it. No database lock or transaction is held
// while the network is used.
//
// A row in receipts is not proof that the Auditor has the block. When the
// Auditor refuses a later block and names an earlier number, everything from that
// number is sent again: after a restore it has lost blocks that have receipts
// here. For the newest block, when nothing else waits, the row is checked with
// the Auditor's key, and a block whose row is not the Auditor's receipt is sent.
//
// limit: the first look for an unreceipted block reads past all receipted ones.
// If that becomes slow, start from a stored mark.
func (s *Sender) Send(ctx context.Context) (int, error) {
	stored := 0
	var held []int64 // blocks left without a receipt because of a hold
	var heldErr error
	tried := int64(0) // the block for which earlier ones were sent again, once
	after := 0        // receipts stored after the first of them: one may be the release
	for last := int64(0); ; {
		var n int64
		err := s.conn.QueryRowContext(ctx,
			`SELECT n FROM ledger_blocks b
			 WHERE n > $1 AND NOT EXISTS (SELECT 1 FROM receipts r WHERE r.n = b.n)
			 ORDER BY n LIMIT 1`, last).Scan(&n)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return stored, fmt.Errorf("feed: read the next block: %w", err)
		}
		new, err := s.deliver(ctx, n)
		if errors.Is(err, ErrHeld) {
			held, heldErr, last = append(held, n), err, n
			continue
		}
		if errors.Is(err, ErrRefused) && n != tried {
			// The Auditor may lack earlier blocks, whatever the rows in receipts say.
			sent, again, againErr := s.sendFrom(ctx, err, n)
			stored += again
			if againErr != nil {
				return stored, againErr
			}
			if sent > 0 {
				tried = n
				continue
			}
		}
		if err != nil {
			return stored, err
		}
		stored += new
		if heldErr != nil {
			after += new
		}
		last = n
	}
	// A release that was sent just now frees the blocks before it.
	if after > 0 {
		heldErr = nil
		for _, n := range held {
			new, err := s.deliver(ctx, n)
			if errors.Is(err, ErrHeld) {
				heldErr = err
				continue
			}
			if err != nil {
				return stored, err
			}
			stored += new
		}
	}
	var newest int64
	if err := s.conn.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM ledger_blocks`).Scan(&newest); err != nil {
		return stored, fmt.Errorf("feed: read the newest block: %w", err)
	}
	_, new, err := s.resend(ctx, newest)
	return stored + new, errors.Join(heldErr, err)
}

// CatchUp sends the newest receipted block again, so that an Auditor that was restored from a backup says what it
// lacks also when no new block waits, and then sends that. An Auditor that has the block answers with the receipt
// it gave, and nothing changes.
func (s *Sender) CatchUp(ctx context.Context) error {
	var n int64
	if err := s.conn.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM receipts`).Scan(&n); err != nil {
		return fmt.Errorf("feed: read the newest receipt: %w", err)
	}
	if n == 0 {
		return nil
	}
	_, err := s.deliver(ctx, n)
	if errors.Is(err, ErrRefused) {
		sent, _, againErr := s.sendFrom(ctx, err, n)
		if againErr != nil {
			return againErr
		}
		if sent > 0 {
			_, err = s.deliver(ctx, n)
		}
	}
	if errors.Is(err, ErrHeld) { // the Auditor has it
		return nil
	}
	return err
}

// sendFrom sends, when refused names a number that the Auditor waits for below n, the blocks from there to n-1
// again. It returns how many it sent and how many receipts it stored.
func (s *Sender) sendFrom(ctx context.Context, refused error, n int64) (sent, stored int, err error) {
	var r *refusal
	if !errors.As(refused, &r) || r.next < 1 || r.next >= n {
		return 0, 0, nil
	}
	for old := s.have.Load(); old >= r.next && !s.have.CompareAndSwap(old, r.next-1); old = s.have.Load() {
	}
	for i := r.next; i < n; i++ {
		new, err := s.deliver(ctx, i)
		if err != nil && !errors.Is(err, ErrHeld) { // a held block is stored there; Send reports the hold
			return sent, stored, err
		}
		sent, stored = sent+1, stored+new
	}
	return sent, stored, nil
}

// heldFor is the receipt of block number b.N stored here that carries the Auditor's signature, or nil. It goes with
// the block even when the block no longer matches it: that is what lets a restored Auditor refuse a block that was
// changed here.
func (s *Sender) heldFor(ctx context.Context, b ledger.Block) (*ledger.Receipt, error) {
	r := ledger.Receipt{N: b.N, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq}
	var code []byte
	err := s.conn.QueryRowContext(ctx, `SELECT alg, code, received_at, sig, late FROM receipts WHERE n = $1`, b.N).
		Scan(&r.Alg, &code, &r.Time, &r.Sig, &r.Late)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("feed: read receipt %d: %w", b.N, err)
	}
	copy(r.Code[:], code)
	r.Time = r.Time.UTC()
	keys, err := s.Keys(ctx)
	if err != nil {
		return nil, err
	}
	if len(code) != len(r.Code) || r.Verify(keys.At(b.N)) != nil {
		slog.Error("feed: a stored receipt is not the Auditor's; the block is sent again", "block", b.N)
		return nil, nil
	}
	return &r, nil
}

// deliver sends block n and keeps its receipt. It returns 1 when the receipt was stored now.
func (s *Sender) deliver(ctx context.Context, n int64) (int, error) {
	b := ledger.Block{N: n}
	var caseRef sql.NullString
	var caseSeq sql.NullInt64
	var code []byte
	err := s.conn.QueryRowContext(ctx, `SELECT case_ref, case_seq, code, envelope FROM ledger_blocks WHERE n = $1`, n).
		Scan(&caseRef, &caseSeq, &code, &b.Envelope)
	if err != nil {
		return 0, fmt.Errorf("feed: read block %d: %w", n, err)
	}
	b.CaseRef, b.CaseSeq = caseRef.String, caseSeq.Int64
	copy(b.Code[:], code)
	held, err := s.heldFor(ctx, b)
	if err != nil {
		return 0, err
	}
	r, err := s.post(ctx, b, held)
	if err != nil {
		return 0, fmt.Errorf("feed: block %d: %w", n, err)
	}
	// A row that is already there was stored by another Sender, or is not a receipt at all.
	res, err := s.conn.ExecContext(ctx,
		`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (n) DO NOTHING`,
		r.N, r.Alg, r.Code[:], r.Time, r.Sig, r.Late)
	if err != nil {
		return 0, fmt.Errorf("feed: store receipt %d: %w", n, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("feed: store receipt %d: %w", n, err)
	}
	s.holds(n)
	return int(rows), nil
}

func (s *Sender) holds(n int64) {
	for old := s.have.Load(); n > old && !s.have.CompareAndSwap(old, n); old = s.have.Load() {
	}
}

// resend looks down from block top for the newest block with the Auditor's own receipt, which proves that the
// Auditor has it and all before it, and sends the blocks above that one. It returns how many it sent and how many
// receipts it stored.
func (s *Sender) resend(ctx context.Context, top int64) (sent, stored int, err error) {
	var gap []int64 // newest first
	for from, proven := top, false; !proven && from > s.have.Load(); {
		lowest := from
		err := s.receipts(ctx, s.conn, `b.n <= $1 AND b.n > $2 ORDER BY b.n DESC LIMIT 100`, []any{from, s.have.Load()},
			func(n int64, state receiptState) {
				lowest = n
				switch {
				case proven:
				case state == receiptGood:
					proven = true
					s.holds(n)
				default:
					gap = append(gap, n)
					if state == receiptFalse {
						slog.Error("feed: a stored receipt is not the Auditor's; the block is sent again", "block", n)
					}
				}
			})
		if err != nil {
			return 0, 0, err
		}
		if lowest == from && !proven && (len(gap) == 0 || gap[len(gap)-1] != from) {
			break // no block left
		}
		from = lowest - 1
	}
	for i := len(gap) - 1; i >= 0; i-- {
		new, err := s.deliver(ctx, gap[i])
		if errors.Is(err, ErrHeld) { // the Auditor has it; Send reports the hold
			continue
		}
		if err != nil {
			return sent, stored, err
		}
		sent, stored = sent+1, stored+new
	}
	return sent, stored, nil
}

// post sends one block, with the receipt held for it if there is one, and returns its receipt, after checking that the Auditor
// signed it and that it is the receipt of the block as saved.
func (s *Sender) post(ctx context.Context, b ledger.Block, own *ledger.Receipt) (ledger.Receipt, error) {
	var r ledger.Receipt
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base.JoinPath("blocks").String(), bytes.NewReader(b.Envelope))
	if err != nil {
		return r, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cms-Server-Time", s.now().UTC().Format(time.RFC3339))
	if own != nil {
		raw, err := json.Marshal(own)
		if err != nil {
			return r, err
		}
		req.Header.Set("Cms-Receipt", base64.StdEncoding.EncodeToString(raw))
	}
	res, err := s.client.Do(req)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return r, fmt.Errorf("read the answer: %w", err)
	}
	if res.StatusCode == http.StatusLocked {
		return r, ErrHeld
	}
	if res.StatusCode == http.StatusConflict {
		var said struct {
			Next int64 `json:"next"`
		}
		if json.Unmarshal(body, &said) != nil {
			said.Next = 0 // nothing is sent again; the refusal is reported
		}
		return r, &refusal{said.Next, body}
	}
	if res.StatusCode != http.StatusOK {
		return r, fmt.Errorf("the Auditor answered %s: %.300q", res.Status, body)
	}
	if len(body) > maxAnswer {
		return r, errors.New("the answer is too large to be a receipt")
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return r, fmt.Errorf("the answer is not a receipt: %w", err)
	}
	// b.Code is the code saved with the block. A receipt for other bytes means
	// the stored block was changed after it was saved.
	keys, err := s.Keys(ctx)
	if err != nil {
		return r, err
	}
	if err := checkReceipt(keys, r, b); err != nil {
		return r, err
	}
	return r, nil
}

// checkReceipt refuses a receipt that the Auditor did not sign, or that is not the receipt of block b.
func checkReceipt(keys ledger.Keys, r ledger.Receipt, b ledger.Block) error {
	if err := r.Verify(keys.At(b.N)); err != nil {
		return err
	}
	if r.N != b.N || r.Code != b.Code || r.CaseRef != b.CaseRef || r.CaseSeq != b.CaseSeq {
		return errors.New("the receipt is not for this block as it was saved")
	}
	return nil
}
