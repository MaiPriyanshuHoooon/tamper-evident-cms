# Locking a backup with one key, opening it with another

- A backup holds everything. So it is encrypted before it reaches a disk.
- With **one** key for both, the server that makes the backups could also open them all. A thief of the server gets both.
- With a **pair** of keys, the server has the public key, which only locks. The private key, which opens, stays off the server.
- **HPKE** (RFC 9180) is the standard way to do this. It makes a fresh secret for each backup, and locks that secret to the public key.
- A large file is locked in **pieces**, so it never has to fit in memory. Each piece has a number built in, so pieces cannot be moved. The last piece is marked, so a cut file is noticed.
- The price: **lose the private key and every backup is lost**.
- What it does not prove: who made the file. Anyone with the public key can make one. So a restored database is compared with the Auditor's copy.
- Where: `server/internal/backup/backup.go`, `server/cmd/cms-server/backup.go`.
