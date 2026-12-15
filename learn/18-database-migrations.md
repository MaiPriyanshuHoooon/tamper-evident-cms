# 18 Database migrations

**Analogy:** a building's alteration register. Each change to the building is a numbered entry. A new owner reads the register to know exactly which changes were made, in which order. An entry is never rewritten once the work is done.

**Technical:**
- A migration is one numbered SQL file (`0001_ledger_tables.sql`, `0002_…`) that changes the database's structure.
- The runner applies the files in number order. Each file runs in one transaction: it either fully happens or leaves no trace.
- The table `schema_migrations` records each applied file with its SHA-256. If an applied file is later changed or removed, the runner refuses to go on, because the database would no longer match the code.
- A mistake is fixed by a **new** migration, never by editing an old one. This is the same rule the ledger follows.

**In our system:**
- Files: `server/internal/db/migrations/`. Runner: `server/internal/db/migrate.go`.
- Tests make a fresh, empty database each time and apply every migration to it (`server/internal/db/dbtest`).
- In production, migrations need the table owner, so they are run with the emergency account (SDS §2.7).
