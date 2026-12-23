# ADR-028: The court package and its offline check

**Status:** Proposed 2026-12-23

## Context
- A court must be able to check one case without the laboratory's servers (FR-CRT-01, FR-VER-01).
- Other cases must not be disclosed by the package.
- A missing block must be visible, also the last one (FR-CRT-05).

## Decision
- The package is a ZIP file of plain files: the blocks, receipts and proofs as JSON, certificates and lists as DER, and the texts. The released reports are under `files/`, named by SHA-256.
- The **Auditor** signs a statement of the case at each export: count, newest code, case root, time and incidents. It gives its newest checkpoint with it. It never signs a new, unchecked checkpoint for an export.
- For each statement it signs, the Auditor writes an entry of its own audit log: the case, the number of blocks and the newest code, the time, and the officer who asked as the main server names him or her.
- Only the user blocks of the officers who signed are included. Each is tied to the checkpoint by its own inclusion proof.
- The texts are written from the signed records. The verifier writes them again and compares.
- The verifier trusts two things only, both given on the command line from paper: the fingerprint of the Auditor's key and of the root certificate. It never uses the clock of the computer.
- Server and verifier use the same Go code for signatures, trees, the order and roles of actions, and the texts.
- `certificate.txt` is one of the texts (FR-CRT-02). It is written from the signed blocks only, and the verifier compares it like the others. It can also be opened on its own, for printing, after the same checks.
- The certificate is a draft. Its wording is limited to what the documents of this repository give. Everything else is a marked blank.
- **Each signature in a block carries the verified path** from the signer to the root, not what the token held. So the fingerprint of the root is enough to check it (SDS §8).
- **The statement names the user records.** It lists the ledger numbers of the user blocks that were in force for the signatures, and the package must hold exactly these. An older record of an officer is also a true block of the ledger, so without this list an older name could take the place of the newer one.
- **A ZIP file is taken only as the export writes it.** Programs that unpack a ZIP do not all read it the same way. The verifier writes the file again from its names and compressed contents and compares byte for byte. Each content must unpack to the listed size with nothing behind it. A package that was unpacked and zipped again is refused; the unpacked folder itself is taken.
- **The output says what was checked:** the case, the number of blocks and the time of the Auditor's statement, and the number of steps without a signature.
- **No format version is added.** No package has left the system, so there is no older package a newer verifier must still accept. The first change of wording after a package has left needs one.

## Consequences
- The verifier does not repeat the checks of the data of each action, which need users and files that are not in the package. The Auditor made them; its receipts and checkpoint cover the blocks.
- A session action (no DSC) is checked for order, role stated, time and the Auditor's receipt, not for who made it.
- A change of wording in a text needs a format version, or older packages fail in newer verifiers.
- The verifier depends on the writer of ZIP files of the Go version it is built with being the same in form as the server's. Both are built from one release.
- The verifier shares packages with the server, so database and network code is linked into the program, though the checks do not call it.

## Limits
- A step without a signature (session action) is tied to no person.
- The verifier does not judge the history of users as a whole. It relies on the Auditor's statement for which records were in force.
- It takes one key of the Auditor. There is no written procedure for replacing that key, and no way to check a package across a replacement.
- It knows of a cancelled DSC only from the lists in the package, which were current at signing, and from `-crl`. A DSC that a later list cancels from an earlier date gives an alert on the Auditor server and no hold (D-62, Q23). The package is still made and says nothing of the alert. It passes without `-crl`, and fails with that list given as `-crl`.
- The package holds the lists of the issuing authorities only. A cancellation of an issuing authority by the root is noticed from a list of the root given with `-crl`; without one a `NOTE:` says that none was looked at.
- A token must hold the certificate of every authority between the officer's certificate and the root. The servers are given roots only.
- **Sizes are bounded by kind**, so that a small file cannot make the program use much memory: a block or user record at most as large as a block of the ledger (2 MiB); receipts, signatures and certificates 64 KiB; other records 64 MiB; all parts except the reports 1 GiB together. A file with a part over its bound is not unpacked. The reports are bounded one by one (20 GiB) and not together, so a small file of reports full of zeros can keep the program busy for long. It never passes.
- The Windows program has not been run on a clean Windows computer.
