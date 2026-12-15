# The write-once file store

Evidence files must never change once they are received (FR-ITEM-03).

## How a file is saved
1. The file is read in small pieces. Each piece is written to a temporary file and added to the SHA-256 calculation at the same time. The whole file is never held in memory (NFR-PERF-03).
2. A file larger than the allowed size, or of a type not on the allowed list, is refused and the temporary file is removed.
3. The temporary file is made read-only and given its final name: the 64-character fingerprint. Nothing the user typed is used in the name.
4. If a file of that name is already there, it is never replaced. It is checked: the same fingerprint means the same file was sent again; a different one is reported as a mismatch.
5. A row in the add-only `files` table records the fingerprint, the algorithm name, size, type and time (UTC).

## Two layers
- The application never replaces or changes a stored file.
- The storage itself (a write-once NAS, ADR-012) refuses changes and deletion, even by its administrator. It is copied every night to a second write-once store.

## Checking later
`Verify` reads the file again and recalculates its fingerprint. Any change shows as a mismatch.
