# ADR-026: The Auditor's pages have their own accounts, their own address and a second web build

Status: Proposed 2026-12-23

## Context
- FR-AUD-09: the Auditor's sign-in, screens and alerts run on the Auditor server and work when the main server is down.
- The Auditor server shares no credentials with the main server.
- The main server already has sign-in, sessions, limits and page serving that have been reviewed and tested.

## Decision
- **One code, two stores.** The sign-in and page code of the main server is used by both programs, through one interface for accounts and sessions (`api.Accounts`). The Auditor gives it its own tables: `credentials` and `page_sessions`. Who may sign in is read from the Auditor's own blocks.
- **Own listener.** The pages are on their own port, without a client certificate. The link of the main server stays on its port, with certificate pinning (ADR-019). Neither answers the other's addresses.
- **Second web build.** `web/auditor/` is a second entry of the same web project, built to `web/dist-auditor`. It shares the components and the style. It loads nothing from another address.
- **Signing program.** It answers one more address, given by `-auditor-origin`.
- **Lab Manager.** The main server asks the Auditor for alerts and passes the release signature on. It stores neither.
- **Backup.** The backup account must not read the sign-ins. `pg_dump` locks every table whose definition it dumps and needs the right to read for that, so the right stays and row security hides the rows.

## Consequences
- One password and one authenticator secret more for the Auditor.
- A fault in the shared sign-in code affects both servers.
- There is no screen for the first set-up of an account on either server.
