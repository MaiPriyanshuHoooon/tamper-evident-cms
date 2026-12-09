# Glossary

Alphabetical. `[L n]` = the concept file in `learn/`. Add a term in the same change that introduces it.

- **Access gateway** [L 07]: the only route for administrators into servers and the database; records every session and command and copies them to the Auditor.
- **ADR (architecture decision record)**: a short file recording one design decision, its context and consequences (`docs/02-architecture/adr/`).
- **Audit log**: the read-only record of every action and attempt (who, role, IP, time, result), stored on the Auditor server.
- **Auditor server** [L 05]: a separate machine with its own administrator. It keeps its own copy of every block code, checks the ledger every hour and raises alerts.
- **Block** [L 03]: one ledger record per action: time, case, action, officer, DSC signature, file fingerprints and the previous block's code.
- **Block code** [L 03]: SHA-256 of a block's canonical content plus the previous block's code.
- **BSA Section 63**: the Bharatiya Sakshya Adhiniyam 2023 certificate needed to admit electronic records in court; it includes hash values.
- **Canonical JSON (RFC 8785)**: one fixed way to write JSON (sorted keys, no spaces), so equal content always gives equal bytes and equal hashes.
- **Case Merkle tree / case root** [L 04]: a small Merkle tree over one case's block codes; its root goes into the court package.
- **Chain of custody**: the unbroken record of who held or handled evidence, when and why.
- **Checkpoint** [L 05]: the Auditor's signed statement every hour of (number of blocks, Merkle root, time).
- **Consistency proof** [L 04]: a short proof that a newer ledger tree contains an older one unchanged, i.e. only added to.
- **Court package**: the export for court: report, custody timeline, case blocks, case root, inclusion proofs, checkpoint, fingerprints and the Section 63 certificate.
- **DSC (Digital Signature Certificate)** [L 02]: a CCA-chain certificate on a USB token; gives a legally recognised electronic signature (IT Act 2000).
- **Executor**: the Sonnet subagent that writes production code to pass the tests. It never edits tests.
- **Fingerprint (SHA-256)** [L 01]: a 64-character value calculated from a file; any change to the file changes it.
- **Hash chain** [L 03]: records where each holds the previous one's hash, so a change breaks every later link.
- **Hourly check** [L 05]: the Auditor recalculates the chain, the Merkle root and consistency, and compares them with its own copy.
- **Inclusion proof** [L 04]: about log₂ n hashes proving one block is in the ledger tree.
- **Integrity alert / on hold**: what a mismatch causes. The Lab Manager and Auditor are alerted, and work on the case stops.
- **Live standby** [L 08]: a second server that copies every change and takes over if the main server fails.
- **Merkle tree / Merkle root** [L 04]: a tree of pairwise hashes whose top value (root) fingerprints all leaves; used to pinpoint a changed block and to prove one block without the whole ledger.
- **Module / feature**: a module is a group of features (e.g. M1 Ledger); a feature is one ticket. The user reviews every feature, then every module.
- **Orchestrator**: the main Opus session; plans, splits work and briefs subagents, and stops for the user's review.
- **Pinpointing** [L 04]: walking the Merkle tree from the root down to find exactly which block changed.
- **Priority**: Critical, Urgent or Routine, set by the Lab Manager.
- **RFC 6962**: the Certificate Transparency standard whose Merkle tree hashing we follow (leaf prefix 0x00, node prefix 0x01).
- **Roles**: Investigating Officer, Lab Manager, Team Lead, Analyst, Auditor, Super Admin, Database Admin.
- **SDS / SRS**: Software Design Specification (how it works inside) / Software Requirements Specification (what it shall do).
- **Storage A / B**: A keeps case files, uploads and reports (default). B also keeps full forensic images.
- **Tamper-evident**: changes are detected. Our ledger is tamper-evident; never call it tamper-proof.
- **TDD (test-driven development)** [L 09]: write a failing test, make it pass with the least code, then tidy.
- **Test-writer**: the Sonnet subagent that writes failing tests before any code.
- **Write-once storage (WORM)** [L 06]: storage that refuses any change or replacement once a file is saved.
