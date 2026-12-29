package api

import (
	"context"
	"database/sql"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

// Remindable is what a read of the reminders takes from the database: the references of those cases.
func Remindable(ctx context.Context, tx *sql.Tx, userID string, role auth.Role, soon string) (refs []string, err error) {
	list, err := remindable(ctx, tx, userID, []auth.Role{role, ""}, soon)
	for _, c := range list {
		refs = append(refs, c.ref)
	}
	return refs, err
}

// SearchFor is the condition of the search for the words of the parameters.
func SearchFor(params ...string) string { return searchFor(params) }
