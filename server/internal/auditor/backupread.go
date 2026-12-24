package auditor

// Reading by hand with the backup account (FR-ALR-02, SDS §6). The program's name proves nothing: whoever has the
// password of cms_backup names his own. So a command of this account that names a table of the system is judged by
// its form, and only the forms that pg_dump and the file copy send are ordinary work.
//
// limit: not seen are a `COPY <table> TO stdout` typed by hand, which is what pg_dump sends, and pg_dump itself
// started by hand on Server 1. The names are those of this release's migrations: a table made outside them is not
// looked for. Upgrade path: a log of the objects read, which needs an extension of PostgreSQL.

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

var (
	createTable = regexp.MustCompile(`(?i)CREATE (?:UNLOGGED )?(?:TABLE|VIEW|MATERIALIZED VIEW) (?:IF NOT EXISTS )?(?:public\.)?([a-z_0-9]+)`)

	mainTables = tableNames(db.Migrations)

	// The statements of ordinary work that name a table, as scan leaves them, in small letters.
	backupForms = []*regexp.Regexp{
		regexp.MustCompile(`^lock table (only )?public\.[a-z_0-9]+(, (only )?public\.[a-z_0-9]+)* in access share mode$`),
		regexp.MustCompile(`^copy public\.[a-z_0-9]+ (\([a-z_0-9, ]*\) )?to stdout$`),
		regexp.MustCompile(`^select sha256, size from files order by stored_at, sha256$`), // storage.CopyTo
		regexp.MustCompile(`^select sha256 from erased_files$`),                           // storage.CopyTo, FR-RET-02
	}

	// Functions that read what a text or a name given to them says: no literal is looked into.
	readingFunctions = []string{"ts_stat", "ts_rewrite"}
)

func tableNames(migrations fs.FS) map[string]bool {
	names := map[string]bool{}
	err := fs.WalkDir(migrations, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		sql, err := fs.ReadFile(migrations, path)
		for _, m := range createTable.FindAllStringSubmatch(string(sql), -1) {
			names[strings.ToLower(m[1])] = true
		}
		return err
	})
	if err != nil {
		panic("auditor: the migrations of the main database: " + err.Error()) // they are part of the program
	}
	return names
}

// readsByHand tells whether a command of the backup account reads the system's data in a form that neither pg_dump
// nor the file copy uses.
func readsByHand(command string) bool {
	text, certain := scan(command, true)
	if !certain {
		return true
	}
	for statement := range strings.SplitSeq(strings.ToLower(text), ";") {
		statement = strings.Join(strings.Fields(statement), " ")
		if slices.ContainsFunc(backupForms, func(f *regexp.Regexp) bool { return f.MatchString(statement) }) {
			continue
		}
		words := strings.FieldsFunc(statement, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if slices.ContainsFunc(words, func(w string) bool {
			return mainTables[w] || strings.Contains(w, "_to_xml") || slices.Contains(readingFunctions, w)
		}) {
			return true
		}
	}
	return false
}
