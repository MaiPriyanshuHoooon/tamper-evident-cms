-- The blocks of no case (the records of users) are read from the last one already known onwards.

CREATE INDEX blocks_no_case ON blocks (n) WHERE case_ref IS NULL;
