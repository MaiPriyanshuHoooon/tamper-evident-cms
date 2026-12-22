-- A lock secret belongs to one version of the registration of its case (FR-ITEM-05, D-33): the
-- case.registered or case.resubmitted block that was the latest when it was typed. Only the secret
-- of the latest version is ever shown, so one item may have one row per version.
--
-- There is no default, on purpose. The system holds no real data yet. On a database that already has
-- rows in item_secrets this migration fails ("column contains null values") and nothing changes: the
-- version an old row belongs to must not be invented. Such a database needs a decision, not a value.

ALTER TABLE item_secrets ADD COLUMN registration bigint NOT NULL REFERENCES ledger_blocks (n);
ALTER TABLE item_secrets DROP CONSTRAINT item_secrets_case_ref_mark_key;
ALTER TABLE item_secrets ADD CONSTRAINT item_secrets_version_key UNIQUE (case_ref, mark, registration);
