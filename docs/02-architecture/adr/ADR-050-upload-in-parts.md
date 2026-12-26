# ADR-050: A large file is sent in parts to a temporary folder, and the store gets it only complete

**Status:** Proposed 2026-12-26

## Context
An officer's file can be many GiB. It was sent in one request. A broken connection meant starting again (I8, D-80). The evidence store is write-once: what reaches it cannot be taken back.

## Decision
- A file larger than one part (8 MiB) is sent as `POST /api/uploads`, then parts, then `finish`. A smaller file is sent in one request, as before.
- The parts are kept in a folder that is not evidence (`upload_folder`, normally `/var/lib/cms-uploads`). Each upload is one file of bytes and one small file that says whose it is and how much is safe on disk. No database table.
- The name of an upload is SHA-256 over the officer, the case of the page, and the file's name, size and fingerprint. A draft counts as no case, so saving a new case as a draft does not begin the file again; a draft is never on hold. So the same file picked again finds its upload, and nothing from the browser becomes a path.
- The server says how much it has. A part must start there and have exactly the expected length.
- At the end the store reads the whole file, works out SHA-256 and takes it only if it is the stated one. The role and a hold are checked at every step; size, kind and fingerprint at the end.
- **No running fingerprint.** The store hashes the whole file anyway, so no hash state is saved between parts. Cost: the end of a large upload takes as long as reading and copying the file, and the disk holds it twice for that time.
- Limits: 5 unfinished uploads and 40 GiB for one officer (two of the largest files), 100 GiB for all together by stated size, removed one day after the last part, and after one hour when nothing of it has arrived.
- The page's Stop drops the officer's own upload (`POST /api/uploads/{id}/stop`), so it holds no room.
- One request at a time works on one upload; another gets "busy" and tries again.

## What happens in the middle
| Event | Result |
|---|---|
| The server is started again | What was safe on disk stays. The page goes on by itself |
| Two windows send the same file | One part at a time; each asks where the upload stands. The file is stored once |
| Sign-out, or the session ends | The next part is refused. The parts stay; the same officer goes on after signing in |
| The case or the ledger is put on hold | Every further step is refused. The parts stay until they are a day old. Nothing reaches the store |
| The disk is full | A plain message. The parts already safe stay |

## Consequences
- Every part gives an entry of the audit log, like every request that acts (FR-LOG-01): about 130 for each GiB.
- A small file is sent in one request, as before, and that request does not look at holds. The action that would name the file is refused.
- The locks are in the memory of one `cms-server`. `limit:` one server process for one folder.
- The folder holds evidence bytes for a short time. It needs the same disk encryption as the server.

## Alternatives rejected
- Writing parts into the evidence store: it is write-once, so unfinished or wrong files would stay.
- A database table for the state: the folder already has to be read, and the two could disagree.
- Letting the browser say how much was sent: it can be wrong.
- Saving the SHA-256 state between parts: the store would still hash the whole file, so it would save nothing.
