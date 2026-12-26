# M3 · Intake (steps 1–2)

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B2 Intake

## What it is
The IO registers a case and its evidence items. Files are fingerprinted while streaming and saved to write-once storage. One DSC signature submits the case and every item.

## Where
- **Code:** `server/internal/cases/`, `server/internal/storage/`, `server/internal/secrets/`
- **Read first:** SDS §2.3–2.4, §9 (lock PIN); `learn/01`, `learn/06`, `learn/14`, `learn/15`
- **Exit test:** MVP scenario step 1 (`docs/05-delivery/mvp.md` §3).

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F3.1 | Streamed SHA-256 hashing and write-once store, files named by fingerprint | FR-ITEM-03, NFR-PERF-03 | Memory does not grow with file size; a stored file cannot be replaced | `feat(storage): streamed SHA-256 and write-once file store named by fingerprint` |
| ✅ | F3.2 | Case form with the legal fields: FIR / GD / court order, police station, sections, court, pending before 1 July 2024 | FR-CASE-01, FR-CASE-04 | Missing required fields are refused | `feat(cases): case details with legal fields read with exact keys; cases table` |
| ✅ | F3.3 | Legal due date and reason, shown on every queue and sorted within priority | FR-CASE-05 | Queues sort by due date within each priority | `feat(cases): queues sorted by legal due date within priority` |
| ✅ | F3.4 | Case documents, each fingerprinted on upload | FR-CASE-02 | Each document has a SHA-256 with algorithm name | `feat(cases): case documents with fingerprint and algorithm; case_files table` |
| ✅ | F3.5 | Part A prompt for uploaded files; shown at acceptance when missing | FR-CRT-03 | Missing Part A is flagged at acceptance | `feat(cases): flag digital files without the source's Part A` |
| ✅ | F3.6 | Evidence items of the 8 types, with mark, seal, seizure details and photographs | FR-ITEM-01, FR-ITEM-02 | All 8 types can be added with their fields | `feat(cases): evidence items of 8 types with device details and condition at seizure; items table` |
| ✅ | F3.7 | Device details for the s.63 Schedule: make, model, colour, serial, IMEI / UIN / UID / MAC / Cloud ID | FR-ITEM-04 | Fields saved and in the block | `feat(cases): evidence items of 8 types with device details and condition at seizure; items table` |
| ✅ | F3.8 | Condition at seizure and at arrival | FR-ITEM-06 | Both conditions are recorded | `feat(cases): evidence items of 8 types with device details and condition at seizure; items table` |
| ✅ | F3.9 | Lock PIN, password or pattern encrypted; only the assigned analyst reveals it, with a signed block | FR-ITEM-05 | PIN in no block, log or export; others see “Held, hidden” | `feat(secrets): lock PIN sealed with AES-256-GCM; only the assigned analyst can reveal it` |
| ✅ | F3.10 | Submit with one DSC signature → one ledger block for the case and all its items | FR-CASE-03 | MVP scenario step 1 passes | `feat(cases): submit a case and all items as one signed block; case tables rebuilt from blocks` |

## Module review
- Code review: 2026-12-15, FAIL with 2 blocking findings (B1, B2), both fixed ([record](../../docs/08-reviews/M3-intake.md))
- Security audit: 2026-12-15, FAIL with 3 blocking findings (S1 to S3), fixed; PASS after the re-audit ([record](../../docs/08-reviews/M3-intake.md))

## Notes
- F3.1: the 256 MiB memory test runs in `make test`; the SRS 10 GB test is run by hand before a release. FR-ITEM-03 stays *planned* in the technical specification until the upload endpoint uses the store. True write-once (no delete even by an administrator) is the NAS (ADR-012).
- F3.2 builds the case details check (`cases.ParseDetails`) and the `cases` table. Writing the row from a signed `case.registered` block, and the case reference format, come with F3.10. `io` is not a form field: the officer is the block's actor.
- F3.6–F3.8 were built as one change (D-12): they are fields of the same item record. Condition on arrival is recorded at acceptance (M4) with the same `ParseCondition`.
- F3.9: the signed `secret.revealed` block that must come with each reveal is written by the M4 action pipeline, which calls `secrets.Reveal`. The key file is loaded with `secrets.LoadKey` at start (0400/0600 only).
- Order: F3.5 (Part A flag at acceptance) needs the evidence items, so it is built after F3.6.
- F3.10 extends M1 F1.6 to the case tables (`cases.Project`, `cases.Rebuild`). The technical-specification clauses for M3 stay *planned* until the intake screens and endpoints (M5) use this code end to end.
- Extend M1 F1.6 `project` with the case blocks; build M1 F1.7 (corrections, SDS §3.5) once the case and item fields exist (D-6).
