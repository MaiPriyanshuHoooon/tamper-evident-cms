-- A forgotten password or a lost authenticator of an Auditor (F2.9, FR-ADM-04, ADR-042): as in the main database,
-- an account says under which reset its password and its authenticator were set. 0 is never reset.

ALTER TABLE credentials ADD COLUMN password_reset bigint NOT NULL DEFAULT 0, ADD COLUMN totp_reset bigint NOT NULL DEFAULT 0;
ALTER TABLE credentials ALTER COLUMN password_reset DROP DEFAULT, ALTER COLUMN totp_reset DROP DEFAULT;
