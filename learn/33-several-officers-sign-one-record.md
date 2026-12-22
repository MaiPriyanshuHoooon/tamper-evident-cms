# 33 Several officers sign one record

**Analogy:** a form that needs two signatures goes from desk to desk. It is filed only when the last person has signed. Until then it can be sent back.

**Technical:**
- All officers sign exactly the same bytes. A signature cannot be moved to another text.
- The signatures are collected outside the ledger. One block is made with all of them.
- At each step the rules are checked again, because the case can change while the form waits.
- Signing and saving at the last step happen in one transaction, under the ledger lock. So the same form cannot be filed twice, and a withdrawn form cannot be filed.

**In our system:**
- Change of Investigating Officer, change of analyst after receipt, and correction of identity fields.
- All signatures within 10 minutes. After that the first officer starts again.
