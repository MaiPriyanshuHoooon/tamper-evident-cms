# Resetting a sign-in without knowing any secret

## The problem
- An officer forgets the password or loses the authenticator device.
- Someone must be able to help. That someone must not get into the account.

## The idea
- Two persons only **permit** a new one. They never see or choose it.
- The officer sets it, and proves who they are with the thing that was not lost: the DSC token. If only one of the two was lost, the other is asked for too.

## Making the old one stop
- Erasing the stored password is not enough: a copy of the old row could be put back.
- So the permission is written in the ledger, which only grows. The stored password says "I was set after permission number 0". The ledger now says the newest permission is number 57. They differ, so the row is refused.
- The sealed authenticator secret is tied to that number. Changing the number in the row breaks the seal.

## What it does not do
- It cannot help when both persons who may permit are locked out themselves.
- A session that already exists is ended by removing it, not by the ledger.

## Where it is used
- `server/internal/auth/reset.go`, `server/internal/api/setup.go`. ADR-042.
