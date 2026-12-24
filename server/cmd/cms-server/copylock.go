package main

// The nightly copy and an erasure must not run at once: the copy could write back into the second store a file
// that the erasure has just removed from it. The database account of the copy may take no database lock (SDS §2.7),
// and both commands run on the main server, so they lock the mark file of the storage (storage.MarkName): the copy
// shared, an erasure alone.
//
// limit: it holds between the two commands of this program on one server. On a storage that is a network share, the
// exclusive lock of a file opened only to read can be refused; the erasure then stops with that error.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// lockStore takes the lock and returns what releases it. It does not wait: the one who is refused runs again. A
// storage without the mark has no lock: erase refuses such a storage, so there is nothing to keep apart.
func lockStore(dir string, alone bool) (release func(), err error) {
	f, err := os.OpenFile(filepath.Join(dir, storage.MarkName), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, fs.ErrNotExist) && !alone {
		return func() {}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the storage: %w", err)
	}
	how := syscall.LOCK_SH
	if alone {
		how = syscall.LOCK_EX
	}
	if err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("the nightly copy or an erasure is running; run this again later")
		}
		return nil, fmt.Errorf("the storage: lock: %w", err)
	}
	return func() { f.Close() }, nil // closing releases the lock
}
