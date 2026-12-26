-- Every stored hash has the name of its algorithm beside it (NFR-INT-01): the fingerprint of the DSC of a sign-in,
-- and the hash of a session's token. The default is a constant, so that the rows of before have it too: the
-- add-only table is not updated, and no program needs to name it.

ALTER TABLE sign_ins ADD COLUMN cert_alg text NOT NULL DEFAULT 'SHA-256' CHECK (cert_alg = 'SHA-256');
ALTER TABLE sessions ADD COLUMN alg text NOT NULL DEFAULT 'SHA-256' CHECK (alg = 'SHA-256');
