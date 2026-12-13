# Comparing with an independent copy

**In one line:** a hash chain on one server can be rebuilt by whoever controls that server, so the Auditor server keeps its own copy and compares the main database with it every 30 seconds.

## Why a chain alone is not enough
- Changing block 2 breaks the link to block 3. But the person who changed it can recalculate every later code too.
- In a test on a laptop, 100,000 blocks were recalculated in 0.27 seconds. Speed gives no protection.
- What gives protection is a second copy held by someone else: the Auditor server, on another machine, run by another person, with no shared password.

## How the 30-second comparison works
```mermaid
flowchart LR
  A[Auditor: expected rows,<br/>from its own blocks] --> C{Same?}
  B[Main database: rows now,<br/>read in one snapshot] --> C
  C -- yes --> W[wait 30 s]
  C -- no --> H[alert + hold + full check]
```
1. The Auditor knows what each record should say, because it holds every block. It keeps the expected rows in memory.
2. With its own read-only account it reads the case rows and block codes in one `REPEATABLE READ` snapshot. Readers take no locks, so officers are not slowed.
3. A difference, or no finished round for 60 seconds, is an alert.

## What it costs
- Test result on a laptop, with 100,000 blocks and 30,000 item rows:
  - recalculating every block code took 0.3 s;
  - one digest per case took 0.05 s;
  - together that is about 1–2% of one core every 30 seconds.
- The cost grows with the ledger. The upgrade path is to read only the rows whose PostgreSQL row version (`xmin`) changed since the last round:
  - any SQL change gives a row a new `xmin`;
  - freezing keeps the old value;
  - the full read moves to the hourly check.

## Why not triggers or permissions alone
- Whoever controls the database can switch off triggers and permissions.
- An independent copy cannot be changed from the main server.
- The same idea is used in Certificate Transparency (RFC 6962): an append-only Merkle log, checked by independent monitors.
