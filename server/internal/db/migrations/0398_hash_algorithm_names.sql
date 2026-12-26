-- Every stored hash of a record has the name of its algorithm beside it (NFR-INT-01): the fingerprint of the DSC of
-- a sign-in. The default is a constant, so that the rows of before have it too: the add-only table is not updated,
-- and no program needs to name it. The columns of sessions are fixed by SDS §2.1 and are left as they are.

ALTER TABLE sign_ins ADD COLUMN cert_alg text NOT NULL DEFAULT 'SHA-256' CHECK (cert_alg = 'SHA-256');
