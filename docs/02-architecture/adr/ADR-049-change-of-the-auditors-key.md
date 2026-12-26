# ADR-049: The Auditor server's key is changed by a ledger block of two persons

**Status:** Proposed 2026-12-26

## Context
The Auditor server signs receipts, checkpoints, signed counts and statements of a case, the blocks `hold.placed` and `hold.ended`, and the copy for a put-back. Its public key is installed on the main server, on each officer's computer and on the paper used with `cms-verify`. There was one key for the life of the system. The key must be changeable: by plan every few years, and after a loss or theft (Q25, D-80). A main server under full control of an attacker must not be able to bring in a key of its own.

## Decision
- A new key counts only by a block `auditor.key_changed`, of no case, signed by an Auditor and then by the Lab Manager. It names the old key, the new key, the reason (`planned`, `lost` or `stolen`), and the first record of the new key.
- The new private key is made on the Auditor server (`cms-auditor new-key`) and never leaves it. The ledger and the main server hold public keys only.
- **Planned:** the old key also signs the new one. The new key counts from the block's own number. It is refused, when it is prepared and when it arrives, while any record waits for its receipt: once the old private key is destroyed, a record of it that waits would never get one. The main server saves a planned change only when every record saved before it has its receipt. Without this, a record that the Auditor server held on arrival, followed by the change, would stop the ledger: the change would be refused, and the release of the hold, saved after it, could not arrive.
- **Lost or stolen:** the old key signs nothing new. The new key counts from the record after the newest receipted one. Records below that without a receipt are listed in the block and are receipted by the new key. Until the change is signed, the Auditor server stores records and signs nothing.
- **Which key is taken:**
  - A receipt: exactly the key that counts at its record number.
  - A checkpoint, a signed answer, `hold.placed`, `hold.ended`: the key of the record number, or an earlier one that was not yet replaced at the time that the text states.
- **Each program starts from the one key that it was given** and follows the blocks from there.

| Program | Key given to it | What it accepts |
|---|---|---|
| `cms-auditor` | `signing_key`, and `old_signing_key` or `old_public_key` | A change to a key that its own configuration names, and no other |
| `cms-server` | `auditor_key` (the first key; it need not be changed) | Changes in its own ledger. It saves one only after both officers' signatures, roles and certificates pass |
| Signing program | `-auditor-key` | It asks the Auditor for the changes when an answer does not verify. From its key it follows planned changes, and older keys behind a newer one |
| `cms-server restore-drill`, `cms-auditor restore-drill` | `auditor_key` of `drill.json` | Planned changes from it, and older keys behind a newer one. It does not check the officers' signatures, so after a loss or theft it must be the new key |
| `cms-verify` | the fingerprint of `-auditor` | The package carries each change block and its receipt under `keys/`. Both officers' signatures are checked |

- **The signing programs need no visit after a planned change.** After a loss or theft each computer needs the new key: it warns and accepts nothing from the new key.
- **`cms-verify` after a loss or theft** needs the fingerprint of the new key, from the paper. With an older fingerprint the package fails. After a planned change both fingerprints pass.
- The receipt's form is unchanged.

## What a stolen old key can still do
The old key can be copied. A change cannot take that back. Whoever holds it can still make:
- receipts for record numbers below the first record of the new key, with any time or late mark, or for other content at such a number;
- checkpoints, signed answers, `hold.placed` and `hold.ended` texts that state a time before the change;
- court packages that look right to a person who checks them with the old fingerprint and leaves out the change.

What limits it:
- A record that the main server sends with such a receipt is judged as any other before it is stored: signatures, roles and state. A change of the key needs both officers' signatures and a key that the Auditor server's configuration names.
- The Auditor server's own copy keeps the first content of every number, and its comparison finds another one.
- A court package made after the change has its statement and checkpoint signed by the new key, over the Auditor's copy.
- `cms-verify` with the new fingerprint fails a package in which the change is left out.
- A checkpoint saved on outside media before the theft still fixes the records up to then.
- The paper with the fingerprints must say from which date the old key is no longer to be trusted for packages made later.

## Other limits
- A signing program has no root certificate. It checks the two officers' signatures of a change with the certificates in the block. What stops a forged planned change is the old key's signature.
- A signing program learns of a change at the first answer that its key does not verify.
- A change to a key that was used before is refused.
- `put-back` reads a file, so it follows a lost or stolen key only backwards: after such a change, give it the new public key in `auditor_key`.
- After a restore from a backup made before the change, the main server's ledger or the Auditor's configuration brings the change back. The Auditor server does not start when its newest receipt is of a key that its configuration does not name.
- A change prepared but not signed by both can be replaced by a new one. It is refused if the records or keys have changed since it was prepared, also when it arrives as a block after both signed it.

## Consequences
- Migration 0371 (Auditor: the new action). The main database needs none.
- `cms-auditor` has the command `new-key` and two optional settings.
- The old private key stays on the Auditor server until the block of a planned change is recorded. Then it can be replaced by its public half, and the private key destroyed or sealed. The page **Maintenance** says so.

## Alternatives rejected
- A certificate authority for the Auditor's keys: a second key to guard, with the same problem.
- The main server announcing the new key: an attacker who controls it could bring in his own.
- Signing old receipts again with the new key: it would replace records that are add-only.
