-- The Auditor marks a receipt "late" when a block fails its time check (SDS §3.6),
-- and the mark is part of what it signs, so it is kept with the receipt.
-- The default is only there to fill rows that exist when the column is added,
-- without an UPDATE on an add-only table. Package feed always writes the value.
ALTER TABLE receipts ADD COLUMN late boolean NOT NULL DEFAULT false;
