# ADR-024: Backups are locked with HPKE; health figures come from one function
**Status:** Proposed 2026-12-23

## Context
- Backups run under a service account and must be encrypted (FR-ADM-03). The server that makes them should not be able to open them.
- A new dependency needs approval. Go's standard library has HPKE (`crypto/hpke`).
- The Super Admin's database account may see health figures only. PostgreSQL's role `pg_monitor`, used until now, also shows the statements of other sessions.

## Decision
- A backup is encrypted with HPKE (RFC 9180), base mode, DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, AES-256-GCM, one context per file, in records of 64 KiB. The exact form is in SDS §2.9.
- The key pair is made with `openssl`. The server has the public key only.
- **The health role:** `cms_health` may run one function, `cms_health()`, in the database `postgres`, which gives four figures with the rights of its owner; `pg_monitor` is taken from the admin accounts.

## Consequences
- A restore needs no program of ours: any RFC 9180 library opens a backup. `cms-server backup-open` does it.
- Losing the private key loses every backup.
- The form does not show who made a backup. Its SHA-256 is printed when it is made, kept away from that server and compared before a restore. After a restore the database must match the Auditor's copy.
- A new health figure is a change to the function, and `bootstrap` run again.
