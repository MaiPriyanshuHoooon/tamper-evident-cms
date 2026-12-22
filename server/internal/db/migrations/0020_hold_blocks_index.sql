-- The hold blocks of all cases, for the lists (FR-WF-10): a few among all blocks, found without reading the
-- others. An envelope is canonical JSON, so the action is the first field of its content and these bytes stand in
-- every hold block. The predicate must be the same text in workflow.Held.

CREATE INDEX ledger_blocks_holds ON ledger_blocks (case_ref, case_seq)
    WHERE position('"content":{"action":"hold.'::bytea in envelope) > 0;
