# ADR-042: A password or authenticator is reset by two persons, in the ledger
**Status:** Proposed 2026-12-24

## Context
- A password that was set could not be replaced. An officer who forgot it, or lost the authenticator device, could not work again (Q12).
- One person must not be able to take over another officer's account (CLAUDE.md §6, FR-ADM-04).

## Decision
- **Two steps, the same as for any change of a user.** The Super Admin proposes and the Lab Manager confirms. The Auditor confirms for the Lab Manager's account. For the Super Admin's account the Lab Manager proposes and the Auditor confirms. So neither of the two is the person concerned.
- **In the ledger** it is the existing pair `user.proposed`, `user.confirmed`, with two more fields: `reset` (`password`, `authenticator` or `both`) and `reason` (at most 500 characters). The record itself (name, role, certificate, active) must be the one in force. There is no new action.
- **Old secrets stop with the confirmation.** A stored account says under which reset block its password and its authenticator were set. It is good only while these are the newest reset blocks of the ledger. All sessions of the user are removed in the same transaction.
- **New secrets** are set on the same page as the first ones, only with the officer's own registered DSC, within 24 hours of the confirmation. The first set-up had no such limit; only the 10 minutes for the code of a new key.
- **When one of the two is reset, the other is asked for as proof.** Password reset: a code of the present device. Device reset: the present password.
- **The sealed authenticator secret** is tied to these block numbers and to the password hash beside it. So an older row that is put back is not accepted.
- **Both servers** apply the reset to their own accounts, each from its own copy of the ledger.

## Added 2026-12-25: an officer resets one lost factor alone (D-75)
- **Why:** a forgotten password needed two other persons, and nobody could reset when two of the three oversight officers were locked out.
- **What:** a new password needs the DSC and a code of the authenticator. A new authenticator needs the DSC and the password, and a code of the new key confirms it. With both lost, the decision above applies. Nobody is signed in.
- **Proof:** a challenge held apart from those of sign-in and set-up proves the token. On the main server the officer then signs the record of the change. Wrong attempts are counted as at set-up. A code and a challenge are used once.
- **A block, not only an audit entry:** `account.renewed`, signed by the officer alone, with the factor and nothing else. The stored account then names that block, as after a reset. So the older row, put back by the owner of the database, is refused at sign-in. An audit entry alone would not stop it.
- **On the Auditor server** its own secrets are changed there and recorded in its own audit log. It writes no ledger block. A block of the main server changes nothing there.
- **Refused** while a reset by two persons is under way, for a deactivated user, for a stored account that a newer block has overtaken, and, on the main server, while the whole ledger is on hold. This is what the reset by two persons does; sign-in works during a hold and still does.
- **No alert.** The audit action is `account.renew`, so the alert for a second set-up does not fire. `put-back` names officers who renewed after the backup.
- **The officer is told** at the next sign-in, with the block number on the main server.
- **Price:** whoever holds the token with its PIN and the authenticator can set a new password, and whoever holds the token with its PIN and the password can set a new authenticator.
- **Limit:** after a database is restored, an officer who renewed after the backup has older secrets than the ledger allows. That officer needs a reset by two persons.
- **Limit:** on the Auditor server an older row, put back by the owner of its database, is accepted again. Only the audit log of that server shows the change.
- **Limit:** a server and an Auditor from before this change refuse the new block, and an older signing program refuses to sign it. All are updated together.

## Not chosen
- A new pair of actions: a second two-step mechanism and new rules in the Auditor, for the same two signatures.
- A flag or a blank row in `user_secrets`: it is not in the ledger, so an old row put back would not be noticed.
- A one-time password made by an administrator: that person would know a secret of another.

## Consequences
- Old ledgers stay valid, and the tables are rebuilt from the blocks as before. A server and an Auditor from before this change refuse a block with a reset, so both are updated together.
- **Nobody can reset when two of the only Super Admin, the only Lab Manager and the only Auditor are locked out.** A second account for one of these roles, held by another person, prevents this.
- A hold of the whole ledger refuses a reset, as other user changes.
- **Not seen:** the main server does not read the ledger again for a session that exists. A database administrator who puts a removed session row back, or who removes the reset blocks, is not stopped at sign-in. The Auditor finds removed blocks. A refused old row is recorded as a refused sign-in, but raises no alert.
- The reason is part of the block and is kept for as long as the ledger.
