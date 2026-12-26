# Reminders that are worked out when the page is read

**The problem.** Officers should be told of a due case, a waiting signature or a certificate that ends. The system has no e-mail and no outside network.

**The rule used here.**
- Nothing is stored and nothing is sent. The server asks the records each time the page is opened, so a reminder cannot be out of date or left over.
- A reminder goes to the officer whose step is next. Telling everybody teaches people to ignore it.
- The number of questions to the database is fixed. It does not grow with the number of cases or users.

**Where.** `server/internal/api/reminders.go`, `web/src/reminders.tsx`, ADR-053.
