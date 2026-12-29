# Trigram index

**Everyday picture.** The index at the back of a book lists whole words from their first letter. Someone remembers only the middle of a word. Now imagine an index of every three letters that stand together, with the pages for each. Look up the groups of what you remember, and keep the pages that stand in all the lists.

**How it works.**
1. "7777/2025" holds the groups `777`, `77/`, `7/2`, `/20`, `202`, `025`.
2. For each group the index has a list of rows.
3. PostgreSQL keeps the rows that stand in all the lists. These are the candidates.
4. It compares each candidate with the real word, because the groups could stand in another order.

**Why an ordinary index does not help.** It is sorted from the first character. `LIKE '%7777%'` starts anywhere, so there is no place to begin.

**What to know.**
- The query must use exactly the same expression as the index: here `lower(…)` of the joined fields.
- One or two characters make no group of three, so the index cannot help.
- An `OR` across tables can stop the use of indexes. `UNION ALL` of small queries lets each use its own.
- The index is a copy that must be written at every save. It costs some space.

**Where.** `server/internal/db/migrations/0399_search_trigrams.sql`, `server/internal/api/search.go` (`searchFor`). Decision: ADR-062.
