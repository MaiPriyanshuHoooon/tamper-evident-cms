# Is the shelf empty, or is this the wrong shelf?

- **Everyday picture:** you find an empty shelf. Either everything was taken, or you are in the wrong room. A label fixed to the right shelf tells them apart.
- **On a server:** a disk that is not mounted leaves an ordinary empty folder. A check that reads it would report every file as lost and put every case on hold.
- **The mark:** the folder of evidence files gets one small file, `.cms-evidence-store`, when the store is made. A folder with none of the expected files and no mark is "not readable": one alert, no result for any file.
- **Why the mark is written only once:** if the program wrote it again at every start, it would also write it into the empty folder of the missing disk, and the check would be switched off.
- **What it does not do:** it does not protect files. It only says which of two faults has happened. Both raise an alert.
- Where: `server/internal/storage/storage.go` (`Mark`), `server/internal/auditor/filecheck.go` (`isStore`).
