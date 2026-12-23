-- The blocks of a month, for the Lab Manager's figures (FR-DASH-04). The time of saving is inside the envelope,
-- which is canonical JSON, so it is the text after "saved_at". The index and the query must use the same
-- expression. The text of a time in UTC sorts as the time does.

CREATE INDEX ledger_blocks_saved ON ledger_blocks
    ((substring(envelope from position('","saved_at":"'::bytea in envelope) + 14 for 20)))
    WHERE case_ref IS NOT NULL;
