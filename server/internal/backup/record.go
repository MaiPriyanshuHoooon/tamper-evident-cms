package backup

// The record of how a nightly job last ended (F5.14). The job writes it into the folder that systemd gives it
// (StateDirectory), and cms-server reads it for the Super Admin. It holds a time and a result, and of a backup the
// name, size and SHA-256 of the file, which cms-server sends to the Auditor's audit log (Tell). Nothing secret.
//
// limit: it says what the job's account wrote. Whoever can act as that account, or as root, can write it too. A run
// that was killed writes nothing, so the record before it stands until it is too old.

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Record struct {
	Ended time.Time `json:"ended"`
	OK    bool      `json:"ok"`
	// Of the backup that was made; empty otherwise.
	File   string `json:"file,omitempty"`
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// maxRecord is more than any record takes.
const maxRecord = 4 << 10

// WriteRecord replaces the record of job in dir. Every account can read it.
func WriteRecord(dir, job string, r Record) (err error) {
	content, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".record-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	_, werr := f.Write(content)
	// The job runs with a narrow umask, and the file holds nothing secret.
	if err := errors.Join(werr, f.Chmod(0o644), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, job+".json"))
}

// ReadRecord reads the record of job in dir. The error wraps os.ErrNotExist when there is none. A record without
// both a time and a result is an error.
func ReadRecord(dir, job string) (Record, error) {
	f, err := os.Open(filepath.Join(dir, job+".json"))
	if err != nil {
		return Record{}, err
	}
	defer f.Close()
	content, err := io.ReadAll(io.LimitReader(f, maxRecord+1))
	if err != nil {
		return Record{}, err
	}
	var r struct {
		Ended  *time.Time `json:"ended"`
		OK     *bool      `json:"ok"`
		File   string     `json:"file"`
		Size   int64      `json:"size"`
		SHA256 string     `json:"sha256"`
	}
	if len(content) > maxRecord || json.Unmarshal(content, &r) != nil || r.Ended == nil || r.OK == nil {
		return Record{}, errors.New("backup: the record of the job cannot be understood")
	}
	return Record{Ended: *r.Ended, OK: *r.OK, File: r.File, Size: r.Size, SHA256: r.SHA256}, nil
}
