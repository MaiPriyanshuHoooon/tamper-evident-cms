-- The newest block of each first signer, for the reminder that a DSC ends soon (F5.16). The index and the query
-- (internal/api, signerOf) must use the same expression: the user ID after the mark, with the quote that ends it.

CREATE INDEX ledger_blocks_signer ON ledger_blocks (
    (substring(substring(envelope from position('","signatures":[{"by":"'::bytea in envelope) + 23 for 80)
        for position('\x22'::bytea in substring(envelope from position('","signatures":[{"by":"'::bytea in envelope) + 23 for 80)))),
    n)
    WHERE position('","signatures":[{"by":"'::bytea in envelope) > 0;
