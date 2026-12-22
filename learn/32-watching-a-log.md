# Watching a log that must not go silent

- A database can write down every sign-in and every command. This is its command log.
- A change can be made and undone between two comparisons. The log still shows both commands.
- **Send it away at once.** A copy on another machine cannot be edited by the person who works on the first one.
- **List what is expected, and alert on everything else.** A list of bad commands is always too short.
- **A name is not proof.** A program can call itself anything. So also check what belongs together: the system changes a record only in the same transaction that adds a block. A change alone is a change by hand.
- **Silence is a finding.** A log that stops looks the same as a quiet day. So the watcher does something itself, with a random value, and waits to see that value in the log.
- **Keep the shape, not the values.** `UPDATE cases SET offence = ?` tells what was done without copying anyone's data or a password.
- **Do not trust the text.** A command can contain line breaks, quotes and even text that looks like a log line. Read the log with a strict reader of its format.
- Where: `server/internal/dblog/`, `server/internal/auditor/commandlog.go`, `writes.go` and `judge.go`.
