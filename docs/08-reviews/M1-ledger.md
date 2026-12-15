# M1 Ledger: review record
Date: 2026-12-15 · Commits: da827a0..def760a · SRS IDs: FR-LED-01, FR-LED-02, FR-LED-03 (code half), FR-LED-06, FR-MRK-01, FR-MRK-02, NFR-INT-01, NFR-INT-02
Scope: F1.1–F1.5. F1.6 (`project`) and F1.7 (corrections) wait for the first actions (D-6) and are reviewed with the module they land in.

## Code review (code-reviewer, Opus): CHANGES REQUIRED → fixed
| # | Severity | file:line | Finding | Fixed in |
|---|---|---|---|---|
| 1 | Blocking | `server/internal/ledger/envelope.go` | Content never checked against SDS §3.1: `{}` became a block with an empty one-time ID | `fix(ledger): enforce the signed content schema and refuse invalid UTF-8` (+27 negative cases in `content_schema_test.go`, through `Bytes`, `ParseEnvelope` and `Append`) |
| 2 | Non-blocking | `envelope.go` | Invalid UTF-8 silently replaced by U+FFFD in `Content.Bytes` | same commit |
| 3 | Non-blocking | `append.go` | `saved_at` fixed before the lock | `limit:` comment (same commit); see security finding 2 |
| 4 | Non-blocking | `append.go` | Unique-violation match by substring of the constraint name | exact name, same commit |
| 5 | Non-blocking | `dbtest/dbtest.go` | Test lock released by forcing the session closed | Kept: documented `database/sql` behaviour, also used in `internal/db/conn.go` |
| 6 | Non-blocking | tech spec, `proof.go` | Clauses not marked shipped; no `limit:` on proof cost | `docs(spec): mark ledger blocks…` and the `limit:` comment |

## Security audit (security-auditor, Opus): FAIL → fixed → PASS
| # | Severity | file:line | Finding | Fixed in |
|---|---|---|---|---|
| 1 | Blocking | `envelope.go`, `block.go`, `append.go` | Go's JSON struct decoding folds key case (`Case`, `caſe` → `case`): content showing case B to an exact reader was filed under case A, with a valid signature | `fix(ledger): read signed content with exact keys so folded keys cannot change the case` — one reader, `readContent`, map with exact keys; regression cases added; re-audit refused all content and 11 envelope-level folding attacks |
| 2 | Non-blocking | `append.go` | `saved_at` before the lock can give the Auditor false "late" alerts under load | Open: noted for M6 (pass a clock and read it after the lock if the alerts appear) |
| 3 | Non-blocking | migration 0001 | `case_seq` is `int` in the table, `int64` in Go | Open: an insert past 2^31 blocks in one case would fail, not be wrong |

Out of M1 scope: signature, certificate and revocation checks (M2/M6); DSC-or-session rule per action (M4/M6); keeping the lock PIN out of `data` (M3, FR-ITEM-05); look-alike characters in case references (M3).

## Tests
`make test` → db, ledger, merkle, netcheck ok; web 1 passed. Vectors: RFC 8785 sort vector, FIPS 180-2, `sha256sum` of a fixed envelope, CT/RFC 6962 roots and Python-computed proofs. Mutation checks: Merkle size check removed → 48 failures.

## User module review
Not yet: waiting for Priyanshu.
