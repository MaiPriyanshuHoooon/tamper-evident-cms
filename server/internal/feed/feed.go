// Package feed is the main server's side of the block feed: it sends every saved
// block to the Auditor server and keeps the signed receipt (SDS §3.3 step 7).
// It holds only the Auditor's public key.
package feed

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/pin"
)

const (
	timeout   = 30 * time.Second // one block and its receipt
	maxAnswer = 64 << 10         // a receipt is a few hundred bytes
)

// ErrRefused is in the error when the Auditor answered that it will not store a
// block (409). That is not a fault of the line: it needs a person.
var ErrRefused = errors.New("feed: the Auditor refuses the block")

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
	url        string
	client     *http.Client
	auditorKey *ecdsa.PublicKey
	now        func() time.Time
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
		url:        u.JoinPath("blocks").String(),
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

type block struct {
	n        int64
	caseRef  sql.NullString
	caseSeq  sql.NullInt64
	code     []byte
	envelope []byte
}

// Send sends every block that has no receipt, in order of n, and returns how
// many receipts it stored. It stops at the first failure; the next call starts
// there again. Two Senders may run at once: the Auditor gives each the same
// receipt and one of them stores it. No database lock or transaction is held
// while the network is used.
//
// limit: the first look for an unreceipted block reads past all receipted ones.
// If that becomes slow, start from a stored mark.
func (s *Sender) Send(ctx context.Context) (int, error) {
	stored := 0
	for last := int64(0); ; {
		var b block
		err := s.conn.QueryRowContext(ctx,
			`SELECT n, case_ref, case_seq, code, envelope FROM ledger_blocks b
			 WHERE n > $1 AND NOT EXISTS (SELECT 1 FROM receipts r WHERE r.n = b.n)
			 ORDER BY n LIMIT 1`, last).
			Scan(&b.n, &b.caseRef, &b.caseSeq, &b.code, &b.envelope)
		if errors.Is(err, sql.ErrNoRows) {
			return stored, nil
		}
		if err != nil {
			return stored, fmt.Errorf("feed: read the next block: %w", err)
		}
		r, err := s.post(ctx, b)
		if err != nil {
			return stored, fmt.Errorf("feed: block %d: %w", b.n, err)
		}
		// A row that is already there was stored by another Sender.
		res, err := s.conn.ExecContext(ctx,
			`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (n) DO NOTHING`,
			r.N, r.Alg, r.Code[:], r.Time, r.Sig, r.Late)
		if err != nil {
			return stored, fmt.Errorf("feed: store receipt %d: %w", b.n, err)
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return stored, fmt.Errorf("feed: store receipt %d: %w", b.n, err)
		}
		stored += int(rows)
		last = b.n
	}
}

// post sends one block and returns its receipt, after checking that the Auditor
// signed it and that it is the receipt of the block as saved.
func (s *Sender) post(ctx context.Context, b block) (ledger.Receipt, error) {
	var r ledger.Receipt
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(b.envelope))
	if err != nil {
		return r, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cms-Server-Time", s.now().UTC().Format(time.RFC3339))
	res, err := s.client.Do(req)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return r, fmt.Errorf("read the answer: %w", err)
	}
	if res.StatusCode == http.StatusConflict {
		return r, fmt.Errorf("%w: %.300q", ErrRefused, body)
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
	if err := r.Verify(s.auditorKey); err != nil {
		return r, err
	}
	// b.code is the code saved with the block. A receipt for other bytes means
	// the stored block was changed after it was saved.
	if r.N != b.n || !bytes.Equal(r.Code[:], b.code) || r.CaseRef != b.caseRef.String || r.CaseSeq != b.caseSeq.Int64 {
		return r, errors.New("the receipt is not for this block as it was saved")
	}
	return r, nil
}
