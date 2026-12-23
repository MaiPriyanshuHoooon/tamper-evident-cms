# One file, two readings

- A ZIP file holds its files one after another, and at the end a list of them.
- Some programs follow the list. Others read from the front. Some take another name from an extra field.
- So one ZIP can show one thing to the program that checks it and another to the person who opens it.
- Looking for each trick by name misses the next one.
- Better: accept **one layout only**. Write the file again from what was read, and compare byte for byte. Anything that was not read makes a difference.
- Where: `server/cmd/cms-verify/layout.go`.
