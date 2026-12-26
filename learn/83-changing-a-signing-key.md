# Changing the key that signs (FR-AUD-01)

## The problem
A server signs what it has seen. One day its key must be replaced. Old signatures must still pass. Nobody who breaks into another server may slip in a key of their own.

## The idea
- The new public key is announced in the record that cannot be rewritten: a ledger block.
- Two persons sign that block with their own tokens.
- In a planned change the old key signs the new one. A checker who knows only the old key can then follow.
- The private key is made where it is used and never travels.

## After a theft
The thief has the old key too. Its signature on a new key proves nothing. So a person must carry the new fingerprint to whoever checks: on paper.

## In this project
`server/internal/ledger/keys.go`, `server/internal/auditor/keychange.go`, ADR-049.
