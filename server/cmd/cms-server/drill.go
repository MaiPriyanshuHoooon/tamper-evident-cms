package main

// The restore drill of the main server's backup (NFR-AVL-01, FR-ADM-06). The drill is in package backup; here is
// its comparison with the running Auditor.

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/rowcheck"
)

// drillConfig is the configuration file of the drill. The last four entries are those of cms-server.json; without
// auditor_url the copy is not compared with the Auditor.
type drillConfig struct {
	backup.DrillConfig
	AuditorURL         string `json:"auditor_url"`
	AuditorFingerprint string `json:"auditor_fingerprint"`
	TLSCert            string `json:"tls_cert"`
	TLSKey             string `json:"tls_key"`
}

func restoreDrill(ctx context.Context, configPath, key, in, report, expected string) error {
	var c drillConfig
	if err := settings.Read(configPath, &c); err != nil {
		return err
	}
	return backup.Drill{DrillConfig: c.DrillConfig, Key: key, In: in, Report: report, Blocks: "ledger_blocks",
		Expected: expected, AddOnly: db.MainAddOnly, Rows: rowcheck.CompareRestored, Compare: c.compare}.Run(ctx)
}

// compare asks the running Auditor for the signed count of every case of the restored copy. The backup is older
// than the Auditor's copy, so it may hold fewer blocks of a case, never more, and with the same number the newest
// must be the same. It only asks: nothing changes on the Auditor. An answer that is not the Auditor's fails the
// drill; no answer does not.
//
// limit: the blocks that belong to no case (users) have no signed count and are not compared.
func (c drillConfig) compare(ctx context.Context, restored *sql.DB, auditorKey *ecdsa.PublicKey) (string, error) {
	if c.AuditorURL == "" {
		return "not compared: the configuration names no Auditor", nil
	}
	const notAsked = "not compared: see the reason"
	var fingerprint [sha256.Size]byte
	raw, err := hex.DecodeString(c.AuditorFingerprint)
	if err != nil || len(raw) != len(fingerprint) {
		return notAsked, errors.New("configuration: auditor_fingerprint must be 64 hexadecimal characters")
	}
	copy(fingerprint[:], raw)
	if err := settings.OwnerOnly(c.TLSKey); err != nil {
		return notAsked, fmt.Errorf("configuration: tls_key: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey)
	if err != nil {
		return notAsked, fmt.Errorf("configuration: tls_cert and tls_key: %w", err)
	}
	sender, err := feed.New(restored, c.AuditorURL, feed.ClientTLS(cert, fingerprint), auditorKey, time.Now)
	if err != nil {
		return notAsked, fmt.Errorf("configuration: auditor_url: %w", err)
	}

	type newest struct {
		ref   string
		count int64
		code  []byte
	}
	rows, err := restored.QueryContext(ctx, `SELECT case_ref, count(*), (array_agg(code ORDER BY case_seq DESC))[1]
		FROM public.ledger_blocks WHERE case_ref IS NOT NULL GROUP BY case_ref ORDER BY case_ref`)
	if err != nil {
		return notAsked, fmt.Errorf("the restored cases: %w", err)
	}
	defer rows.Close()
	var cases []newest
	for rows.Next() {
		var n newest
		if err := rows.Scan(&n.ref, &n.count, &n.code); err != nil {
			return notAsked, fmt.Errorf("the restored cases: %w", err)
		}
		cases = append(cases, n)
	}
	if err := rows.Err(); err != nil {
		return notAsked, fmt.Errorf("the restored cases: %w", err)
	}
	if len(cases) == 0 {
		return "not compared: the copy holds no case", nil
	}
	for i, n := range cases {
		answer, err := sender.CaseCount(ctx, n.ref)
		if errors.Is(err, feed.ErrNoAnswer) {
			return fmt.Sprintf("not compared: no answer after %d of %d cases: %v", i, len(cases), err), nil
		}
		if err != nil {
			return notAsked, fmt.Errorf("the Auditor's answer was refused: %w", err)
		}
		if answer.Count < n.count {
			return "compared: a difference was found", fmt.Errorf("case %q: the backup holds %d blocks, the Auditor only %d", n.ref, n.count, answer.Count)
		}
		if answer.Count == n.count && hex.EncodeToString(answer.LastCode[:]) != hex.EncodeToString(n.code) {
			return "compared: a difference was found", fmt.Errorf("case %q: the newest block of the backup is not the Auditor's", n.ref)
		}
	}
	return fmt.Sprintf("compared: %d cases", len(cases)), nil
}
