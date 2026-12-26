package db

import (
	"regexp"
	"sync"
)

var createTable = regexp.MustCompile(`(?mi)^\s*CREATE TABLE (?:IF NOT EXISTS )?([a-z0-9_]+)`)

// release is what the Auditor compares a command of the main database's log with: the migrations of this release,
// each as Migrate sends it, and the tables of the main database.
var release = sync.OnceValue(func() (r struct{ statements, tables map[string]bool }) {
	ms, err := load(Migrations)
	if err != nil {
		panic(err) // the folder is embedded at build time; failure is a build fault
	}
	r.statements, r.tables = map[string]bool{}, map[string]bool{"schema_migrations": true} // made by Bootstrap
	for _, m := range ms {
		r.statements[m.sql] = true
		for _, t := range createTable.FindAllStringSubmatch(m.sql, -1) {
			r.tables[t[1]] = true
		}
	}
	return r
})

// IsMigration tells whether statement is, byte for byte, a migration of this release as Migrate sends it: the
// whole file, as one command. A single statement of a file, typed by hand, is not.
func IsMigration(statement string) bool { return release().statements[statement] }

// IsTable tells whether name is a table of the main database.
func IsTable(name string) bool { return release().tables[name] }
