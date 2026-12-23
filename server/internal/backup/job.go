package backup

// Making one backup, as both servers do it (FR-ADM-05, NFR-AVL-01, SDS §2.9).

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

// Job is what differs between the backups of the two servers.
type Job struct {
	Account  string // the one database account that the job signs in as
	Prefix   string // of the file's name
	LeaveOut string // the pg_dump option that keeps the open sign-ins out of the backup
}

// jobConfig is the configuration file of a backup. Every entry is required.
type jobConfig struct {
	Database  string `json:"database"`   // URL; signs in as Job.Account
	PublicKey string `json:"public_key"` // PEM, X25519; the private key is kept off the server
	Dir       string `json:"dir"`        // folder of the backups
}

// Make writes one new backup and returns its path. The file gets its name only when it is complete; the plain
// dump goes from pg_dump into the encryption and never reaches a disk.
//
// sum is the SHA-256 of the file. The file does not show who made it, so the caller tells the sum, to be kept away
// from this server and compared before a restore.
func (j Job) Make(ctx context.Context, configPath string) (path, sum string, err error) {
	var c jobConfig
	if err := settings.Read(configPath, &c); err != nil {
		return "", "", err
	}
	public, err := readPublicKey(c.PublicKey)
	if err != nil {
		return "", "", fmt.Errorf("configuration: public_key: %w", err)
	}
	// Not made here: an absent folder can be a backup store that is not mounted.
	if fi, err := os.Stat(c.Dir); err != nil || !fi.IsDir() {
		return "", "", fmt.Errorf("configuration: dir: the backup folder %q is not there", c.Dir)
	}
	conn, hide, err := SignIn(ctx, c.Database, j.Account)
	if err != nil {
		return "", "", err
	}
	if err := conn.Close(); err != nil {
		return "", "", hide(err)
	}

	name := j.Prefix + time.Now().UTC().Format("20060102T150405Z") + ".dump.enc"
	path = filepath.Join(c.Dir, name)
	hash := sha256.New()
	err = WriteNewFile(path, ".backup-*", func(f io.Writer) error {
		sealed, err := NewWriter(io.MultiWriter(f, hash), public, name)
		if err != nil {
			return err
		}
		if err := j.dump(ctx, c.Database, sealed); err != nil {
			return err
		}
		return sealed.Close() // only now: a dump that stopped half way never becomes a backup
	})
	if err != nil {
		return "", "", fmt.Errorf("the backup failed, no backup was made: %w", hide(err))
	}
	return path, hex.EncodeToString(hash.Sum(nil)), nil
}

// SignIn signs in and refuses every account but the one given. hide removes the password from a later error.
func SignIn(ctx context.Context, database, account string) (*sql.DB, func(error) error, error) {
	conn, hide, err := db.Open(database, "")
	if err != nil {
		return nil, nil, fmt.Errorf("configuration: database: %w", err)
	}
	var user, session string
	if err := conn.QueryRowContext(ctx, `SELECT current_user, session_user`).Scan(&user, &session); err != nil {
		return nil, nil, fmt.Errorf("configuration: database: %w", hide(errors.Join(err, conn.Close())))
	}
	if user != account || session != account {
		return nil, nil, errors.Join(fmt.Errorf("configuration: database: this job signs in as %s, not as %s", account, session), conn.Close())
	}
	return conn, hide, nil
}

// dump streams a custom-format dump into out.
func (j Job) dump(ctx context.Context, database string, out io.Writer) error {
	to := &keptError{w: out}
	cmd, complaint, err := program(ctx, database, "pg_dump", "--format=custom", j.LeaveOut)
	if err != nil {
		return err
	}
	cmd.Stdout = to
	err = cmd.Run()
	if to.err != nil { // the cause; what pg_dump then says is only that its output broke
		return fmt.Errorf("write the backup: %w", to.err)
	}
	if err != nil {
		return fmt.Errorf("pg_dump: %w\n%s", err, strings.TrimSpace(string(complaint.b)))
	}
	return nil
}

// program prepares one of PostgreSQL's own programs on the database. The password goes in the environment, which
// other accounts cannot read, not on the command line.
func program(ctx context.Context, database, name string, args ...string) (*exec.Cmd, *tail, error) {
	u, err := url.Parse(database)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, nil, errors.New("configuration: database must be a postgres:// URL")
	}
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
	complaint := &tail{}
	cmd := exec.CommandContext(ctx, name, append(args, "--no-password", "--dbname="+u.String())...)
	cmd.Stderr = complaint
	cmd.WaitDelay = 10 * time.Second
	if has {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
	}
	return cmd, complaint, nil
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

// WriteNewFile writes a file that only its owner can read, under a temporary name, and gives it the name path when
// fill and the write to disk have succeeded. It never replaces a file.
func WriteNewFile(path, pattern string, fill func(io.Writer) error) (err error) {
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

func readPublicKey(path string) (*ecdh.PublicKey, error) {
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

// ReadPrivateKey reads the key that opens backups (PEM, X25519). Only its owner may use the file.
func ReadPrivateKey(path string) (*ecdh.PrivateKey, error) {
	if err := settings.OwnerOnly(path); err != nil {
		return nil, err
	}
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
