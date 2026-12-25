# ADR-043: Records that a restored backup lacks are put back from the Auditor's copy
**Status:** Proposed 2026-12-24

## Context
- The main server is restored from the last backup. The Auditor server holds the later blocks and receipts, names them as missing and holds the whole ledger.
- Nothing could bring them back. A server that goes on writes new blocks under the same numbers.

## Decision
- **Two commands and a file.** `cms-auditor copy-out` writes the Auditor's copy. `cms-server put-back` reads it on the stopped main server. No new network path, no new account, no new right.
- **The file is signed by the Auditor:** each receipt covers its block, and one statement covers the number of blocks, their Merkle root, the highest audit number and the account set-ups. The statement is needed because a block can have no receipt.
- **The main side trusts nothing it can check.** The database must be an exact beginning of the copy. Every block passes the checks of a rebuild, officers' signatures included. One failure changes nothing.
- **Only additions.** Blocks go in by the ledger's own insert, in one transaction with their rows, so the command log shows a normal recorded change.
- **The hold is untouched.** It ends with a full check that matches and the two signatures. Changed by ADR-045: the hold ends by itself then, and the signatures follow.
- **Numbers are not used again** (audit log, sign-ins).
- **What no record holds is lost** and is listed in the installation guide, section 13.

## Consequences
- The file holds case data. It is carried on encrypted media and deleted.
- Passwords, authenticators and lock codes set after the backup do not come back. The command names them.
- A file named by a record and held by neither store is named, and its row has size 0 for good.
- Records that the Auditor never received are lost.
- Somebody who holds the Auditor's signing key and a main server's database account could add blocks, but only with the officers' signatures on every custody and decision action.

## Not chosen
- **The main server fetching the blocks itself over the feed.** It would give the running server a way to write old blocks, at any time.
- **Writing rows as a superuser.** It needs the emergency account and switches off the protections.
