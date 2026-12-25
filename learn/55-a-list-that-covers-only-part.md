# A list that covers only part

- The system takes the newest list of an authority as everything that authority has cancelled.
- The standard also allows shorter lists: only the changes, only users, only authorities, only some reasons, or one part of many.
- Such a list, taken as the newest of everything, would make every certificate it leaves out good again. An honest mistake is enough.
- **Two kinds are safe to take**, because a certificate shows which kind it is: the list for users and the list for authorities. The system keeps the newest of each and uses it for its own kind only.
- If only the list of the wrong kind is held, the answer is "not known", and "not known" is treated as "no".
- A list limited to some reasons, to the changes, or to another issuer's certificates is refused.
- A list may also name its address (a "distribution point"). It may be one part of a split list. It is taken only as the first list of its kind, or after a list of the same address.
- Where: `server/internal/auth/scope.go`.
