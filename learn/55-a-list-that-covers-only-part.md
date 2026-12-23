# A list that covers only part

- The system takes the newest list of an authority as everything that authority has cancelled.
- The standard also allows shorter lists: only the changes, only users, only some reasons, or one part of many.
- Such a list, taken as the newest, would make every certificate it leaves out good again. An honest mistake is enough.
- So a list that says it covers only some certificates is refused.
- A list may also name its address (a "distribution point") and say nothing else. It may be one part of a split list. It is taken only as the first list, or after a list of the same address.
- Where: `server/internal/auth/scope.go`.
