# Checking a record by building it again

- The ledger is the master copy. The case tables are a working copy made from it.
- To check a working copy, do not ask it about itself. Make a fresh one from the master and compare the two.
- A temporary table is a table that only one database session sees and that ends with it. It is a good place for the fresh copy.
- Compare both ways: a row that is missing and a row that is extra are both differences. `EXCEPT ALL` in SQL gives the rows of one side that the other lacks.
- Use the same function that fills the real tables. Then there is one rule, not two that may drift apart.
- Where: `server/internal/workflow/open.go`.
