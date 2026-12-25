# Erasing a file without forgetting it

- Evidence is not kept for ever. A retention rule or a court can say that the files must go.
- **The record must stay.** Who held the item, who examined it and what was released are still true.
- **The fingerprint stays.** If a copy turns up later, it can be shown whether it is the same file.
- **A missing file is normally an alarm.** So the system must be able to tell an ordered removal from a theft.
  It does this from a signed order of two officers, held in the Auditor's own copy.
- **Order first, removal second.** The order is saved and receipted before anything is deleted. A removal that stops half way can be run again.
- **Ask the second witness again at the last moment.** Which files are still needed is decided only when the main server holds every record that the Auditor holds. A main server restored from an old backup would not know the newest cases.
- **Deleting a file is not destroying a disk.** The bytes can remain on the medium. NIST SP 800-88 names three stronger steps: clear, purge and destroy. A person does these.
- **Check the list of what was removed.** The web server can write that list, so the witness compares it with the orders it holds itself, in its hourly full check.
- Where: `server/internal/workflow/erasure.go`, `erase.go`.
