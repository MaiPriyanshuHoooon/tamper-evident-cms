package db

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
)

// discard closes the session behind conn instead of returning it to the pool,
// so nothing it set (a role, a session lock) can leak into later work. Closing
// the session is what undoes them; there is no RESET to forget or to fail.
func discard(conn *sql.Conn) error {
	// database/sql closes the connection itself when Raw's function returns ErrBadConn.
	err := conn.Raw(func(any) error { return driver.ErrBadConn })
	if errors.Is(err, driver.ErrBadConn) {
		return nil
	}
	return fmt.Errorf("close database session: %v", err)
}
