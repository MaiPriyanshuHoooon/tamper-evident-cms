-- Indexes for the lists behind the screens: the cases of one IO and the items of one analyst. The statistics
-- tell the planner how rare hold blocks are, so that it uses ledger_blocks_holds and does not read every block.

CREATE INDEX cases_io ON cases (io);
CREATE INDEX items_analyst ON items (analyst);
CREATE STATISTICS ledger_blocks_holds_rate ON (position('"content":{"action":"hold.'::bytea in envelope)) FROM ledger_blocks;
