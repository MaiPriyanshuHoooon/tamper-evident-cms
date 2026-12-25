# Keeping some old backups and not all (NFR-AVL-01)

## The problem
A backup is made every night. Without a rule the store fills up. A rule that removes files can also remove the wrong ones.

## The rule
- Keep **every** backup of the last 90 days.
- Keep **one of each month** for a year: the newest of the month.
- Keep **the 90 newest files** in every case.

## Why the third line
Age is worked out from the clock. A clock can be wrong. Backups can fail for months. A count of files does not depend on either.

## Other care
- Remove only after a new backup was made. A broken job must not eat the old ones.
- Remove only files that look exactly like the job's own. A link or a folder is left alone.
- A time in the future means something is wrong. Remove nothing and say so.

## In this project
`server/internal/backup/prune.go`.
