# Which key counts for which record (FR-AUD-01)

## The problem
After a change there are two keys. "Any key we ever had" is the wrong rule: a stolen old key would sign for ever.

## The rule
- Each record has a number. The change says the first number of the new key.
- A receipt is taken only from the key of its number. Not from an earlier one, not from a later one.

## Why time alone is not enough
Whoever signs writes the time. A thief writes an old one. A record number is already taken by the record that is kept in the Auditor's copy, so the two can be compared.

## The limit
For texts that carry only a time, an old key can still write an old date. It is said openly in ADR-049, with what limits it.

## In this project
`ledger.Keys` in `server/internal/ledger/keys.go`.
