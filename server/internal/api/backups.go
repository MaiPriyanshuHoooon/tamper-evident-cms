package api

// When the last database backup and the last nightly copy of the files ended, and how (F5.14), for the Super Admin.
// Only what the jobs recorded is told: without a record that can be read, no run is claimed. The Auditor server's
// own backup is not seen from here.

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
)

const (
	// The jobs run every night; the two hours more are for a run that takes longer than the one before.
	runDue = 26 * time.Hour
	// A record later than this server's clock by more than this is not believed.
	clockSlack = 5 * time.Minute
)

type lastRun struct {
	State string `json:"state"` // ok, failed, old, missing or unreadable
	Ended string `json:"ended"` // "" when not known
}

func (cfg Config) lastRun(job string) lastRun {
	if cfg.JobRecords == "" {
		return lastRun{State: "missing"}
	}
	r, err := backup.ReadRecord(cfg.JobRecords, job)
	if errors.Is(err, os.ErrNotExist) {
		return lastRun{State: "missing"}
	}
	age := cfg.Now().Sub(r.Ended)
	if err == nil && age < -clockSlack {
		err = errors.New("the record is of a time that has not come")
	}
	if err != nil {
		slog.Error("api: the record of a nightly job cannot be used", "job", job, "err", err)
		return lastRun{State: "unreadable"}
	}
	out := lastRun{State: "ok", Ended: r.Ended.UTC().Format(stamp)}
	switch {
	case !r.OK:
		out.State = "failed"
	case age > runDue:
		out.State = "old"
	}
	return out
}

func (cfg Config) backups(w http.ResponseWriter, _ *http.Request, _ *auth.Session) {
	writeJSON(w, map[string]any{"checked_at": cfg.Now().UTC().Format(stamp),
		"backup": cfg.lastRun("backup"), "filecopy": cfg.lastRun("filecopy")})
}
