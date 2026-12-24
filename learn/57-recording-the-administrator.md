# Recording a person who has great rights

- An administrator must work on the servers. The record of that work must not be in the administrator's hands.
- So the administrator does not connect to a server. A gateway connects, and the administrator types into that connection.
- The recorder runs as a different account (root, through `sudo`). The administrator can neither stop it nor open its files.
- The servers accept the gateway only. A rule on the server is what makes the gateway the only way; the gateway alone would be a suggestion.
- A second copy goes to the Auditor server while the session runs. What has arrived there cannot be taken back from the gateway.
- A recorder shows what it saw, not what it missed. Numbered sessions show a missing one. A steady message shows a recorder that stopped.
- It does not stop a person who controls the gateway itself, or who sits at a server's keyboard.
- Where: `deploy/gateway/`, `server/internal/dblog/recordings.go`, `server/internal/auditor/gateway.go`.
