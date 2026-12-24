# ADR-038: The access gateway is OpenSSH and sudo, and the Auditor server keeps the recordings

**Status:** Proposed 2026-12-24. Decides the tool left open by [ADR-005](ADR-005-access-gateway.md).

## Context
- Administrators must reach servers and the database only through a gateway that records every session and command and copies the record to the Auditor server (FR-GW-01).
- The system has no outside network, and a new dependency needs approval.

## Decision
- **OpenSSH and sudo of the distribution.** The gateway has its own `sshd` with one forced command. It starts the onward `ssh` or `psql` under `sudo`, as an account that the administrator is not. `sudo` writes the recording as root's files (input and output, written at once; a session that cannot be recorded ends).
- **The administrator never holds a key of a server.** Servers and the database accept the gateway's address only: `AllowUsers`, root-owned key files, `pg_hba.conf`, `nftables`.
- **The copy:** `cms-server gatewaylog` sends every new byte to an address of its own on the Auditor server, with the gateway's own certificate. The Auditor keeps the bytes add-only, each with its fingerprint. It alerts on: other bytes for a part it has; a file cut or removed; a missing or re-used number; a session not ended after 24 hours; one minute of silence. It reuses the alerts, the pinned TLS and the sender of the command log.

| Way | Why chosen or not |
|---|---|
| OpenSSH + sudo I/O log | **Chosen.** In the base system. The recorder is root, so the administrator cannot stop it or edit its files. Leaves out what follows a password prompt |
| OpenSSH + `script` | In the base system. Records typed passwords. No numbering |
| `pam_tty_audit` with `auditd` | Keystrokes only, no output |
| `tlog`, `sudo_logsrvd` | Extra packages; need approval. They give nothing that the copy above does not |
| Bastion products | A large new dependency with its own server, accounts and database |

## Consequences
- **What it does not stop:**
  - **Root of the gateway** can switch the recording off, use the onward keys without `sudo`, or change a recording before it is sent (about one second). Seen: the sender stopping (silence alert), and a change to what has already arrived. **Not seen:** a session that was never recorded. For the database, the command log still shows the sign-in.
  - **Root of a server, or a person at its console,** is not recorded at all and can open another way in. Changes to the database are still detected by the Auditor. Changes to the server itself are not.
  - **A recording stopped halfway:** ending the recording process ends the session. The recording stays "not ended"; the Auditor alerts after 24 hours. It cannot tell this from a session still open before that.
- **A recording is what crossed the terminal,** not every command that ran. A script's content, or text typed with echo switched off, may not be readable.
- **Passwords:** input after a password prompt is kept as stars. A password typed with no prompt, or before the prompt appears, is recorded.
- Recordings can hold case data that was shown on a screen. They are kept on the Auditor server, in its database and its encrypted backup.
- The gateway has no DSC sign-in: it uses SSH keys.
- Gateway sessions are not ledger blocks. They are not actions on a case.
- **Hardware Option 1** puts the gateway on Server 1. Then root of Server 1 is root of the gateway. A machine of its own is the stronger way.
