# One sign-in program, two sets of accounts

Two servers need the same way of signing in, but must not share anything that lets a person in.

- The **program** is shared: the same checks of password, code and DSC, the same limits on wrong attempts, the same session rules.
- The **data** is not shared: each server has its own passwords, authenticator secrets, sessions and key files.
- The program asks for the data through a small list of questions, such as "who is this user" and "is this session alive". Each server answers from its own database.

Why it matters: someone who holds the main server still cannot sign in as the Auditor on the Auditor server.

In the code: `api.Accounts` in `server/internal/api/accounts.go` and `server/internal/auditor/accounts.go`.
