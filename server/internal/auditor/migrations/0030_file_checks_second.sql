-- The Auditor also watches the second write-once store of the evidence files (NFR-AVL-02, SDS §5.4). A result
-- now says of which store it is: the two are kept apart, so that a fault in one does not silence the other.

ALTER TABLE file_checks ADD COLUMN second boolean NOT NULL DEFAULT false;
