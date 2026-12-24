# Putting back what a backup lacks

## The problem
- A backup is a picture of one moment. What was done after it is not in the picture.
- Another computer, the Auditor server, has a copy of every record. But a copy is not a database.

## The idea
- The Auditor writes its records into a file and signs the file.
- The restored server reads the file and checks it as if it did not trust it.
- It adds only what is missing, at the end. It never changes what is there.

## Why it is safe to add
- Each record names the code of the record before it. So the records fit only in one order.
- Each custody record carries the officer's signature. A forged one is refused.
- The signed statement says how many records there are and what their codes are. So none can be left out.
- If the database has a record that the copy does not have, the program stops. Two histories cannot be joined by a program.

## What does not come back
- Only records come back. Drafts, open sign-ins, passwords and lock codes are not records.
- A number that was given out must not be given out again, or two things would share one name.

## Where it is used
- `server/internal/auditor/copyout.go`, `server/internal/ledger/copy.go`, `server/internal/workflow/putback.go`.
