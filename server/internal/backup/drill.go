package backup

// The restore drill (NFR-AVL-01): a backup is restored into an empty database, the copy is checked and the result
// is written down. It places no hold and works on no database that holds a table.

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// DrillConfig are the entries that the configuration of every drill has.
type DrillConfig struct {
	Database   string `json:"database"`    // URL of an empty database
	AuditorKey string `json:"auditor_key"` // PEM, the Auditor's public signing key
}

// Drill is one restore drill.
type Drill struct {
	DrillConfig
	Key, In, Report string // the private key, the backup and the report to write
	Blocks          string // the table of the blocks: a name from the program
	// Expected is the SHA-256 that the backup must have, as recorded elsewhere; "" when none is given. Anyone with
	// the public key can make a file that opens and restores.
	Expected string
	// AddOnly are the add-only tables of the copy, whose triggers are looked at.
	AddOnly []string
	// Rows, when set, compares the rows of the copy with its ledger and returns what the report says of it.
	Rows func(ctx context.Context, restored *sql.DB) (string, error)
	// Compare, when set, compares a copy that passed the other checks with the running Auditor. It returns what it
	// did, for the report.
	Compare func(ctx context.Context, restored *sql.DB, auditorKey *ecdsa.PublicKey) (string, error)
	// AuditLog, when set, checks the audit log of the copy and returns what the report says of it.
	AuditLog func(ctx context.Context, restored *sql.DB, auditorKey *ecdsa.PublicKey) (string, error)
}

type drillResult struct{ sum, expected, last, unreceipted, rows, auditor, log string }

var ist = time.FixedZone("IST", 5*3600+1800)

// Run does the drill and writes its report. It is nil only when the result is PASSED.
func (d Drill) Run(ctx context.Context) error {
	if _, err := os.Lstat(d.Report); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("restore-drill: the report %s exists already, or cannot be looked at: give a new file name", d.Report)
	}
	started := time.Now()
	r := drillResult{sum: "not worked out", last: "none", unreceipted: "not worked out",
		expected: "none given: it was not checked that this is the file that the backup job made"}
	if d.Compare != nil {
		r.auditor = "not compared"
	}
	cause := d.check(ctx, &r)

	result := "PASSED"
	if cause != nil {
		result = "FAILED"
	}
	text := fmt.Sprintf("Result: %s\nBackup: %s\nSHA-256 of the backup: %s\nExpected SHA-256: %s\nStarted: %s IST\nTime taken: %d seconds\nLast record: %s\nBlocks without a receipt: %s\n",
		result, filepath.Base(d.In), r.sum, r.expected, started.In(ist).Format("2006-01-02 15:04:05"), int(time.Since(started).Seconds()), r.last, r.unreceipted)
	if r.rows != "" {
		text += "Rows against the ledger: " + oneLine(r.rows) + "\n"
	}
	if r.log != "" {
		text += "Audit log: " + oneLine(r.log) + "\n"
	}
	if r.auditor != "" {
		text += "Auditor: " + oneLine(r.auditor) + "\n"
	}
	if cause != nil {
		text += "Reason: " + oneLine(cause.Error()) + "\n"
	}
	err := WriteNewFile(d.Report, ".drill-*", func(w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	})
	if err != nil {
		return errors.Join(fmt.Errorf("restore-drill: the report was not written: %w", err), cause)
	}
	if cause != nil {
		return fmt.Errorf("restore-drill: FAILED (report %s): %w", d.Report, cause)
	}
	fmt.Println("restore-drill: PASSED, report:", d.Report)
	return nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// check fills r as it goes, so that the report of a failed drill says how far it came.
func (d Drill) check(ctx context.Context, r *drillResult) (err error) {
	f, err := os.Open(d.In)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("read the backup: %w", err)
	}
	r.sum = hex.EncodeToString(h.Sum(nil))
	// Before anything of the file is used.
	if d.Expected != "" {
		if !strings.EqualFold(d.Expected, r.sum) {
			r.expected = "not the same"
			return errors.New("the SHA-256 of the file is not the expected one: this is not the backup that was made")
		}
		r.expected = "the same"
	}

	auditorKey, err := settings.ReadPublicKey(d.AuditorKey)
	if err != nil {
		return fmt.Errorf("configuration: auditor_key: %w", err)
	}
	conn, hide, err := db.Open(d.Database, "")
	if err != nil {
		return fmt.Errorf("configuration: database: %w", err)
	}
	defer func() { err = hide(errors.Join(err, conn.Close())) }()
	if err := checkDrillAccount(ctx, conn); err != nil {
		return err
	}
	// Before anything else: a database in use is never written to.
	var used int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\_%' AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S')`).
		Scan(&used); err != nil {
		return fmt.Errorf("the empty database: %w", err)
	}
	if used > 0 {
		return errors.New("the database of the drill is not empty: it was left as it was")
	}

	private, err := ReadPrivateKey(d.Key)
	if err != nil {
		return fmt.Errorf("the private key: %w", err)
	}
	// The whole backup is accepted before anything of it is restored.
	if err := openFrom(io.Discard, f, private); err != nil {
		return fmt.Errorf("the backup was not opened: %w", err)
	}
	if err := restore(ctx, d.Database, f, private); err != nil {
		return err
	}

	var last int64
	if err := conn.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) FROM public.`+d.Blocks).Scan(&last); err != nil {
		return fmt.Errorf("the restored copy: %w", err)
	}
	r.last = strconv.FormatInt(last, 10)
	var unreceipted int64
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM public.`+d.Blocks+` b
		WHERE NOT EXISTS (SELECT 1 FROM public.receipts r WHERE r.n = b.n)`).Scan(&unreceipted); err != nil {
		return fmt.Errorf("the restored copy: %w", err)
	}
	r.unreceipted = strconv.FormatInt(unreceipted, 10)
	// A copy of an empty ledger passes every check below, and proves nothing about the backup.
	if last == 0 {
		return errors.New("the backup holds no record of the ledger")
	}
	if err := ledger.CheckTable(ctx, conn, "public."+d.Blocks); err != nil {
		return err
	}
	// The changes of key are in the restored ledger itself (ADR-049). The officers' signatures of a change are not
	// checked here, so none for a lost or stolen key is followed: the drill is given the new key.
	query := ledger.MainKeys
	if d.Blocks == "blocks" {
		query = ledger.AuditorKeys
	}
	changes, err := ledger.ReadKeyChanges(ctx, conn, query)
	var keys ledger.Keys
	if err == nil {
		keys, err = ledger.KeysFrom(auditorKey, changes, false)
	}
	if err != nil {
		return err
	}
	if err := checkReceipts(ctx, conn, d.Blocks, keys); err != nil {
		return err
	}
	if d.AuditLog != nil {
		if r.log, err = d.AuditLog(ctx, conn, auditorKey); err != nil {
			return err
		}
	}
	if d.Compare != nil {
		if r.auditor, err = d.Compare(ctx, conn, auditorKey); err != nil {
			return err
		}
	}
	// The copy was restored without owners and rights, so only the triggers can be looked at.
	if err := db.CheckProtected(ctx, conn, d.AddOnly, false); err != nil {
		return err
	}
	if d.Rows != nil {
		r.rows, err = d.Rows(ctx, conn)
	}
	return err
}

// checkDrillAccount refuses an account that was given the right to run programs on the database server, or to read
// or write its files: a backup that was tampered with can do so with these rights while it is restored.
//
// limit: a superuser has these rights without being given them and is not refused here. The installation guide
// says to sign the drill in as an account of its own.
func checkDrillAccount(ctx context.Context, conn *sql.DB) error {
	var role string
	err := conn.QueryRowContext(ctx, `SELECT r.rolname FROM pg_roles r, pg_roles me
		WHERE me.rolname = session_user AND NOT me.rolsuper
		AND r.rolname IN ('pg_execute_server_program', 'pg_read_server_files', 'pg_write_server_files')
		AND pg_has_role(me.oid, r.oid, 'MEMBER') ORDER BY r.rolname LIMIT 1`).Scan(&role)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("the account of the drill: %w", err)
	}
	return fmt.Errorf("the account of the drill is a member of %s: a backup that was tampered with could use this; "+
		"sign in as an account that only owns the empty database", role)
}

// openFrom opens the backup from the start of the file, under the file's own name.
func openFrom(out io.Writer, f *os.File, private *ecdh.PrivateKey) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return Open(out, f, private, filepath.Base(f.Name()))
}

// restore gives the dump to pg_restore as it is opened: the plain dump never reaches a disk. It restores all or
// nothing, and without the owners and rights, so the server of the drill needs none of the system's accounts.
func restore(ctx context.Context, database string, f *os.File, private *ecdh.PrivateKey) error {
	cmd, complaint, err := program(ctx, database, "pg_restore", "--single-transaction", "--no-owner", "--no-privileges")
	if err != nil {
		return err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("pg_restore: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("pg_restore: %w", err)
	}
	to := &keptError{w: in}
	opened := openFrom(to, f, private)
	var killed error
	if opened != nil && to.err == nil { // the backup failed, not the program: stop it before it sees an end
		killed = cmd.Process.Kill()
	}
	closed := in.Close()
	ran := cmd.Wait()
	switch {
	case opened != nil && to.err == nil:
		return errors.Join(fmt.Errorf("the backup was not opened: %w", opened), killed)
	case ran != nil:
		// Only the program's own lines: what follows them can quote the data.
		var said []string
		for _, line := range strings.Split(string(complaint.b), "\n") {
			if strings.HasPrefix(line, "pg_restore:") {
				said = append(said, line)
			}
		}
		return fmt.Errorf("pg_restore: %w: %s", ran, strings.Join(said, " "))
	}
	return errors.Join(opened, closed)
}

// checkReceipts checks every receipt against its block and the Auditor's key. A block without one waits for it
// and is no fault. The blocks have passed CheckTable, so their codes are those of their bytes.
func checkReceipts(ctx context.Context, conn *sql.DB, blocks string, keys ledger.Keys) error {
	rows, err := conn.QueryContext(ctx, `SELECT r.n, r.alg, r.code, r.received_at, r.late, r.sig, b.code, b.case_ref, b.case_seq
		FROM public.receipts r LEFT JOIN public.`+blocks+` b ON b.n = r.n ORDER BY r.n`)
	if err != nil {
		return fmt.Errorf("the restored receipts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r ledger.Receipt
		var code, blockCode []byte
		var caseRef sql.NullString
		var caseSeq sql.NullInt64
		if err := rows.Scan(&r.N, &r.Alg, &code, &r.Time, &r.Late, &r.Sig, &blockCode, &caseRef, &caseSeq); err != nil {
			return fmt.Errorf("the restored receipts: %w", err)
		}
		if !bytes.Equal(code, blockCode) {
			return fmt.Errorf("block %d: it is not the block that the Auditor receipted", r.N)
		}
		copy(r.Code[:], code)
		r.CaseRef, r.CaseSeq, r.Time = caseRef.String, caseSeq.Int64, r.Time.UTC()
		if err := r.Verify(keys.At(r.N)); err != nil {
			return fmt.Errorf("block %d: its receipt: %w", r.N, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("the restored receipts: %w", err)
	}
	return nil
}
