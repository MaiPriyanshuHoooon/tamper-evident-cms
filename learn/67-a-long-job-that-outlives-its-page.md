# A long job that outlives its page

- Some work takes longer than one request of a web page should, for example reading large files again.
- So the page does not do the work. It **asks** for it, and the server answers at once: "accepted".
- The server's own loop does the work and keeps the state: which part runs, how many files are read.
- The page reads that state every few seconds. If you leave and come back, it reads the same state.
- "One at a time" is then simple: while the state says "not finished", a second request is refused.
- A part that could not be done must say so. "Not checked" is never shown as "Match".
- Where: `server/internal/auditor/verify.go`, `web/src/auditor/verify.tsx`.
