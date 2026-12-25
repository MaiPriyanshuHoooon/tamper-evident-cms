package api

// The health figures of the main server for the Super Admin (F5.13, FR-ADM-03): numbers, times, the names of the
// certifying authorities and the version. Nothing of a case, a file or an officer's action. A figure that cannot
// be read is left out, never shown as zero.

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"syscall"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type diskSpace struct {
	Free  uint64 `json:"free"` // for the server's own account
	Total uint64 `json:"total"`
}

// disk is the space of the file system that holds folder, or nil when it cannot be told.
func disk(folder string) *diskSpace {
	if folder == "" {
		return nil
	}
	var s syscall.Statfs_t
	if err := syscall.Statfs(folder, &s); err != nil {
		slog.Error("api: the disk space cannot be read", "folder", folder, "err", err)
		return nil
	}
	return &diskSpace{Free: s.Bavail * uint64(s.Bsize), Total: s.Blocks * uint64(s.Bsize)}
}

type auditorContact struct {
	LastContact  string `json:"last_contact"`
	DifferenceMS int64  `json:"difference_ms"` // this server's clock minus the Auditor's
}

type authorityList struct {
	Authority string `json:"authority"`
	Issued    string `json:"issued"`
	NextDue   string `json:"next_due"`
}

type healthFigures struct {
	CheckedAt string `json:"checked_at"`
	Database  struct {
		Reachable bool   `json:"reachable"`
		Bytes     *int64 `json:"bytes"`
	} `json:"database"`
	Storage         *diskSpace      `json:"storage"`
	DatabaseDisk    *diskSpace      `json:"database_disk"`
	Auditor         *auditorContact `json:"auditor"` // nil until it has answered since the server started
	WaitingReceipts *int64          `json:"waiting_receipts"`
	Lists           []authorityList `json:"lists"`   // the newest of each authority; nil when they cannot be read
	Version         string          `json:"version"` // "" when the program was built without it
}

func (cfg Config) health(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	ctx := r.Context()
	h := healthFigures{CheckedAt: cfg.Now().UTC().Format(stamp), Version: version()}
	figure := func(what, query string) *int64 {
		var n int64
		if err := cfg.DB.QueryRowContext(ctx, query).Scan(&n); err != nil {
			slog.Error("api: a health figure cannot be read", "figure", what, "err", err)
			return nil
		}
		return &n
	}
	h.Database.Reachable = cfg.DB.PingContext(ctx) == nil
	h.Database.Bytes = figure("database size", `SELECT pg_database_size(current_database())`)
	h.WaitingReceipts = figure("waiting receipts",
		`SELECT count(*) FROM ledger_blocks b WHERE NOT EXISTS (SELECT 1 FROM receipts r WHERE r.n = b.n)`)
	if cfg.Files != nil {
		h.Storage = disk(cfg.Files.Dir)
	}
	h.DatabaseDisk = disk(cfg.DatabaseFolder)
	if at, difference, ok := cfg.Auditor.LastClock(); ok {
		h.Auditor = &auditorContact{LastContact: at.UTC().Format(stamp), DifferenceMS: difference.Milliseconds()}
	}
	h.Lists = cfg.newestLists(ctx)
	writeJSON(w, h)
}

func (cfg Config) newestLists(ctx context.Context) []authorityList {
	lists, err := (&auth.RevocationLists{DB: cfg.DB}).Latest(ctx)
	if err != nil {
		slog.Error("api: a health figure cannot be read", "figure", "revocation lists", "err", err)
		return nil
	}
	out := []authorityList{}
	for _, l := range lists {
		out = append(out, authorityList{Authority: l.CRL.Issuer.String() + auth.KindWords(l.CRL),
			Issued: l.CRL.ThisUpdate.UTC().Format(stamp), NextDue: l.CRL.NextUpdate.UTC().Format(stamp)})
	}
	return out
}

// version is the commit that the program was built from (make release), with "+changes" if the files had changed.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	out, changed := "", ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			out = s.Value[:min(12, len(s.Value))]
		case "vcs.modified":
			if s.Value == "true" {
				changed = "+changes"
			}
		}
	}
	if out == "" {
		return ""
	}
	return out + changed
}
