# ADR-017: The signing program on the officer's computer

**Status:** Accepted, 2026-12-22, option A. The project owner gave a general approval for open decisions on that date (`REVIEW.md`, D-8), and did not look at this one by itself; please confirm it before officers install the program.

## Context
- ADR-004 left open how the browser reaches the officer's DSC USB token. SDS §3.7 and §11 say what the program must do: show the content it signs, take the PIN once per sitting, lock after 30 minutes idle, pick files itself and fingerprint them, keep a list of what it signed and check the Auditor's receipts, and at step 10 compare the report with the release block fetched from the Auditor.
- A web page cannot reach a USB token by itself. Some local program is needed.
- Tokens used in India (CCA chain) come with PKCS#11 drivers for Windows; most officers use Windows PCs.

## Options
| Option | For | Against |
|---|---|---|
| **A. Our own small Go program (`cms-signer`)**, its own window, talking to the token through the vendor's PKCS#11 driver | Shows the content in its own window, not the web page; one code base with the server (canonical JSON, ledger, receipts checks reused); one file to install | Needs a PKCS#11 binding for Go (cgo, e.g. `github.com/miekg/pkcs11`) — a new dependency; a native window toolkit or a local web page served by the program |
| B. A third-party "DSC signer" utility already used by government portals | Officers may have it already | Signs what the web page sends without showing our content in its own window, so "sign what you see" (FR-SIG-04) cannot be met; closed source; no receipt checks |
| C. Windows certificate store (CNG) through the token's minidriver | No PKCS#11 binding | Windows only; idle lock and PIN-once rules depend on each driver |

## Recommendation
Option A. The browser talks to `cms-signer` only on `127.0.0.1`, through a pairing made once per sign-in. The program's own window shows the content and the files it fingerprinted, and has the "Sign" button. The PIN is typed into the program, never into the page.

## Consequences
- New dependency (PKCS#11 binding), needing its own approval under ADR-015's rule.
- A second program to install and update on each officer's computer.
- The sign-in challenge (F2.2 `Attempt.Challenge`) is signed by `cms-signer` with the token, so the sign-in endpoint is built with F2.5.

## Details fixed on acceptance
- **Dependency:** `github.com/miekg/pkcs11` v1.1.2 (BSD-3), pinned. It is a thin binding of the standard PKCS#11 calls and brings no other package. It needs cgo, so it is used only by `cms-signer`; `cms-server` and `cms-auditor` do not import it.
- **Window:** a page the program serves itself on `127.0.0.1`, opened by the program with a secret in the address. No window toolkit is added. The CMS web page cannot read or click this page: it is another origin, and it does not know the secret.
- **Browser setting:** Chrome and Edge stop a page from the internal network from calling a program on the officer's own computer, unless the browser allows it for that address. This was seen in Chromium 159. The setting is made once, by browser policy, for the CMS address only (installation guide, section 12).
- **Tests** use SoftHSM 2 (`softhsm2` package), a software token with a real PKCS#11 driver. The drivers of the tokens the officers use must be tried on real hardware before the pilot.

## Added with the receipt check (2026-12-23)
- The list of records without a receipt is a file in the reports folder, so closing the program does not forget it. Every officer who signs therefore needs the Auditor settings of ADR-030, not only an IO, and the officer's computer must reach the Auditor's address for signing programs.
- The question for a receipt is made without a click: the token signs the TLS handshake while it is unlocked. It signs no record.
- When no token is seen, the program stops and starts the PKCS#11 driver to look again. This is tested with SoftHSM only; try it with each token model before the pilot.
