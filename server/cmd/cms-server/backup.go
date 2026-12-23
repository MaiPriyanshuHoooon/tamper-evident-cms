package main

// The encrypted backup of the database (FR-ADM-03, SDS §2.7, ADR-024) and its opening.

import (
	"context"
	"crypto/ecdh"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
)

// backupConfig is the configuration file of the backup. Every entry is required.
type backupConfig struct {
	Database  string `json:"database"`   // URL; signs in as cms_backup
	PublicKey string `json:"public_key"` // PEM, X25519; the private key is kept off the server
	Dir       string `json:"dir"`        // folder of the backups
}

// makeBackup writes one new backup. The file gets its name only when it is complete; the plain dump goes from
// pg_dump into the encryption and never reaches a disk.
func makeBackup(ctx context.Context, configPath string) (err error) {
	var c backupConfig
	if err := settings.Read(configPath, &c); err != nil {
		return err
	}
	public, err := readBackupPublicKey(c.PublicKey)
	if err != nil {
		return fmt.Errorf("configuration: public_key: %w", err)
	}
	// Not made here: an absent folder can be a backup store that is not mounted.
	if fi, err := os.Stat(c.Dir); err != nil || !fi.IsDir() {
		return fmt.Errorf("configuration: dir: the backup folder %q is not there", c.Dir)
	}
	conn, hide, err := openBackupAccount(ctx, c.Database)
	if err != nil {
		return err
	}
	if err := conn.Close(); err != nil {
		return hide(err)
	}

	name := "cms-" + time.Now().UTC().Format("20060102T150405Z") + ".dump.enc"
	err = writeNewFile(filepath.Join(c.Dir, name), ".backup-*", func(f io.Writer) error {
		sealed, err := backup.NewWriter(f, public, name)
		if err != nil {
			return err
		}
		if err := pgDump(ctx, c.Database, sealed); err != nil {
			return err
		}
		return sealed.Close() // only now: a dump that stopped half way never becomes a backup
	})
	if err != nil {
		return fmt.Errorf("the backup failed, no backup was made: %w", hide(err))
	}
	fmt.Println("cms-server: backup made:", filepath.Join(c.Dir, name))
	return nil
}

// openBackupAccount signs in and refuses every account but cms_backup.
func openBackupAccount(ctx context.Context, database string) (*sql.DB, func(error) error, error) {
	conn, hide, err := openDatabase(database)
	if err != nil {
		return nil, nil, fmt.Errorf("configuration: database: %w", err)
	}
	var user, session string
	if err := conn.QueryRowContext(ctx, `SELECT current_user, session_user`).Scan(&user, &session); err != nil {
		return nil, nil, fmt.Errorf("configuration: database: %w", hide(errors.Join(err, conn.Close())))
	}
	if user != "cms_backup" || session != "cms_backup" {
		return nil, nil, errors.Join(fmt.Errorf("configuration: database: this job signs in as cms_backup, not as %s", session), conn.Close())
	}
	return conn, hide, nil
}

// pgDump streams a custom-format dump into out. The table sessions is left out: cms_backup may not read it.
func pgDump(ctx context.Context, database string, out io.Writer) error {
	u, err := url.Parse(database)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return errors.New("configuration: database must be a postgres:// URL")
	}
	// The password goes in the environment, which other accounts cannot read, not on the command line.
	password, has := "", false
	if u.User != nil {
		password, has = u.User.Password()
		u.User = url.User(u.User.Username())
	}
	query := u.Query()
	if query.Has("password") {
		password, has = query.Get("password"), true
		query.Del("password")
		u.RawQuery = query.Encode()
	}
	to := &keptError{w: out}
	complaint := &tail{}
	cmd := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--exclude-table=public.sessions", "--no-password", "--dbname="+u.String())
	cmd.Stdout, cmd.Stderr = to, complaint
	cmd.WaitDelay = 10 * time.Second
	if has {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
	}
	err = cmd.Run()
	if to.err != nil { // the cause; what pg_dump then says is only that its output broke
		return fmt.Errorf("write the backup: %w", to.err)
	}
	if err != nil {
		return fmt.Errorf("pg_dump: %w\n%s", err, strings.TrimSpace(string(complaint.b)))
	}
	return nil
}

type keptError struct {
	w   io.Writer
	err error
}

func (k *keptError) Write(p []byte) (int, error) {
	n, err := k.w.Write(p)
	if err != nil {
		k.err = err
	}
	return n, err
}

// tail keeps the end of what a program complains.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	t.b = t.b[max(0, len(t.b)-4<<10):]
	return len(p), nil
}

// writeNewFile writes a file that only its owner can read, under a temporary name, and gives it the name path when
// fill and the write to disk have succeeded. It never replaces a file.
func writeNewFile(path, pattern string, fill func(io.Writer) error) (err error) {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, pattern) // mode 0600
	if err != nil {
		return err
	}
	defer func() {
		if cerr := os.Remove(f.Name()); err == nil && cerr != nil {
			err = cerr
		}
	}()
	err = fill(f)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	// Link, unlike rename, fails when the name is taken.
	if err := os.Link(f.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// openBackup writes the dump that a backup holds. It needs no database and no configuration.
func openBackup(keyPath, in, out string) (err error) {
	private, err := readBackupPrivateKey(keyPath)
	if err != nil {
		return fmt.Errorf("the private key: %w", err)
	}
	if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s exists already, or cannot be looked at: give a new file name", out)
	}
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	err = writeNewFile(out, ".backup-open-*", func(w io.Writer) error {
		return backup.Open(w, f, private, filepath.Base(in))
	})
	if err != nil {
		return fmt.Errorf("the backup was not opened: %w", err)
	}
	return nil
}

func onePEM(path, kind string) ([]byte, error) {
	blocks, err := settings.PEM(path, kind)
	if err != nil {
		return nil, err
	}
	if len(blocks) != 1 {
		return nil, errors.New("must hold one key")
	}
	return blocks[0], nil
}

var errNotX25519 = errors.New("the key must be an X25519 key")

func readBackupPublicKey(path string) (*ecdh.PublicKey, error) {
	der, err := onePEM(path, "PUBLIC KEY")
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdh.PublicKey)
	if !ok || key.Curve() != ecdh.X25519() {
		return nil, errNotX25519
	}
	return key, nil
}

func readBackupPrivateKey(path string) (*ecdh.PrivateKey, error) {
	der, err := onePEM(path, "PRIVATE KEY")
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdh.PrivateKey)
	if !ok || key.Curve() != ecdh.X25519() {
		return nil, errNotX25519
	}
	return key, nil
}
