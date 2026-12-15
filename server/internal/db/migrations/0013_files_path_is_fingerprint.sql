-- M3 audit S1: a files row must name the stored file by its fingerprint and nothing else, so a row
-- added first cannot send a fingerprint to another file or out of the store. The table is add-only,
-- so a bad row could never be corrected. (alg = 'SHA-256' is already checked in 0007.)

ALTER TABLE files ADD CONSTRAINT files_path_is_fingerprint CHECK (path = encode(sha256, 'hex'));
