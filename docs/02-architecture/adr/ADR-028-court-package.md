# ADR-028: The court package and its offline check

**Status:** Proposed 2026-12-23

## Context
- A court must be able to check one case without the laboratory's servers (FR-CRT-01, FR-VER-01).
- Other cases must not be disclosed by the package.
- A missing block must be visible, also the last one (FR-CRT-05).

## Decision
- The package is a ZIP file of plain files: the blocks, receipts and proofs as JSON, certificates and lists as DER, and the texts. The released reports are under `files/`, named by SHA-256.
- The **Auditor** signs a statement of the case at each export: count, newest code, case root, time and incidents. It gives its newest checkpoint with it. It never signs a new, unchecked checkpoint for an export.
- Only the user blocks of the officers who signed are included. Each is tied to the checkpoint by its own inclusion proof.
- The texts are written from the signed records. The verifier writes them again and compares.
- The verifier trusts two things only, both given on the command line from paper: the fingerprint of the Auditor's key and of the root certificate. It never uses the clock of the computer.
- Server and verifier use the same Go code for signatures, trees, the order and roles of actions, and the texts.
- `certificate.txt` is one of the texts (FR-CRT-02). It is written from the signed blocks only, and the verifier compares it like the others. It can also be opened on its own, for printing, after the same checks.
- The certificate is a draft. Its wording is limited to what the documents of this repository give. Everything else is a marked blank.
- **No format version is added.** No package has left the system, so there is no older package a newer verifier must still accept. The first change of wording after a package has left needs one.

## Consequences
- The verifier does not repeat the checks of the data of each action, which need users and files that are not in the package. The Auditor made them; its receipts and checkpoint cover the blocks.
- A session action (no DSC) is checked for order, role stated, time and the Auditor's receipt, not for who made it.
- A change of wording in a text needs a format version, or older packages fail in newer verifiers.
- The verifier shares packages with the server, so database and network code is linked into the program, though the checks do not call it.
