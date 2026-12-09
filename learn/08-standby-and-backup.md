# 08 Standby and backup

| | Analogy | Protects against | Data lost | Back in |
|---|---|---|---|---|
| Nightly backup + weekly off-site copy | Photocopy of the register locked away | Disk failure, mistakes | Up to 1 day | Hours to days |
| Live standby server | A second clerk copying every line live | Main server failure | Nothing | Minutes |
| Backup site | A second office in another building | Fire or flood | Minutes of work | Minutes to hours |

**In our system:** hardware Option 1 = backup only. Option 2 adds a standby, and Option 3 adds a backup site. Record integrity is the same in all three; these protect availability. (RPO = how much data you can lose; RTO = how long you can be down.)
