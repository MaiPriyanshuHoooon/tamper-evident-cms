# ADR-063: Files are chosen in the browser, and the page makes their fingerprint

**Status:** Accepted 2026-12-30 by Priyanshu, after the loss below was explained to him. Replaces the file picker of [ADR-017](ADR-017-signing-program.md) and no. 2 of [ADR-013](ADR-013-second-attack-and-check.md).

## Context
- A click on **Attach** opened the signing program, because the program read each file itself and signed only fingerprints of files it had read.
- For an officer this was surprising: two windows, and a list of folders that does not look like the one of the computer.
- Three ways were offered: the program opens the computer's own file window and the protection stays; the browser's normal file window with less protection; no change. Priyanshu chose the browser's window.

## Decision
- **Attach** opens the browser's own file window. The signing program does not open for it.
- The page reads the file on the officer's computer and works out SHA-256. A file up to 8 MiB goes to the browser's own function. That function takes a file only as a whole, so for a larger one the page has a SHA-256 of its own (`web/src/sha256.ts`), which reads pieces of 2 MiB.
- The server works out SHA-256 of every file it receives, as before. If the two differ, the file is not attached.
- The signing program has no picker and reads no file for a signature. It shows each fingerprint and says that it has not read the files.

## What is lost
- The page comes from the server. Somebody who changes the page on the server can show one file and give the fingerprint of another. Before, the program refused such a signature. Now it is signed, and only an officer who compares the fingerprint by hand sees it.
- A file that is not sent to the server has no second reading: the forensic image, and the analyst's own copy of an uploaded file.
- A change of the file between Attach and the signature is not noticed. The server's copy stays the one that was attached.

- A disk image of more than about 1 TB cannot be recorded: the page reads about 170 MB a second (measured outside the browser), and a sign-in ends after 2 hours without a request (D-66). See D-90 in `REVIEW.md`.

## What the papers say
- The certificate, the timeline and `fingerprints.txt` of the court package, and the printed receipt, say that the fingerprint of an image was worked out on the analyst's computer and that this system never received the image (security audit, 2026-12-31).
- The verifier compares these texts, so the server and `cms-verify` are released together. A package made before this change fails in the newer verifier. No installation is in use, so none exists but for tests.

## What remains
- The program still shows every field that is signed, in its own window, and the PIN never reaches the page.
- The server's copy is in write-once storage and is compared with the signed fingerprint, by the server and by the Auditor.
- The report at step 10 is still downloaded and checked by the signing program, against the Auditor's copy.

## Consequences
- The pages and the signing program are updated together: an older signing program refuses files that it did not read.
- About 700 lines of the signing program and their tests are gone.

## Alternatives rejected
- The computer's own window opened by the signing program: it keeps the protection, but Priyanshu wants the normal behaviour of a web page.
- WebAssembly for the fingerprint: faster, but the pages' security policy forbids it, and it would have to be loosened.
