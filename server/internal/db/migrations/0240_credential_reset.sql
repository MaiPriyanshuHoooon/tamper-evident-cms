-- A forgotten password or a lost authenticator (F2.9, FR-ADM-04, ADR-042). The ledger says which block last reset
-- each of the two; a stored secret says which reset it was set under, and is good only while the two agree. 0 is
-- never reset. No defaults (SDS §2.1).

ALTER TABLE user_secrets ADD COLUMN password_reset bigint NOT NULL DEFAULT 0, ADD COLUMN totp_reset bigint NOT NULL DEFAULT 0;
ALTER TABLE user_secrets ALTER COLUMN password_reset DROP DEFAULT, ALTER COLUMN totp_reset DROP DEFAULT;
