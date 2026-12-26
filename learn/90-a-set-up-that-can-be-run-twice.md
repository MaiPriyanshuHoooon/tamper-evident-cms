# A set-up that can be run twice

**Everyday picture.** A checklist says "the door has a lock", not "fit a lock". If the lock is there, you do nothing. You can walk through the list any number of times.

**The technical picture.** Each step looks first and changes only what differs: the file, the certificate, the browser setting. The program writes down what it added itself. When it takes things out, it takes only those, so a setting that the organisation had before stays.

**Check before change.** Everything that can be wrong (settings, files against the release's fingerprints) is checked before the first change, so a bad copy leaves the computer as it was.

**Where.** `server/cmd/cms-setup/`, ADR-053.
