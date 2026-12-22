-- The one-time ID of each action. An ID is used once in the whole ledger, so a
-- signed action cannot be sent again in a new block (SDS §3.6 check 5, FR-LED-06).
--
-- There is no default, on purpose. The system holds no real data yet. On a
-- database that already has blocks this migration fails and nothing changes.

ALTER TABLE blocks ADD COLUMN action_id text NOT NULL;
ALTER TABLE blocks ADD CONSTRAINT blocks_action_id_key UNIQUE (action_id);
