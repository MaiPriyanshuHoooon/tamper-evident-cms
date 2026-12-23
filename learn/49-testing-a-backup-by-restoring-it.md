# Testing a backup by restoring it

- A backup that was never restored is only a hope. The file can be complete and still not restore.
- A **restore drill** restores it on a spare computer and checks the result.
- **Empty first.** The drill refuses a database that holds a table. So it can never write over the real one.
- **Accept, then restore.** The whole encrypted file is checked before any of it goes into the database.
- **Streaming.** The opened dump goes from one program straight into the other. It is never a file on a disk.
- **A restored copy is checked like the original:** the chain of blocks, the Auditor's receipts, and the Auditor's signed count of each case. An older copy may hold fewer blocks, never different ones.
- **A failed job must be visible.** A systemd timer marks it as failed. Somebody must still look.
- Where: `server/internal/backup/drill.go`, `deploy/systemd/`.
