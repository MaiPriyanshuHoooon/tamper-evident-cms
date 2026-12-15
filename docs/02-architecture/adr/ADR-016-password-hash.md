# ADR-016: Password hash: Argon2id from golang.org/x/crypto

**Status:** Proposed, 2026-12-15. Chosen by the build agent under CLAUDE.md §3.5; waits for the project owner's approval (`REVIEW.md` → *Decisions to confirm*, D-7).

## Context
- NFR-SEC-01 requires passwords hashed with a memory-hard function. Go's standard library has PBKDF2, which is not memory-hard, and no scrypt or Argon2.
- Writing a password hash ourselves is security code we must not write (CLAUDE.md §5).

## Decision
- Use **Argon2id** (RFC 9106) from `golang.org/x/crypto/argon2`, the Go project's own extended library. Only that package is used.
- Parameters: memory 64 MiB, 3 passes, 2 lanes, 16-byte random salt, 32-byte output. Stored in the usual PHC text form `$argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>`, so the parameters travel with each hash and can be raised later.
- Checking compares in constant time.

## Consequences
- One new module dependency, pinned in `go.sum`. It makes no network connection.
- `limit:` 64 MiB per check means about 15 sign-ins at the same moment per GiB of free memory; enough for about 50 users. Raising the parameters later re-hashes a password at its next successful sign-in.
