package db

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Open reads the address of a database; name, when not empty, is another database of the same server. hide removes
// the password from an error of the driver before the error is shown.
func Open(url, name string) (conn *sql.DB, hide func(error) error, err error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		// The driver's message can repeat the address, so it is not shown.
		return nil, nil, errors.New("the database address cannot be read")
	}
	if name != "" {
		cfg.Database = name
	}
	hide = func(err error) error {
		if err == nil || cfg.Password == "" || !strings.Contains(err.Error(), cfg.Password) {
			return err
		}
		return errors.New(strings.ReplaceAll(err.Error(), cfg.Password, "(password)"))
	}
	return stdlib.OpenDB(*cfg), hide, nil
}
