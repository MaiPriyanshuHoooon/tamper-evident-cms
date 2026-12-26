# Look at the lock, not only at the room

**Everyday picture.** A guard can count the files in a locked cupboard. He should also try the door. An open door with every file still inside is already a fault.

**The technical picture.** A database keeps a **catalog**: tables about its own tables. It says who owns a table, who may change it, and which **triggers** (small checks that run before a change) are switched on. Any account may read it.

**What the system does.** Both servers read the catalog when they start. The Auditor server reads it on the main database every time it compares. If a right was given or a trigger was switched off, the table is named, before any record is changed.

**Where.** `server/internal/db/protect.go`, ADR-056.
