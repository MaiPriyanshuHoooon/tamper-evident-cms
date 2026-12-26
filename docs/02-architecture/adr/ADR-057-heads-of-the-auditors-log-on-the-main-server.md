# ADR-057: The main server keeps the heads of the Auditor's log and alerts

**Status:** Proposed 2026-12-26.

## Context
- FR-AUD-13 asks to chain the Auditor's audit log and alerts, and to send the head hourly to the main server.
- The audit log was chained. The alerts were not.
- Both chains lie on the Auditor server only. Whoever controls its database can cut off their end, or write them again from any point, and the chain still agrees with itself.

## Decision
- **Alerts are chained by the Auditor's database.** A trigger adds one row of `alert_chain` for each alert. Alerts are written at many places of the program; one trigger misses none. It runs when the alert's transaction ends, so that its lock is held for a moment only.
- **The main server asks; the Auditor does not send.** The request uses the pinned link that exists. No new connection and no new right.
- **The statement is signed** with the Auditor's key, as the answers about a case are. It states the newest number and code of each chain, and the code at the numbers that the main server kept last.
- **The main server keeps it** in the add-only table `auditor_heads`, once an hour.
- **A lower number or another code is an alert.** The main server queues an audit event, and the Auditor raises an alert of kind `audit_log`, as it does for a block that waits too long for a receipt (ADR-034). The main server also writes it in its own log.
- **Nothing waits for it.** An officer's work does not depend on the head.

## Consequences
- A restore of the Auditor server from a backup raises this alert once. That is correct: entries and alerts after the backup are lost.
- The alert is shown by the Auditor server, which is the server under suspicion. The line in the log of the main server and the kept statements stay outside its reach.
- A person who controls the Auditor server and holds its signing key can still state what he likes about new entries. He cannot change what was already stated without being seen.
- Not covered: entries added and removed again within one hour. Whoever can write to both databases can hide a change.
- The alerts of before this change are chained by the migration, as they stand on that day.
