# ADR-062: Trigram indexes for the search of cases

**Status:** Accepted 2026-12-29 (Priyanshu asked for the indexes; the details below are Claude's).

## Context
- The search of cases (F5.15) finds a word anywhere in a text, for example "7777" in "FIR-7777/2025". An ordinary index serves only the beginning of a text, so every search read every case.
- Measured with 20,000 cases and 60,000 items on the Mac: 0.6 to 0.9 seconds for one count.

## Decision
- **`pg_trgm`**, an extension that is part of PostgreSQL. It cuts a text into groups of three characters. Two indexes hold these groups: one for the case (reference, FIR number, station), one for the item (mark, make, model, serial number, IMEI).
- **A schema of its own, `trgm`.** It is in no search path, so nothing in it can stand in the place of another function.
- **The check of the database at start stays strict.** It allows this one extension, only in this schema, only on the main server, and only functions from PostgreSQL's own compiled file. Anything else is refused as before.
- **Who may find what does not change.** The condition of the role stands in the same SQL query as the words.
- **Not taken:** full text search. It finds whole words, not a part of a number. A search program of its own would be one more server with a copy of the case data.

## Consequences
- The same searches take about 10 milliseconds. The page finds the same cases as before.
- A word of one or two characters holds no group of three. It is still compared with every case (about 0.12 seconds).
- The indexes took 19 MB for this amount. Each save of a case or an item also writes its index.
- On systems of the Red Hat family the extension is in the package `postgresql-contrib`. It must be installed on the main server and on the computer of the restore drill.
