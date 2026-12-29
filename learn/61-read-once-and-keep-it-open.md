# Read once, and keep the file open

## The problem
- The officer signs the fingerprint of a file. So the file must not change between the reading and the signature.
- The simple answer is to read it again at the click. A large disk image takes about an hour to read. Nobody waits a second hour, and the click would not be answered.

## The idea
- The program opens the file and reads it once.
- It does not close it. An open file stays the same file, also when another is put under its name.
- At the click it asks two things: has the open file the same size and time of change, and does the name still lead to it?

## What it does not prove
- A program that changes the content and then sets the time back is not seen at signing.
- The officer signs "the file had this fingerprint when I read it". That stays true. The next comparison of the fingerprint finds a later change.
- So the window says when the file was read, and that it was not read again.

## Where it is used
- In the signing program until 2026-12-30. Since ADR-063 the browser reads the files; it breaks the reading off by itself when the file was changed after it was chosen.
