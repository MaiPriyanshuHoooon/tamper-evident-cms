package main

// The encrypted backup of the Auditor server and its restore drill (FR-ADM-05, NFR-AVL-01). The work is in package
// backup, which cms-server uses too. A backup is opened with cms-server backup-open.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

// backupJob signs in as an account that only reads. Of the sign-ins on the Auditor's own pages the table is kept
// and no row: a restored server needs the table.
var backupJob = backup.Job{Account: "cms_auditor_backup", Prefix: "cms-auditor-", LeaveOut: "--exclude-table-data=public.page_sessions"}

// backupCommand runs "backup" or "restore-drill", the name of flags. Every flag is required.
func backupCommand(flags *flag.FlagSet, args []string) error {
	names := []string{"config"}
	if flags.Name() == "restore-drill" {
		names = append(names, "key", "in", "report")
	}
	values := map[string]*string{}
	for _, name := range names {
		values[name] = flags.String(name, "", "")
	}
	// The one flag that may be left out.
	var expected string
	if flags.Name() == "restore-drill" {
		flags.StringVar(&expected, "sha256", "", "")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	for _, name := range names {
		if *values[name] == "" || flags.NArg() > 0 {
			return errors.New(usage)
		}
	}
	// A stop by systemd or by hand ends pg_dump and pg_restore too, and no half file stays.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if flags.Name() == "backup" {
		path, sum, err := backupJob.Make(ctx, *values["config"])
		if err != nil {
			return err
		}
		fmt.Println("cms-auditor: backup made:", path, "SHA-256", sum)
		backupJob.Tidy(os.Stdout, os.Stderr, "cms-auditor", path)
		return nil
	}
	var c backup.DrillConfig
	if err := settings.Read(*values["config"], &c); err != nil {
		return err
	}
	return backup.Drill{DrillConfig: c, Key: *values["key"], In: *values["in"], Report: *values["report"], Blocks: "blocks",
		Expected: expected, AddOnly: db.AuditorAddOnly, AuditLog: auditor.CheckRestoredAuditLog}.Run(ctx)
}
