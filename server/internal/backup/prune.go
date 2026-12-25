package backup

// Removal of old backups (M9 F9.7, D-79), by the job itself, after a backup that was made.
//
// limit: the time of a backup is the time in its name, by this server's clock. A clock that is far ahead makes old
// backups look older than they are; then only the number below protects. A store that writes once refuses the
// removal: the job says so every night, and the store's own rule decides how long a backup stays.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	keepNewest = 90 // files that are never removed, whatever the clock and the names say
	keepDays   = 90 // every backup of these days is kept; of older months the newest, for a year
	nameTime   = "20060102T150405Z"
	nameEnd    = ".dump.enc"
)

// RemoveOld removes this job's old backups from dir and returns their names. Only a plain file whose name is
// exactly the job's own counts: no link, no folder, no other name. Months are those of UTC, as in the names. A
// name with a time after now removes nothing. A file that cannot be removed does not stop the others.
func (j Job) RemoveOld(dir string, now time.Time) (removed []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type file struct {
		name string
		made time.Time
	}
	var files []file
	for _, e := range entries {
		middle := strings.TrimSuffix(strings.TrimPrefix(e.Name(), j.Prefix), nameEnd)
		made, err := time.Parse(nameTime, middle)
		// Formatted again: the name must be exactly what Make writes, and Parse takes more than that.
		if err != nil || j.Prefix+made.Format(nameTime)+nameEnd != e.Name() || !e.Type().IsRegular() {
			continue
		}
		if made.After(now) {
			return nil, fmt.Errorf("%s has a time in the future: see the server's clock and this file", e.Name())
		}
		files = append(files, file{e.Name(), made})
	}
	slices.SortFunc(files, func(a, b file) int { return b.made.Compare(a.made) })
	var refused []error
	month := ""
	for i, f := range files {
		newestOfMonth := f.made.Format("200601") != month
		month = f.made.Format("200601")
		if i < keepNewest || !f.made.Before(now.AddDate(0, 0, -keepDays)) || newestOfMonth && !f.made.Before(now.AddDate(-1, 0, 0)) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil {
			refused = append(refused, err)
			continue
		}
		removed = append(removed, f.name)
	}
	if len(refused) > 0 {
		return removed, fmt.Errorf("%d could not be removed, the first: %w", len(refused), refused[0])
	}
	return removed, nil
}

// Tidy is RemoveOld after the backup at path was made, and says what it did: the job's log is the record of it.
// What goes wrong here does not make the backup a failed one, so it is told and no error is returned.
func (j Job) Tidy(out, complaints io.Writer, program, path string) {
	removed, err := j.RemoveOld(filepath.Dir(path), time.Now().UTC())
	for _, name := range removed {
		fmt.Fprintf(out, "%s: removed old backup: %s\n", program, name)
	}
	if err != nil {
		fmt.Fprintf(complaints, "%s: old backups were not removed: %v\n", program, err)
	}
}
