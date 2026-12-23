# ADR-030: The report is checked and saved by the signing program, which asks the Auditor itself
**Status:** Proposed 2026-12-23

## Context
- Someone who controls the main server can change a report file and the web pages (FR-AUD-12).
- The check of a report must not rest on anything the main server or its pages say.
- Many DSC tokens hold RSA keys. TLS 1.3 takes only RSA-PSS from them.

## Decision
- `cms-auditor` listens on a second address for signing programs. The officer's DSC certificate is the sign-in.
- The signing program holds the Auditor's address, certificate fingerprint and public key from installation. The page can pass none of them.
- The page only carries the bytes. The program compares them with the release and saves the files itself, when all match.
- The token layer makes RSA-PSS with the token's own mechanism, or with raw RSA and padding made in the program.
- Files are moved into place with a hard link, which never writes over a file.
- A mismatch raises an alert, not a hold: the Auditor did not see the bytes itself.

## Consequences
- IOs' computers must reach the Auditor server on one port.
  - Added 2026-12-23: the same address now also gives each officer the receipts of what that officer signed, so every signing officer's computer must reach it (ADR-017).
- A report cannot be collected while the Auditor server is away.
- The reports folder must be on a disk with hard links.
- The page holds each report in the browser's memory on its way. A very large report needs much memory.
- Each officer's call is in the audit log as an entry that has no number of the main server.
