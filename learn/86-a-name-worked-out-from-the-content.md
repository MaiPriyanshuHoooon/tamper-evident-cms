# A name that comes from what it names (FR-AUTH-03)

## The problem
A page is loaded again. It has lost the number the server gave to a half-sent file. How is the file found again, without trusting a name from the browser?

## The idea
Work the name out from the things that must be the same: the officer, the case, and the file's name, size and fingerprint. Take SHA-256 of them.

## What this gives
- The same file of the same officer for the same case gives the same name. Nothing has to be remembered.
- Any one of them differs: another name. One officer's parts can never land in another's file.
- The name is 64 hexadecimal characters, so it is always safe in a path.

## Care needed
- A name that can be worked out is not a secret. The server still checks who asks, every time.
- Write the parts of the name down in a fixed form (here JSON), so that `ab` + `c` and `a` + `bc` differ.

## In this project
`Info.ID` in `server/internal/partial/partial.go`. The store of evidence files does the same with the content itself.
