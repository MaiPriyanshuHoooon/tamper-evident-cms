-- A users row is written in the same transaction as the block it points to,
-- before that block is inserted (SDS 3.4). The link is checked at commit.

ALTER TABLE users ALTER CONSTRAINT users_last_block_fkey DEFERRABLE INITIALLY DEFERRED;
