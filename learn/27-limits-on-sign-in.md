# 27 Limits on sign-in

**Analogy:** a bank stops a card after a few wrong PINs. But a stranger who only knows your name must not be able to stop your card.

**Technical:**
- A guess is a password and a one-time code. Limits make guessing too slow to work.
- A limit on the account alone lets anyone lock an officer out, by typing wrong passwords under the officer's name.
- So the server first looks for the DSC token: the registered certificate, and its signature over a fresh challenge.
  - With the token, the attempt is counted on a count of its own.
  - Without it, the attempt is counted against the typed user ID and against the address.
- The attempt is counted **before** the password is checked. Otherwise many guesses sent at the same moment would all pass.
- Each password check uses 64 MiB of memory (Argon2id), so only a few run at once.

**In our system:**
- FR-AUTH-01, FR-AUTH-04; numbers in SDS §12; code in `server/internal/api/limits.go`.
- A stolen token does not give unlimited guesses: its count also stops at 5.
- **Limit:** the counts are kept in memory, so a restart of the server clears them.
