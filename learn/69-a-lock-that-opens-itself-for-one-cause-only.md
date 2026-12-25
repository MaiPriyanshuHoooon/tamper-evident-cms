# A lock that opens itself, for one cause only

**The problem.** A restore from a backup removes the newest records. The system holds all work. The records are then put back exactly. Should people still wait for two officers?

**The rule used here.**
- The one who locks also decides why it locked. The locked side is never asked.
- It opens itself only for one cause: something is missing at the end, and nothing else is wrong.
- Any other finding, at any time while it is closed, puts the lock back under two keys.
- Opening is not forgiving. The incident stays open until two people have signed it.

**Why "at any time".** A record changed and then put right again leaves no trace in the next comparison. So the finding is written down when it is made, in an add-only table, and it counts even after the change is gone.

**Where.** `server/internal/auditor/lossend.go`, ADR-045.
