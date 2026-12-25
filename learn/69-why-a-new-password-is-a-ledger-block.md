# 69. Why a new password is a ledger block

## The problem
- A password is stored as a fingerprint (hash) in the database.
- When an officer sets a new one, the old row is replaced.
- Whoever owns the database could copy the old row first and put it back later. The old password would work again.

## The idea
- Each change of a password or authenticator is written to the ledger.
- The stored row says which ledger block it was set under.
- At sign-in the server compares the two. An old row names an old block, so it is refused.
- The block holds no secret: only who, when and which of the two.

## In this system
- `account.renewed` is the block of a change that the officer makes alone.
- A reset by two persons works the same way (ADR-042).
- Removing blocks to get round this is what the Auditor server's copy finds.
