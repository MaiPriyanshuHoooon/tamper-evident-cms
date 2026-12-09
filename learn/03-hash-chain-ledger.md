# 03 Hash-chain ledger

**Analogy:** a bound register where each page's stamp is made from its own text plus the stamp on the page before. Rewrite page 5, and page 6's stamp no longer fits.

**Technical:**
```
Block 1          Block 2          Block 3
prev: 000…       prev: a3f9       prev: 7c21
code: a3f9  ───▶ code: 7c21  ───▶ code: e04b
```
- code = SHA-256(content ‖ previous code).
- Change block 2 and its code changes. Block 3 still points to the old code, so the link is broken.
- The table is add-only: corrections are new blocks, never edits.

**In our system:** one block per action. This is the "blockchain" in the product name: blocks linked by hashes, signed and add-only, on the organisation's own servers. There are no nodes and no consensus, because there is one organisation and one writer.
